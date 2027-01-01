//! The window gives its place to the game, then comes back.
//!
//! "Play" goes through the Daemon, which starts the emulator. The shell then
//! looks for a few seconds for what started ([`Opening`]), puts it in front and
//! hides the window as its closing does; the application rests as usual
//! (`rest.rs`). A thread sleeps until the system says that the program ended
//! ([`crate::program::Running`]): nothing is asked more often during the game.
//! The window then comes back on the same game, unless a rule of
//! [`Play::returns`] keeps it away.
//!
//! All of it is in memory: a session that ends, or the application, forgets it.

use std::sync::Mutex;
use std::time::{Duration, Instant};

use crate::daemon::lock;

/// How long the emulator has to start, then to show its window.
pub const STARTS_WITHIN: Duration = Duration::from_secs(15);
pub const SHOWS_WITHIN: Duration = Duration::from_secs(60);
/// Where the system does not tell the windows of others, a program that lived
/// this long is there.
pub const SETTLES: Duration = Duration::from_secs(2);
/// Between two looks for the emulator, while it opens only.
pub const LOOK_EVERY: Duration = Duration::from_millis(250);
/// The web view asks to rest by itself within a minute. macOS holds the page of
/// a hidden window still: after this, the shell closes it in its place.
pub const RESTS_WITHIN: Duration = Duration::from_secs(75);
/// A device that slept longer during the game does not get the window back.
pub const SLEPT_AT_MOST: Duration = Duration::from_secs(2 * 60 * 60);
/// Between two looks for another emulator, once the game ended.
pub const FREE_EVERY: Duration = Duration::from_millis(500);
/// How long another emulator may still be there, once the game ended: by the
/// list of the processes, then by the Daemon, which first sends the save.
pub const FREE_WITHIN: Duration = Duration::from_secs(3);
pub const SENT_WITHIN: Duration = Duration::from_secs(20);

/// What is seen of the program the Daemon started.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Seen {
    Nothing,
    /// It runs; no window of it is known.
    Runs(u32),
    Shows(u32),
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Step {
    Wait,
    /// The window leaves its place to this program.
    Leave(u32),
    /// The window stays, and says so.
    GiveUp,
}

/// The wait for the emulator, from the answer of the Daemon.
pub struct Opening {
    asked: Instant,
    since: Option<(u32, Instant)>,
    sees_windows: bool,
}

impl Opening {
    pub fn new(asked: Instant, sees_windows: bool) -> Self {
        Opening {
            asked,
            since: None,
            sees_windows,
        }
    }

    pub fn step(&mut self, seen: Seen, now: Instant) -> Step {
        let waited = now.saturating_duration_since(self.asked);
        match seen {
            Seen::Shows(id) => Step::Leave(id),
            Seen::Runs(id) => {
                let since = match self.since {
                    Some((same, at)) if same == id => at,
                    _ => now,
                };
                self.since = Some((id, since));
                if !self.sees_windows && now.saturating_duration_since(since) >= SETTLES {
                    Step::Leave(id)
                } else if waited >= SHOWS_WITHIN {
                    Step::GiveUp
                } else {
                    Step::Wait
                }
            }
            Seen::Nothing => {
                self.since = None;
                if waited >= STARTS_WITHIN {
                    Step::GiveUp
                } else {
                    Step::Wait
                }
            }
        }
    }
}

/// The name the web view gives to a game: kept and given back as it is.
pub fn valid_game(game: &str) -> bool {
    !game.is_empty() && game.len() <= 512 && !game.chars().any(char::is_control)
}

struct Away {
    turn: u64,
    game: String,
    /// How long the device had slept when the window left.
    slept: Duration,
}

#[derive(Default)]
struct Inner {
    /// Counts the presses on "Play".
    turn: u64,
    before: Vec<u32>,
    last: Option<u32>,
    away: Option<Away>,
}

/// The game opened from here, if any.
#[derive(Default)]
pub struct Play(Mutex<Inner>);

impl Play {
    /// The player pressed "Play"; `before` are the processes that run already.
    pub fn coming(&self, before: Vec<u32>) {
        let mut inner = lock(&self.0);
        inner.turn += 1;
        inner.before = before;
        inner.away = None;
    }

    /// This press, the processes there before it, and the last program opened:
    /// a second press gives the same one.
    pub fn opening(&self) -> (u64, Vec<u32>, Option<u32>) {
        let inner = lock(&self.0);
        (inner.turn, inner.before.clone(), inner.last)
    }

    pub fn is_turn(&self, turn: u64) -> bool {
        lock(&self.0).turn == turn
    }

    /// The program `id` has the place of the window, which comes back on `game`
    /// when there is one.
    pub fn leaves(&self, turn: u64, id: u32, game: Option<String>, slept: Duration) {
        let mut inner = lock(&self.0);
        if inner.turn == turn {
            inner.last = Some(id);
            inner.away = game.map(|game| Away { turn, game, slept });
        }
    }

    /// Somebody opened the window: it is no longer ours to bring back.
    pub fn opened_by_hand(&self) {
        lock(&self.0).away = None;
    }

    /// Whether the window still waits for the end of this game.
    pub fn waits(&self, turn: u64) -> bool {
        lock(&self.0).away.as_ref().is_some_and(|a| a.turn == turn)
    }

    /// The game ended: the one to come back on, once. `slept` is how long the
    /// device slept until now, `free` that no emulator runs any more.
    pub fn returns(&self, turn: u64, slept: Duration, free: bool) -> Option<String> {
        let mut inner = lock(&self.0);
        let away = inner.away.take_if(|away| away.turn == turn)?;
        let rested = slept.saturating_sub(away.slept) >= SLEPT_AT_MOST;
        (free && !rested).then_some(away.game)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const ZERO: Duration = Duration::ZERO;

    fn played(game: Option<&str>) -> (Play, u64) {
        let play = Play::default();
        play.coming(vec![1, 2]);
        let (turn, before, last) = play.opening();
        assert_eq!((before, last), (vec![1, 2], None));
        play.leaves(turn, 9, game.map(str::to_owned), ZERO);
        (play, turn)
    }

    #[test]
    fn the_window_leaves_once_the_emulator_shows() {
        let start = Instant::now();
        let mut opening = Opening::new(start, true);
        assert_eq!(opening.step(Seen::Nothing, start), Step::Wait);
        // A slow one has time, as long as it runs.
        let late = start + STARTS_WITHIN * 2;
        assert_eq!(opening.step(Seen::Runs(7), late), Step::Wait);
        assert_eq!(opening.step(Seen::Shows(7), late), Step::Leave(7));
    }

    #[test]
    fn the_window_stays_when_no_emulator_comes() {
        let start = Instant::now();
        let mut opening = Opening::new(start, true);
        let just_before = start + STARTS_WITHIN - LOOK_EVERY;
        assert_eq!(opening.step(Seen::Nothing, just_before), Step::Wait);
        assert_eq!(
            opening.step(Seen::Nothing, start + STARTS_WITHIN),
            Step::GiveUp
        );
        // It runs and shows nothing.
        let mut opening = Opening::new(start, true);
        assert_eq!(
            opening.step(Seen::Runs(7), start + SHOWS_WITHIN),
            Step::GiveUp
        );
    }

    #[test]
    fn a_program_that_ends_at_once_is_not_there() {
        let start = Instant::now();
        let mut opening = Opening::new(start, false);
        assert_eq!(opening.step(Seen::Runs(7), start), Step::Wait);
        assert_eq!(opening.step(Seen::Nothing, start + SETTLES), Step::Wait);
        // Another one: its time starts again.
        let second = start + SETTLES * 2;
        assert_eq!(opening.step(Seen::Runs(8), second), Step::Wait);
        assert_eq!(
            opening.step(Seen::Runs(8), second + SETTLES),
            Step::Leave(8)
        );
    }

    #[test]
    fn the_window_comes_back_on_the_same_game_once() {
        let (play, turn) = played(Some("nds/A"));
        assert!(play.waits(turn));
        assert_eq!(play.returns(turn, ZERO, true).as_deref(), Some("nds/A"));
        assert!(!play.waits(turn));
        assert_eq!(play.returns(turn, ZERO, true), None);
        // The same program is known for a second press.
        assert_eq!(play.opening().2, Some(9));
    }

    #[test]
    fn the_window_does_not_come_back_against_the_player() {
        // The setting is off.
        let (play, turn) = played(None);
        assert!(!play.waits(turn));
        assert_eq!(play.returns(turn, ZERO, true), None);
        // Opened again meanwhile.
        let (play, turn) = played(Some("a"));
        play.opened_by_hand();
        assert_eq!(play.returns(turn, ZERO, true), None);
        // Another game opened since.
        let (play, turn) = played(Some("a"));
        play.coming(vec![]);
        let (second, _, _) = play.opening();
        play.leaves(second, 10, Some("b".to_owned()), ZERO);
        assert_eq!(play.returns(turn, ZERO, true), None);
        assert_eq!(play.returns(second, ZERO, true).as_deref(), Some("b"));
    }

    #[test]
    fn the_window_never_covers_another_emulator() {
        let (play, turn) = played(Some("a"));
        assert_eq!(play.returns(turn, ZERO, false), None);
        // Nor later, when that one ends.
        assert_eq!(play.returns(turn, ZERO, true), None);
    }

    #[test]
    fn the_window_does_not_come_back_after_a_long_sleep() {
        let (play, turn) = played(Some("a"));
        assert_eq!(play.returns(turn, SLEPT_AT_MOST, true), None);
        let (play, turn) = played(Some("a"));
        let nap = SLEPT_AT_MOST - Duration::from_secs(1);
        assert!(play.returns(turn, nap, true).is_some());
    }

    #[test]
    fn a_game_has_a_plain_name() {
        assert!(valid_game("switch/0100000000010000"));
        assert!(!valid_game(""));
        assert!(!valid_game("a\nb"));
        assert!(!valid_game(&"a".repeat(513)));
    }
}
