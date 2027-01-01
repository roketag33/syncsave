//! The mark over a running game, on Windows (E04, asked by the user on
//! 2027-01-01): a small message at the top left of the game for three seconds,
//! a shortcut that sends the last save made in the game, and a reminder.
//!
//! Nothing enters the game: no injection, no keyboard hook, no reading of its
//! memory. The message is a window of ours above it ([`win`]), which never
//! takes the focus nor a click and exists only while it shows. The shortcut is
//! the system's own (`RegisterHotKey`), held only while an emulator is in
//! front. Between two messages a thread sleeps until Windows says that another
//! window came to the front.
//!
//! SyncSave cannot save in place of the game: no text here may say so.

pub mod draw;
mod glyphs;
pub mod rules;
#[cfg(windows)]
pub mod win;

/// What the mark says.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Kind {
    /// The shortcut was pressed, the answer is not there yet.
    Sending,
    Sent,
    Offline,
    Later,
    /// Nothing was saved in the game since the last sending.
    Nothing,
    /// The application has something to ask, after the game.
    Attention,
    /// A long time without a save in the game.
    Silence,
}

impl Kind {
    pub const ALL: [Kind; 7] = [
        Kind::Sending,
        Kind::Sent,
        Kind::Offline,
        Kind::Later,
        Kind::Nothing,
        Kind::Attention,
        Kind::Silence,
    ];

    /// The name of the kind in the messages and in the local API.
    pub fn name(self) -> &'static str {
        match self {
            Kind::Sending => "sending",
            Kind::Sent => "sent",
            Kind::Offline => "offline",
            Kind::Later => "later",
            Kind::Nothing => "nothing",
            Kind::Attention => "attention",
            Kind::Silence => "silence",
        }
    }

    pub fn from_name(name: &str) -> Option<Kind> {
        Kind::ALL.into_iter().find(|kind| kind.name() == name)
    }
}

/// A message, already translated: no text lives here.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Text {
    pub title: String,
    pub body: String,
}

/// What the player chose, with the messages in their language.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Settings {
    pub shortcut: Option<rules::Shortcut>,
    pub reminder: bool,
    /// In the order of [`Kind::ALL`].
    pub texts: [Text; 7],
}

impl Settings {
    pub fn text(&self, kind: Kind) -> &Text {
        &self.texts[kind as usize]
    }
}

/// What the Daemon says, now and then.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Play {
    /// The programs that are emulators, in lower case.
    pub processes: Vec<String>,
    /// The id and the kind of what to say now.
    pub notice: Option<(String, Kind)>,
}

/// The way to the Daemon. Both calls may block: they run on a thread of their
/// own.
pub trait Link: Send + Sync + 'static {
    /// `None` when the Daemon does not answer.
    fn look(&self) -> Option<Play>;
    /// Sends what the player saved, and says what became of it.
    fn send(&self) -> Kind;
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn kinds_keep_their_place_and_their_name() {
        for (i, kind) in Kind::ALL.into_iter().enumerate() {
            assert_eq!(kind as usize, i);
            assert_eq!(Kind::from_name(kind.name()), Some(kind));
        }
        assert_eq!(Kind::from_name("saved"), None);
    }
}
