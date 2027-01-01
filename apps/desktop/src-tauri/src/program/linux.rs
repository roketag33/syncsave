//! Linux: the processes by `/proc`, their end by a pidfd. Wayland tells nobody
//! about the windows of others: a program that stays is there.

use std::os::fd::{AsRawFd, FromRawFd, OwnedFd};
use std::time::Duration;

use super::{started, Process};
use crate::play::Seen;

pub const SEES_WINDOWS: bool = false;

/// The processes that run before the emulator.
pub fn before() -> Vec<u32> {
    processes().into_iter().map(|p| p.id).collect()
}

pub(super) fn processes() -> Vec<Process> {
    let Ok(entries) = std::fs::read_dir("/proc") else {
        return Vec::new();
    };
    entries
        .flatten()
        .filter_map(|entry| {
            entry.file_name().to_str()?.parse::<u32>().ok()?;
            process_of(&std::fs::read_to_string(entry.path().join("stat")).ok()?)
        })
        .collect()
}

/// A line of `/proc/<pid>/stat`; `None` for one that ended and waits for its
/// parent to know.
fn process_of(stat: &str) -> Option<Process> {
    let (id, rest) = stat.split_once(" (")?;
    let (name, rest) = rest.rsplit_once(") ")?;
    let mut fields = rest.split(' ');
    if matches!(fields.next()?, "Z" | "X") {
        return None;
    }
    Some(Process {
        id: id.parse().ok()?,
        parent: fields.next()?.parse().ok()?,
        name: name.to_lowercase(),
    })
}

/// The Daemon starts an emulator in a session of its own, and nothing else.
fn leads_a_session(id: u32) -> bool {
    unsafe { libc::getsid(id as libc::pid_t) == id as libc::pid_t }
}

pub fn look(daemon: &str, before: &[u32], last: Option<u32>) -> Seen {
    started(&processes(), daemon, before, last)
        .into_iter()
        .find(|id| leads_a_session(*id))
        .map_or(Seen::Nothing, Seen::Runs)
}

/// The desktop decides who is in front once our window is gone.
pub fn to_front(_id: u32) {}

/// A program whose end can be waited for.
pub struct Running(Option<OwnedFd>);

impl Running {
    /// `None` when the system cannot tell its end.
    pub fn of(id: u32) -> Option<Self> {
        let fd = unsafe { libc::syscall(libc::SYS_pidfd_open, id as libc::pid_t, 0) };
        if fd >= 0 {
            return Some(Running(Some(unsafe { OwnedFd::from_raw_fd(fd as i32) })));
        }
        let gone = std::io::Error::last_os_error().raw_os_error() == Some(libc::ESRCH);
        gone.then_some(Running(None))
    }

    /// Sleeps until the program ended.
    pub fn wait(&self) {
        let Some(fd) = &self.0 else {
            return;
        };
        let mut ended = libc::pollfd {
            fd: fd.as_raw_fd(),
            events: libc::POLLIN,
            revents: 0,
        };
        while unsafe { libc::poll(&mut ended, 1, -1) } < 0
            && std::io::Error::last_os_error().kind() == std::io::ErrorKind::Interrupted
        {}
    }
}

/// Left to the Daemon, which knows an emulator behind its wrapper too.
pub fn any_runs(_names: &[String], _but: u32) -> Option<bool> {
    None
}

/// How long the device slept since it started.
pub fn slept() -> Duration {
    clock(libc::CLOCK_BOOTTIME).saturating_sub(clock(libc::CLOCK_MONOTONIC))
}

fn clock(id: libc::clockid_t) -> Duration {
    let mut now = libc::timespec {
        tv_sec: 0,
        tv_nsec: 0,
    };
    unsafe { libc::clock_gettime(id, &mut now) };
    Duration::new(now.tv_sec as u64, now.tv_nsec as u32)
}

/// A session that ends stops the application itself.
pub fn session_ends() -> bool {
    false
}

#[cfg(test)]
mod tests {
    use super::process_of;

    #[test]
    fn a_process_is_read_whatever_its_name() {
        let read = process_of("42 (a) b (c)) S 7 42 42 0 -1").unwrap();
        assert_eq!(
            (read.id, read.parent, read.name.as_str()),
            (42, 7, "a) b (c)")
        );
        assert_eq!(process_of("42 (eden) Z 7 42 42 0 -1"), None);
        assert_eq!(process_of("not a process"), None);
    }
}
