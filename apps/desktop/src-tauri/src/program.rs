//! What the shell asks of the system about the emulator the Daemon started:
//! which process it is, its window, and its end. Nothing of that process is
//! read nor changed, and no list of emulators is needed: the program is the one
//! the Daemon has just started.

#[cfg(target_os = "linux")]
#[path = "program/linux.rs"]
mod system;
#[cfg(target_os = "macos")]
#[path = "program/macos.rs"]
mod system;
#[cfg(windows)]
#[path = "program/windows.rs"]
mod system;

pub use system::{any_runs, before, look, session_ends, slept, to_front, Running, SEES_WINDOWS};

/// A process of the system, its name in lower case.
#[cfg_attr(target_os = "macos", allow(dead_code))]
#[derive(Debug, Clone, PartialEq, Eq)]
struct Process {
    id: u32,
    parent: u32,
    name: String,
}

/// What a Daemon started since `before`, `last` being the program of a press
/// just before this one.
#[cfg_attr(target_os = "macos", allow(dead_code))]
fn started(all: &[Process], daemon: &str, before: &[u32], last: Option<u32>) -> Vec<u32> {
    let is_daemon = |id: u32| all.iter().any(|p| p.id == id && p.name == daemon);
    all.iter()
        .filter(|p| !before.contains(&p.id) || last == Some(p.id))
        .filter(|p| is_daemon(p.parent))
        .map(|p| p.id)
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_what_the_daemon_started_since_counts() {
        let process = |id, parent, name: &str| Process {
            id,
            parent,
            name: name.to_owned(),
        };
        let all = [
            process(1, 0, "syncsave"),
            process(2, 1, "eden"),
            process(3, 1, "melonds"),
            process(4, 0, "other"),
            process(5, 4, "eden"),
        ];
        assert_eq!(started(&all, "syncsave", &[1, 2, 4], None), [3]);
        assert!(started(&all, "syncsave", &[1, 2, 3, 4], None).is_empty());
        // Pressed twice: the first press opened it.
        assert_eq!(started(&all, "syncsave", &[1, 2, 3, 4], Some(3)), [3]);
        assert!(started(&all, "syncsave", &[1, 2, 3, 4], Some(5)).is_empty());
    }

    #[test]
    fn a_device_that_stays_awake_does_not_sleep() {
        let first = slept();
        std::thread::sleep(std::time::Duration::from_millis(50));
        assert!(slept().saturating_sub(first) < std::time::Duration::from_millis(40));
    }

    /// The names of the emulators come in lower case from the Daemon.
    #[cfg(target_os = "macos")]
    #[test]
    fn an_application_that_runs_is_known_by_its_program() {
        let named = |name: &str| any_runs(&[name.to_owned()], 0);
        assert_eq!(any_runs(&[], 0), None);
        assert_eq!(named("no such emulator"), Some(false));
        assert_eq!(named("finder"), Some(true));
    }

    /// The end of a real program is known at once, without asking for it.
    #[cfg(unix)]
    #[test]
    fn the_end_of_a_program_is_told() {
        use std::time::{Duration, Instant};
        let mut child = std::process::Command::new("/bin/sleep")
            .arg("60")
            .spawn()
            .unwrap();
        let running = Running::of(child.id()).expect("a program to wait for");
        let (told, end) = std::sync::mpsc::channel();
        std::thread::spawn(move || {
            running.wait();
            told.send(Instant::now()).unwrap();
        });
        assert!(end.recv_timeout(Duration::from_millis(300)).is_err());
        let killed = Instant::now();
        child.kill().unwrap();
        let at = end.recv_timeout(Duration::from_secs(5)).expect("its end");
        assert!(at.duration_since(killed) < Duration::from_secs(1));
        child.wait().unwrap();
        // One that is gone already ends at once.
        Running::of(child.id()).expect("its end is known").wait();
    }

    /// A program in a session of its own, as the Daemon starts it, whose parent
    /// has the name of this test.
    #[cfg(target_os = "linux")]
    #[test]
    fn a_program_just_started_is_found() {
        use std::os::unix::process::CommandExt;
        let name = std::fs::read_to_string("/proc/self/stat").unwrap();
        let name = name[name.find('(').unwrap() + 1..name.rfind(')').unwrap()].to_lowercase();
        let there = before();
        let mut command = std::process::Command::new("/bin/sleep");
        command.arg("60");
        unsafe {
            command.pre_exec(|| {
                libc::setsid();
                Ok(())
            })
        };
        let mut child = command.spawn().unwrap();
        let found = started(&system::processes(), &name, &there, None);
        child.kill().unwrap();
        child.wait().unwrap();
        assert!(found.contains(&child.id()), "{found:?}");
    }
}
