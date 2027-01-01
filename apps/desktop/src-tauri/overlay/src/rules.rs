//! When the mark speaks, apart from any window.

use crate::{Kind, Play, Settings};

/// A shortcut of the list the settings offer: Ctrl and Shift with one key.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Shortcut {
    S,
    E,
    F9,
}

impl Shortcut {
    pub fn from_name(name: &str) -> Option<Shortcut> {
        match name {
            "ctrl+shift+s" => Some(Shortcut::S),
            "ctrl+shift+e" => Some(Shortcut::E),
            "ctrl+shift+f9" => Some(Shortcut::F9),
            _ => None,
        }
    }

    /// The virtual key of Windows.
    pub fn key(self) -> u32 {
        match self {
            Shortcut::S => 0x53,
            Shortcut::E => 0x45,
            Shortcut::F9 => 0x78,
        }
    }
}

/// What was said and what is awaited.
#[derive(Debug, Default)]
pub struct Rules {
    said: Option<String>,
    sending: bool,
}

impl Rules {
    /// What to say after a look at the Daemon, the game being in front: each
    /// notice once, the reminder only if the player wants it, and nothing over
    /// the answer to the shortcut.
    pub fn notice(&mut self, play: &Play, settings: &Settings) -> Option<Kind> {
        let (id, kind) = play.notice.as_ref()?;
        if self.sending || self.said.as_ref() == Some(id) {
            return None;
        }
        self.said = Some(id.clone());
        (*kind != Kind::Silence || settings.reminder).then_some(*kind)
    }

    /// The shortcut was pressed: whether to ask the Daemon. Pressing it again
    /// before the answer does nothing.
    pub fn press(&mut self) -> bool {
        !std::mem::replace(&mut self.sending, true)
    }

    pub fn answered(&mut self) {
        self.sending = false;
    }

    pub fn is_sending(&self) -> bool {
        self.sending
    }
}

/// Whether the program `name` is an emulator of the catalogue.
pub fn is_emulator(processes: &[String], name: &str) -> bool {
    let name = name.to_lowercase();
    processes.contains(&name)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn settings(reminder: bool) -> Settings {
        Settings {
            shortcut: None,
            reminder,
            texts: Default::default(),
        }
    }

    fn play(id: &str, kind: Kind) -> Play {
        Play {
            processes: Vec::new(),
            notice: Some((id.to_owned(), kind)),
        }
    }

    #[test]
    fn a_notice_is_said_once() {
        let mut rules = Rules::default();
        let on = settings(true);
        assert_eq!(rules.notice(&Play::default(), &on), None);
        assert_eq!(
            rules.notice(&play("a-1", Kind::Sent), &on),
            Some(Kind::Sent)
        );
        assert_eq!(rules.notice(&play("a-1", Kind::Sent), &on), None);
        let silence = play("a-2", Kind::Silence);
        assert_eq!(rules.notice(&silence, &on), Some(Kind::Silence));
        assert_eq!(rules.notice(&silence, &on), None);
    }

    #[test]
    fn a_reminder_turned_off_stays_silent() {
        let mut rules = Rules::default();
        let silence = play("a-1", Kind::Silence);
        assert_eq!(rules.notice(&silence, &settings(false)), None);
        // Turned on again, an old reminder does not come back.
        assert_eq!(rules.notice(&silence, &settings(true)), None);
        let sent = play("a-2", Kind::Sent);
        assert_eq!(rules.notice(&sent, &settings(false)), Some(Kind::Sent));
    }

    #[test]
    fn one_answer_at_a_time() {
        let mut rules = Rules::default();
        assert!(rules.press());
        assert!(!rules.press(), "pressed twice");
        // What the Daemon says meanwhile waits for the next look.
        let silence = play("a-1", Kind::Silence);
        assert_eq!(rules.notice(&silence, &settings(true)), None);
        rules.answered();
        assert!(!rules.is_sending());
        assert_eq!(rules.notice(&silence, &settings(true)), Some(Kind::Silence));
        assert!(rules.press());
    }

    #[test]
    fn only_emulators_count() {
        let known = ["melonds.exe".to_owned()];
        assert!(is_emulator(&known, "melonDS.exe"));
        assert!(!is_emulator(&known, "winword.exe"));
        assert!(!is_emulator(&[], "melonds.exe"));
    }

    #[test]
    fn shortcuts_have_a_name() {
        assert_eq!(Shortcut::from_name("ctrl+shift+s"), Some(Shortcut::S));
        assert_eq!(Shortcut::S.key(), u32::from(b'S'));
        assert_eq!(Shortcut::E.key(), u32::from(b'E'));
        assert_eq!(Shortcut::from_name("ctrl+s"), None);
    }
}
