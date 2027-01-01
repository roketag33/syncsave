//! The mark on Windows: one thread with a message loop, which sleeps until
//! Windows says that another window came to the front, and one that talks to
//! the Daemon. Both end when the player turns the mark off.

use std::ptr::{null, null_mut};
use std::sync::mpsc::{channel, Receiver, Sender};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::thread;
use std::time::{Duration, Instant};

use windows_sys::Win32::Foundation::{
    CloseHandle, HWND, LPARAM, LRESULT, POINT, RECT, SIZE, WPARAM,
};
use windows_sys::Win32::Graphics::Gdi::{
    ClientToScreen, CreateCompatibleDC, CreateDIBSection, DeleteDC, DeleteObject, GetMonitorInfoW,
    MonitorFromWindow, SelectObject, AC_SRC_ALPHA, AC_SRC_OVER, BITMAPINFO, BITMAPINFOHEADER,
    BI_RGB, BLENDFUNCTION, DIB_RGB_COLORS, HMONITOR, MONITORINFO, MONITOR_DEFAULTTONEAREST,
};
use windows_sys::Win32::System::LibraryLoader::GetModuleHandleW;
use windows_sys::Win32::System::Threading::{
    GetCurrentThreadId, OpenProcess, QueryFullProcessImageNameW, PROCESS_NAME_WIN32,
    PROCESS_QUERY_LIMITED_INFORMATION,
};
use windows_sys::Win32::UI::Accessibility::{SetWinEventHook, UnhookWinEvent, HWINEVENTHOOK};
use windows_sys::Win32::UI::HiDpi::{
    GetDpiForMonitor, SetThreadDpiAwarenessContext, DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2,
    MDT_EFFECTIVE_DPI,
};
use windows_sys::Win32::UI::Input::KeyboardAndMouse::{
    RegisterHotKey, UnregisterHotKey, MOD_CONTROL, MOD_NOREPEAT, MOD_SHIFT,
};
use windows_sys::Win32::UI::WindowsAndMessaging::{
    CreateWindowExW, DefWindowProcW, DestroyWindow, DispatchMessageW, GetClientRect,
    GetForegroundWindow, GetMessageW, GetWindowThreadProcessId, IsWindow, KillTimer, PeekMessageW,
    PostThreadMessageW, RegisterClassExW, SetTimer, SetWindowPos, UnregisterClassW,
    UpdateLayeredWindow, EVENT_SYSTEM_FOREGROUND, HTTRANSPARENT, HWND_TOPMOST, MA_NOACTIVATE, MSG,
    PM_NOREMOVE, SWP_NOACTIVATE, SWP_NOMOVE, SWP_NOSIZE, SWP_SHOWWINDOW, ULW_ALPHA,
    WINEVENT_OUTOFCONTEXT, WM_APP, WM_HOTKEY, WM_MOUSEACTIVATE, WM_NCHITTEST, WM_TIMER,
    WNDCLASSEXW, WS_EX_LAYERED, WS_EX_NOACTIVATE, WS_EX_TOOLWINDOW, WS_EX_TOPMOST,
    WS_EX_TRANSPARENT, WS_POPUP,
};

use crate::draw::{draw, Picture};
use crate::rules::{is_emulator, Rules, Shortcut};
use crate::{Kind, Link, Play, Settings};

/// DIAGNOSIS, not kept.
pub static LOG: Mutex<Vec<(Instant, &str, usize, u32)>> = Mutex::new(Vec::new());
pub fn say(what: &'static str, window: HWND, code: u32) {
    lock(&LOG).push((Instant::now(), what, window as usize, code));
}

/// The class of the window of the mark.
pub const CLASS: &str = "SyncSaveInGame";

/// Another window came to the front; its handle is in `lparam`.
const FRONT: u32 = WM_APP + 1;
/// A [`Call`] waits in the channel.
const CALL: u32 = WM_APP + 2;
const HOTKEY: i32 = 1;
/// Of the corner of the game, at 100 %.
const MARGIN: u32 = 16;
/// The list of the emulators changes with the catalogue only.
const LIST_FOR: Duration = Duration::from_secs(600);

/// How long things last; the tests shorten them.
#[derive(Debug, Clone, Copy)]
pub struct Pace {
    /// How long a message shows.
    pub show: Duration,
    /// How often the Daemon is asked while an emulator is in front.
    pub look: Duration,
    /// Between two tries while the Daemon does not answer.
    pub retry: Duration,
    /// An answer that comes before shows no "sending".
    pub patience: Duration,
}

impl Default for Pace {
    fn default() -> Self {
        Pace {
            show: Duration::from_secs(3),
            look: Duration::from_secs(15),
            retry: Duration::from_secs(60),
            patience: Duration::from_millis(400),
        }
    }
}

fn lock<T>(mutex: &Mutex<T>) -> MutexGuard<'_, T> {
    mutex.lock().unwrap_or_else(PoisonError::into_inner)
}

enum Call {
    Set(Box<Settings>),
    Looked(Option<Play>),
    Answered(Kind),
    /// Whether another program holds the shortcut.
    Taken(Sender<bool>),
    Stop,
}

enum Ask {
    Look,
    Send,
}

/// The way to the thread of the mark.
#[derive(Clone)]
struct Door {
    calls: Sender<Call>,
    thread: u32,
}

impl Door {
    fn call(&self, call: Call) {
        if self.calls.send(call).is_ok() {
            unsafe { PostThreadMessageW(self.thread, CALL, 0, 0) };
        }
    }
}

struct Running {
    door: Door,
    thread: thread::JoinHandle<()>,
}

/// The mark over the game. Nothing runs until it is turned on.
pub struct Overlay {
    link: Arc<dyn Link>,
    pace: Pace,
    running: Mutex<Option<Running>>,
}

impl Overlay {
    pub fn new(link: Arc<dyn Link>) -> Self {
        Self::with_pace(link, Pace::default())
    }

    pub fn with_pace(link: Arc<dyn Link>, pace: Pace) -> Self {
        Overlay {
            link,
            pace,
            running: Mutex::new(None),
        }
    }

    /// Applies what the player chose; `None` turns the mark off, and nothing of
    /// it stays. Returns whether it is done.
    pub fn set(&self, settings: Option<Settings>) -> bool {
        let mut running = lock(&self.running);
        let Some(settings) = settings else {
            if let Some(old) = running.take() {
                old.door.call(Call::Stop);
                let _ = old.thread.join();
            }
            return true;
        };
        if running.is_none() {
            *running = start(Arc::clone(&self.link), self.pace);
        }
        match running.as_ref() {
            Some(now) => {
                now.door.call(Call::Set(Box::new(settings)));
                true
            }
            None => false,
        }
    }

    /// Whether another program holds `shortcut` now.
    pub fn taken(&self, shortcut: Shortcut) -> bool {
        if let Some(now) = lock(&self.running).as_ref() {
            let (reply, answer) = channel();
            now.door.call(Call::Taken(reply));
            if let Ok(taken) = answer.recv_timeout(Duration::from_secs(2)) {
                return taken;
            }
        }
        !is_free(shortcut)
    }
}

impl Drop for Overlay {
    fn drop(&mut self) {
        self.set(None);
    }
}

fn hold(shortcut: Shortcut) -> bool {
    let with = MOD_CONTROL | MOD_SHIFT | MOD_NOREPEAT;
    unsafe { RegisterHotKey(null_mut(), HOTKEY, with, shortcut.key()) != 0 }
}

fn release() {
    unsafe { UnregisterHotKey(null_mut(), HOTKEY) };
}

fn is_free(shortcut: Shortcut) -> bool {
    let free = hold(shortcut);
    if free {
        release();
    }
    free
}

fn start(link: Arc<dyn Link>, pace: Pace) -> Option<Running> {
    let (calls, inbox) = channel();
    let (asks, questions) = channel::<Ask>();
    let (ready, started) = channel();
    let own = calls.clone();
    let thread = thread::Builder::new()
        .name("in-game".to_owned())
        .spawn(move || {
            let mut message = MSG::default();
            // Gives this thread its message queue: nobody writes to it before.
            unsafe { PeekMessageW(&mut message, null_mut(), 0, 0, PM_NOREMOVE) };
            let door = Door {
                calls: own,
                thread: unsafe { GetCurrentThreadId() },
            };
            if ready.send(door).is_ok() {
                run(&inbox, asks, pace);
            }
        })
        .ok()?;
    let door = started.recv().ok()?;
    let back = door.clone();
    let asked = thread::Builder::new()
        .name("in-game-ask".to_owned())
        .spawn(move || {
            // Ends with the thread of the mark, which holds the other side.
            for ask in questions {
                back.call(match ask {
                    Ask::Look => Call::Looked(link.look()),
                    Ask::Send => Call::Answered(link.send()),
                });
            }
        });
    if asked.is_err() {
        door.call(Call::Stop);
        let _ = thread.join();
        return None;
    }
    Some(Running { door, thread })
}

/// Called by Windows on the thread of the mark, from its message loop.
unsafe extern "system" fn came_to_front(
    _hook: HWINEVENTHOOK,
    _event: u32,
    window: HWND,
    _object: i32,
    _child: i32,
    _thread: u32,
    _time: u32,
) {
    unsafe { PostThreadMessageW(GetCurrentThreadId(), FRONT, 0, window as LPARAM) };
}

fn run(inbox: &Receiver<Call>, asks: Sender<Ask>, pace: Pace) {
    let class = wide(CLASS);
    unsafe {
        SetThreadDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
        let shape = WNDCLASSEXW {
            cbSize: size_of::<WNDCLASSEXW>() as u32,
            lpfnWndProc: Some(answer_window),
            hInstance: GetModuleHandleW(null()),
            lpszClassName: class.as_ptr(),
            ..Default::default()
        };
        RegisterClassExW(&shape);
    }
    // Out of context: Windows writes to this thread, no code of ours goes into
    // another program.
    let hook = unsafe {
        SetWinEventHook(
            EVENT_SYSTEM_FOREGROUND,
            EVENT_SYSTEM_FOREGROUND,
            null_mut(),
            Some(came_to_front),
            0,
            0,
            WINEVENT_OUTOFCONTEXT,
        )
    };
    let mut mark = Mark {
        asks,
        pace,
        class,
        settings: None,
        rules: Rules::default(),
        processes: Vec::new(),
        listed: None,
        looking: false,
        game: null_mut(),
        held: None,
        refused: false,
        window: null_mut(),
        hide: 0,
        look: 0,
        patience: 0,
    };
    mark.ask_look();
    let mut message = MSG::default();
    'loop_: while unsafe { GetMessageW(&mut message, null_mut(), 0, 0) } > 0 {
        match message.message {
            FRONT => {
                say("event", message.lParam as HWND, 0);
                mark.front(message.lParam as HWND);
            }
            WM_HOTKEY => mark.pressed(),
            WM_TIMER if message.hwnd.is_null() => mark.timer(message.wParam),
            CALL => {
                for call in inbox.try_iter() {
                    match call {
                        Call::Set(settings) => mark.set(*settings),
                        Call::Looked(play) => mark.looked(play),
                        Call::Answered(kind) => mark.answered(kind),
                        Call::Taken(reply) => {
                            let _ = reply.send(mark.taken());
                        }
                        Call::Stop => break 'loop_,
                    }
                }
            }
            _ => {
                unsafe { DispatchMessageW(&message) };
            }
        }
    }
    mark.leave();
    unsafe {
        if !hook.is_null() {
            UnhookWinEvent(hook);
        }
        stop(&mut mark.look);
        UnregisterClassW(mark.class.as_ptr(), GetModuleHandleW(null()));
    }
}

unsafe extern "system" fn answer_window(
    window: HWND,
    message: u32,
    wparam: WPARAM,
    lparam: LPARAM,
) -> LRESULT {
    match message {
        // The clicks are for the game.
        WM_NCHITTEST => HTTRANSPARENT as LRESULT,
        WM_MOUSEACTIVATE => MA_NOACTIVATE as LRESULT,
        _ => unsafe { DefWindowProcW(window, message, wparam, lparam) },
    }
}

/// Everything here belongs to the thread of the mark.
struct Mark {
    asks: Sender<Ask>,
    pace: Pace,
    class: Vec<u16>,
    settings: Option<Settings>,
    rules: Rules,
    processes: Vec<String>,
    /// When the list was last read.
    listed: Option<Instant>,
    looking: bool,
    /// The emulator in front, null without one.
    game: HWND,
    held: Option<Shortcut>,
    /// The shortcut was asked for in a game, and another program has it.
    refused: bool,
    window: HWND,
    /// The timers, 0 when stopped.
    hide: usize,
    look: usize,
    patience: usize,
}

fn begin(timer: &mut usize, after: Duration) {
    stop(timer);
    *timer = unsafe { SetTimer(null_mut(), 0, after.as_millis() as u32, None) };
}

fn stop(timer: &mut usize) {
    if *timer != 0 {
        unsafe { KillTimer(null_mut(), *timer) };
        *timer = 0;
    }
}

impl Mark {
    fn ask_look(&mut self) {
        if !self.looking {
            self.looking = self.asks.send(Ask::Look).is_ok();
        }
    }

    fn set(&mut self, settings: Settings) {
        let changed = self.settings.as_ref().map(|s| s.shortcut) != Some(settings.shortcut);
        self.settings = Some(settings);
        say("set", self.game, 0);
        if changed {
            self.refused = false;
            self.let_go();
            self.take();
        }
    }

    /// Takes the shortcut, for as long as the emulator is in front.
    fn take(&mut self) {
        let wanted = self.settings.as_ref().and_then(|s| s.shortcut);
        if self.game.is_null() || self.held.is_some() {
            return;
        }
        if let Some(shortcut) = wanted {
            self.refused = !hold(shortcut);
            let code = unsafe { windows_sys::Win32::Foundation::GetLastError() };
            say(
                if self.refused { "REFUSED" } else { "held" },
                self.game,
                code,
            );
            self.held = (!self.refused).then_some(shortcut);
        }
    }

    fn let_go(&mut self) {
        if self.held.take().is_some() {
            release();
        }
    }

    fn taken(&self) -> bool {
        match self.settings.as_ref().and_then(|s| s.shortcut) {
            _ if self.held.is_some() => false,
            Some(shortcut) => !is_free(shortcut),
            None => false,
        }
    }

    fn front(&mut self, window: HWND) {
        let emulator =
            program(window).is_some_and(|program| is_emulator(&self.processes, &program));
        if emulator {
            let first = self.game.is_null();
            self.game = window;
            if first {
                self.take();
                self.ask_look();
                begin(&mut self.look, self.pace.look);
            }
            return;
        }
        self.leave();
        if self.listed.is_none_or(|at| at.elapsed() >= LIST_FOR) {
            self.ask_look();
        }
    }

    /// The emulator is no longer in front: the shortcut goes back to the other
    /// programs, and nothing of ours stays on the screen.
    fn leave(&mut self) {
        if self.game.is_null() {
            return;
        }
        say("leave", self.game, 0);
        self.game = null_mut();
        self.let_go();
        stop(&mut self.look);
        self.hide();
    }

    fn timer(&mut self, id: usize) {
        if id == 0 {
            return;
        }
        if id == self.hide {
            self.hide();
        } else if id == self.patience {
            stop(&mut self.patience);
            if self.rules.is_sending() && !self.game.is_null() {
                self.show(Kind::Sending);
            }
        } else if id == self.look {
            if self.game.is_null() {
                // The Daemon did not answer yet.
                stop(&mut self.look);
            } else {
                // A game that closes may leave nobody in front, without a word.
                let front = unsafe { GetForegroundWindow() };
                if !front.is_null() {
                    self.front(front);
                } else if unsafe { IsWindow(self.game) } == 0 {
                    self.leave();
                }
                if self.game.is_null() {
                    return;
                }
                self.take();
            }
            self.ask_look();
        }
    }

    fn looked(&mut self, play: Option<Play>) {
        self.looking = false;
        say("looked; front is", unsafe { GetForegroundWindow() }, 0);
        let Some(play) = play else {
            if self.game.is_null() && self.processes.is_empty() {
                begin(&mut self.look, self.pace.retry);
            }
            return;
        };
        self.listed = Some(Instant::now());
        self.processes.clone_from(&play.processes);
        if self.game.is_null() {
            // A game started before the list was there.
            let front = unsafe { GetForegroundWindow() };
            if !front.is_null() {
                self.front(front);
            }
        }
        if self.game.is_null() {
            return;
        }
        let said = self
            .settings
            .as_ref()
            .and_then(|settings| self.rules.notice(&play, settings));
        if let Some(kind) = said {
            self.show(kind);
        }
    }

    fn pressed(&mut self) {
        if self.game.is_null() || !self.rules.press() {
            return;
        }
        if self.asks.send(Ask::Send).is_ok() {
            begin(&mut self.patience, self.pace.patience);
        } else {
            self.rules.answered();
        }
    }

    fn answered(&mut self, kind: Kind) {
        stop(&mut self.patience);
        self.rules.answered();
        if !self.game.is_null() {
            self.show(kind);
        }
    }

    fn hide(&mut self) {
        stop(&mut self.hide);
        if !self.window.is_null() {
            unsafe { DestroyWindow(self.window) };
            self.window = null_mut();
        }
    }

    fn show(&mut self, kind: Kind) {
        self.hide();
        let Some(settings) = self.settings.as_ref() else {
            return;
        };
        let (area, dpi) = place(self.game);
        let picture = draw(kind, settings.text(kind), dpi);
        let margin = (MARGIN * dpi / 96) as i32;
        let at = POINT {
            x: area.left + margin,
            y: area.top + margin,
        };
        self.window = open(&self.class, &picture, at);
        // "Sending" goes as the others: a large save takes minutes, and the
        // answer shows when it comes.
        if !self.window.is_null() {
            begin(&mut self.hide, self.pace.show);
        }
    }
}

/// Where the game shows, and the scale of its display: the inside of its
/// window, or the display when that is too small for a message.
fn place(game: HWND) -> (RECT, u32) {
    let mut area = RECT::default();
    let (mut dpi, mut same) = (96, 96);
    unsafe {
        let display: HMONITOR = MonitorFromWindow(game, MONITOR_DEFAULTTONEAREST);
        GetDpiForMonitor(display, MDT_EFFECTIVE_DPI, &mut dpi, &mut same);
        let mut corner = POINT::default();
        let known = GetClientRect(game, &mut area) != 0 && ClientToScreen(game, &mut corner) != 0;
        let least = (500 * dpi / 96) as i32;
        if known && area.right >= least && area.bottom >= least / 2 {
            area.left += corner.x;
            area.right += corner.x;
            area.top += corner.y;
            area.bottom += corner.y;
        } else {
            let mut info = MONITORINFO {
                cbSize: size_of::<MONITORINFO>() as u32,
                ..Default::default()
            };
            GetMonitorInfoW(display, &mut info);
            area = info.rcWork;
        }
    }
    (area, dpi)
}

/// Opens the window of a message above the others, without the focus: null when
/// Windows refuses, and nothing shows.
fn open(class: &[u16], picture: &Picture, at: POINT) -> HWND {
    let size = SIZE {
        cx: picture.width as i32,
        cy: picture.height as i32,
    };
    unsafe {
        let window = CreateWindowExW(
            WS_EX_LAYERED | WS_EX_TRANSPARENT | WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW | WS_EX_TOPMOST,
            class.as_ptr(),
            null(),
            WS_POPUP,
            at.x,
            at.y,
            size.cx,
            size.cy,
            null_mut(),
            null_mut(),
            GetModuleHandleW(null()),
            null(),
        );
        if window.is_null() {
            return window;
        }
        if !paint(window, picture, at, size) {
            DestroyWindow(window);
            return null_mut();
        }
        SetWindowPos(
            window,
            HWND_TOPMOST,
            0,
            0,
            0,
            0,
            SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE | SWP_SHOWWINDOW,
        );
        window
    }
}

/// Gives the picture to Windows, which keeps its own copy.
unsafe fn paint(window: HWND, picture: &Picture, at: POINT, size: SIZE) -> bool {
    let shape = BITMAPINFO {
        bmiHeader: BITMAPINFOHEADER {
            biSize: size_of::<BITMAPINFOHEADER>() as u32,
            biWidth: size.cx,
            // Negative: the first row is the top one.
            biHeight: -size.cy,
            biPlanes: 1,
            biBitCount: 32,
            biCompression: BI_RGB,
            ..Default::default()
        },
        ..Default::default()
    };
    unsafe {
        let context = CreateCompatibleDC(null_mut());
        if context.is_null() {
            return false;
        }
        let mut bits = null_mut();
        let bitmap = CreateDIBSection(context, &shape, DIB_RGB_COLORS, &mut bits, null_mut(), 0);
        let mut done = false;
        if !bitmap.is_null() && !bits.is_null() {
            let pixels = &picture.pixels;
            std::ptr::copy_nonoverlapping(pixels.as_ptr(), bits.cast::<u32>(), pixels.len());
            let before = SelectObject(context, bitmap);
            let blend = BLENDFUNCTION {
                BlendOp: AC_SRC_OVER as u8,
                BlendFlags: 0,
                SourceConstantAlpha: 255,
                AlphaFormat: AC_SRC_ALPHA as u8,
            };
            let origin = POINT { x: 0, y: 0 };
            done = UpdateLayeredWindow(
                window,
                null_mut(),
                &at,
                &size,
                context,
                &origin,
                0,
                &blend,
                ULW_ALPHA,
            ) != 0;
            SelectObject(context, before);
        }
        if !bitmap.is_null() {
            DeleteObject(bitmap);
        }
        DeleteDC(context);
        done
    }
}

/// The file name of the program a window belongs to. Only the name is asked
/// for: no right to read the program is taken.
fn program(window: HWND) -> Option<String> {
    let mut name = [0u16; 1024];
    let mut length = name.len() as u32;
    unsafe {
        let mut id = 0;
        GetWindowThreadProcessId(window, &mut id);
        if id == 0 {
            return None;
        }
        let process = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, 0, id);
        if process.is_null() {
            return None;
        }
        let known =
            QueryFullProcessImageNameW(process, PROCESS_NAME_WIN32, name.as_mut_ptr(), &mut length);
        CloseHandle(process);
        if known == 0 {
            return None;
        }
    }
    let path = String::from_utf16_lossy(&name[..length as usize]);
    path.rsplit('\\').next().map(str::to_owned)
}

fn wide(text: &str) -> Vec<u16> {
    text.encode_utf16().chain(Some(0)).collect()
}
