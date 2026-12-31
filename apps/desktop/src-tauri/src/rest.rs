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

use std::sync::Mutex;
use std::time::{Duration, Instant};

use serde::Deserialize;

use crate::daemon::lock;

/// Argument of a start with the session: no window shows.
pub const BACKGROUND_ARG: &str = "--background";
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
    }

    #[test]
    fn a_start_with_the_session_shows_no_window() {
        let args = |list: &[&str]| list.iter().map(|a| (*a).to_owned()).collect::<Vec<_>>();
        assert!(in_background(args(&["app.exe", "--background"])));
        assert!(!in_background(args(&["app.exe"])));
        assert!(!in_background(args(&["app.exe", "--background-color"])));
    }
}
