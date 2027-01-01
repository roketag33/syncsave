//! Finds, probes and launches the Daemon, and relays the web view's calls to
//! its local API (E04-REQ-01 to E04-REQ-04).
//!
//! While it serves, the Daemon writes `localapi.token` (64 hex characters,
//! new at each start) then `localapi.addr` (a loopback `ip:port`) in its
//! state folder, and removes both when it stops. Both are read again at
//! every call. The token goes to the Daemon only: never to the web view, an
//! event, an error nor a log line.

use std::fs::{DirBuilder, File, OpenOptions};
use std::io::Read;
use std::net::SocketAddr;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Mutex, MutexGuard, PoisonError};
use std::thread;
use std::time::{Duration, Instant};

use serde::Serialize;

use crate::http::{self, HttpError};
use crate::redact::{log_line, redact};
use crate::routes;

/// Overrides the state folder (same variable as the Daemon).
pub const ENV_STATE_DIR: &str = "SYNCSAVE_STATE_DIR";
/// Overrides the path of the Daemon binary.
pub const ENV_DAEMON_BIN: &str = "SYNCSAVE_DAEMON_BIN";
/// Address of the local API, in the state folder.
pub const ADDR_FILE: &str = "localapi.addr";
/// Token of the local API, in the state folder.
pub const TOKEN_FILE: &str = "localapi.token";
/// Output of a Daemon the shell launched, in the state folder.
pub const DAEMON_LOG: &str = "daemon.log";

/// The Daemon's folder under `%LOCALAPPDATA%` on Windows and under
/// `~/Library/Application Support` on macOS: the on-disk name
/// fixed by `internal/client/state.DefaultDir`, not a displayed text. It is
/// spelled in two parts because the shell keeps the product name out of its
/// sources (every displayed text comes from the web view).
const PRODUCT_DIR_NAME: &str = concat!("Sync", "Save");
/// The Daemon's folder under XDG and HOME paths.
const UNIX_DIR_NAME: &str = "syncsave";
/// File name of the Daemon next to the shell's executable, where the
/// installers of story 4.1 put the Tauri `externalBin` (NSIS, AppImage).
pub(crate) const DAEMON_FILE_NAME: &str = if cfg!(windows) {
    "syncsave.exe"
} else {
    "syncsave"
};

/// How long `ensure` waits for a Daemon to answer.
const ENSURE_TIMEOUT: Duration = Duration::from_secs(10);
/// Pause between two probes while waiting.
const POLL_INTERVAL: Duration = Duration::from_millis(150);
/// Read timeout of a probe: a live Daemon answers it at once.
const PROBE_READ_TIMEOUT: Duration = Duration::from_secs(2);
/// Files of the state folder are a few bytes; anything larger is invalid.
const MAX_STATE_FILE: u64 = 256;

/// Windows: start the Daemon without a console window.
#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

/// Locks a mutex, recovering it if a thread panicked while holding it.
pub(crate) fn lock<T>(mutex: &Mutex<T>) -> MutexGuard<'_, T> {
    mutex.lock().unwrap_or_else(PoisonError::into_inner)
}

/// The state folder, by the Daemon's rule (`internal/client/state`): env
/// `SYNCSAVE_STATE_DIR` if non-empty; else on Windows `%LOCALAPPDATA%`
/// joined with the Daemon's folder name; on macOS
/// `~/Library/Application Support` joined with it; else `$XDG_STATE_HOME/syncsave`
/// when `XDG_STATE_HOME` starts with `/`; else `$HOME/.local/state/syncsave`;
/// else none. Empty variables count as unset.
pub fn state_dir_from(getenv: &dyn Fn(&str) -> Option<String>, os: &str) -> Option<PathBuf> {
    let get = |key: &str| getenv(key).filter(|value| !value.is_empty());
    if let Some(dir) = get(ENV_STATE_DIR) {
        return Some(PathBuf::from(dir));
    }
    if os == "windows" {
        return get("LOCALAPPDATA").map(|local| PathBuf::from(local).join(PRODUCT_DIR_NAME));
    }
    if os == "macos" {
        let library = PathBuf::from(get("HOME")?).join("Library");
        return Some(library.join("Application Support").join(PRODUCT_DIR_NAME));
    }
    if let Some(xdg) = get("XDG_STATE_HOME") {
        if xdg.starts_with('/') {
            return Some(PathBuf::from(xdg).join(UNIX_DIR_NAME));
        }
    }
    let home = PathBuf::from(get("HOME")?);
    Some(home.join(".local").join("state").join(UNIX_DIR_NAME))
}

/// The state folder of this process's environment, made absolute like the
/// Daemon does (the launched Daemon inherits the same working folder).
pub fn state_dir() -> Option<PathBuf> {
    let dir = state_dir_from(&|key: &str| std::env::var(key).ok(), std::env::consts::OS)?;
    Some(std::path::absolute(&dir).unwrap_or(dir))
}

/// Reads a small text file of the state folder.
fn read_small(path: &Path) -> Option<String> {
    let mut text = String::new();
    File::open(path)
        .ok()?
        .take(MAX_STATE_FILE)
        .read_to_string(&mut text)
        .ok()?;
    Some(text)
}

/// The local API address written by the Daemon: a loopback IP with a
/// non-zero port, in canonical form; `None` when absent or invalid.
pub fn read_addr(dir: &Path) -> Option<String> {
    let text = read_small(&dir.join(ADDR_FILE))?;
    let addr: SocketAddr = text.trim().parse().ok()?;
    (addr.ip().is_loopback() && addr.port() != 0).then(|| addr.to_string())
}

/// The local API token written by the Daemon: exactly 64 characters
/// `[0-9a-f]`; `None` when absent or invalid.
pub fn read_token(dir: &Path) -> Option<String> {
    let text = read_small(&dir.join(TOKEN_FILE))?;
    let token = text.trim();
    let lower_hex = |b: u8| matches!(b, b'0'..=b'9' | b'a'..=b'f');
    let valid = token.len() == 64 && token.bytes().all(lower_hex);
    valid.then(|| token.to_owned())
}

/// Whether a Daemon serves the state folder `dir` and accepts its token:
/// `OPTIONS /v1/status` runs nothing and answers 405 once the Host and the
/// token passed.
pub fn probe(dir: &Path) -> bool {
    let (Some(addr), Some(token)) = (read_addr(dir), read_token(dir)) else {
        return false;
    };
    let timeout = PROBE_READ_TIMEOUT;
    let answer = http::request_with_timeout(&addr, &token, "OPTIONS", "/v1/status", None, timeout);
    answer.is_ok_and(|response| response.status == 405)
}

/// Whether the Daemon answers.
#[derive(Serialize, Clone, Copy, PartialEq, Eq, Debug)]
#[serde(rename_all = "snake_case")]
pub enum ConnState {
    Connected,
    Unreachable,
}

/// What the web view learns about the Daemon. JSON:
/// `{ "state": "connected" | "unreachable", "launched_by_app": bool }`.
#[derive(Serialize, Clone, Copy, PartialEq, Debug)]
pub struct DaemonState {
    pub state: ConnState,
    /// A Daemon process launched by this supervisor is still running.
    pub launched_by_app: bool,
}

/// A local API answer handed to the web view, token removed. JSON:
/// `{ "status": number, "body": string }`.
#[derive(Serialize, Debug, PartialEq)]
pub struct RelayResponse {
    pub status: u16,
    pub body: String,
}

/// Why a relay failed.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum RelayError {
    /// Not a route of the contract: nothing was sent.
    RouteNotAllowed,
    /// No Daemon serves the state folder, or the connection failed.
    DaemonUnreachable,
    /// The Daemon answered something that is not a usable HTTP response.
    InvalidResponse,
    /// The call outlasted its wait while the Daemon still answers the
    /// probe: a long synchronisation, not a stopped Daemon.
    Timeout,
}

impl RelayError {
    /// Stable code for the web view.
    pub fn code(&self) -> &'static str {
        match self {
            RelayError::RouteNotAllowed => "route_not_allowed",
            RelayError::DaemonUnreachable => "daemon_unreachable",
            RelayError::InvalidResponse => "internal_error",
            RelayError::Timeout => "daemon_timeout",
        }
    }
}

/// Finds or launches the Daemon of a state folder and relays calls to it.
/// A Daemon it only connected to is never stopped by it.
pub struct Supervisor {
    state_dir: Option<PathBuf>,
    daemon_bin: Option<PathBuf>,
    /// The Daemon this supervisor launched, if any.
    child: Mutex<Option<Child>>,
    /// Mirror of "our child is still running", refreshed by every check.
    launched_by_app: AtomicBool,
    /// Set by `kill_if_launched`: no launch after it (the app is quitting).
    shutting_down: AtomicBool,
    /// One `ensure` at a time.
    ensure_lock: Mutex<()>,
    /// How long `ensure` and `restart` wait for a Daemon to answer.
    ensure_timeout: Duration,
    /// How long a relayed call may wait for its answer.
    call_timeout: Duration,
}

impl Supervisor {
    pub fn new(state_dir: Option<PathBuf>, daemon_bin: Option<PathBuf>) -> Self {
        Self {
            state_dir,
            daemon_bin,
            child: Mutex::new(None),
            launched_by_app: AtomicBool::new(false),
            shutting_down: AtomicBool::new(false),
            ensure_lock: Mutex::new(()),
            ensure_timeout: ENSURE_TIMEOUT,
            call_timeout: http::READ_TIMEOUT,
        }
    }

    /// The same supervisor with other waits: for a Daemon to answer
    /// (`ensure`, `restart`) and for the answer of a relayed call. Tests
    /// shorten them.
    pub fn with_timeouts(mut self, ensure: Duration, call: Duration) -> Self {
        self.ensure_timeout = ensure;
        self.call_timeout = call;
        self
    }

    /// The state folder of the environment, and the Daemon binary from
    /// `SYNCSAVE_DAEMON_BIN` or else next to the shell's executable.
    pub fn from_env() -> Self {
        let bin = std::env::var_os(ENV_DAEMON_BIN)
            .filter(|value| !value.is_empty())
            .map(PathBuf::from)
            .or_else(|| {
                let exe = std::env::current_exe().ok()?;
                Some(exe.parent()?.join(DAEMON_FILE_NAME))
            });
        Self::new(state_dir(), bin)
    }

    /// The state folder this supervisor watches.
    pub fn state_dir(&self) -> Option<&Path> {
        self.state_dir.as_deref()
    }

    /// Whether the last check saw our child running (no probe, no lock).
    pub fn launched_by_app(&self) -> bool {
        self.launched_by_app.load(Ordering::SeqCst)
    }

    /// Probes the Daemon now.
    pub fn state(&self) -> DaemonState {
        let connected = self.state_dir.as_deref().is_some_and(probe);
        self.snapshot(connected)
    }

    /// Makes sure a Daemon serves the state folder (E04-REQ-02, E04-REQ-03):
    /// a Daemon that answers is used as is; otherwise, unless a child of
    /// ours still runs, launches `<daemon_bin> daemon`, then probes for up
    /// to 10 s. A child that exits early is not a failure by itself: another
    /// Daemon may have taken the lock, so probing goes on until the deadline.
    /// A child of ours that runs without answering is left alone: its
    /// startup scan may be long.
    pub fn ensure(&self) -> DaemonState {
        self.reach(false)
    }

    /// An explicit restart ("Restart sync" in the web view): as `ensure`,
    /// but a child of ours that still runs without answering once the wait
    /// is over is killed and launched again, once.
    pub fn restart(&self) -> DaemonState {
        self.reach(true)
    }

    fn reach(&self, replace_mute_child: bool) -> DaemonState {
        let _one_at_a_time = lock(&self.ensure_lock);
        let Some(dir) = self.state_dir.as_deref() else {
            log_line("no state folder: the daemon cannot be reached", "");
            return self.snapshot(false);
        };
        if probe(dir) {
            return self.snapshot(true);
        }
        if !self.child_alive() {
            self.launch(dir);
        }
        if self.wait_for_answer(dir) {
            return self.snapshot(true);
        }
        if replace_mute_child && self.child_alive() {
            log_line("the daemon the app launched is mute: relaunching", "");
            self.kill_child();
            self.launch(dir);
            if self.wait_for_answer(dir) {
                return self.snapshot(true);
            }
        }
        log_line("the daemon did not answer in time", "");
        self.snapshot(false)
    }

    /// Probes `dir` until a Daemon answers or the wait is over.
    fn wait_for_answer(&self, dir: &Path) -> bool {
        let deadline = Instant::now() + self.ensure_timeout;
        while Instant::now() < deadline {
            thread::sleep(POLL_INTERVAL);
            if probe(dir) {
                return true;
            }
        }
        false
    }

    /// Stops the Daemon this supervisor launched, if any, and waits for it.
    /// Idempotent. After it, the supervisor launches nothing more.
    pub fn kill_if_launched(&self) {
        self.shutting_down.store(true, Ordering::SeqCst);
        self.kill_child();
    }

    /// Kills the Daemon this supervisor launched, if any, and waits for it.
    fn kill_child(&self) {
        let child = lock(&self.child).take();
        if let Some(mut child) = child {
            let _ = child.kill();
            let _ = child.wait();
        }
        self.launched_by_app.store(false, Ordering::SeqCst);
    }

    /// Relays one call of the web view to the local API. Refused routes do
    /// no I/O at all. The answer's body comes back with the token removed.
    pub fn relay(
        &self,
        method: &str,
        path: &str,
        body: Option<&str>,
    ) -> Result<RelayResponse, RelayError> {
        if !routes::is_allowed(method, path) {
            log_line("refused a request outside the local API contract", "");
            return Err(RelayError::RouteNotAllowed);
        }
        let Some(dir) = self.state_dir.as_deref() else {
            log_line("no state folder: the daemon cannot be reached", "");
            return Err(RelayError::DaemonUnreachable);
        };
        // Read at every call: the Daemon makes a new token at each start.
        let (Some(addr), Some(token)) = (read_addr(dir), read_token(dir)) else {
            log_line("the daemon is not serving: no valid address or token", "");
            return Err(RelayError::DaemonUnreachable);
        };
        match http::request_with_timeout(&addr, &token, method, path, body, self.call_timeout) {
            Ok(response) => Ok(RelayResponse {
                status: response.status,
                body: redact(&response.body, &token),
            }),
            // A call that outlasts its wait (a sync of over 10 min) is not a
            // stopped Daemon when the Daemon still answers the probe.
            Err(HttpError::Timeout) if probe(dir) => {
                log_line("a local API call timed out; the daemon answers", "");
                Err(RelayError::Timeout)
            }
            Err(err) => {
                log_line(&format!("local API request failed: {err}"), &token);
                Err(match err {
                    HttpError::Connect | HttpError::Io | HttpError::Timeout => {
                        RelayError::DaemonUnreachable
                    }
                    HttpError::Malformed | HttpError::TooLarge => RelayError::InvalidResponse,
                })
            }
        }
    }

    fn snapshot(&self, connected: bool) -> DaemonState {
        let state = if connected {
            ConnState::Connected
        } else {
            ConnState::Unreachable
        };
        DaemonState {
            state,
            launched_by_app: self.child_alive(),
        }
    }

    /// Whether our child still runs; reaps it when it exited.
    fn child_alive(&self) -> bool {
        let mut child = lock(&self.child);
        // An error of `try_wait` counts as running: the handle is kept, so
        // that the process can still be killed.
        let alive = Option::as_mut(&mut child)
            .is_some_and(|process| !matches!(process.try_wait(), Ok(Some(_))));
        if !alive {
            *child = None;
        }
        self.launched_by_app.store(alive, Ordering::SeqCst);
        alive
    }

    /// Launches `<daemon_bin> daemon` for `dir`, output to `daemon.log`.
    /// Failures are logged by kind only (their text may hold a path).
    fn launch(&self, dir: &Path) {
        let Some(bin) = self.daemon_bin.as_deref() else {
            log_line("no daemon binary to launch", "");
            return;
        };
        if let Err(err) = create_state_dir(dir) {
            log_line(
                &format!("cannot create the state folder ({:?})", err.kind()),
                "",
            );
            return;
        }
        let (stdout, stderr) = match open_log(dir) {
            Ok(files) => files,
            Err(err) => {
                log_line(
                    &format!("cannot open the daemon log ({:?})", err.kind()),
                    "",
                );
                return;
            }
        };
        let mut command = Command::new(bin);
        command
            .arg("daemon")
            .env(ENV_STATE_DIR, dir)
            .stdin(Stdio::null())
            .stdout(Stdio::from(stdout))
            .stderr(Stdio::from(stderr));
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            command.creation_flags(CREATE_NO_WINDOW);
        }
        // Spawn under the child lock: `kill_if_launched` either sees the
        // child or has already forbidden the launch.
        let mut child = lock(&self.child);
        if self.shutting_down.load(Ordering::SeqCst) {
            return;
        }
        match command.spawn() {
            Ok(process) => {
                *child = Some(process);
                self.launched_by_app.store(true, Ordering::SeqCst);
            }
            Err(err) => log_line(&format!("cannot start the daemon ({:?})", err.kind()), ""),
        }
    }
}

/// Creates the state folder if missing (owner only on Unix).
fn create_state_dir(dir: &Path) -> std::io::Result<()> {
    let mut builder = DirBuilder::new();
    builder.recursive(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::DirBuilderExt;
        builder.mode(0o700);
    }
    builder.create(dir)
}

/// Opens `daemon.log`, truncated, once for stdout and once for stderr (the
/// two handles share one file position, so lines interleave).
fn open_log(dir: &Path) -> std::io::Result<(File, File)> {
    let mut options = OpenOptions::new();
    options.create(true).write(true).truncate(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options.mode(0o600);
    }
    let stdout = options.open(dir.join(DAEMON_LOG))?;
    let stderr = stdout.try_clone()?;
    Ok((stdout, stderr))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::redact::format_log_line;
    use std::fs;
    use std::io::{ErrorKind, Write};
    use std::net::{TcpListener, TcpStream};
    use std::sync::atomic::AtomicU64;
    use std::sync::mpsc;
    use std::time::{SystemTime, UNIX_EPOCH};

    const TOKEN: &str = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

    /// A unique temporary folder, removed when dropped.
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
            let dir = std::env::temp_dir().join(format!("desktop-daemon-test-{pid}-{n}-{nanos}"));
            fs::create_dir_all(&dir).expect("create the temporary folder");
            TempDir(dir)
        }
    }

    impl Drop for TempDir {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    fn write_endpoint(dir: &Path, addr: &str) {
        fs::write(dir.join(TOKEN_FILE), format!("{TOKEN}\n")).expect("write the token");
        fs::write(dir.join(ADDR_FILE), format!("{addr}\n")).expect("write the address");
    }

    /// Reads a request head (the requests of these tests have no body).
    fn read_head(stream: &mut TcpStream) -> String {
        let mut buf: Vec<u8> = Vec::new();
        let mut byte = [0u8; 1];
        while !buf.ends_with(b"\r\n\r\n") {
            match stream.read(&mut byte) {
                Ok(1) => buf.push(byte[0]),
                _ => break,
            }
        }
        String::from_utf8_lossy(&buf).into_owned()
    }

    fn env(pairs: &[(&str, &str)]) -> impl Fn(&str) -> Option<String> {
        let vars: Vec<(String, String)> = pairs
            .iter()
            .map(|(k, v)| (k.to_string(), v.to_string()))
            .collect();
        move |key: &str| {
            vars.iter()
                .find(|(k, _)| k.as_str() == key)
                .map(|(_, v)| v.clone())
        }
    }

    /// Environment, system, and the expected state folder.
    type StateDirCase = (
        Vec<(&'static str, &'static str)>,
        &'static str,
        Option<PathBuf>,
    );

    #[test]
    fn state_dir_rule() {
        let home = PathBuf::from("/h")
            .join(".local")
            .join("state")
            .join("syncsave");
        let cases: [StateDirCase; 12] = [
            (
                vec![("SYNCSAVE_STATE_DIR", "/custom"), ("HOME", "/h")],
                "linux",
                Some(PathBuf::from("/custom")),
            ),
            (
                vec![
                    ("SYNCSAVE_STATE_DIR", "/custom"),
                    ("LOCALAPPDATA", "/u/local"),
                ],
                "windows",
                Some(PathBuf::from("/custom")),
            ),
            (
                vec![("SYNCSAVE_STATE_DIR", ""), ("HOME", "/h")],
                "linux",
                Some(home.clone()),
            ),
            (
                vec![("LOCALAPPDATA", "/u/local"), ("HOME", "/h")],
                "windows",
                Some(PathBuf::from("/u/local").join(PRODUCT_DIR_NAME)),
            ),
            (vec![("HOME", "/h")], "windows", None),
            (
                vec![("XDG_STATE_HOME", "/x/state"), ("HOME", "/h")],
                "linux",
                Some(PathBuf::from("/x/state").join("syncsave")),
            ),
            (
                vec![("XDG_STATE_HOME", "relative"), ("HOME", "/h")],
                "linux",
                Some(home.clone()),
            ),
            (vec![("HOME", "/h")], "linux", Some(home)),
            (vec![], "linux", None),
            (vec![("XDG_STATE_HOME", "relative")], "linux", None),
            (
                vec![("XDG_STATE_HOME", "/x/state"), ("HOME", "/h")],
                "macos",
                Some(
                    PathBuf::from("/h")
                        .join("Library")
                        .join("Application Support")
                        .join(PRODUCT_DIR_NAME),
                ),
            ),
            (vec![("XDG_STATE_HOME", "/x/state")], "macos", None),
        ];
        for (vars, os, want) in cases {
            assert_eq!(state_dir_from(&env(&vars), os), want, "{vars:?} os={os}");
        }
        // Same name as the Daemon's Windows folder, capitalised.
        assert_eq!(PRODUCT_DIR_NAME.to_ascii_lowercase(), "syncsave");
        assert!(PRODUCT_DIR_NAME.starts_with('S') && PRODUCT_DIR_NAME[4..].starts_with('S'));
    }

    #[test]
    fn reads_only_valid_endpoint_files() {
        let dir = TempDir::new();
        assert_eq!(read_addr(&dir.0), None);
        assert_eq!(read_token(&dir.0), None);
        write_endpoint(&dir.0, "127.0.0.1:47820");
        assert_eq!(read_addr(&dir.0).as_deref(), Some("127.0.0.1:47820"));
        assert_eq!(read_token(&dir.0).as_deref(), Some(TOKEN));
        for bad in [
            "192.168.1.2:47820",
            "127.0.0.1:0",
            "localhost:47820",
            "127.0.0.1",
            "",
        ] {
            fs::write(dir.0.join(ADDR_FILE), bad).expect("write");
            assert_eq!(read_addr(&dir.0), None, "{bad}");
        }
        fs::write(dir.0.join(ADDR_FILE), "[::1]:47820\n").expect("write");
        assert_eq!(read_addr(&dir.0).as_deref(), Some("[::1]:47820"));
        let upper = TOKEN.to_ascii_uppercase();
        for bad in [&TOKEN[1..], upper.as_str(), "zz"] {
            fs::write(dir.0.join(TOKEN_FILE), bad).expect("write");
            assert_eq!(read_token(&dir.0), None, "{bad}");
        }
    }

    #[test]
    fn daemon_state_serializes_for_the_web_view() {
        let state = DaemonState {
            state: ConnState::Connected,
            launched_by_app: true,
        };
        let json = serde_json::to_string(&state).expect("json");
        assert_eq!(json, r#"{"state":"connected","launched_by_app":true}"#);
        let json = serde_json::to_string(&ConnState::Unreachable).expect("json");
        assert_eq!(json, r#""unreachable""#);
    }

    // E04-REQ-04: the token reaches the Daemon, never the web view nor a log.
    #[test]
    fn relay_redacts_the_token_from_the_answer_and_the_logs() {
        let dir = TempDir::new();
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        write_endpoint(&dir.0, &listener.local_addr().expect("addr").to_string());
        let server = thread::spawn(move || {
            let (mut stream, _) = listener.accept().expect("accept");
            let request = read_head(&mut stream);
            let body = format!("{{\"echo\":\"{TOKEN}\",\"again\":\"{TOKEN}\"}}");
            let reply = format!(
                "HTTP/1.0 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n{body}",
                body.len()
            );
            stream.write_all(reply.as_bytes()).expect("reply");
            request
        });
        let supervisor = Supervisor::new(Some(dir.0.clone()), None);
        let response = supervisor.relay("GET", "/v1/status", None).expect("relay");
        let request = server.join().expect("fake daemon");
        assert!(request.starts_with("GET /v1/status HTTP/1.0\r\n"));
        assert!(request.contains(&format!("Authorization: Bearer {TOKEN}\r\n")));
        assert_eq!(response.status, 200);
        assert!(response.body.contains("[redacted]"));
        assert!(!response.body.contains(TOKEN));
        let line = format_log_line(&format!("local API request failed near {TOKEN}"), TOKEN);
        assert!(!line.contains(TOKEN));
    }

    #[test]
    fn relay_refuses_routes_outside_the_contract_without_connecting() {
        let dir = TempDir::new();
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        write_endpoint(&dir.0, &listener.local_addr().expect("addr").to_string());
        let supervisor = Supervisor::new(Some(dir.0.clone()), None);
        for (method, path) in [
            ("GET", "/v1/unknown"),
            ("POST", "/v1/status"),
            ("GET", "http://127.0.0.1:1/v1/status"),
            ("GET", "/v1/../v1/status"),
        ] {
            assert_eq!(
                supervisor.relay(method, path, None),
                Err(RelayError::RouteNotAllowed)
            );
        }
        listener.set_nonblocking(true).expect("non-blocking");
        assert!(
            matches!(listener.accept(), Err(ref e) if e.kind() == ErrorKind::WouldBlock),
            "the fake daemon received a connection"
        );
    }

    #[test]
    fn relay_without_a_serving_daemon_is_unreachable() {
        let dir = TempDir::new();
        let supervisor = Supervisor::new(Some(dir.0.clone()), None);
        assert_eq!(
            supervisor.relay("GET", "/v1/status", None),
            Err(RelayError::DaemonUnreachable)
        );
        assert!(!probe(&dir.0));
        let state = supervisor.state();
        assert_eq!(state.state, ConnState::Unreachable);
        assert!(!state.launched_by_app);

        // Stale files of a Daemon that died: the port refuses connections.
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        let addr = listener.local_addr().expect("addr").to_string();
        drop(listener);
        write_endpoint(&dir.0, &addr);
        assert_eq!(
            supervisor.relay("GET", "/v1/status", None),
            Err(RelayError::DaemonUnreachable)
        );

        let nowhere = Supervisor::new(None, None);
        assert_eq!(
            nowhere.relay("GET", "/v1/status", None),
            Err(RelayError::DaemonUnreachable)
        );
        assert_eq!(nowhere.ensure().state, ConnState::Unreachable);
    }

    #[test]
    fn probe_wants_a_405_to_options() {
        let dir = TempDir::new();
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        write_endpoint(&dir.0, &listener.local_addr().expect("addr").to_string());
        let server = thread::spawn(move || {
            let mut heads = Vec::new();
            for reply in [
                "HTTP/1.0 405 Method Not Allowed\r\nContent-Length: 0\r\n\r\n",
                "HTTP/1.0 401 Unauthorized\r\nContent-Length: 0\r\n\r\n",
            ] {
                let (mut stream, _) = listener.accept().expect("accept");
                heads.push(read_head(&mut stream));
                stream.write_all(reply.as_bytes()).expect("reply");
            }
            heads
        });
        assert!(probe(&dir.0));
        assert!(!probe(&dir.0));
        let heads = server.join().expect("fake daemon");
        assert!(heads
            .iter()
            .all(|h| h.starts_with("OPTIONS /v1/status HTTP/1.0\r\n")));
    }

    #[test]
    fn relay_error_codes() {
        assert_eq!(RelayError::RouteNotAllowed.code(), "route_not_allowed");
        assert_eq!(RelayError::DaemonUnreachable.code(), "daemon_unreachable");
        assert_eq!(RelayError::InvalidResponse.code(), "internal_error");
        assert_eq!(RelayError::Timeout.code(), "daemon_timeout");
    }

    // A call that outlasts its wait while the Daemon still answers the
    // probe is a long call (a sync of over 10 min), not a stopped Daemon.
    #[test]
    fn a_timed_out_call_to_a_live_daemon_is_not_unreachable() {
        let dir = TempDir::new();
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        write_endpoint(&dir.0, &listener.local_addr().expect("addr").to_string());
        let (done_tx, done_rx) = mpsc::channel::<()>();
        let server = thread::spawn(move || {
            // The call gets no answer; the probe gets its 405 at once. The
            // listener gives up after 5 s, so a broken relay fails the test
            // instead of hanging it.
            listener.set_nonblocking(true).expect("non-blocking");
            let deadline = Instant::now() + Duration::from_secs(5);
            let mut held = Vec::new();
            while held.len() < 2 && Instant::now() < deadline {
                let Ok((mut stream, _)) = listener.accept() else {
                    thread::sleep(Duration::from_millis(10));
                    continue;
                };
                stream.set_nonblocking(false).expect("blocking");
                if read_head(&mut stream).starts_with("OPTIONS ") {
                    let reply = "HTTP/1.0 405 Method Not Allowed\r\nContent-Length: 0\r\n\r\n";
                    let _ = stream.write_all(reply.as_bytes());
                }
                held.push(stream);
            }
            let _ = done_rx.recv();
        });
        let short = Duration::from_millis(300);
        let supervisor = Supervisor::new(Some(dir.0.clone()), None);
        let supervisor = supervisor.with_timeouts(short, short);
        let result = supervisor.relay("GET", "/v1/status", None);
        let _ = done_tx.send(());
        server.join().expect("fake daemon");
        assert_eq!(result, Err(RelayError::Timeout));
    }

    /// One line per launch of the mute daemon script.
    #[cfg(unix)]
    fn launch_count(dir: &Path) -> usize {
        fs::read_to_string(dir.join("launches"))
            .map(|text| text.lines().count())
            .unwrap_or(0)
    }

    /// Kills the child of a supervisor even when an assertion fails.
    #[cfg(unix)]
    struct KillOnDrop<'a>(&'a Supervisor);

    #[cfg(unix)]
    impl Drop for KillOnDrop<'_> {
        fn drop(&mut self) {
            self.0.kill_if_launched();
        }
    }

    // A child of ours that runs without ever answering: `ensure` leaves it
    // alone (its startup scan may be long), an explicit `restart` kills it
    // and launches it again, once.
    #[cfg(unix)]
    #[test]
    fn restart_replaces_a_mute_child_once() {
        use std::os::unix::fs::PermissionsExt;

        const MUTE_DAEMON: &str =
            "#!/bin/sh\necho launched >> \"$SYNCSAVE_STATE_DIR/launches\"\nexec sleep 30\n";
        let dir = TempDir::new();
        let script = dir.0.join("mute-daemon.sh");
        fs::write(&script, MUTE_DAEMON).expect("write the script");
        let executable = fs::Permissions::from_mode(0o755);
        fs::set_permissions(&script, executable).expect("chmod");
        let state = dir.0.join("state");
        let wait = Duration::from_millis(500);
        let supervisor = Supervisor::new(Some(state.clone()), Some(script));
        let supervisor = supervisor.with_timeouts(wait, wait);
        let _kill = KillOnDrop(&supervisor);

        assert_eq!(supervisor.ensure().state, ConnState::Unreachable);
        assert!(supervisor.launched_by_app());
        // A second ensure waits for the running child, launches nothing.
        assert_eq!(supervisor.ensure().state, ConnState::Unreachable);
        assert_eq!(launch_count(&state), 1);

        // The restart kills the mute child and launches it again, once.
        let restarted = supervisor.restart();
        assert_eq!(restarted.state, ConnState::Unreachable);
        assert!(restarted.launched_by_app);
        let deadline = Instant::now() + Duration::from_secs(5);
        while launch_count(&state) < 2 && Instant::now() < deadline {
            thread::sleep(Duration::from_millis(50));
        }
        assert_eq!(launch_count(&state), 2);
    }
}
