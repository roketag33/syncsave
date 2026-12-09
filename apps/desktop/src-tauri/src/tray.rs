//! The tray menu the web view asks for (E04-REQ-06 to E04-REQ-08). The web
//! view computes the model with translated labels; the shell only checks it
//! and draws it. No text of the menu lives in the shell.

use serde::Deserialize;

/// Names of the tray icons, one per global state.
pub const TRAY_ICONS: [&str; 5] = ["ok", "syncing", "attention", "error", "offline"];
/// Ids of the menu entries the shell knows how to handle.
pub const TRAY_ITEM_IDS: [&str; 5] = ["status", "sync_now", "open", "conflicts", "quit"];
pub const MAX_TOOLTIP_CHARS: usize = 120;
pub const MAX_LABEL_CHARS: usize = 200;
pub const MAX_ITEMS: usize = 5;

const ICON_OK: &[u8] = include_bytes!("../icons/tray/ok.png");
const ICON_SYNCING: &[u8] = include_bytes!("../icons/tray/syncing.png");
const ICON_ATTENTION: &[u8] = include_bytes!("../icons/tray/attention.png");
const ICON_ERROR: &[u8] = include_bytes!("../icons/tray/error.png");
const ICON_OFFLINE: &[u8] = include_bytes!("../icons/tray/offline.png");

/// The tray as the web view wants it. JSON:
/// `{ "icon": "ok", "tooltip": "...", "items": [{ "id": "status", "label": "...", "enabled": false }] }`.
#[derive(Deserialize, Clone, PartialEq, Debug)]
pub struct TrayModel {
    pub icon: String,
    pub tooltip: String,
    pub items: Vec<TrayItem>,
}

/// One menu entry, in display order.
#[derive(Deserialize, Clone, PartialEq, Debug)]
pub struct TrayItem {
    pub id: String,
    pub label: String,
    pub enabled: bool,
}

impl TrayModel {
    /// Checks the model: a known icon; a tooltip of at most 120 characters;
    /// 1 to 5 entries with known, distinct ids and labels of 1 to 200
    /// characters without control characters. The error names the rule
    /// only, never a label.
    pub fn validate(&self) -> Result<(), String> {
        if !TRAY_ICONS.contains(&self.icon.as_str()) {
            return Err("unknown tray icon".to_owned());
        }
        if self.tooltip.chars().count() > MAX_TOOLTIP_CHARS {
            return Err("tray tooltip too long".to_owned());
        }
        if self.items.is_empty() || self.items.len() > MAX_ITEMS {
            return Err("a tray menu holds 1 to 5 entries".to_owned());
        }
        let mut seen: Vec<&str> = Vec::with_capacity(self.items.len());
        for item in &self.items {
            let id = item.id.as_str();
            if !TRAY_ITEM_IDS.contains(&id) {
                return Err("unknown tray entry id".to_owned());
            }
            if seen.contains(&id) {
                return Err("duplicate tray entry id".to_owned());
            }
            seen.push(id);
            let length = item.label.chars().count();
            if length == 0 || length > MAX_LABEL_CHARS || item.label.chars().any(char::is_control) {
                return Err("invalid tray entry label".to_owned());
            }
        }
        Ok(())
    }
}

/// The PNG bytes of a tray icon, by name.
pub fn icon_bytes(icon: &str) -> Option<&'static [u8]> {
    match icon {
        "ok" => Some(ICON_OK),
        "syncing" => Some(ICON_SYNCING),
        "attention" => Some(ICON_ATTENTION),
        "error" => Some(ICON_ERROR),
        "offline" => Some(ICON_OFFLINE),
        _ => None,
    }
}

/// What closing the main window does. The Daemon keeps running either way.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum WindowMode {
    /// Hide the window: the tray icon brings it back.
    Hide,
    /// Minimize the window: there may be no tray to bring it back.
    Minimize,
}

/// Decides what closing the window does: `Minimize` when the tray icon could
/// not be built, when `XDG_CURRENT_DESKTOP` is exactly `GNOME`, or when
/// `SYNCSAVE_NO_TRAY` is `1`; `Hide` otherwise.
///
/// Provisional heuristic: vanilla GNOME shows no tray icon, while
/// `ubuntu:GNOME` ships an indicator extension, so only the exact value
/// counts. Its benign failure is a window minimized where hiding would do.
pub fn window_mode(
    tray_built: bool,
    xdg_current_desktop: Option<&str>,
    no_tray_env: Option<&str>,
) -> WindowMode {
    if !tray_built || xdg_current_desktop == Some("GNOME") || no_tray_env == Some("1") {
        WindowMode::Minimize
    } else {
        WindowMode::Hide
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const PNG_SIGNATURE: [u8; 8] = [0x89, b'P', b'N', b'G', 0x0D, 0x0A, 0x1A, 0x0A];

    fn model(icon: &str, items: &[(&str, &str, bool)]) -> TrayModel {
        TrayModel {
            icon: icon.to_owned(),
            tooltip: "tooltip".to_owned(),
            items: items
                .iter()
                .map(|(id, label, enabled)| TrayItem {
                    id: (*id).to_owned(),
                    label: (*label).to_owned(),
                    enabled: *enabled,
                })
                .collect(),
        }
    }

    fn full() -> TrayModel {
        model(
            "attention",
            &[
                ("status", "state line", false),
                ("sync_now", "sync now", true),
                ("open", "open", true),
                ("conflicts", "to decide (2)", true),
                ("quit", "quit", true),
            ],
        )
    }

    #[test]
    fn window_mode_table() {
        assert_eq!(window_mode(true, Some("KDE"), None), WindowMode::Hide);
        assert_eq!(window_mode(true, None, None), WindowMode::Hide);
        assert_eq!(window_mode(false, Some("KDE"), None), WindowMode::Minimize);
        assert_eq!(window_mode(true, Some("GNOME"), None), WindowMode::Minimize);
        assert_eq!(
            window_mode(true, Some("ubuntu:GNOME"), None),
            WindowMode::Hide
        );
        assert_eq!(
            window_mode(true, Some("KDE"), Some("1")),
            WindowMode::Minimize
        );
        assert_eq!(window_mode(true, Some("KDE"), Some("0")), WindowMode::Hide);
    }

    #[test]
    fn a_full_valid_model_is_accepted() {
        assert_eq!(full().validate(), Ok(()));
        for icon in TRAY_ICONS {
            assert_eq!(model(icon, &[("quit", "quit", true)]).validate(), Ok(()));
        }
    }

    #[test]
    fn invalid_models_are_refused() {
        assert!(model("ok", &[("settings", "settings", true)])
            .validate()
            .is_err());
        let unknown_icon = model("busy", &[("quit", "quit", true)]);
        assert!(unknown_icon.validate().is_err());
        assert!(
            model("ok", &[("open", "open", true), ("open", "again", true)])
                .validate()
                .is_err()
        );
        assert!(model("ok", &[("open", "", true)]).validate().is_err());
        assert!(model("ok", &[("open", "line\nbreak", true)])
            .validate()
            .is_err());
        let long_label = "x".repeat(MAX_LABEL_CHARS + 1);
        assert!(model("ok", &[("open", long_label.as_str(), true)])
            .validate()
            .is_err());
        assert!(model("ok", &[]).validate().is_err());
        let mut six = full();
        six.items.push(six.items[0].clone());
        assert!(six.validate().is_err());
        let mut long_tooltip = full();
        long_tooltip.tooltip = "x".repeat(121);
        assert!(long_tooltip.validate().is_err());
    }

    #[test]
    fn every_icon_is_an_embedded_png() {
        for icon in TRAY_ICONS {
            let bytes = icon_bytes(icon).expect("icon bytes");
            assert!(bytes.starts_with(&PNG_SIGNATURE), "{icon}");
            assert!(tauri::image::Image::from_bytes(bytes).is_ok(), "{icon}");
        }
        assert!(icon_bytes("busy").is_none());
    }
}
