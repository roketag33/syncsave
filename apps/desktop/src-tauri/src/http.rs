//! A minimal HTTP/1.0 client for the Daemon's local API, on std only.
//!
//! HTTP/1.0 keeps Go's server from answering with `Transfer-Encoding:
//! chunked`: it sends a `Content-Length` or closes the connection after the
//! body. Errors name their kind only: never the token, the request nor a
//! path.

use std::fmt;
use std::io::{ErrorKind, Read, Write};
use std::net::{SocketAddr, TcpStream};
use std::time::Duration;

/// Time allowed to open the connection.
pub const CONNECT_TIMEOUT: Duration = Duration::from_secs(2);
/// Time allowed between two reads: a sync can take minutes.
pub const READ_TIMEOUT: Duration = Duration::from_secs(10 * 60);
/// Time allowed for each write of the request.
pub const WRITE_TIMEOUT: Duration = Duration::from_secs(10);
/// Largest response accepted, head included.
pub const MAX_RESPONSE: usize = 16 << 20;

const HEAD_END: &[u8] = b"\r\n\r\n";

/// A response of the local API.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Response {
    pub status: u16,
    pub body: String,
}

/// Why a request failed. The message names the kind only.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum HttpError {
    /// The address is invalid, or nothing accepts connections there.
    Connect,
    /// The connection failed after it opened.
    Io,
    /// No answer came within the read timeout: the server may be busy
    /// (a long synchronisation) rather than gone.
    Timeout,
    /// The request could not be written safely, or the response is not
    /// HTTP/1.x (chunked bodies included).
    Malformed,
    /// The response is larger than [`MAX_RESPONSE`].
    TooLarge,
}

impl fmt::Display for HttpError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(match self {
            HttpError::Connect => "cannot connect to the local API",
            HttpError::Io => "the connection to the local API failed",
            HttpError::Timeout => "the local API did not answer in time",
            HttpError::Malformed => "malformed HTTP message",
            HttpError::TooLarge => "the local API response is too large",
        })
    }
}

impl std::error::Error for HttpError {}

/// Sends one request to the local API at `addr` (a loopback `ip:port`
/// already validated by the caller) and reads the whole response.
pub fn request(
    addr: &str,
    token: &str,
    method: &str,
    path: &str,
    body: Option<&str>,
) -> Result<Response, HttpError> {
    request_with_timeout(addr, token, method, path, body, READ_TIMEOUT)
}

/// Same as [`request`] with another read timeout (the probe uses a short
/// one, so that a stuck Daemon does not hold it for minutes).
pub fn request_with_timeout(
    addr: &str,
    token: &str,
    method: &str,
    path: &str,
    body: Option<&str>,
    read_timeout: Duration,
) -> Result<Response, HttpError> {
    // What goes into the request line and the headers must not be able to
    // add a line: printable ASCII without space only.
    let safe = |s: &str| !s.is_empty() && s.bytes().all(|b| b.is_ascii_graphic());
    if !safe(method) || !safe(path) || !safe(token) {
        return Err(HttpError::Malformed);
    }
    let sock: SocketAddr = addr.parse().map_err(|_| HttpError::Connect)?;
    let mut stream =
        TcpStream::connect_timeout(&sock, CONNECT_TIMEOUT).map_err(|_| HttpError::Connect)?;
    stream
        .set_read_timeout(Some(read_timeout))
        .map_err(|_| HttpError::Io)?;
    stream
        .set_write_timeout(Some(WRITE_TIMEOUT))
        .map_err(|_| HttpError::Io)?;

    let mut head = format!(
        "{method} {path} HTTP/1.0\r\nHost: {sock}\r\nAuthorization: Bearer {token}\r\nAccept: application/json\r\nConnection: close\r\n"
    );
    match body {
        Some(text) => head.push_str(&format!(
            "Content-Type: application/json\r\nContent-Length: {}\r\n",
            text.len()
        )),
        None if method == "POST" => head.push_str("Content-Length: 0\r\n"),
        None => {}
    }
    head.push_str("\r\n");
    stream
        .write_all(head.as_bytes())
        .map_err(|_| HttpError::Io)?;
    if let Some(text) = body {
        stream
            .write_all(text.as_bytes())
            .map_err(|_| HttpError::Io)?;
    }
    stream.flush().map_err(|_| HttpError::Io)?;
    read_response(&mut stream, MAX_RESPONSE)
}

/// Status line and headers of a response.
struct Head {
    status: u16,
    content_length: Option<usize>,
    body_start: usize,
}

/// Reads a response of at most `max` bytes: until the `Content-Length` is
/// reached when the server gives one, else until EOF.
fn read_response<R: Read>(reader: &mut R, max: usize) -> Result<Response, HttpError> {
    let mut buf: Vec<u8> = Vec::new();
    let mut chunk = [0u8; 8192];
    let mut head: Option<Head> = None;
    let mut scanned: usize = 0;
    loop {
        if let Some(head) = &head {
            let received = buf.len() - head.body_start;
            if head.content_length.is_some_and(|len| received >= len) {
                break;
            }
        }
        let n = match reader.read(&mut chunk) {
            Ok(n) => n,
            Err(e) if e.kind() == ErrorKind::Interrupted => continue,
            Err(e) => return Err(read_error(e.kind())),
        };
        if n == 0 {
            break;
        }
        if buf.len() + n > max {
            return Err(HttpError::TooLarge);
        }
        buf.extend_from_slice(&chunk[..n]);
        if head.is_none() {
            // Search only the new bytes (and the 3 before them).
            let from = scanned.saturating_sub(HEAD_END.len() - 1);
            let mut windows = buf[from..].windows(HEAD_END.len());
            if let Some(pos) = windows.position(|w| w == HEAD_END) {
                let end = from + pos;
                head = Some(parse_head(&buf[..end], end + HEAD_END.len(), max)?);
            }
            scanned = buf.len();
        }
    }
    let head = head.ok_or(HttpError::Malformed)?;
    let mut body = &buf[head.body_start..];
    if let Some(len) = head.content_length {
        if body.len() < len {
            return Err(HttpError::Malformed);
        }
        body = &body[..len];
    }
    Ok(Response {
        status: head.status,
        body: String::from_utf8_lossy(body).into_owned(),
    })
}

/// A read that waited past the read timeout is a timeout (`WouldBlock` on
/// Unix, `TimedOut` on Windows); any other failure is an I/O error.
fn read_error(kind: ErrorKind) -> HttpError {
    match kind {
        ErrorKind::WouldBlock | ErrorKind::TimedOut => HttpError::Timeout,
        _ => HttpError::Io,
    }
}

/// Parses `HTTP/1.x NNN reason` and the headers (names without regard to
/// case). Refuses a chunked body and conflicting lengths.
fn parse_head(raw: &[u8], body_start: usize, max: usize) -> Result<Head, HttpError> {
    let text = String::from_utf8_lossy(raw);
    let mut lines = text.split("\r\n");
    let status_line = lines.next().unwrap_or("");
    let mut parts = status_line.splitn(3, ' ');
    let version = parts.next().unwrap_or("");
    let code = parts.next().unwrap_or("");
    if !version.starts_with("HTTP/1.")
        || code.len() != 3
        || !code.bytes().all(|b| b.is_ascii_digit())
    {
        return Err(HttpError::Malformed);
    }
    let status: u16 = code.parse().map_err(|_| HttpError::Malformed)?;
    let mut content_length: Option<usize> = None;
    for line in lines {
        let (name, value) = line.split_once(':').ok_or(HttpError::Malformed)?;
        let value = value.trim();
        if name.eq_ignore_ascii_case("content-length") {
            let len: usize = value.parse().map_err(|_| HttpError::Malformed)?;
            if content_length.is_some_and(|previous| previous != len) {
                return Err(HttpError::Malformed);
            }
            if len > max {
                return Err(HttpError::TooLarge);
            }
            content_length = Some(len);
        } else if name.eq_ignore_ascii_case("transfer-encoding")
            && value.to_ascii_lowercase().contains("chunked")
        {
            return Err(HttpError::Malformed);
        }
    }
    Ok(Head {
        status,
        content_length,
        body_start,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Cursor;
    use std::net::TcpListener;
    use std::sync::mpsc;
    use std::thread;

    const TOKEN: &str = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

    /// Reads one request (head, then a `Content-Length` body) on the server
    /// side.
    fn read_request(stream: &mut TcpStream) -> String {
        let mut buf: Vec<u8> = Vec::new();
        let mut chunk = [0u8; 1024];
        loop {
            if let Some(end) = buf.windows(4).position(|w| w == HEAD_END) {
                let head = String::from_utf8_lossy(&buf[..end]).into_owned();
                let len = head
                    .lines()
                    .find_map(|l| l.strip_prefix("Content-Length: "))
                    .and_then(|v| v.trim().parse::<usize>().ok())
                    .unwrap_or(0);
                if buf.len() >= end + 4 + len {
                    break;
                }
            }
            match stream.read(&mut chunk) {
                Ok(0) | Err(_) => break,
                Ok(n) => buf.extend_from_slice(&chunk[..n]),
            }
        }
        String::from_utf8_lossy(&buf).into_owned()
    }

    /// A fake server for one connection: it reads the request, writes
    /// `reply`, closes, then hands over the request it read.
    fn serve_once(reply: &'static [u8]) -> (String, mpsc::Receiver<String>) {
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        let addr = listener.local_addr().expect("local addr").to_string();
        let (tx, rx) = mpsc::channel();
        thread::spawn(move || {
            if let Ok((mut stream, _)) = listener.accept() {
                let request = read_request(&mut stream);
                let _ = stream.write_all(reply);
                drop(stream);
                let _ = tx.send(request);
            }
        });
        (addr, rx)
    }

    #[test]
    fn parses_the_status_and_the_body() {
        let (addr, _rx) = serve_once(
            b"HTTP/1.0 200 OK\r\nContent-Type: application/json\r\nContent-Length: 11\r\n\r\n{\"ok\":true}",
        );
        let response = request(&addr, TOKEN, "GET", "/v1/status", None).expect("response");
        assert_eq!(response.status, 200);
        assert_eq!(response.body, "{\"ok\":true}");
    }

    #[test]
    fn respects_the_content_length() {
        let (addr, _rx) =
            serve_once(b"HTTP/1.1 200 OK\r\ncontent-length: 5\r\n\r\nhelloEXTRA BYTES");
        let response = request(&addr, TOKEN, "GET", "/v1/status", None).expect("response");
        assert_eq!(response.body, "hello");
    }

    #[test]
    fn reads_until_eof_without_a_content_length() {
        let (addr, _rx) =
            serve_once(b"HTTP/1.0 405 Method Not Allowed\r\nAllow: GET\r\n\r\n{\"code\":\"x\"}");
        let response = request(&addr, TOKEN, "OPTIONS", "/v1/status", None).expect("response");
        assert_eq!(response.status, 405);
        assert_eq!(response.body, "{\"code\":\"x\"}");
    }

    #[test]
    fn sends_http_1_0_with_the_bearer_and_the_host() {
        let (addr, rx) = serve_once(b"HTTP/1.0 200 OK\r\nContent-Length: 2\r\n\r\n{}");
        request(&addr, TOKEN, "POST", "/v1/sync", Some("{}")).expect("response");
        let sent = rx.recv().expect("request");
        assert!(sent.starts_with("POST /v1/sync HTTP/1.0\r\n"), "{sent}");
        assert!(sent.contains(&format!("\r\nHost: {addr}\r\n")));
        assert!(sent.contains(&format!("\r\nAuthorization: Bearer {TOKEN}\r\n")));
        assert!(sent.contains("\r\nContent-Type: application/json\r\n"));
        assert!(sent.contains("\r\nContent-Length: 2\r\n"));
        assert!(sent.ends_with("\r\n\r\n{}"));
    }

    #[test]
    fn a_post_without_body_sends_a_zero_length() {
        let (addr, rx) = serve_once(b"HTTP/1.0 200 OK\r\nContent-Length: 2\r\n\r\n{}");
        request(&addr, TOKEN, "POST", "/v1/finish", None).expect("response");
        let sent = rx.recv().expect("request");
        assert!(sent.contains("\r\nContent-Length: 0\r\n"));
        assert!(!sent.contains("Content-Type"));
    }

    #[test]
    fn a_chunked_response_is_refused() {
        let (addr, _rx) = serve_once(
            b"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\n{}\r\n0\r\n\r\n",
        );
        let result = request(&addr, TOKEN, "GET", "/v1/status", None);
        assert_eq!(result, Err(HttpError::Malformed));
    }

    #[test]
    fn a_short_body_is_refused() {
        let (addr, _rx) = serve_once(b"HTTP/1.0 200 OK\r\nContent-Length: 10\r\n\r\nshort");
        let result = request(&addr, TOKEN, "GET", "/v1/status", None);
        assert_eq!(result, Err(HttpError::Malformed));
    }

    #[test]
    fn a_refused_connection_is_a_connect_error_without_the_token() {
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        let addr = listener.local_addr().expect("local addr").to_string();
        drop(listener);
        let err = request(&addr, TOKEN, "GET", "/v1/status", None).expect_err("refused");
        assert_eq!(err, HttpError::Connect);
        let message = format!("{err} {err:?}");
        assert!(!message.contains(TOKEN));
        assert!(!message.contains("/v1/status"));
    }

    #[test]
    fn a_silent_server_is_a_timeout() {
        let listener = TcpListener::bind("127.0.0.1:0").expect("bind");
        let addr = listener.local_addr().expect("local addr").to_string();
        let (done_tx, done_rx) = mpsc::channel::<()>();
        let server = thread::spawn(move || {
            // Reads the request, then answers nothing until the client gave up.
            if let Ok((mut stream, _)) = listener.accept() {
                read_request(&mut stream);
                let _ = done_rx.recv();
            }
        });
        let timeout = Duration::from_millis(200);
        let result = request_with_timeout(&addr, TOKEN, "GET", "/v1/status", None, timeout);
        let _ = done_tx.send(());
        server.join().expect("fake server");
        assert_eq!(result, Err(HttpError::Timeout));
        assert_eq!(read_error(ErrorKind::TimedOut), HttpError::Timeout);
        assert_eq!(read_error(ErrorKind::ConnectionReset), HttpError::Io);
    }

    #[test]
    fn header_injection_is_refused_before_connecting() {
        let result = request("127.0.0.1:1", TOKEN, "GET", "/v1/status\r\nX: y", None);
        assert_eq!(result, Err(HttpError::Malformed));
        let result = request("127.0.0.1:1", "", "GET", "/v1/status", None);
        assert_eq!(result, Err(HttpError::Malformed));
    }

    #[test]
    fn a_response_over_the_limit_is_refused() {
        let mut long = Cursor::new(b"HTTP/1.0 200 OK\r\n\r\n0123456789abcdef".to_vec());
        assert!(matches!(
            read_response(&mut long, 16),
            Err(HttpError::TooLarge)
        ));
        let mut announced = Cursor::new(b"HTTP/1.0 200 OK\r\nContent-Length: 100\r\n\r\n".to_vec());
        assert!(matches!(
            read_response(&mut announced, 64),
            Err(HttpError::TooLarge)
        ));
    }

    #[test]
    fn a_response_that_is_not_http_is_refused() {
        let mut garbage = Cursor::new(b"SSH-2.0-OpenSSH\r\n\r\n".to_vec());
        assert!(matches!(
            read_response(&mut garbage, 1024),
            Err(HttpError::Malformed)
        ));
        let mut no_head = Cursor::new(b"HTTP/1.0 200 OK\r\n".to_vec());
        assert!(matches!(
            read_response(&mut no_head, 1024),
            Err(HttpError::Malformed)
        ));
    }
}
