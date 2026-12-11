//! System notifications (story 4.6, ECR-23, E04-REQ-94): the web view
//! decides when to notify and translates the texts; the `show_notification` command
//! only shows them, through the notification plugin called from Rust. The
//! web view gets no notification permission.

/// The longest title or body shown, in characters.
pub const MAX_TEXT_CHARS: usize = 256;

/// Whether a title and a body may be shown: a title that is not blank, both
/// at most [`MAX_TEXT_CHARS`] characters, no control character but a line
/// feed in the body.
pub fn valid_texts(title: &str, body: &str) -> bool {
    !title.trim().is_empty()
        && title.chars().count() <= MAX_TEXT_CHARS
        && body.chars().count() <= MAX_TEXT_CHARS
        && !title.chars().any(char::is_control)
        && !body.chars().any(|c| c.is_control() && c != '\n')
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn translated_texts_are_shown() {
        assert!(valid_texts("Product", "A save needs your choice."));
        assert!(valid_texts(
            "Produit",
            "Votre essai se termine dans 3 jours."
        ));
        assert!(valid_texts("Product", ""));
        assert!(valid_texts("Product", "Line one\nLine two"));
    }

    #[test]
    fn blank_long_or_control_texts_are_refused() {
        assert!(!valid_texts("", "body"));
        assert!(!valid_texts("   ", "body"));
        let long = "a".repeat(MAX_TEXT_CHARS + 1);
        assert!(!valid_texts(&long, "body"));
        assert!(!valid_texts("Product", &long));
        assert!(valid_texts(&"é".repeat(MAX_TEXT_CHARS), "body"));
        assert!(!valid_texts("Pro\nduct", "body"));
        assert!(!valid_texts("Product", "bo\u{7}dy"));
    }
}
