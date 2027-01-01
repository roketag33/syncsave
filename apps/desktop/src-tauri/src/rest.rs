//! The application at rest: while nobody looks at its window, there is none.
//!
//! A hidden web view keeps some 200 MB for nothing while the player plays.
//! Once hidden for a while and with nothing left to tell, the web view asks to
//! rest ([`Rest::may`]): the window is destroyed, and only the tray icon and
//! the Daemon stay. A thread of the shell then reads `GET /v1/launches` now and
//! then, which measures no save, and compares its `attention` mark with the one
//! the web view saw last ([`wakes`]): when it changed, a hidden window opens,
//! tells the player as before (tray icon, notification), and rests again. A
//! game that waits for a choice opens the window itself (E04-REQ-103).
//!
//! The same look says when a new version may install by itself ([`update_ready`]):
//! only the shell knows whether somebody looks at the window.

use std::sync::Mutex;
use std::time::{Duration, Instant};

use serde::Deserialize;

use crate::daemon::lock;

/// Argument of a start with the session: no window shows.
pub const BACKGROUND_ARG: &str = "--background";
/// Set for the process an update starts again in this one's place, which keeps
/// its first arguments: `1` when no window shows, `0` otherwise.
pub const ENV_RESTARTED_HIDDEN: &str = "SYNCSAVE_RESTARTED_HIDDEN";
/// How long the window stays hidden before it may go.
pub const HIDDEN_FOR: Duration = Duration::from_secs(20);
/// How often the shell asks the Daemon while there is no window: what a hidden
/// window did.
pub const WATCH_EVERY: Duration = Duration::from_secs(30);

/// Whether a Daemon of ours that runs and says nothing is replaced after this
/// many looks without an answer; before, it may only be slow beside a game.
pub fn is_mute(looks: u32) -> bool {
    looks > 0 && looks.is_multiple_of(4)
}

/// What the shell does after a look at the Daemon.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Wake {
    /// Nothing concerns the player.
    Stay,
    /// Something changed: the web view tells it, its window hidden.
    Look,
    /// A game waits for a choice: the window shows.
    Show,
}

#[derive(Deserialize)]
struct Launches {
    #[serde(default)]
    launches: Vec<Launch>,
    #[serde(default)]
    attention: String,
    #[serde(default)]
    playing: bool,
    #[serde(default)]
    update_ready: bool,
}

#[derive(Deserialize)]
struct Launch {
    #[serde(default)]
    waiting: bool,
}

/// Compares an answer of `GET /v1/launches` with the mark the web view saw
/// last. An answer that is not understood wakes nobody, and nothing but a game
/// that waits opens a window, even hidden, while the player plays.
pub fn wakes(body: &str, mark: &str) -> Wake {
    match serde_json::from_str::<Launches>(body) {
        Ok(now) if now.launches.iter().any(|launch| launch.waiting) => Wake::Show,
        Ok(now) if now.attention != mark && !now.playing => Wake::Look,
        _ => Wake::Stay,
    }
}

/// The mark of an answer of `GET /v1/launches`; `None` when it is not understood.
pub fn attention(body: &str) -> Option<String> {
    let now = serde_json::from_str::<Launches>(body).ok()?;
    Some(now.attention)
}

/// Whether an answer of `GET /v1/launches` says that no emulator runs, and that
/// the save of the last one is dealt with.
pub fn is_over(body: &str) -> bool {
    serde_json::from_str::<Launches>(body).is_ok_and(|now| !now.playing)
}

/// Whether an answer of `GET /v1/launches` says that a new version may install
/// by itself, somebody having asked for it or not; never during a game, nor
/// before one that waits.
pub fn update_ready(body: &str) -> bool {
    serde_json::from_str::<Launches>(body).is_ok_and(|now| {
        now.update_ready && !now.playing && !now.launches.iter().any(|launch| launch.waiting)
    })
}

/// The bodies of `POST /v1/update/apply` of an update nobody watches, in order:
/// the file first, which may take long, then its install, which stops the
/// application. Somebody who opens the window in between keeps it.
pub const UPDATE_STEPS: [&str; 2] = [
    r#"{"background":true,"download_only":true}"#,
    r#"{"background":true}"#,
];

/// Whether an answer of `POST /v1/update/apply` leaves the next step to do.
pub fn goes_on(body: &str) -> bool {
    #[derive(Deserialize)]
    struct Applied {
        state: String,
    }
    serde_json::from_str::<Applied>(body).is_ok_and(|applied| applied.state == "available")
}

/// Whether this start shows no window: what the application was when an update
/// restarted it (`restarted`), else its arguments.
pub fn starts_hidden<I: IntoIterator<Item = String>>(restarted: Option<&str>, args: I) -> bool {
    match restarted {
        Some("1") => true,
        Some("0") => false,
        _ => in_background(args),
    }
}

/// Whether the arguments of a start ask for no window.
pub fn in_background<I: IntoIterator<Item = String>>(args: I) -> bool {
    args.into_iter().any(|arg| arg == BACKGROUND_ARG)
}

#[derive(Default)]
struct Inner {
    /// Since when the window is hidden; none while it shows or is not there.
    hidden: Option<Instant>,
    /// The mark the web view saw last, while there is no window.
    mark: Option<String>,
    /// The tray action the next window starts with.
    action: Option<String>,
    /// The game that has just ended, on which the next window starts.
    game: Option<String>,
    /// The window was opened hidden, to tell what happened since.
    quiet: bool,
}

/// The state of the window, for the shell only.
#[derive(Default)]
pub struct Rest(Mutex<Inner>);

impl Rest {
    /// A window is about to open, hidden (`quiet`) or not: what it asks when it
    /// starts. The watch goes on until it is there.
    pub fn opening(&self, quiet: bool) {
        lock(&self.0).quiet = quiet;
    }

    /// The window was hidden, or opened hidden (`quiet`).
    pub fn hidden(&self, now: Instant, quiet: bool) {
        let mut inner = lock(&self.0);
        inner.hidden.get_or_insert(now);
        inner.quiet = quiet;
        inner.mark = None;
    }

    /// The window shows.
    pub fn shown(&self) {
        let mut inner = lock(&self.0);
        inner.hidden = None;
        inner.mark = None;
    }

    /// Whether the window may go now, `mark` being what the web view saw last;
    /// the shell then watches in its place.
    pub fn may(&self, now: Instant, mark: String) -> bool {
        let mut inner = lock(&self.0);
        let long_enough = inner
            .hidden
            .is_some_and(|since| now.saturating_duration_since(since) >= HIDDEN_FOR);
        if long_enough {
            inner.hidden = None;
            inner.mark = Some(mark);
        }
        long_enough
    }

    /// The mark to compare with, while there is no window.
    pub fn mark(&self) -> Option<String> {
        lock(&self.0).mark.clone()
    }

    /// Keeps a tray action for the window about to open.
    pub fn keep(&self, action: &str) {
        lock(&self.0).action = Some(action.to_owned());
    }

    /// The tray action the window starts with, once.
    pub fn take(&self) -> Option<String> {
        lock(&self.0).action.take()
    }

    /// Keeps the game that has just ended for the window about to open.
    pub fn keep_game(&self, game: String) {
        lock(&self.0).game = Some(game);
    }

    /// The game the window starts on, once.
    pub fn take_game(&self) -> Option<String> {
        lock(&self.0).game.take()
    }

    /// Whether the window was opened hidden, to tell what happened since.
    pub fn quiet(&self) -> bool {
        lock(&self.0).quiet
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_what_concerns_the_player_wakes() {
        let quiet = r#"{"launches":[],"attention":"ab12"}"#;
        assert_eq!(wakes(quiet, "ab12"), Wake::Stay);
        assert_eq!(wakes(quiet, "other"), Wake::Look);
        let waiting =
            r#"{"launches":[{"launch_id":"x","waiting":true,"conflicts":[]}],"attention":"ab12"}"#;
        assert_eq!(wakes(waiting, "ab12"), Wake::Show);
        let done =
            r#"{"launches":[{"launch_id":"x","waiting":false,"conflicts":[]}],"attention":"ab12"}"#;
        assert_eq!(wakes(done, "ab12"), Wake::Stay);
        assert_eq!(wakes("not json", "ab12"), Wake::Stay);
        // During a game, only the game that waits counts.
        let playing = r#"{"launches":[],"attention":"ab12","playing":true}"#;
        assert_eq!(wakes(playing, "other"), Wake::Stay);
        let starts = r#"{"launches":[{"launch_id":"x","waiting":true,"conflicts":[]}],"attention":"ab12","playing":true}"#;
        assert_eq!(wakes(starts, "ab12"), Wake::Show);
        // A Daemon of before has no mark: the window it slept with had none.
        assert_eq!(wakes(r#"{"launches":[]}"#, ""), Wake::Stay);
    }

    #[test]
    fn a_version_installs_alone_only_when_the_daemon_says_so() {
        assert!(update_ready(
            r#"{"launches":[],"attention":"a","playing":false,"update_ready":true}"#
        ));
        assert!(!update_ready(
            r#"{"launches":[],"attention":"a","playing":false}"#
        ));
        assert!(!update_ready(
            r#"{"launches":[],"attention":"a","playing":true,"update_ready":true}"#
        ));
        assert!(!update_ready(
            r#"{"launches":[{"waiting":true}],"update_ready":true}"#
        ));
        assert!(!update_ready("not json"));
    }

    #[test]
    fn a_game_is_over_when_the_daemon_says_so() {
        assert!(is_over(r#"{"launches":[],"playing":false}"#));
        assert!(!is_over(r#"{"launches":[],"playing":true}"#));
        assert!(!is_over("not json"));
        let mark = attention(r#"{"launches":[],"attention":"ab12"}"#);
        assert_eq!(mark.as_deref(), Some("ab12"));
        assert_eq!(attention("not json"), None);
    }

    #[test]
    fn the_install_follows_a_whole_download_only() {
        assert!(goes_on(r#"{"state":"available","kind":"desktop"}"#));
        for state in ["refused", "postponed", "installed", "up_to_date"] {
            assert!(!goes_on(&format!(r#"{{"state":"{state}"}}"#)));
        }
        assert!(!goes_on("not json"));
        // Both steps are the application's own, and only the first one keeps
        // the version in place.
        assert!(UPDATE_STEPS.iter().all(|b| b.contains("background")));
        assert!(UPDATE_STEPS[0].contains("download_only"));
        assert!(!UPDATE_STEPS[1].contains("download_only"));
    }

    #[test]
    fn an_update_gives_the_application_back_as_it_was() {
        let args = |list: &[&str]| list.iter().map(|a| (*a).to_owned()).collect::<Vec<_>>();
        // Started with the session, then opened by the player.
        assert!(!starts_hidden(Some("0"), args(&["app", "--background"])));
        // Started by the player, then closed.
        assert!(starts_hidden(Some("1"), args(&["app"])));
        assert!(starts_hidden(None, args(&["app", "--background"])));
        assert!(!starts_hidden(Some("other"), args(&["app"])));
    }

    #[test]
    fn the_window_goes_once_hidden_for_long() {
        let rest = Rest::default();
        let start = Instant::now();
        assert!(!rest.may(start + HIDDEN_FOR, "m".to_owned()), "it shows");
        rest.hidden(start, false);
        assert!(
            !rest.may(start + HIDDEN_FOR / 2, "m".to_owned()),
            "too early"
        );
        // Hidden again: the first time counts.
        rest.hidden(start + HIDDEN_FOR / 2, false);
        assert_eq!(rest.mark(), None);
        assert!(rest.may(start + HIDDEN_FOR, "m".to_owned()));
        assert_eq!(rest.mark().as_deref(), Some("m"));
        // A window about to open does not end the watch: it may fail to.
        rest.opening(true);
        assert!(rest.quiet());
        assert_eq!(rest.mark().as_deref(), Some("m"));
        rest.shown();
        assert_eq!(rest.mark(), None);
        assert!(
            !rest.may(start + HIDDEN_FOR * 9, "m".to_owned()),
            "it shows again"
        );
    }

    #[test]
    fn a_slow_daemon_has_time_to_answer() {
        let replaced: Vec<u32> = (0..10).filter(|n| is_mute(*n)).collect();
        assert_eq!(replaced, [4, 8]);
    }

    #[test]
    fn an_action_waits_for_one_window() {
        let rest = Rest::default();
        rest.keep("conflicts");
        assert_eq!(rest.take().as_deref(), Some("conflicts"));
        assert_eq!(rest.take(), None);
        rest.keep_game("nds/A".to_owned());
        assert_eq!(rest.take_game().as_deref(), Some("nds/A"));
        assert_eq!(rest.take_game(), None);
    }

    #[test]
    fn a_start_with_the_session_shows_no_window() {
        let args = |list: &[&str]| list.iter().map(|a| (*a).to_owned()).collect::<Vec<_>>();
        assert!(in_background(args(&["app.exe", "--background"])));
        assert!(!in_background(args(&["app.exe"])));
        assert!(!in_background(args(&["app.exe", "--background-color"])));
    }
}
