//! Starts the application with the session on Linux (E04-REQ-26).
//!
//! When the application runs from an AppImage (its runtime sets `APPIMAGE`
//! to the absolute path of the AppImage file), it writes the XDG autostart
//! entry `${XDG_CONFIG_HOME:-$HOME/.config}/autostart/syncsave.desktop`,
//! whose `Exec` starts that file. The entry is written through a temporary
//! file and a rename, and only when its content differs: an AppImage moved
//! elsewhere is followed at its next launch. On Windows the installer
//! writes the `Run` value (packaging/windows/installer-hooks.nsh); on other
//! systems, and outside an AppImage, nothing is done.
//!
//! An entry the player turned off, from the desktop's settings or from the
//! Settings tab (`Hidden=true` or `X-GNOME-Autostart-enabled=false`), is
//! left as it is; a deleted entry comes back at the next launch from an
//! AppImage.
//!
//! Story 4.6 (ECR-26): the Settings tab reads and sets the start with the
//! session through [`state`] and [`set`]. On Linux, from an AppImage only:
//! turning it off writes the entry with `Hidden=true`, which [`turned_off`]
//! respects at every launch; turning it on writes the entry again. On
//! Windows: the `Run` value of HKCU, and a marker
//! `HKCU\Software\SyncSave\AutostartDisabled` (DWORD 1) that the installer
//! reads so that an update does not write the `Run` value back, and that the
//! uninstaller keeps (Tauri's installer runs the uninstaller of the version
//! in place before an update, without telling it so)
//! [HYPOTHÈSE : désactiver le démarrage sous Windows pose un marqueur que
//! l'installateur respecte] [HYPOTHÈSE : le marqueur AutostartDisabled
//! survit à la désinstallation, comme le dossier d'état]. On macOS: an agent
//! of the player, for an application in an Applications folder only
//! (macapp.rs). Elsewhere the setting is not supported.
//!
//! Nothing here fails the application: an error is logged (an
//! `io::ErrorKind`, never a path) and the application goes on.

use std::fs::{self, File};
use std::io::{self, Write};
use std::path::{Path, PathBuf};

use serde::Serialize;

use crate::redact::log_line;

/// Set by the AppImage runtime: absolute path of the AppImage file.
pub const ENV_APPIMAGE: &str = "APPIMAGE";
/// File name of the autostart entry.
pub const ENTRY_FILE_NAME: &str = "syncsave.desktop";
/// Name of the entry in the desktop's list of startup applications: the
/// product name, spelled in two parts as in `daemon.rs` (every other
/// displayed text of the shell comes from the web view).
const APP_NAME: &str = concat!("Sync", "Save");

/// What [`write_entry`] did.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Outcome {
    /// The entry was created or replaced.
    Written,
    /// The entry already had this content.
    Unchanged,
    /// The player turned the entry off: it was left as it is.
    TurnedOff,
}

/// The path of the autostart entry: `$XDG_CONFIG_HOME/autostart/...` when
/// `XDG_CONFIG_HOME` is absolute, else `$HOME/.config/autostart/...` when
/// `HOME` is absolute, else none. Empty variables count as unset. Paths are
/// judged by the POSIX rule (a leading `/`), whatever the host.
pub fn entry_path_from(getenv: &dyn Fn(&str) -> Option<String>) -> Option<PathBuf> {
    let get = |key: &str| getenv(key).filter(|value| !value.is_empty());
    let config = match get("XDG_CONFIG_HOME") {
        Some(dir) if dir.starts_with('/') => PathBuf::from(dir),
        _ => {
            let home = get("HOME").filter(|home| home.starts_with('/'))?;
            PathBuf::from(home).join(".config")
        }
    };
    Some(config.join("autostart").join(ENTRY_FILE_NAME))
}

/// Quotes one argument of an `Exec` key (Desktop Entry Specification, "The
/// Exec key"): between double quotes, where `"`, `` ` ``, `$` and `\` take
/// a backslash; then the escapes of a string value apply to every
/// backslash (`\` becomes `\\`), and `%` becomes `%%` (field codes). `None`
/// for an argument holding a control character, which an `Exec` line
/// cannot carry.
pub fn quote_exec_arg(arg: &str) -> Option<String> {
    if arg.chars().any(char::is_control) {
        return None;
    }
    let mut quoted = String::with_capacity(arg.len() + 2);
    quoted.push('"');
    for c in arg.chars() {
        match c {
            // Quoting gives `\"`, then the string escape gives `\\"`.
            '"' | '`' | '$' => {
                quoted.push_str("\\\\");
                quoted.push(c);
            }
            // Quoting gives `\\`, then the string escape gives `\\\\`.
            '\\' => quoted.push_str("\\\\\\\\"),
            '%' => quoted.push_str("%%"),
            _ => quoted.push(c),
        }
    }
    quoted.push('"');
    Some(quoted)
}

/// The content of the autostart entry starting the AppImage at `appimage`;
/// `None` when that path is not absolute or cannot go in an `Exec` key.
pub fn entry_content(appimage: &str) -> Option<String> {
    if !appimage.starts_with('/') {
        return None;
    }
    let exec = quote_exec_arg(appimage)?;
    Some(format!(
        "[Desktop Entry]\nType=Application\nName={APP_NAME}\nExec={exec} {}\nTerminal=false\nX-GNOME-Autostart-enabled=true\n",
        crate::rest::BACKGROUND_ARG
    ))
}

/// Whether an existing entry was turned off by the player: `Hidden=true` or
/// `X-GNOME-Autostart-enabled=false` in its `[Desktop Entry]` group.
pub fn turned_off(existing: &str) -> bool {
    let mut in_entry = false;
    for line in existing.lines() {
        let line = line.trim();
        if line.starts_with('[') {
            in_entry = line == "[Desktop Entry]";
            continue;
        }
        if !in_entry {
            continue;
        }
        let Some((key, value)) = line.split_once('=') else {
            continue;
        };
        match (key.trim(), value.trim()) {
            ("Hidden", "true") | ("X-GNOME-Autostart-enabled", "false") => return true,
            _ => {}
        }
    }
    false
}

/// Writes `content` at `path` unless the file already holds it or was
/// turned off by the player. The content goes to a temporary file of the
/// same folder, then is renamed over `path`; the temporary file is removed
/// on failure.
pub fn write_entry(path: &Path, content: &str) -> io::Result<Outcome> {
    if let Ok(existing) = fs::read(path) {
        if existing == content.as_bytes() {
            return Ok(Outcome::Unchanged);
        }
        if turned_off(&String::from_utf8_lossy(&existing)) {
            return Ok(Outcome::TurnedOff);
        }
    }
    replace_entry(path, content).map(|()| Outcome::Written)
}

/// The content of the entry turned off from the Settings tab: the entry of
/// [`entry_content`], not started (`X-GNOME-Autostart-enabled=false`) and
/// hidden (`Hidden=true`), which [`turned_off`] recognises.
pub fn disabled_content(appimage: &str) -> Option<String> {
    let content = entry_content(appimage)?;
    let on = "X-GNOME-Autostart-enabled=true\n";
    let off = "X-GNOME-Autostart-enabled=false\nHidden=true\n";
    Some(content.replace(on, off))
}

/// Whether the entry at `path` starts the application: it exists and was
/// not turned off.
pub fn entry_enabled(path: &Path) -> bool {
    match fs::read(path) {
        Ok(existing) => !turned_off(&String::from_utf8_lossy(&existing)),
        Err(_) => false,
    }
}

/// Turns the entry at `path` on or off for the AppImage at `appimage`,
/// whatever the entry held before (the choice of the Settings tab).
pub fn set_entry(path: &Path, appimage: &str, enabled: bool) -> io::Result<()> {
    let content = if enabled {
        entry_content(appimage)
    } else {
        disabled_content(appimage)
    };
    let Some(content) = content else {
        return Err(io::Error::from(io::ErrorKind::InvalidInput));
    };
    if let Ok(existing) = fs::read(path) {
        if existing == content.as_bytes() {
            return Ok(());
        }
    }
    replace_entry(path, &content)
}

/// Writes `content` at `path` through a temporary file of the same folder
/// and a rename; the temporary file is removed on failure.
fn replace_entry(path: &Path, content: &str) -> io::Result<()> {
    let (Some(dir), Some(name)) = (path.parent(), path.file_name()) else {
        return Err(io::Error::from(io::ErrorKind::InvalidInput));
    };
    fs::create_dir_all(dir)?;
    let tmp = dir.join(format!(
        ".{}.{}.tmp",
        name.to_string_lossy(),
        std::process::id()
    ));
    let written = write_new(&tmp, content.as_bytes()).and_then(|()| fs::rename(&tmp, path));
    if written.is_err() {
        let _ = fs::remove_file(&tmp);
    }
    written
}

/// Creates (or truncates) `path` with `bytes`, flushed to the disk.
fn write_new(path: &Path, bytes: &[u8]) -> io::Result<()> {
    let mut file = File::create(path)?;
    file.write_all(bytes)?;
    file.sync_all()
}

/// Writes the autostart entry when the application runs from an AppImage on
/// Linux, or from an Applications folder on macOS; does nothing elsewhere. Never fails: an error is logged.
pub fn ensure_from_env() {
    #[cfg(target_os = "macos")]
    if let Err(err) = platform::ensure() {
        log_line(
            &format!("could not write the login agent: {:?}", err.kind()),
            "",
        );
    }
    if !cfg!(target_os = "linux") {
        return;
    }
    let getenv = |key: &str| std::env::var(key).ok();
    let Some(appimage) = getenv(ENV_APPIMAGE).filter(|value| !value.is_empty()) else {
        return;
    };
    let Some(content) = entry_content(&appimage) else {
        log_line("the AppImage path cannot go in an autostart entry", "");
        return;
    };
    let Some(path) = entry_path_from(&getenv) else {
        log_line(
            "no configuration folder: the autostart entry is not written",
            "",
        );
        return;
    };
    if let Err(err) = write_entry(&path, &content) {
        log_line(
            &format!("could not write the autostart entry: {:?}", err.kind()),
            "",
        );
    }
}

/// The start with the session as the Settings tab shows it (story 4.6):
/// `supported` false where the shell cannot set it.
#[derive(Serialize, Debug, Clone, Copy, PartialEq, Eq)]
pub struct AutostartState {
    pub supported: bool,
    pub enabled: bool,
}

pub const UNSUPPORTED: AutostartState = AutostartState {
    supported: false,
    enabled: false,
};

/// The AppImage and the path of its autostart entry, from an AppImage whose
/// path can go in an entry; none otherwise.
pub fn linux_entry(getenv: &dyn Fn(&str) -> Option<String>) -> Option<(String, PathBuf)> {
    let appimage = getenv(ENV_APPIMAGE).filter(|value| !value.is_empty())?;
    entry_content(&appimage)?;
    let path = entry_path_from(getenv)?;
    Some((appimage, path))
}

/// Reads the start with the session; never fails (a failure reads as off).
pub fn state() -> AutostartState {
    platform::state()
}

/// Turns the start with the session on or off, then reads it again. An
/// error of the system is logged (its `io::ErrorKind` only) and returned;
/// `Unsupported` where the shell cannot set it.
pub fn set(enabled: bool) -> io::Result<AutostartState> {
    let done = platform::set(enabled);
    if let Err(err) = &done {
        log_line(
            &format!(
                "could not change the start with the session: {:?}",
                err.kind()
            ),
            "",
        );
    }
    done.map(|()| state())
}

/// Linux: the XDG entry, from an AppImage only.
#[cfg(target_os = "linux")]
mod platform {
    use std::io;

    use super::{entry_enabled, linux_entry, set_entry, AutostartState, UNSUPPORTED};

    fn getenv(key: &str) -> Option<String> {
        std::env::var(key).ok()
    }

    pub fn state() -> AutostartState {
        match linux_entry(&getenv) {
            Some((_, path)) => AutostartState {
                supported: true,
                enabled: entry_enabled(&path),
            },
            None => UNSUPPORTED,
        }
    }

    pub fn set(enabled: bool) -> io::Result<()> {
        let Some((appimage, path)) = linux_entry(&getenv) else {
            return Err(io::Error::from(io::ErrorKind::Unsupported));
        };
        set_entry(&path, &appimage, enabled)
    }
}

/// Windows: the `Run` value of HKCU and its marker.
#[cfg(windows)]
mod platform {
    use std::io;

    use super::{windows, AutostartState};

    pub fn state() -> AutostartState {
        AutostartState {
            supported: true,
            enabled: windows::enabled(),
        }
    }

    pub fn set(enabled: bool) -> io::Result<()> {
        windows::set(enabled)
    }
}

/// macOS: the agent of the player.
#[cfg(target_os = "macos")]
mod platform {
    use std::{fs, io};

    use super::{replace_entry, AutostartState, UNSUPPORTED};
    use crate::macapp::{agent_content, agent_off, installed};

    /// Writes the agent of the installed application, unless the player turned
    /// it off.
    pub fn ensure() -> io::Result<()> {
        let Some(here) = installed() else {
            return Ok(());
        };
        let content = agent_content(&here.exe, true);
        match fs::read_to_string(&here.agent) {
            Ok(existing) if existing == content || agent_off(&existing) => Ok(()),
            _ => replace_entry(&here.agent, &content),
        }
    }

    pub fn state() -> AutostartState {
        match installed() {
            Some(here) => AutostartState {
                supported: true,
                enabled: fs::read_to_string(&here.agent)
                    .is_ok_and(|existing| !agent_off(&existing)),
            },
            None => UNSUPPORTED,
        }
    }

    pub fn set(enabled: bool) -> io::Result<()> {
        let Some(here) = installed() else {
            return Err(io::Error::from(io::ErrorKind::Unsupported));
        };
        replace_entry(&here.agent, &agent_content(&here.exe, enabled))
    }
}

/// Any other system: not supported.
#[cfg(not(any(target_os = "linux", target_os = "macos", windows)))]
mod platform {
    use std::io;

    use super::{AutostartState, UNSUPPORTED};

    pub fn state() -> AutostartState {
        UNSUPPORTED
    }

    pub fn set(_enabled: bool) -> io::Result<()> {
        Err(io::Error::from(io::ErrorKind::Unsupported))
    }
}

/// The `Run` value of HKCU and the marker that keeps it off across updates
/// (read by packaging/windows/installer-hooks.nsh).
#[cfg(windows)]
mod windows {
    use std::io;

    use winreg::enums::{HKEY_CURRENT_USER, KEY_READ};
    use winreg::RegKey;

    use super::APP_NAME;

    const RUN_KEY: &str = r"Software\Microsoft\Windows\CurrentVersion\Run";
    const MARKER_VALUE: &str = "AutostartDisabled";

    /// `Software\SyncSave`, the product name spelled in two parts.
    fn marker_key() -> String {
        format!(r"Software\{APP_NAME}")
    }

    /// Whether the `Run` value exists.
    pub fn enabled() -> bool {
        RegKey::predef(HKEY_CURRENT_USER)
            .open_subkey_with_flags(RUN_KEY, KEY_READ)
            .and_then(|run| run.get_value::<String, _>(APP_NAME))
            .is_ok()
    }

    /// Ignores a value that was already absent.
    fn absent_ok(done: io::Result<()>) -> io::Result<()> {
        match done {
            Err(err) if err.kind() == io::ErrorKind::NotFound => Ok(()),
            other => other,
        }
    }

    /// On: the `Run` value names this executable, the marker goes. Off: the
    /// marker is set, then the `Run` value goes.
    pub fn set(enabled: bool) -> io::Result<()> {
        let hkcu = RegKey::predef(HKEY_CURRENT_USER);
        let (run, _) = hkcu.create_subkey(RUN_KEY)?;
        let (marker, _) = hkcu.create_subkey(marker_key())?;
        if enabled {
            let exe = std::env::current_exe()?;
            let command = format!("\"{}\" {}", exe.display(), crate::rest::BACKGROUND_ARG);
            run.set_value(APP_NAME, &command)?;
            absent_ok(marker.delete_value(MARKER_VALUE))
        } else {
            marker.set_value(MARKER_VALUE, &1u32)?;
            absent_ok(run.delete_value(APP_NAME))
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::collections::HashMap;

    fn env(pairs: &[(&str, &str)]) -> impl Fn(&str) -> Option<String> {
        let map: HashMap<String, String> = pairs
            .iter()
            .map(|(key, value)| (key.to_string(), value.to_string()))
            .collect();
        move |key: &str| map.get(key).cloned()
    }

    fn expected(config: PathBuf) -> Option<PathBuf> {
        Some(config.join("autostart").join(ENTRY_FILE_NAME))
    }

    /// Reads an `Exec` argument back as a desktop environment does: the
    /// string escapes first, then the quoting, then `%%`.
    fn read_exec_arg(value: &str) -> String {
        let mut unescaped = String::new();
        let mut chars = value.chars();
        while let Some(c) = chars.next() {
            if c != '\\' {
                unescaped.push(c);
                continue;
            }
            match chars.next() {
                Some('s') => unescaped.push(' '),
                Some('n') => unescaped.push('\n'),
                Some('t') => unescaped.push('\t'),
                Some('r') => unescaped.push('\r'),
                Some('\\') => unescaped.push('\\'),
                Some(other) => {
                    unescaped.push('\\');
                    unescaped.push(other);
                }
                None => unescaped.push('\\'),
            }
        }
        let inner = unescaped
            .strip_prefix('"')
            .and_then(|rest| rest.strip_suffix('"'))
            .expect("the argument is quoted");
        let mut unquoted = String::new();
        let mut chars = inner.chars();
        while let Some(c) = chars.next() {
            if c == '\\' {
                let next = chars.next().expect("a backslash escapes a character");
                assert!(
                    matches!(next, '"' | '`' | '$' | '\\'),
                    "unexpected escape of {next:?}"
                );
                unquoted.push(next);
            } else {
                assert!(c != '"', "an unescaped double quote inside the argument");
                unquoted.push(c);
            }
        }
        unquoted.replace("%%", "%")
    }

    #[test]
    fn an_absolute_xdg_config_home_is_used() {
        let getenv = env(&[("XDG_CONFIG_HOME", "/cfg"), ("HOME", "/home/player")]);
        assert_eq!(entry_path_from(&getenv), expected(PathBuf::from("/cfg")));
    }

    #[test]
    fn a_relative_or_empty_xdg_config_home_falls_back_to_home() {
        for xdg in ["relative/cfg", ""] {
            let getenv = env(&[("XDG_CONFIG_HOME", xdg), ("HOME", "/home/player")]);
            assert_eq!(
                entry_path_from(&getenv),
                expected(PathBuf::from("/home/player").join(".config")),
                "XDG_CONFIG_HOME={xdg:?}"
            );
        }
    }

    #[test]
    fn no_absolute_home_gives_no_path() {
        assert_eq!(entry_path_from(&env(&[])), None);
        assert_eq!(entry_path_from(&env(&[("HOME", "")])), None);
        assert_eq!(entry_path_from(&env(&[("HOME", "home/player")])), None);
    }

    #[test]
    fn a_plain_path_is_only_quoted() {
        assert_eq!(
            quote_exec_arg("/home/player/Applications/app.AppImage").as_deref(),
            Some("\"/home/player/Applications/app.AppImage\"")
        );
        assert_eq!(
            quote_exec_arg("/home/player/My Apps/app 1.AppImage").as_deref(),
            Some("\"/home/player/My Apps/app 1.AppImage\"")
        );
    }

    #[test]
    fn reserved_characters_are_escaped() {
        let input = r#"/a/"q"$v`\x%y"#;
        let quoted = quote_exec_arg(input).unwrap();
        assert_eq!(quoted, r#""/a/\\"q\\"\\$v\\`\\\\x%%y""#);
        assert_eq!(read_exec_arg(&quoted), input);
    }

    #[test]
    fn quoting_reads_back_to_the_same_path() {
        for path in [
            "/home/player/app.AppImage",
            "/home/pl ayer/Jeux & co/app (1).AppImage",
            r#"/odd/$HOME/`cmd`/back\slash/"quoted"/100%/~/#;|<>*?'"#,
            "/home/joueur/Téléchargements/app.AppImage",
        ] {
            let quoted = quote_exec_arg(path).unwrap();
            assert_eq!(
                read_exec_arg(&quoted),
                path,
                "path {path:?} gave {quoted:?}"
            );
        }
    }

    #[test]
    fn control_characters_and_relative_paths_are_refused() {
        assert_eq!(quote_exec_arg("/a\nb"), None);
        assert_eq!(quote_exec_arg("/a\tb"), None);
        assert_eq!(entry_content("/a\rb"), None);
        assert_eq!(entry_content("app.AppImage"), None);
        assert_eq!(entry_content(""), None);
    }

    #[test]
    fn the_entry_starts_the_appimage() {
        let content = entry_content("/home/player/app.AppImage").unwrap();
        let lines: Vec<&str> = content.lines().collect();
        let name = format!("Name={APP_NAME}");
        assert_eq!(
            lines,
            [
                "[Desktop Entry]",
                "Type=Application",
                name.as_str(),
                "Exec=\"/home/player/app.AppImage\" --background",
                "Terminal=false",
                "X-GNOME-Autostart-enabled=true",
            ]
        );
        assert!(content.ends_with('\n'));
        assert!(!turned_off(&content));
    }

    #[test]
    fn an_entry_turned_off_is_recognised() {
        assert!(turned_off(
            "[Desktop Entry]\nType=Application\nHidden=true\n"
        ));
        assert!(turned_off(
            "[Desktop Entry]\nX-GNOME-Autostart-enabled = false\n"
        ));
        assert!(!turned_off(
            "[Desktop Entry]\nHidden=false\nX-GNOME-Autostart-enabled=true\n"
        ));
        assert!(!turned_off(
            "[Desktop Entry]\nType=Application\n[Other Group]\nHidden=true\n"
        ));
        assert!(!turned_off("Hidden=true\n"));
    }

    #[test]
    fn the_entry_is_written_kept_replaced_and_left_when_turned_off() {
        let dir = std::env::temp_dir().join(format!(
            "syncsave-desktop-autostart-test-{}",
            std::process::id()
        ));
        let _ = fs::remove_dir_all(&dir);
        let path = dir.join("autostart").join(ENTRY_FILE_NAME);

        let first = entry_content("/home/player/app.AppImage").unwrap();
        assert_eq!(write_entry(&path, &first).unwrap(), Outcome::Written);
        assert_eq!(fs::read_to_string(&path).unwrap(), first);
        assert_eq!(write_entry(&path, &first).unwrap(), Outcome::Unchanged);

        // The AppImage moved: the entry follows it.
        let moved = entry_content("/home/player/Applications/app.AppImage").unwrap();
        assert_eq!(write_entry(&path, &moved).unwrap(), Outcome::Written);
        assert_eq!(fs::read_to_string(&path).unwrap(), moved);

        // The player turned it off: it stays as the player left it.
        let off = format!("{moved}Hidden=true\n");
        fs::write(&path, &off).unwrap();
        assert_eq!(write_entry(&path, &first).unwrap(), Outcome::TurnedOff);
        assert_eq!(fs::read_to_string(&path).unwrap(), off);

        // No temporary file is left beside the entry.
        let names: Vec<String> = fs::read_dir(path.parent().unwrap())
            .unwrap()
            .map(|entry| entry.unwrap().file_name().to_string_lossy().into_owned())
            .collect();
        assert_eq!(names, [ENTRY_FILE_NAME]);

        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn the_disabled_entry_is_turned_off() {
        let off = disabled_content("/home/player/app.AppImage").unwrap();
        assert!(turned_off(&off));
        assert!(off.contains("Hidden=true\n"));
        assert!(off.contains("X-GNOME-Autostart-enabled=false\n"));
        assert!(!off.contains("X-GNOME-Autostart-enabled=true"));
        assert_eq!(disabled_content("app.AppImage"), None);
    }

    #[test]
    fn the_settings_turn_the_entry_off_and_on() {
        let dir = std::env::temp_dir().join(format!(
            "syncsave-desktop-autostart-settings-test-{}",
            std::process::id()
        ));
        let _ = fs::remove_dir_all(&dir);
        let path = dir.join("autostart").join(ENTRY_FILE_NAME);
        let appimage = "/home/player/app.AppImage";
        assert!(!entry_enabled(&path));

        // Turned off from the Settings tab: the next launch keeps it off.
        set_entry(&path, appimage, false).unwrap();
        assert!(!entry_enabled(&path));
        let on = entry_content(appimage).unwrap();
        assert_eq!(write_entry(&path, &on).unwrap(), Outcome::TurnedOff);
        assert!(!entry_enabled(&path));

        // Turned on again: the entry starts the AppImage.
        set_entry(&path, appimage, true).unwrap();
        assert!(entry_enabled(&path));
        assert_eq!(fs::read_to_string(&path).unwrap(), on);
        assert_eq!(write_entry(&path, &on).unwrap(), Outcome::Unchanged);

        // An entry the desktop turned off is turned on by the setting.
        fs::write(&path, format!("{on}Hidden=true\n")).unwrap();
        assert!(!entry_enabled(&path));
        set_entry(&path, appimage, true).unwrap();
        assert!(entry_enabled(&path));

        // A path that cannot go in an entry is refused, nothing written.
        let err = set_entry(&path, "relative/app.AppImage", false).unwrap_err();
        assert_eq!(err.kind(), io::ErrorKind::InvalidInput);
        assert!(entry_enabled(&path));

        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn the_entry_needs_an_appimage_and_a_folder() {
        let getenv = env(&[
            ("APPIMAGE", "/home/player/app.AppImage"),
            ("HOME", "/home/player"),
        ]);
        let (appimage, path) = linux_entry(&getenv).unwrap();
        assert_eq!(appimage, "/home/player/app.AppImage");
        assert_eq!(
            Some(path),
            expected(PathBuf::from("/home/player").join(".config"))
        );
        assert_eq!(linux_entry(&env(&[("HOME", "/home/player")])), None);
        assert_eq!(
            linux_entry(&env(&[("APPIMAGE", ""), ("HOME", "/home/player")])),
            None
        );
        assert_eq!(
            linux_entry(&env(&[("APPIMAGE", "/home/player/app.AppImage")])),
            None
        );
    }
}
