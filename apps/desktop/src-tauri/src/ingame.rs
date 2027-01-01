//! The mark over a running game (the crate `syncsave-overlay`), as the web view
//! sets it: what the player chose, which it keeps as it keeps the language, and
//! the messages in that language. Windows only: elsewhere the settings do not
//! show.
//!
//! The Daemon decides what there is to say (`GET /v1/play`) and sends the last
//! save made in the game (`POST /v1/play/send`); nothing here reads a save.

use std::sync::Arc;

use serde::{Deserialize, Serialize};
use syncsave_overlay::rules::Shortcut;
use syncsave_overlay::{Kind, Link, Play, Settings, Text};

use crate::daemon::{RelayError, RelayResponse, Supervisor};
use crate::notify::valid_texts;

/// What the web view asks for. JSON: `{ "on": true, "shortcut": "ctrl+shift+s"
/// or null, "reminder": true, "texts": { "sent": { "title": "...", "body":
/// "..." }, ... } }`, with a text for each kind.
#[derive(Deserialize, Debug, Clone)]
pub struct Model {
    pub on: bool,
    pub shortcut: Option<String>,
    pub reminder: bool,
    pub texts: std::collections::HashMap<String, Message>,
}

#[derive(Deserialize, Debug, Clone)]
pub struct Message {
    pub title: String,
    pub body: String,
}

/// What the Settings tab shows: whether the mark exists on this system, and
/// whether another program holds the shortcut.
#[derive(Serialize, Debug, Clone, Copy, PartialEq, Eq)]
pub struct State {
    pub supported: bool,
    pub shortcut_taken: bool,
}

impl Model {
    /// The settings of the mark; the error names the rule only.
    pub fn settings(&self) -> Result<Settings, &'static str> {
        let shortcut = match self.shortcut.as_deref() {
            Some(name) => Some(Shortcut::from_name(name).ok_or("unknown shortcut")?),
            None => None,
        };
        let mut texts: [Text; 7] = Default::default();
        for kind in Kind::ALL {
            let message = self.texts.get(kind.name()).ok_or("missing message")?;
            if !valid_texts(&message.title, &message.body) {
                return Err("invalid message");
            }
            texts[kind as usize] = Text {
                title: message.title.clone(),
                body: message.body.clone(),
            };
        }
        Ok(Settings {
            shortcut,
            reminder: self.reminder,
            texts,
        })
    }
}

/// The Daemon, through the relay of the local API.
pub struct Daemon(pub Arc<Supervisor>);

impl Link for Daemon {
    fn look(&self) -> Option<Play> {
        let answer = self.0.relay("GET", "/v1/play", None).ok()?;
        (answer.status == 200).then(|| play_of(&answer.body))?
    }

    fn send(&self) -> Kind {
        said(self.0.relay("POST", "/v1/play/send", None))
    }
}

/// What to say after `POST /v1/play/send`.
fn said(answer: Result<RelayResponse, RelayError>) -> Kind {
    match answer {
        Ok(answer) if answer.status == 200 => outcome_of(&answer.body),
        // The Daemon still works on it: nothing is asked of the player.
        Err(RelayError::Timeout) => Kind::Later,
        // No account, or a Daemon that stopped: the application tells it.
        _ => Kind::Attention,
    }
}

/// An answer of `GET /v1/play`. A notice this version does not know is silent.
fn play_of(body: &str) -> Option<Play> {
    #[derive(Deserialize)]
    struct Answer {
        processes: Vec<String>,
        notice: Option<Notice>,
    }
    #[derive(Deserialize)]
    struct Notice {
        id: String,
        kind: String,
    }
    let answer: Answer = serde_json::from_str(body).ok()?;
    Some(Play {
        processes: answer.processes,
        notice: answer
            .notice
            .and_then(|notice| Some((notice.id, Kind::from_name(&notice.kind)?))),
    })
}

/// The programs of `GET /v1/play` that are emulators, in lower case; none where
/// the Daemon does not tell them.
pub fn emulators_of(body: &str) -> Vec<String> {
    play_of(body).unwrap_or_default().processes
}

/// An answer of `POST /v1/play/send`. What is not understood never says that
/// the save is safe.
fn outcome_of(body: &str) -> Kind {
    #[derive(Deserialize)]
    struct Answer {
        outcome: String,
    }
    serde_json::from_str::<Answer>(body)
        .ok()
        .and_then(|answer| Kind::from_name(&answer.outcome))
        .unwrap_or(Kind::Attention)
}

/// The mark of this application, off until the web view sets it.
pub struct InGame {
    #[cfg(windows)]
    overlay: syncsave_overlay::win::Overlay,
}

impl InGame {
    #[cfg(windows)]
    pub fn new(supervisor: Arc<Supervisor>) -> Self {
        InGame {
            overlay: syncsave_overlay::win::Overlay::new(Arc::new(Daemon(supervisor))),
        }
    }

    #[cfg(not(windows))]
    pub fn new(_supervisor: Arc<Supervisor>) -> Self {
        InGame {}
    }

    /// Whether the mark exists here, and whether another program holds the
    /// shortcut `name`.
    #[cfg(windows)]
    pub fn state(&self, name: Option<&str>) -> State {
        let shortcut = name.and_then(Shortcut::from_name);
        State {
            supported: true,
            shortcut_taken: shortcut.is_some_and(|shortcut| self.overlay.taken(shortcut)),
        }
    }

    #[cfg(not(windows))]
    pub fn state(&self, _name: Option<&str>) -> State {
        State {
            supported: false,
            shortcut_taken: false,
        }
    }

    /// Applies what the player chose.
    pub fn set(&self, model: &Model) -> Result<State, &'static str> {
        let settings = model.settings()?;
        #[cfg(windows)]
        self.overlay.set(model.on.then_some(settings));
        #[cfg(not(windows))]
        drop(settings);
        let shortcut = model.shortcut.as_deref().filter(|_| model.on);
        Ok(self.state(shortcut))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn model(shortcut: Option<&str>) -> Model {
        let message = |kind: Kind| Message {
            title: format!("title of {}", kind.name()),
            body: "body".to_owned(),
        };
        Model {
            on: true,
            shortcut: shortcut.map(str::to_owned),
            reminder: true,
            texts: Kind::ALL
                .into_iter()
                .map(|kind| (kind.name().to_owned(), message(kind)))
                .collect(),
        }
    }

    #[test]
    fn a_model_of_the_web_view_becomes_settings() {
        let settings = model(Some("ctrl+shift+s")).settings().unwrap();
        assert_eq!(settings.shortcut, Some(Shortcut::S));
        assert_eq!(settings.text(Kind::Later).title, "title of later");
        assert_eq!(model(None).settings().unwrap().shortcut, None);
    }

    #[test]
    fn a_wrong_model_is_refused() {
        assert!(model(Some("ctrl+c")).settings().is_err());
        let mut short = model(None);
        short.texts.remove("sent");
        assert!(short.settings().is_err());
        let mut blank = model(None);
        blank.texts.get_mut("sent").unwrap().title = " ".to_owned();
        assert!(blank.settings().is_err());
    }

    #[test]
    fn the_answers_of_the_daemon_are_read() {
        let play = play_of(r#"{"processes":["a.exe"],"notice":{"id":"x-1","kind":"silence"}}"#);
        let play = play.unwrap();
        assert_eq!(play.processes, ["a.exe"]);
        assert_eq!(play.notice, Some(("x-1".to_owned(), Kind::Silence)));
        assert_eq!(play_of(r#"{"processes":[]}"#), Some(Play::default()));
        let unknown = play_of(r#"{"processes":[],"notice":{"id":"x-1","kind":"new"}}"#);
        assert_eq!(unknown, Some(Play::default()));
        assert_eq!(play_of("not json"), None);
    }

    #[test]
    fn a_slow_daemon_asks_nothing_of_the_player() {
        assert_eq!(said(Err(RelayError::Timeout)), Kind::Later);
        assert_eq!(said(Err(RelayError::DaemonUnreachable)), Kind::Attention);
    }

    #[test]
    fn a_save_is_said_safe_only_when_the_daemon_says_so() {
        assert_eq!(outcome_of(r#"{"outcome":"sent"}"#), Kind::Sent);
        assert_eq!(outcome_of(r#"{"outcome":"nothing"}"#), Kind::Nothing);
        for other in [r#"{"outcome":"new"}"#, "{}", "not json"] {
            assert_eq!(outcome_of(other), Kind::Attention);
        }
    }
}
