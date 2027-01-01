//! Native shell of the desktop application: tray icon, main window, Daemon
//! supervision and the relay of the local API's contract routes.
//!
//! Every displayed text comes from the web view (window title, tray tooltip
//! and menu labels). The local API token never leaves this process: it is
//! in no command result, error, event nor log line.

#[cfg(target_os = "linux")]
pub mod appimage;
pub mod autostart;
pub mod daemon;
pub mod http;
pub mod ingame;
pub mod links;
pub mod macapp;
pub mod notify;
pub mod play;
pub mod program;
pub mod redact;
pub mod rest;
pub mod routes;
pub mod tray;

use std::sync::{Arc, Mutex};
use std::time::Instant;

use serde::{Deserialize, Serialize};
use tauri::image::Image;
use tauri::menu::{Menu, MenuEvent, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, TrayIcon, TrayIconBuilder, TrayIconEvent};
use tauri::{
    AppHandle, Emitter, Manager, RunEvent, Runtime, State, WebviewWindowBuilder, Window,
    WindowEvent,
};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;

use crate::autostart::AutostartState;
use crate::daemon::{lock, DaemonState, RelayResponse, Supervisor};
use crate::ingame::InGame;
use crate::play::{Opening as Arrival, Play, Step};
use crate::redact::log_line;
use crate::rest::{Rest, Wake};
use crate::tray::{icon_bytes, window_mode, TrayModel, WindowMode};

/// Id of the tray icon.
const TRAY_ID: &str = "main";
/// Label of the main window (`tauri.conf.json`).
const MAIN_WINDOW: &str = "main";
/// Event sent to the web view for a tray action. Payload: the string
/// `"sync_now"`, `"open"` or `"conflicts"`.
const TRAY_ACTION_EVENT: &str = "tray-action";
/// Event sent to the web view when the game opened from here has ended. Payload:
/// the name the web view gave to that game.
const GAME_OVER_EVENT: &str = "game-over";
/// `1` disables the tray icon.
const ENV_NO_TRAY: &str = "SYNCSAVE_NO_TRAY";

/// Rejection of a command, as the web view receives it: `{ "code": "..." }`,
/// one of `daemon_unreachable`, `daemon_timeout` (a call outlasted its wait
/// while the Daemon still answers), `route_not_allowed`,
/// `invalid_tray_model`, `invalid_url`, `invalid_notification`, `invalid_ingame`,
/// `invalid_game`,
/// `autostart_unsupported`, `autostart_failed` or `internal_error`.
#[derive(Serialize, Debug, Clone, PartialEq, Eq)]
struct CommandError {
    code: String,
}

impl CommandError {
    fn new(code: &str) -> Self {
        Self {
            code: code.to_owned(),
        }
    }
}

/// The tray model last applied, to skip identical updates.
struct TrayState(Mutex<Option<TrayModel>>);

/// What closing the main window does, decided once at setup.
struct ModeState(WindowMode);

/// Whether closing the main window hides it: the tray icon brings it back.
fn hides<R: Runtime>(app: &AppHandle<R>) -> bool {
    app.try_state::<ModeState>()
        .is_some_and(|mode| mode.0 == WindowMode::Hide)
}

/// One window is opened at a time.
struct Opening(Mutex<()>);

/// Runs blocking work (sockets, files, processes) off the async runtime.
async fn run_blocking<T, F>(work: F) -> Result<T, CommandError>
where
    T: Send + 'static,
    F: FnOnce() -> T + Send + 'static,
{
    tauri::async_runtime::spawn_blocking(work)
        .await
        .map_err(|_| CommandError::new("internal_error"))
}

/// Relays one call to the local API. `body` is the JSON text of the request
/// body, if any. Resolves to `{ status, body }` with the token removed.
#[tauri::command]
async fn local_api(
    supervisor: State<'_, Arc<Supervisor>>,
    method: String,
    path: String,
    body: Option<String>,
) -> Result<RelayResponse, CommandError> {
    let supervisor = Arc::clone(supervisor.inner());
    run_blocking(move || supervisor.relay(&method, &path, body.as_deref()))
        .await?
        .map_err(|err| CommandError::new(err.code()))
}

/// Probes the Daemon: `{ state: "connected" | "unreachable", launched_by_app }`.
#[tauri::command]
async fn daemon_state(supervisor: State<'_, Arc<Supervisor>>) -> Result<DaemonState, CommandError> {
    let supervisor = Arc::clone(supervisor.inner());
    run_blocking(move || supervisor.state()).await
}

/// Launches the Daemon unless one answers, then waits for it (up to 10 s);
/// a Daemon the app launched that still does not answer is killed and
/// launched again, once.
#[tauri::command]
async fn restart_daemon(
    supervisor: State<'_, Arc<Supervisor>>,
) -> Result<DaemonState, CommandError> {
    let supervisor = Arc::clone(supervisor.inner());
    run_blocking(move || supervisor.restart()).await
}

/// Applies the tray model of the web view. A synchronous command: it runs on
/// the main thread, where menus are built.
#[tauri::command]
fn update_tray(
    app: AppHandle,
    tray_state: State<'_, TrayState>,
    model: TrayModel,
) -> Result<(), CommandError> {
    if model.validate().is_err() {
        return Err(CommandError::new("invalid_tray_model"));
    }
    let mut last = lock(&tray_state.0);
    if last.as_ref() == Some(&model) {
        return Ok(());
    }
    // Without a tray icon the model is only stored.
    if let Some(icon) = app.tray_by_id(TRAY_ID) {
        if apply_tray(&app, &icon, &model).is_err() {
            log_line("could not update the tray icon", "");
            return Err(CommandError::new("internal_error"));
        }
    }
    *last = Some(model);
    Ok(())
}

/// Whether the window offers Quit itself: when closing only minimizes it,
/// there may be no tray menu to quit from (E04-REQ-08).
#[tauri::command]
fn quit_in_window(app: AppHandle) -> bool {
    app.try_state::<ModeState>()
        .is_some_and(|mode| mode.0 == WindowMode::Minimize)
}

/// Quits from the window, as the tray's `quit` entry does.
#[tauri::command]
fn quit(app: AppHandle) {
    quit_app(&app);
}

/// Opens the native folder picker of the system (story 4.5, E04-REQ-72):
/// the player shows the save folder of an emulator that was not found.
/// Resolves to the folder chosen, or `null` when the player cancels. The
/// web view gets this string only; it passes it as it is to
/// `POST /v1/links`, where the Daemon checks it (INV-14). No permission nor
/// capability is added: the picker is the only effect.
#[tauri::command]
async fn pick_folder() -> Option<String> {
    rfd::AsyncFileDialog::new()
        .pick_folder()
        .await
        .map(|folder| folder.path().to_string_lossy().into_owned())
}

/// Shows and focuses the window, for a game that waits for the choice of
/// the player on a Conflict (story 4.3, E04-REQ-103).
#[tauri::command]
fn show_window(app: AppHandle) {
    show_main(&app);
}

/// What a new web view starts with: whether its window is hidden, opened to
/// tell what happened since the last one, the tray action to run, and the game
/// that has just ended, if any.
#[derive(Serialize, Debug, Clone, PartialEq, Eq)]
struct Start {
    background: bool,
    action: Option<String>,
    game: Option<String>,
}

/// Tells a new web view why it was opened; the action and the game are given
/// once.
#[tauri::command]
fn started(rest: State<'_, Rest>) -> Start {
    Start {
        background: rest.quiet(),
        action: rest.take(),
        game: rest.take_game(),
    }
}

/// The web view has nothing left to do nor to tell: its window goes when it
/// has been hidden long enough and the tray icon can bring it back. `mark` is
/// the `attention` of `GET /v1/launches` it saw last. Resolves to whether the
/// window goes.
#[tauri::command]
async fn rest(app: AppHandle, mark: String) -> bool {
    close_hidden(&app, mark)
}

/// Closes the window that has been hidden long enough, `mark` being the last
/// one it saw; whether it did.
fn close_hidden(app: &AppHandle, mark: String) -> bool {
    let Some(window) = app.get_webview_window(MAIN_WINDOW) else {
        return false;
    };
    if !hides(app) || window.is_visible().unwrap_or(true) {
        return false;
    }
    if !app.state::<Rest>().may(Instant::now(), mark) {
        return false;
    }
    if window.destroy().is_err() {
        log_line("could not close the hidden window", "");
        app.state::<Rest>().hidden(Instant::now(), false);
        return false;
    }
    true
}

/// The player pressed "Play": the emulator may take the front, and what runs
/// before it is noted ([`program::before`]).
#[tauri::command]
fn game_coming(play: State<'_, Play>) {
    play.coming(program::before());
}

/// The Daemon opened the emulator of `game`, as the web view names it: once it
/// shows, it gets the front and the window goes, as when it is closed. `back`:
/// the window comes back when the emulator closes. Resolves to `false` when no
/// emulator came; the window then stays.
#[tauri::command]
async fn game_opened(app: AppHandle, game: String, back: bool) -> Result<bool, CommandError> {
    if !play::valid_game(&game) {
        return Err(CommandError::new("invalid_game"));
    }
    run_blocking(move || give_place(&app, back.then_some(game))).await
}

/// Opens a link the Daemon gave (the account space, the purchase page) in
/// the browser of the system (story 4.6, E04-REQ-90, E04-REQ-93). Anything
/// but an `http(s)` link without credentials is refused as `invalid_url`
/// ([`links::valid_url`]). The link carries a single-use code: it is never
/// logged.
#[tauri::command]
fn open_url(app: AppHandle, url: String) -> Result<(), CommandError> {
    if !links::valid_url(&url) {
        return Err(CommandError::new("invalid_url"));
    }
    let opened = app.opener().open_url(url, None::<&str>);
    opened.map_err(|_| {
        log_line("could not open a link in the browser", "");
        CommandError::new("internal_error")
    })
}

/// Shows a system notification whose texts the web view translated
/// (story 4.6, ECR-23); `invalid_notification` for a blank title or a text
/// too long ([`notify::valid_texts`]).
#[tauri::command]
fn show_notification(app: AppHandle, title: String, body: String) -> Result<(), CommandError> {
    if !notify::valid_texts(&title, &body) {
        return Err(CommandError::new("invalid_notification"));
    }
    let builder = app.notification().builder();
    let shown = builder.title(title).body(body).show();
    shown.map_err(|_| {
        log_line("could not show a system notification", "");
        CommandError::new("internal_error")
    })
}

/// What the About section shows (story 4.6).
#[derive(Serialize, Debug, Clone, PartialEq, Eq)]
struct AppInfo {
    version: String,
    /// `macos`, `windows` or `linux`.
    platform: &'static str,
    /// The application of macOS is not in an Applications folder.
    misplaced: bool,
}

/// The version of the application, its system and its place.
#[tauri::command]
fn app_info(app: AppHandle) -> AppInfo {
    AppInfo {
        version: app.package_info().version.to_string(),
        platform: std::env::consts::OS,
        misplaced: macapp::misplaced(),
    }
}

/// The labels of the menu bar of macOS, given by the web view.
#[derive(Deserialize, Debug)]
#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
struct AppMenuLabels {
    about: String,
    hide: String,
    hide_others: String,
    show_all: String,
    quit: String,
    edit: String,
    undo: String,
    redo: String,
    cut: String,
    copy: String,
    paste: String,
    select_all: String,
    window: String,
    minimize: String,
    close: String,
}

/// Builds the menu bar of macOS in the language of the player; a synchronous
/// command, on the main thread, where menus are built. Elsewhere, nothing.
#[tauri::command]
fn set_app_menu(app: AppHandle, labels: AppMenuLabels) -> Result<(), CommandError> {
    #[cfg(target_os = "macos")]
    if apply_app_menu(&app, &labels).is_err() {
        log_line("could not build the menu bar", "");
        return Err(CommandError::new("internal_error"));
    }
    #[cfg(not(target_os = "macos"))]
    let _ = (app, labels);
    Ok(())
}

#[cfg(target_os = "macos")]
fn apply_app_menu<R: Runtime>(app: &AppHandle<R>, l: &AppMenuLabels) -> tauri::Result<()> {
    use tauri::menu::SubmenuBuilder;
    let about = PredefinedMenuItem::about(app, Some(&l.about), None)?;
    // Our own entry, not the one of the system: the Daemon stops as well
    // (handle_menu_event).
    let quit = MenuItem::with_id(app, "quit", &l.quit, true, Some("Cmd+Q"))?;
    let product = SubmenuBuilder::new(app, app.package_info().name.as_str())
        .item(&about)
        .separator()
        .item(&PredefinedMenuItem::hide(app, Some(&l.hide))?)
        .item(&PredefinedMenuItem::hide_others(app, Some(&l.hide_others))?)
        .item(&PredefinedMenuItem::show_all(app, Some(&l.show_all))?)
        .separator()
        .item(&quit)
        .build()?;
    let edit = SubmenuBuilder::new(app, &l.edit)
        .item(&PredefinedMenuItem::undo(app, Some(&l.undo))?)
        .item(&PredefinedMenuItem::redo(app, Some(&l.redo))?)
        .separator()
        .item(&PredefinedMenuItem::cut(app, Some(&l.cut))?)
        .item(&PredefinedMenuItem::copy(app, Some(&l.copy))?)
        .item(&PredefinedMenuItem::paste(app, Some(&l.paste))?)
        .item(&PredefinedMenuItem::select_all(app, Some(&l.select_all))?)
        .build()?;
    let window = SubmenuBuilder::new(app, &l.window)
        .item(&PredefinedMenuItem::minimize(app, Some(&l.minimize))?)
        .item(&PredefinedMenuItem::close_window(app, Some(&l.close))?)
        .build()?;
    app.set_menu(Menu::with_items(app, &[&product, &edit, &window])?)?;
    Ok(())
}

/// macOS: the application is in the Dock and has a menu bar while its window
/// shows; at rest, only its icon of the menu bar stays. Elsewhere, nothing.
fn in_dock<R: Runtime>(app: &AppHandle<R>, shown: bool) {
    #[cfg(target_os = "macos")]
    {
        let policy = if shown {
            tauri::ActivationPolicy::Regular
        } else {
            tauri::ActivationPolicy::Accessory
        };
        if app.set_activation_policy(policy).is_err() {
            log_line("could not change the icon of the Dock", "");
        }
    }
    #[cfg(not(target_os = "macos"))]
    let _ = (app, shown);
}

/// Whether the application starts with the session, where the shell can
/// set it (story 4.6, ECR-26): `{ supported, enabled }`.
#[tauri::command]
async fn autostart_state() -> Result<AutostartState, CommandError> {
    run_blocking(autostart::state).await
}

/// Turns the start with the session on or off, then reads it again:
/// `autostart_unsupported` where the shell cannot set it, `autostart_failed`
/// when the system refused.
#[tauri::command]
async fn set_autostart(enabled: bool) -> Result<AutostartState, CommandError> {
    run_blocking(move || autostart::set(enabled))
        .await?
        .map_err(|err| match err.kind() {
            std::io::ErrorKind::Unsupported => CommandError::new("autostart_unsupported"),
            _ => CommandError::new("autostart_failed"),
        })
}

/// What the Settings tab shows of the mark over a game, `shortcut` being the
/// one the player chose.
#[tauri::command]
async fn ingame_state(
    ingame: State<'_, Arc<InGame>>,
    shortcut: Option<String>,
) -> Result<ingame::State, CommandError> {
    let ingame = Arc::clone(ingame.inner());
    run_blocking(move || ingame.state(shortcut.as_deref())).await
}

/// Applies what the player chose for the mark over a game, with the messages in
/// their language: `invalid_ingame` for a model that cannot be shown.
#[tauri::command]
async fn set_ingame(
    ingame: State<'_, Arc<InGame>>,
    model: ingame::Model,
) -> Result<ingame::State, CommandError> {
    let ingame = Arc::clone(ingame.inner());
    run_blocking(move || ingame.set(&model))
        .await?
        .map_err(|_| CommandError::new("invalid_ingame"))
}

/// Rebuilds the menu (entries in the model's order, a separator after the
/// state line), then sets the icon and the tooltip.
fn apply_tray<R: Runtime>(
    app: &AppHandle<R>,
    icon: &TrayIcon<R>,
    model: &TrayModel,
) -> tauri::Result<()> {
    let menu = Menu::new(app)?;
    for (index, item) in model.items.iter().enumerate() {
        let entry = MenuItem::with_id(
            app,
            item.id.as_str(),
            item.label.as_str(),
            item.enabled,
            None::<&str>,
        )?;
        menu.append(&entry)?;
        if item.id == "status" && index + 1 < model.items.len() {
            menu.append(&PredefinedMenuItem::separator(app)?)?;
        }
    }
    icon.set_menu(Some(menu))?;
    if let Some(bytes) = icon_bytes(&model.icon) {
        icon.set_icon(Some(Image::from_bytes(bytes)?))?;
    }
    let tooltip = if model.tooltip.is_empty() {
        None
    } else {
        Some(model.tooltip.as_str())
    };
    icon.set_tooltip(tooltip)?;
    Ok(())
}

/// Builds the tray icon with the `ok` image and no text: texts and the menu
/// arrive with the first `update_tray`. Returns whether it was built.
fn build_tray<R: Runtime>(app: &AppHandle<R>) -> bool {
    let Some(bytes) = icon_bytes("ok") else {
        return false;
    };
    let image = match Image::from_bytes(bytes) {
        Ok(image) => image,
        Err(_) => {
            log_line("the tray icon image is invalid", "");
            return false;
        }
    };
    let built = TrayIconBuilder::<R>::with_id(TRAY_ID)
        .icon(image)
        .show_menu_on_left_click(true)
        .on_menu_event(handle_menu_event)
        .on_tray_icon_event(handle_tray_event)
        .build(app);
    match built {
        Ok(_) => true,
        Err(_) => {
            log_line("could not create the tray icon", "");
            false
        }
    }
}

fn handle_menu_event<R: Runtime>(app: &AppHandle<R>, event: MenuEvent) {
    let id: &str = event.id().as_ref();
    match id {
        "sync_now" => sync_now(app),
        "conflicts" => open_with(app, "conflicts"),
        "open" => open_main(app),
        "quit" => quit_app(app),
        // The state line is informative only.
        "status" => {}
        _ => log_line("ignored an unknown tray menu entry", ""),
    }
}

fn handle_tray_event<R: Runtime>(icon: &TrayIcon<R>, event: TrayIconEvent) {
    if let TrayIconEvent::DoubleClick { button, .. } = event {
        if matches!(button, MouseButton::Left) {
            open_main(icon.app_handle());
        }
    }
}

/// Closing the main window hides or minimizes it; the app and the Daemon
/// keep running. Quitting goes through the tray's `quit` entry or, when
/// closing only minimizes, the window's own Quit button (`quit` command).
fn handle_window_event<R: Runtime>(window: &Window<R>, event: &WindowEvent) {
    if let WindowEvent::CloseRequested { api, .. } = event {
        if window.label() != MAIN_WINDOW {
            return;
        }
        api.prevent_close();
        // Before setup decided, minimize: the window stays reachable.
        let mode = window
            .try_state::<ModeState>()
            .map(|state| state.0)
            .unwrap_or(WindowMode::Minimize);
        leave(window.app_handle(), mode);
    }
}

/// The window goes, as its closing wants.
fn leave<R: Runtime>(app: &AppHandle<R>, mode: WindowMode) {
    let Some(window) = app.get_webview_window(MAIN_WINDOW) else {
        return;
    };
    let done = match mode {
        WindowMode::Hide => {
            if let Some(rest) = app.try_state::<Rest>() {
                rest.hidden(Instant::now(), false);
            }
            let hidden = window.hide();
            in_dock(app, false);
            hidden
        }
        WindowMode::Minimize => window.minimize(),
    };
    if done.is_err() {
        log_line("could not hide or minimize the main window", "");
    }
}

/// Waits for the emulator the Daemon has just started, then gives it the place
/// of the window; whether it came. `game`: the one to come back on.
fn give_place(app: &AppHandle, game: Option<String>) -> bool {
    let play = app.state::<Play>();
    let (turn, before, last) = play.opening();
    let mut arrival = Arrival::new(Instant::now(), program::SEES_WINDOWS);
    let id = loop {
        let seen = program::look(daemon::DAEMON_FILE_NAME, &before, last);
        match arrival.step(seen, Instant::now()) {
            Step::Leave(id) => break id,
            Step::GiveUp => return false,
            Step::Wait => std::thread::sleep(play::LOOK_EVERY),
        }
        if !play.is_turn(turn) {
            // Another press took over: it tells what becomes of it.
            return true;
        }
    };
    let running = program::Running::of(id);
    // While the window is in front: only then may it give the front away.
    program::to_front(id);
    let game = game.filter(|_| running.is_some());
    play.leaves(turn, id, game, program::slept());
    leave(app, app.state::<ModeState>().0);
    rest_in_game(app.clone(), turn);
    if let Some(running) = running.filter(|_| play.waits(turn)) {
        await_end(app.clone(), turn, id, running);
    }
    true
}

/// Closes the hidden window of a game that goes on, when the web view did not ask
/// for it: nothing of it stays while the player plays.
fn rest_in_game(app: AppHandle, turn: u64) {
    let spawned = std::thread::Builder::new()
        .name("game-rest".to_owned())
        .spawn(move || {
            let supervisor = Arc::clone(app.state::<Arc<Supervisor>>().inner());
            let launches = || {
                let answer = supervisor.relay("GET", "/v1/launches", None).ok()?;
                (answer.status == 200).then_some(answer.body)
            };
            // What the web view has just seen: a change since is told later.
            let Some(mark) = launches().and_then(|body| rest::attention(&body)) else {
                return;
            };
            std::thread::sleep(play::RESTS_WITHIN);
            let there = app.get_webview_window(MAIN_WINDOW).is_some();
            if there
                && app.state::<Play>().is_turn(turn)
                && launches().is_some_and(|body| !rest::is_over(&body))
            {
                close_hidden(&app, mark);
            }
        });
    if spawned.is_err() {
        log_line("could not start the rest of the window", "");
    }
}

/// Brings the window back once the game ended. The thread sleeps all along: the
/// system wakes it.
fn await_end(app: AppHandle, turn: u64, id: u32, running: program::Running) {
    let spawned = std::thread::Builder::new()
        .name("game-end".to_owned())
        .spawn(move || {
            running.wait();
            drop(running);
            let play = app.state::<Play>();
            if !play.waits(turn) || program::session_ends() {
                return;
            }
            let free = no_emulator(&app, id);
            if let Some(game) = play.returns(turn, program::slept(), free) {
                come_back(&app, game);
            }
        });
    if spawned.is_err() {
        log_line("could not wait for the end of the game", "");
    }
}

/// Whether no other emulator runs, once the program `id` ended. Where its list
/// of emulators is known, the processes tell it at once; elsewhere the Daemon
/// does, within its next turn.
fn no_emulator(app: &AppHandle, id: u32) -> bool {
    let supervisor = Arc::clone(app.state::<Arc<Supervisor>>().inner());
    let ask = |path: &str| {
        let answer = supervisor.relay("GET", path, None).ok()?;
        (answer.status == 200).then_some(answer.body)
    };
    let names = ask("/v1/play").map_or_else(Vec::new, |body| ingame::emulators_of(&body));
    let start = Instant::now();
    loop {
        let (free, within) = match program::any_runs(&names, id) {
            Some(runs) => (!runs, play::FREE_WITHIN),
            None => (
                ask("/v1/launches").is_some_and(|body| rest::is_over(&body)),
                play::SENT_WITHIN,
            ),
        };
        if free || start.elapsed() >= within {
            return free;
        }
        std::thread::sleep(play::FREE_EVERY);
    }
}

/// The window comes back on the shelf, on `game`.
fn come_back(app: &AppHandle, game: String) {
    if app.get_webview_window(MAIN_WINDOW).is_none() {
        app.state::<Rest>().keep_game(game);
        open_window(app, true);
        return;
    }
    show_main(app);
    if app.emit(GAME_OVER_EVENT, game).is_err() {
        log_line("could not tell the window that the game ended", "");
    }
}

fn emit_action<R: Runtime>(app: &AppHandle<R>, action: &str) {
    if app.emit(TRAY_ACTION_EVENT, action).is_err() {
        log_line("could not send a tray action to the window", "");
    }
}

/// Shows, restores and focuses the main window; opens it when the application
/// is at rest.
fn show_main<R: Runtime>(app: &AppHandle<R>) {
    if let Some(play) = app.try_state::<Play>() {
        play.opened_by_hand();
    }
    let Some(window) = app.get_webview_window(MAIN_WINDOW) else {
        open_window(app, true);
        return;
    };
    if let Some(rest) = app.try_state::<Rest>() {
        rest.shown();
    }
    in_dock(app, true);
    let steps = [window.show(), window.unminimize(), window.set_focus()];
    if steps.iter().any(Result::is_err) {
        log_line("could not bring the main window forward", "");
    }
}

/// Opens the main window again, shown or hidden. On a thread of its own: on
/// Windows, building a window from an event of the main thread waits for ever.
fn open_window<R: Runtime>(app: &AppHandle<R>, visible: bool) {
    let app = app.clone();
    let spawned = std::thread::Builder::new()
        .name("window-open".to_owned())
        .spawn(move || {
            let opening = app.state::<Opening>();
            let _one_at_a_time = lock(&opening.0);
            if app.get_webview_window(MAIN_WINDOW).is_some() {
                if visible {
                    show_main(&app);
                }
                return;
            }
            let rest = app.state::<Rest>();
            rest.opening(!visible);
            let Some(config) = app.config().app.windows.first() else {
                return;
            };
            if visible {
                in_dock(&app, true);
            }
            let built = WebviewWindowBuilder::from_config(&app, config)
                .and_then(|builder| builder.visible(visible).build());
            match built {
                Ok(window) if visible => {
                    rest.shown();
                    let _ = window.set_focus();
                }
                Ok(_) => rest.hidden(Instant::now(), true),
                Err(_) => log_line("could not open the main window", ""),
            }
        });
    if spawned.is_err() {
        log_line("could not start the thread of the window", "");
    }
}

fn open_main<R: Runtime>(app: &AppHandle<R>) {
    open_with(app, "open");
}

/// Shows the window for a tray action: the one that is there gets it now, a new
/// one when it starts.
fn open_with<R: Runtime>(app: &AppHandle<R>, action: &str) {
    if app.get_webview_window(MAIN_WINDOW).is_none() {
        if let Some(rest) = app.try_state::<Rest>() {
            rest.keep(action);
        }
        // Opens it, for there is none.
        show_main(app);
        return;
    }
    show_main(app);
    emit_action(app, action);
}

/// "Sync now" from the tray: the web view does it and shows it; without one,
/// the shell asks the Daemon itself.
fn sync_now<R: Runtime>(app: &AppHandle<R>) {
    if app.get_webview_window(MAIN_WINDOW).is_some() {
        emit_action(app, "sync_now");
        return;
    }
    let supervisor = Arc::clone(app.state::<Arc<Supervisor>>().inner());
    let spawned = std::thread::Builder::new()
        .name("tray-sync".to_owned())
        .spawn(move || {
            // A failure is in the marks of the Daemon: the window tells it.
            let _ = supervisor.relay("POST", "/v1/sync", None);
        });
    if spawned.is_err() {
        log_line("could not start the synchronisation thread", "");
    }
}

/// Whether somebody may be looking at the window.
fn is_seen<R: Runtime>(app: &AppHandle<R>) -> bool {
    app.get_webview_window(MAIN_WINDOW)
        .is_some_and(|w| w.is_visible().unwrap_or(true) && !w.is_minimized().unwrap_or(false))
}

/// Installs a new version while nobody looks. The installer of Windows, and the
/// Daemon of macOS, stop the application, then its Daemon, and start the new
/// one; on Linux the
/// Daemon replaces the AppImage and [`watch_appimage`] restarts.
fn update_alone<R: Runtime>(app: &AppHandle<R>, supervisor: &Supervisor) {
    for step in rest::UPDATE_STEPS {
        if is_seen(app) {
            return;
        }
        // A refusal is in the status of the Daemon, which tells it and says
        // when to try again.
        match supervisor.relay("POST", "/v1/update/apply", Some(step)) {
            Ok(answer) if answer.status == 200 && rest::goes_on(&answer.body) => {}
            _ => return,
        }
    }
}

/// While nobody sees the window, there or not, looks at the Daemon: one that
/// stopped starts again, whatever the web view does. Without a window, tells
/// what concerns the player as well. A new version installs then.
fn watch_at_rest(app: AppHandle, supervisor: Arc<Supervisor>) {
    let spawned = std::thread::Builder::new()
        .name("rest-watch".to_owned())
        .spawn(move || {
            let mut mute = 0;
            loop {
                std::thread::sleep(rest::WATCH_EVERY);
                if is_seen(&app) {
                    mute = 0;
                    continue;
                }
                let window = app.get_webview_window(MAIN_WINDOW);
                let mut update = false;
                // No mark and no window: one that failed to open.
                let mark = app.state::<Rest>().mark().unwrap_or_default();
                let wake = match supervisor.relay("GET", "/v1/launches", None) {
                    Ok(answer) if answer.status == 200 => {
                        mute = 0;
                        update = rest::update_ready(&answer.body);
                        rest::wakes(&answer.body, &mark)
                    }
                    // It answers, late or something else: it runs.
                    Ok(_) | Err(daemon::RelayError::Timeout) => {
                        mute = 0;
                        Wake::Stay
                    }
                    Err(_) => {
                        mute += 1;
                        let now = if rest::is_mute(mute) {
                            supervisor.restart()
                        } else {
                            supervisor.ensure()
                        };
                        match now.state {
                            daemon::ConnState::Connected => Wake::Stay,
                            // It does not start: a window tells it.
                            daemon::ConnState::Unreachable => Wake::Look,
                        }
                    }
                };
                // A web view that is there tells it itself.
                match wake {
                    Wake::Show if window.is_none() => show_main(&app),
                    // What is new is told before anything installs.
                    Wake::Look if window.is_none() => open_window(&app, false),
                    _ if update => update_alone(&app, &supervisor),
                    _ => {}
                }
            }
        });
    if spawned.is_err() {
        log_line("could not start the watch of the application at rest", "");
    }
}

/// Stops a Daemon the app launched (never one it only connected to), then
/// exits.
fn quit_app<R: Runtime>(app: &AppHandle<R>) {
    if let Some(supervisor) = app.try_state::<Arc<Supervisor>>() {
        supervisor.kill_if_launched();
    }
    app.exit(0);
}

/// Starts the application and its Daemon again once an update replaced the
/// AppImage they run from (story 4.8). The exit stops the Daemon, as Quit
/// does; the new process starts its own.
#[cfg(target_os = "linux")]
fn watch_appimage(app: AppHandle) {
    let Some(mut watch) = appimage::Watch::from_env() else {
        return;
    };
    let spawned = std::thread::Builder::new()
        .name("appimage-watch".to_owned())
        .spawn(move || {
            while !watch.replaced() {
                std::thread::sleep(appimage::POLL_INTERVAL);
            }
            log_line("a new version is in place: restarting", "");
            let hidden = if is_seen(&app) { "0" } else { "1" };
            std::env::set_var(rest::ENV_RESTARTED_HIDDEN, hidden);
            app.request_restart();
        });
    if spawned.is_err() {
        log_line("could not watch the AppImage", "");
    }
}

/// Runs the desktop application.
pub fn run() {
    // Read once, before any thread: the Daemon and a later restart do not
    // inherit it.
    let restarted = std::env::var(rest::ENV_RESTARTED_HIDDEN).ok();
    std::env::remove_var(rest::ENV_RESTARTED_HIDDEN);
    let supervisor = Arc::new(Supervisor::from_env());
    let at_setup = Arc::clone(&supervisor);
    let at_exit = Arc::clone(&supervisor);
    let at_watch = Arc::clone(&supervisor);
    let ingame = Arc::new(InGame::new(Arc::clone(&supervisor)));
    // The single-instance plugin comes first: a second launch of the app
    // shows and focuses the running window, then exits (two shells would
    // fight over the tray and the Daemon).
    let built = tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, args, _cwd| {
            if !rest::in_background(args) {
                show_main(app);
            }
        }))
        // Called from the commands below only: the web view gets no opener nor
        // notification permission (capabilities/default.json).
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_notification::init())
        .manage(supervisor)
        .manage(ingame)
        .manage(TrayState(Mutex::new(None)))
        .manage(Rest::default())
        .manage(Play::default())
        .manage(Opening(Mutex::new(())))
        .invoke_handler(tauri::generate_handler![
            local_api,
            daemon_state,
            restart_daemon,
            update_tray,
            quit_in_window,
            quit,
            show_window,
            started,
            rest,
            game_coming,
            game_opened,
            pick_folder,
            open_url,
            show_notification,
            app_info,
            set_app_menu,
            autostart_state,
            set_autostart,
            ingame_state,
            set_ingame
        ])
        .on_window_event(handle_window_event)
        .setup(move |app| {
            // Linux, from an AppImage: start with the session (E04-REQ-26).
            autostart::ensure_from_env();
            #[cfg(target_os = "linux")]
            watch_appimage(app.handle().clone());
            let no_tray = std::env::var(ENV_NO_TRAY).ok();
            let tray_built = no_tray.as_deref() != Some("1") && build_tray(app.handle());
            let desktop = std::env::var("XDG_CURRENT_DESKTOP").ok();
            let mode = window_mode(tray_built, desktop.as_deref(), no_tray.as_deref());
            app.manage(ModeState(mode));
            // A start with the session shows nothing; without a tray, the
            // window is in the task bar.
            if let Some(window) = app.get_webview_window(MAIN_WINDOW) {
                let background = rest::starts_hidden(restarted.as_deref(), std::env::args());
                in_dock(app.handle(), !background || mode == WindowMode::Minimize);
                let done = match (background, mode) {
                    (false, _) => window.show(),
                    (true, WindowMode::Hide) => {
                        // What is open since the last time is told.
                        app.state::<Rest>().hidden(Instant::now(), true);
                        Ok(())
                    }
                    (true, WindowMode::Minimize) => window.minimize().and_then(|()| window.show()),
                };
                if done.is_err() {
                    log_line("could not show the main window", "");
                }
            }
            watch_at_rest(app.handle().clone(), Arc::clone(&at_watch));
            // Reach or launch the Daemon without blocking the window.
            let spawned = std::thread::Builder::new()
                .name("daemon-ensure".to_owned())
                .spawn(move || {
                    at_setup.ensure();
                });
            if spawned.is_err() {
                log_line("could not start the daemon supervision thread", "");
            }
            Ok(())
        })
        .build(tauri::generate_context!());
    match built {
        Ok(app) => app.run(move |app, event| match event {
            // With a tray icon, the application stays without its window; only
            // Quit, which gives a code, ends it.
            RunEvent::ExitRequested {
                api, code: None, ..
            } if hides(app) => api.prevent_exit(),
            // A Daemon the app launched stops with it.
            RunEvent::Exit => at_exit.kill_if_launched(),
            // macOS: an application that starts out of the Dock opens its window
            // behind the others.
            #[cfg(target_os = "macos")]
            RunEvent::Ready => {
                if let Some(window) = app.get_webview_window(MAIN_WINDOW) {
                    if window.is_visible().unwrap_or(false) && window.set_focus().is_err() {
                        log_line("could not bring the main window forward", "");
                    }
                }
            }
            // macOS: opened again from the Dock, the Finder or Spotlight while
            // it runs.
            #[cfg(target_os = "macos")]
            RunEvent::Reopen {
                has_visible_windows: false,
                ..
            } => show_main(app),
            _ => {}
        }),
        Err(_) => {
            log_line("the application could not start", "");
            std::process::exit(1);
        }
    }
}
