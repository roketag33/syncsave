//! E04-REQ-02 and E04-REQ-03 against the real Daemon (`syncsave daemon`),
//! whose binary `SYNCSAVE_DAEMON_BIN` names. Skipped when it is not set,
//! unless `SYNCSAVE_E2E_REQUIRED=1`, which turns the skip into a failure.

use std::fs;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::sync::atomic::{AtomicU64, Ordering};
use std::thread;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use syncsave_desktop_lib::daemon::{probe, ConnState, Supervisor};

/// A unique temporary state folder, removed when dropped.
struct TempDir(PathBuf);

impl TempDir {
    fn new() -> Self {
        static COUNTER: AtomicU64 = AtomicU64::new(0);
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_nanos())
            .unwrap_or(0);
        let n = COUNTER.fetch_add(1, Ordering::SeqCst);
        let pid = std::process::id();
        let dir = std::env::temp_dir().join(format!("desktop-supervisor-test-{pid}-{n}-{nanos}"));
        fs::create_dir_all(&dir).expect("create the temporary state folder");
        TempDir(dir)
    }

    fn path(&self) -> &Path {
        &self.0
    }
}

impl Drop for TempDir {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.0);
    }
}

/// Stops the Daemon a supervisor launched, even when an assertion fails.
struct StopOnDrop<'a>(&'a Supervisor);

impl Drop for StopOnDrop<'_> {
    fn drop(&mut self) {
        self.0.kill_if_launched();
    }
}

/// Polls `done` every 100 ms until it holds or `timeout` passes.
fn wait_until(timeout: Duration, mut done: impl FnMut() -> bool) -> bool {
    let deadline = Instant::now() + timeout;
    loop {
        if done() {
            return true;
        }
        if Instant::now() >= deadline {
            return false;
        }
        thread::sleep(Duration::from_millis(100));
    }
}

#[test]
fn supervisor_launches_reuses_and_stops_the_daemon() {
    let bin = std::env::var("SYNCSAVE_DAEMON_BIN").unwrap_or_default();
    if bin.is_empty() {
        if std::env::var("SYNCSAVE_E2E_REQUIRED").is_ok_and(|v| v == "1") {
            panic!(
                "SYNCSAVE_E2E_REQUIRED=1 but SYNCSAVE_DAEMON_BIN is not set: \
                 build ./cmd/syncsave and point SYNCSAVE_DAEMON_BIN to the binary"
            );
        }
        eprintln!("skipped: SYNCSAVE_DAEMON_BIN is not set");
        return;
    }
    let bin = PathBuf::from(bin);
    let dir = TempDir::new();

    // REQ-02: no Daemon serves the state folder, so A launches one.
    let a = Supervisor::new(Some(dir.path().to_path_buf()), Some(bin.clone()));
    let _stop_a = StopOnDrop(&a);
    let state = a.ensure();
    assert_eq!(
        state.state,
        ConnState::Connected,
        "A: the launched daemon did not answer"
    );
    assert!(
        state.launched_by_app,
        "A: the daemon should be marked as launched by the app"
    );
    assert!(
        probe(dir.path()),
        "the probe does not see the daemon A launched"
    );

    // REQ-03: a Daemon already answers, so B connects and launches nothing.
    let b = Supervisor::new(Some(dir.path().to_path_buf()), Some(bin.clone()));
    let state = b.ensure();
    assert_eq!(
        state.state,
        ConnState::Connected,
        "B: the running daemon was not found"
    );
    assert!(
        !state.launched_by_app,
        "B: it launched a daemon although one was running"
    );

    // The lock of A's Daemon is intact: a second Daemon on the same state
    // folder refuses to start.
    let mut second = Command::new(bin)
        .arg("daemon")
        .env("SYNCSAVE_STATE_DIR", dir.path())
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .spawn()
        .expect("start a second daemon");
    let mut status = None;
    let exited = wait_until(Duration::from_secs(10), || {
        status = second.try_wait().ok().flatten();
        status.is_some()
    });
    if !exited {
        let _ = second.kill();
        let _ = second.wait();
        panic!("a second daemon on the same state folder still runs after 10 s");
    }
    let status = status.expect("exit status of the second daemon");
    assert!(
        !status.success(),
        "the second daemon should exit with a non-zero code: {status}"
    );
    assert!(probe(dir.path()), "the first daemon stopped answering");

    // Quitting the app stops the Daemon it launched.
    a.kill_if_launched();
    assert!(!a.launched_by_app());
    assert!(
        wait_until(Duration::from_secs(5), || !probe(dir.path())),
        "the daemon still answers 5 s after kill_if_launched"
    );
}
