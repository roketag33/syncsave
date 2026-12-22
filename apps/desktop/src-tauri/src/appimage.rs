//! Restarts the application once its AppImage was replaced by an update
//! (story 4.8, E04-REQ-133). On Windows the installer starts the new version
//! again; on Linux the Daemon only replaces the file, and the application
//! and its Daemon would go on running the old version, from a mount that no
//! longer has a file, until the player quits.
//!
//! The file is watched rather than the answer of the Daemon: an update asked
//! by the command line counts too. An update always renames a whole file
//! into place, so a new inode is a complete AppImage.

use std::fs;
use std::os::unix::fs::{MetadataExt, PermissionsExt};
use std::path::{Path, PathBuf};
use std::time::Duration;

/// Pause between two looks at the file.
pub const POLL_INTERVAL: Duration = Duration::from_secs(2);

/// Device and inode of a file that can be run.
type Identity = (u64, u64);

fn identity(path: &Path) -> Option<Identity> {
    let meta = fs::metadata(path).ok()?;
    let runnable = meta.is_file() && meta.permissions().mode() & 0o100 != 0;
    runnable.then(|| (meta.dev(), meta.ino()))
}

/// The AppImage this process runs from, as it was at the start.
pub struct Watch {
    path: PathBuf,
    first: Identity,
    last: Option<Identity>,
}

impl Watch {
    /// `None` when the application does not run from an AppImage.
    pub fn from_env() -> Option<Self> {
        Self::new(PathBuf::from(std::env::var_os("APPIMAGE")?))
    }

    pub fn new(path: PathBuf) -> Option<Self> {
        let first = identity(&path)?;
        Some(Self {
            path,
            first,
            last: None,
        })
    }

    /// Whether another AppImage took the place of the first one, seen twice
    /// in a row.
    pub fn replaced(&mut self) -> bool {
        let now = identity(&self.path);
        let replaced = now.is_some() && now != Some(self.first) && now == self.last;
        self.last = now;
        replaced
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn write(path: &Path, mode: u32) {
        fs::write(path, "content").expect("write");
        fs::set_permissions(path, fs::Permissions::from_mode(mode)).expect("chmod");
    }

    #[test]
    fn a_file_renamed_into_place_counts_once_it_can_run() {
        let dir = std::env::temp_dir().join(format!("appimage-watch-{}", std::process::id()));
        fs::create_dir_all(&dir).expect("create");
        let app = dir.join("app.AppImage");
        let next = dir.join("next");
        assert!(Watch::new(app.clone()).is_none());
        write(&app, 0o755);
        // Keeps its inode, as the running mount does.
        let _open = fs::File::open(&app).expect("open");
        let mut watch = Watch::new(app.clone()).expect("watch");
        assert!(!watch.replaced() && !watch.replaced());
        fs::remove_file(&app).expect("remove");
        assert!(!watch.replaced() && !watch.replaced());
        write(&next, 0o644);
        fs::rename(&next, &app).expect("rename");
        assert!(!watch.replaced() && !watch.replaced());
        fs::set_permissions(&app, fs::Permissions::from_mode(0o755)).expect("chmod");
        assert!(!watch.replaced());
        assert!(watch.replaced());
        fs::remove_dir_all(&dir).expect("clean");
    }
}
