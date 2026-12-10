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
//! [HYPOTHÈSE : the setting to turn it off comes with story 4.6.] Until
//! then, an entry the player turned off from the desktop's settings
//! (`Hidden=true` or `X-GNOME-Autostart-enabled=false`) is left as it is;
//! a deleted entry comes back at the next launch from an AppImage.
//!
//! Nothing here fails the application: an error is logged (an
//! `io::ErrorKind`, never a path) and the application goes on.

use std::fs::{self, File};
use std::io::{self, Write};
use std::path::{Path, PathBuf};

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
        "[Desktop Entry]\nType=Application\nName={APP_NAME}\nExec={exec}\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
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
    written.map(|()| Outcome::Written)
}

/// Creates (or truncates) `path` with `bytes`, flushed to the disk.
fn write_new(path: &Path, bytes: &[u8]) -> io::Result<()> {
    let mut file = File::create(path)?;
    file.write_all(bytes)?;
    file.sync_all()
}

/// Writes the autostart entry when the application runs from an AppImage on
/// Linux; does nothing elsewhere. Never fails: an error is logged.
pub fn ensure_from_env() {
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
                "Exec=\"/home/player/app.AppImage\"",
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
}
