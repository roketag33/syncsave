//! macOS: the Daemon opens an emulator through the system, which is then its
//! parent: it is the application that came since, as `NSWorkspace` tells. Its end
//! comes by kqueue.

use std::os::fd::{AsRawFd, FromRawFd, OwnedFd};
use std::ptr::{null, null_mut};
use std::time::Duration;

use objc2::rc::autoreleasepool;
use objc2_app_kit::{
    NSApplicationActivationOptions, NSApplicationActivationPolicy, NSRunningApplication,
    NSWorkspace,
};

use crate::play::Seen;

pub const SEES_WINDOWS: bool = true;

fn is_plain(application: &NSRunningApplication) -> bool {
    application.activationPolicy() == NSApplicationActivationPolicy::Regular
}

fn id_of(application: &NSRunningApplication) -> Option<u32> {
    u32::try_from(application.processIdentifier()).ok()
}

/// The applications that run before the emulator.
pub fn before() -> Vec<u32> {
    autoreleasepool(|_| {
        let all = NSWorkspace::sharedWorkspace().runningApplications();
        all.iter().filter_map(|a| id_of(&a)).collect()
    })
}

/// The application that came since: it shows once it is in front.
pub fn look(_daemon: &str, before: &[u32], last: Option<u32>) -> Seen {
    let is_it = |id: &u32| !before.contains(id) || last == Some(*id);
    autoreleasepool(|_| {
        let space = NSWorkspace::sharedWorkspace();
        let front = space.frontmostApplication().filter(|a| is_plain(a));
        if let Some(id) = front.and_then(|a| id_of(&a)).filter(is_it) {
            return Seen::Shows(id);
        }
        for application in space.runningApplications().iter() {
            if !is_plain(&application) {
                continue;
            }
            if let Some(id) = id_of(&application).filter(is_it) {
                // Opened behind the window: it is asked to the front.
                application.activateWithOptions(NSApplicationActivationOptions::ActivateAllWindows);
                return Seen::Runs(id);
            }
        }
        Seen::Nothing
    })
}

/// [`look`] did it.
pub fn to_front(_id: u32) {}

/// A program whose end can be waited for.
pub struct Running(Option<OwnedFd>);

impl Running {
    /// `None` when the system cannot tell its end.
    pub fn of(id: u32) -> Option<Self> {
        let queue = unsafe { libc::kqueue() };
        if queue < 0 {
            return None;
        }
        let queue = unsafe { OwnedFd::from_raw_fd(queue) };
        let end = libc::kevent {
            ident: id as libc::uintptr_t,
            filter: libc::EVFILT_PROC,
            flags: libc::EV_ADD,
            fflags: libc::NOTE_EXIT,
            data: 0,
            udata: null_mut(),
        };
        let asked = unsafe { libc::kevent(queue.as_raw_fd(), &end, 1, null_mut(), 0, null()) };
        if asked >= 0 {
            return Some(Running(Some(queue)));
        }
        let gone = std::io::Error::last_os_error().raw_os_error() == Some(libc::ESRCH);
        gone.then_some(Running(None))
    }

    /// Sleeps until the program ended.
    pub fn wait(&self) {
        let Some(queue) = &self.0 else {
            return;
        };
        let mut ended = libc::kevent {
            ident: 0,
            filter: 0,
            flags: 0,
            fflags: 0,
            data: 0,
            udata: null_mut(),
        };
        while unsafe { libc::kevent(queue.as_raw_fd(), null(), 0, &mut ended, 1, null()) } < 0
            && std::io::Error::last_os_error().kind() == std::io::ErrorKind::Interrupted
        {}
    }
}

/// Whether an application whose program has one of these names runs, `but` the
/// one that has just ended; `None` without names.
pub fn any_runs(names: &[String], but: u32) -> Option<bool> {
    (!names.is_empty()).then(|| {
        autoreleasepool(|_| {
            let all = NSWorkspace::sharedWorkspace().runningApplications();
            all.iter().any(|application| {
                let name = application
                    .executableURL()
                    .and_then(|url| url.lastPathComponent())
                    .map(|name| name.to_string().to_lowercase());
                id_of(&application) != Some(but) && name.is_some_and(|name| names.contains(&name))
            })
        })
    })
}

/// How long the device slept since it started.
pub fn slept() -> Duration {
    clock(libc::CLOCK_MONOTONIC_RAW).saturating_sub(clock(libc::CLOCK_UPTIME_RAW))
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
