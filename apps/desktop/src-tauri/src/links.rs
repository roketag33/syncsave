//! Opens a link of the Service in the browser of the system (story 4.6,
//! E04-REQ-90, E04-REQ-93): the access link of the account space and the
//! purchase page, both given by the Daemon. The web view gets no opener
//! permission: it calls the `open_url` command, which opens only an
//! `http` or `https` link that passes [`valid_url`]. The link carries a
//! single-use code: it is never logged.

/// The longest link opened, in bytes.
pub const MAX_URL_LEN: usize = 2048;

/// Strips `prefix` from the start of `url`, ASCII case ignored.
fn strip_scheme<'a>(url: &'a str, prefix: &str) -> Option<&'a str> {
    let head = url.get(..prefix.len())?;
    if head.eq_ignore_ascii_case(prefix) {
        url.get(prefix.len()..)
    } else {
        None
    }
}

/// Whether `url` may be opened in the browser: `http://` or `https://`
/// (case ignored), at most [`MAX_URL_LEN`] bytes, no control character nor
/// whitespace anywhere, and a host part that is not empty and holds no
/// credentials (`user@`) nor backslash (a browser reads `\` as `/`).
pub fn valid_url(url: &str) -> bool {
    if url.is_empty() || url.len() > MAX_URL_LEN {
        return false;
    }
    if url.chars().any(|c| c.is_control() || c.is_whitespace()) {
        return false;
    }
    let secure = strip_scheme(url, "https://");
    let Some(rest) = secure.or_else(|| strip_scheme(url, "http://")) else {
        return false;
    };
    let end = rest.find(['/', '?', '#']).unwrap_or(rest.len());
    let authority = &rest[..end];
    !authority.is_empty() && !authority.contains('@') && !authority.contains('\\')
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_links_of_the_service_are_accepted() {
        for url in [
            "https://sync.example/account/open?code=acl_SYNTHETIC",
            "https://sync.example/buy?ref=spr_SYNTHETIC",
            "http://localhost:8080/buy?ref=spr_X",
            "HTTPS://Sync.Example/prefix/account/open?code=acl_X#top",
            "https://sync.example",
            "https://[::1]:8443/buy",
        ] {
            assert!(valid_url(url), "{url:?} refused");
        }
    }

    #[test]
    fn other_schemes_are_refused() {
        for url in [
            "",
            "file:///etc/passwd",
            "javascript:alert(1)",
            "ftp://sync.example/",
            "mailto:someone@example.com",
            "sync.example/buy",
            "//sync.example/buy",
            "https:/sync.example",
            "https://",
            "https:///path",
            "smb://server/share",
        ] {
            assert!(!valid_url(url), "{url:?} accepted");
        }
    }

    #[test]
    fn credentials_backslashes_spaces_and_control_characters_are_refused() {
        for url in [
            "https://user@sync.example/buy",
            "https://user:pass@sync.example/buy",
            "https://sync.example@evil.example/",
            "https://evil.example\\@sync.example/",
            "https://sync.example/buy ref",
            "https://sync.example/\nbuy",
            "https://sync.example/\tbuy",
            "https://sync.example/\u{0}",
            "https://sync.example/\u{85}",
            "https://sync.example/\u{a0}",
        ] {
            assert!(!valid_url(url), "{url:?} accepted");
        }
    }

    #[test]
    fn an_at_sign_after_the_host_is_allowed() {
        assert!(valid_url("https://sync.example/path/@name?q=a@b"));
    }

    #[test]
    fn long_links_are_refused() {
        let base = "https://sync.example/";
        let fits = format!("{base}{}", "a".repeat(MAX_URL_LEN - base.len()));
        assert!(valid_url(&fits));
        let over = format!("{fits}a");
        assert!(!valid_url(&over));
    }

    #[test]
    fn a_multibyte_start_does_not_panic() {
        assert!(!valid_url("é"));
        assert!(!valid_url("ééééééééé"));
    }
}
