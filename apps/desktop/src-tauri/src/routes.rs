//! The routes of the local API contract the shell agrees to relay
//! (E04-REQ-01). The list is generated from `contracts/localapi` into
//! `local-api-routes.json` and embedded at build time: nothing else reaches
//! the Daemon through the web view.

use std::sync::OnceLock;

use serde::Deserialize;

use crate::redact::log_line;

/// The generated route list, in contract order.
const ROUTES_JSON: &str = include_str!("../local-api-routes.json");

/// What a relayed path may not hold: no other folder, scheme nor host.
const FORBIDDEN_IN_PATH: [&str; 5] = ["..", "//", "\\", "://", "#"];

/// One operation of the local API contract.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize)]
pub struct Route {
    /// HTTP method, uppercase.
    pub method: String,
    /// Path, without query.
    pub path: String,
    #[serde(rename = "operationId")]
    pub operation_id: String,
}

/// The routes of the contract, parsed once. An invalid embedded list yields
/// no route at all, so that every request is refused (fail closed); the unit
/// tests catch such a list before it ships.
pub fn routes() -> &'static [Route] {
    static ROUTES: OnceLock<Vec<Route>> = OnceLock::new();
    ROUTES.get_or_init(|| {
        serde_json::from_str(ROUTES_JSON).unwrap_or_else(|_| {
            log_line(
                "the embedded route list is invalid: every request is refused",
                "",
            );
            Vec::new()
        })
    })
}

/// Whether the shell relays `method` on `path` (path and optional query).
///
/// The path must start with `/v1/` and hold no `..`, `//`, `\`, `://`, `#`,
/// whitespace nor control character, so it can name neither a scheme nor a
/// host nor another folder. The part before the first `?` must equal the
/// path of a contract route of the same method (exact and case-sensitive;
/// the method must be the uppercase name). The query, if any, is limited to
/// `[A-Za-z0-9._~%&=-]`; an empty query (a bare trailing `?`) is refused,
/// for simplicity.
pub fn is_allowed(method: &str, path: &str) -> bool {
    if !path.starts_with("/v1/") {
        return false;
    }
    if FORBIDDEN_IN_PATH.iter().any(|bad| path.contains(*bad)) {
        return false;
    }
    if path.chars().any(|c| c.is_whitespace() || c.is_control()) {
        return false;
    }
    let (route_path, query) = match path.split_once('?') {
        Some((before, after)) => (before, Some(after)),
        None => (path, None),
    };
    if let Some(query) = query {
        if query.is_empty() || !query.bytes().all(is_query_byte) {
            return false;
        }
    }
    routes()
        .iter()
        .any(|route| route.method == method && route.path == route_path)
}

fn is_query_byte(b: u8) -> bool {
    b.is_ascii_alphanumeric() || matches!(b, b'.' | b'_' | b'~' | b'%' | b'&' | b'=' | b'-')
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_list_holds_the_contract_routes() {
        // The list is generated from the contract (scripts/generate-localapi.mjs)
        // and the TypeScript tests compare it with localapi-v1.yaml: no fixed
        // count here, which every new route of a story would break.
        let list = routes();
        assert!(!list.is_empty());
        let mut seen = std::collections::HashSet::new();
        assert!(list
            .iter()
            .all(|r| seen.insert(format!("{} {}", r.method, r.path))));
        assert!(list
            .iter()
            .any(|r| r.method == "GET" && r.path == "/v1/status" && !r.operation_id.is_empty()));
        assert!(list
            .iter()
            .all(|r| r.method == r.method.to_ascii_uppercase()));
    }

    #[test]
    fn contract_routes_are_allowed() {
        assert!(is_allowed("GET", "/v1/status"));
        assert!(is_allowed("POST", "/v1/sync"));
        assert!(is_allowed(
            "GET",
            "/v1/history?adapter=eden&title_id=0100000000010000"
        ));
        assert!(is_allowed("DELETE", "/v1/join"));
    }

    #[test]
    fn a_wrong_method_is_refused() {
        assert!(!is_allowed("POST", "/v1/status"));
        assert!(!is_allowed("get", "/v1/status"));
        assert!(!is_allowed("OPTIONS", "/v1/status"));
    }

    #[test]
    fn absolute_urls_are_refused() {
        assert!(!is_allowed("GET", "http://127.0.0.1:1/v1/status"));
        assert!(!is_allowed("GET", "//evil/v1/status"));
        assert!(!is_allowed("GET", "/v1//evil/v1/status"));
    }

    #[test]
    fn dot_dot_and_odd_characters_are_refused() {
        assert!(!is_allowed("GET", "/v1/../v1/status"));
        assert!(!is_allowed("GET", "/v1/status#x"));
        assert!(!is_allowed("GET", "/v1\\status"));
        assert!(!is_allowed("GET", "/v1/status\r\nX: y"));
    }

    #[test]
    fn a_query_outside_the_alphabet_is_refused() {
        assert!(!is_allowed("GET", "/v1/history?adapter=<x>"));
        assert!(!is_allowed("GET", "/v1/history?adapter=a b"));
        assert!(!is_allowed("GET", "/v1/history?adapter=a/b"));
        assert!(!is_allowed("GET", "/v1/history?"));
        assert!(!is_allowed("GET", "/v1/history?a=1?b=2"));
    }

    #[test]
    fn unknown_paths_are_refused() {
        assert!(!is_allowed("GET", "/v1/unknown"));
        assert!(!is_allowed("GET", "/v1/status/"));
        assert!(!is_allowed("GET", "/v1/Status"));
        assert!(!is_allowed("GET", "/v2/status"));
        assert!(!is_allowed("GET", ""));
    }
}
