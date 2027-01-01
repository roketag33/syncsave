//! Where the application of macOS runs from, and its start with the session.
//!
//! Opened from the disk image or the downloads, the application runs from a
//! place that goes away, or from the temporary read-only copy macOS makes of it
//! (App Translocation): it neither starts with the session nor updates there,
//! and the window says to drag it into Applications.
//!
//! It starts with the session through an agent of the player,
//! `~/Library/LaunchAgents/app.syncsave.desktop.plist`. Turned off, the agent
//! stays, marked `Disabled`: a launch of the application does not turn it on
//! again. The rules below only handle paths and texts, so that every system
//! tests them.

use std::path::{Path, PathBuf};

/// The identifier of the application (`tauri.conf.json`), and of its agent.
pub const IDENTIFIER: &str = "app.syncsave.desktop";

/// The application (`X.app`) that holds the executable `exe`.
pub fn bundle_of(exe: &str) -> Option<&str> {
    let (dir, _) = exe.rsplit_once('/')?;
    let app = dir.strip_suffix("/Contents/MacOS")?;
    app.ends_with(".app").then_some(app)
}

/// Whether `app` is in the Applications folder of the Mac or of the player.
pub fn placed(app: &str, home: &str) -> bool {
    app.starts_with("/Applications/")
        || (!home.is_empty() && app.starts_with(&format!("{home}/Applications/")))
}

/// The path of the agent of the player.
pub fn agent_path(home: &str) -> PathBuf {
    Path::new(home)
        .join("Library")
        .join("LaunchAgents")
        .join(format!("{IDENTIFIER}.plist"))
}

/// A text in an XML element.
fn escape(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
}

/// The agent that starts `exe` with the session, without a window. macOS keeps
/// what the application started itself once it ended (`AbandonProcessGroup`),
/// and names the application in its list of login items.
pub fn agent_content(exe: &str, enabled: bool) -> String {
    let state = if enabled {
        "\t<key>RunAtLoad</key>\n\t<true/>\n"
    } else {
        "\t<key>Disabled</key>\n\t<true/>\n"
    };
    format!(
        "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n\
         <!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n\
         <plist version=\"1.0\">\n<dict>\n\
         \t<key>Label</key>\n\t<string>{IDENTIFIER}</string>\n\
         \t<key>AssociatedBundleIdentifiers</key>\n\t<string>{IDENTIFIER}</string>\n\
         \t<key>ProgramArguments</key>\n\t<array>\n\
         \t\t<string>{}</string>\n\t\t<string>{}</string>\n\t</array>\n\
         {state}\
         \t<key>AbandonProcessGroup</key>\n\t<true/>\n\
         \t<key>LimitLoadToSessionType</key>\n\t<string>Aqua</string>\n\
         \t<key>ProcessType</key>\n\t<string>Interactive</string>\n\
         </dict>\n</plist>\n",
        escape(exe),
        crate::rest::BACKGROUND_ARG
    )
}

/// Whether an agent was turned off by the player.
pub fn agent_off(existing: &str) -> bool {
    existing.contains("<key>Disabled</key>")
}

/// Where this process runs from.
#[cfg(target_os = "macos")]
pub struct Here {
    /// The executable, in an application of an Applications folder.
    pub exe: String,
    pub agent: PathBuf,
}

/// This application, when it is installed; `None` elsewhere.
#[cfg(target_os = "macos")]
pub fn installed() -> Option<Here> {
    let exe = std::env::current_exe().ok()?.to_str()?.to_owned();
    let home = std::env::var("HOME").ok().filter(|h| h.starts_with('/'))?;
    let here = placed(bundle_of(&exe)?, &home);
    here.then(|| Here {
        agent: agent_path(&home),
        exe,
    })
}

/// Whether the player has to drag the application into Applications: it is an
/// application of macOS, not a build run from a folder of development.
pub fn misplaced() -> bool {
    #[cfg(target_os = "macos")]
    {
        let exe = std::env::current_exe().unwrap_or_default();
        bundle_of(&exe.to_string_lossy()).is_some() && installed().is_none()
    }
    #[cfg(not(target_os = "macos"))]
    false
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_an_applications_folder_is_a_place() {
        let inside = "SyncSave.app/Contents/MacOS/syncsave-desktop";
        for (dir, want) in [
            ("/Applications", true),
            ("/Applications/Games", true),
            ("/Users/a/Applications", true),
            ("/Users/b/Applications", false),
            ("/Users/a/Downloads", false),
            ("/Volumes/SyncSave", false),
            ("/private/var/folders/x/T/AppTranslocation/1-2/d", false),
        ] {
            let exe = format!("{dir}/{inside}");
            let app = bundle_of(&exe).expect("an application");
            assert_eq!(placed(app, "/Users/a"), want, "{dir}");
        }
        assert_eq!(bundle_of("/src/target/debug/syncsave-desktop"), None);
    }

    #[test]
    fn the_agent_starts_the_application_without_a_window() {
        let exe = "/Applications/A & B.app/Contents/MacOS/x";
        let on = agent_content(exe, true);
        assert!(on.contains("<string>/Applications/A &amp; B.app/Contents/MacOS/x</string>"));
        assert!(on.contains("<string>--background</string>"));
        assert!(on.contains("<key>RunAtLoad</key>"));
        assert!(!agent_off(&on));
        let off = agent_content(exe, false);
        assert!(agent_off(&off) && !off.contains("RunAtLoad"));
        assert_eq!(
            agent_path("/Users/a"),
            Path::new("/Users/a")
                .join("Library")
                .join("LaunchAgents")
                .join("app.syncsave.desktop.plist")
        );
    }
}
