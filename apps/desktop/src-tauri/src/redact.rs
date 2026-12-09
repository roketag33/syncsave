//! Keeps the local API token out of what leaves the shell (E04-REQ-04).
//!
//! Every log line of the shell goes through [`log_line`]. Callers pass the
//! token when they know it (an empty string otherwise) and never log a
//! personal path: they log an `io::ErrorKind`, not the full error text.

/// What replaces the token.
pub const REDACTED: &str = "[redacted]";

/// Prefix of every log line of the shell.
const LOG_PREFIX: &str = "desktop: ";

/// Replaces every occurrence of `token` in `text` with [`REDACTED`]. An
/// empty token leaves the text unchanged.
pub fn redact(text: &str, token: &str) -> String {
    if token.is_empty() {
        text.to_owned()
    } else {
        text.replace(token, REDACTED)
    }
}

/// The log line for `msg`, redacted and prefixed.
pub fn format_log_line(msg: &str, token: &str) -> String {
    format!("{LOG_PREFIX}{}", redact(msg, token))
}

/// Writes one log line on stderr, redacted.
pub fn log_line(msg: &str, token: &str) {
    eprintln!("{}", format_log_line(msg, token));
}

#[cfg(test)]
mod tests {
    use super::*;

    const TOKEN: &str = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

    #[test]
    fn redact_replaces_every_occurrence() {
        let text = format!("a {TOKEN} b {TOKEN}");
        assert_eq!(redact(&text, TOKEN), "a [redacted] b [redacted]");
    }

    #[test]
    fn redact_with_an_empty_token_changes_nothing() {
        assert_eq!(redact("some text", ""), "some text");
    }

    #[test]
    fn log_lines_are_prefixed_and_hold_no_token() {
        let line = format_log_line(&format!("request failed near {TOKEN}"), TOKEN);
        assert!(line.starts_with("desktop: "));
        assert!(!line.contains(TOKEN));
        assert!(line.contains(REDACTED));
    }
}
