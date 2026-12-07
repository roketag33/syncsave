package web

import (
	"crypto/rand"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Title variant cookie (E01-REQ-03, E01-REQ-04). It is the only cookie of the
// Service.
const (
	titleCookieName   = "syncsave_title"
	titleCookieMaxAge = 90 * 24 * 60 * 60 // 90 days, in seconds
)

const (
	maxEmailLength  = 254
	maxSourceLength = 200
)

// Survey answer codes (ECR-03). Unknown codes are dropped.
var (
	deviceCodes   = []string{"windows_pc", "linux_pc", "steam_deck", "linux_handheld", "android_handheld", "mac", "other"}
	emulatorCodes = []string{"retroarch", "dolphin", "pcsx2", "ppsspp", "duckstation", "other"}
)

var (
	communityPattern   = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
	surveyTokenPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

func validVariant(v string) bool { return v == "a" || v == "b" }

// drawVariant draws a title variant with crypto randomness.
func drawVariant() string {
	var b [1]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails.
	if b[0]&1 == 0 {
		return "a"
	}
	return "b"
}

// titleVariant returns the visitor's title variant from the cookie, or draws
// one and sets the cookie when it is missing or invalid.
func (s *server) titleVariant(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(titleCookieName); err == nil && validVariant(c.Value) {
		return c.Value
	}
	v := drawVariant()
	http.SetCookie(w, &http.Cookie{
		Name:     titleCookieName,
		Value:    v,
		Path:     "/",
		MaxAge:   titleCookieMaxAge,
		HttpOnly: true,
		Secure:   s.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	return v
}

// validEmail reports whether the trimmed address is valid: at most 254
// bytes, a bare address that net/mail parses to itself, and a domain with an
// inner dot. It returns the trimmed address.
func validEmail(raw string) (string, bool) {
	email := strings.TrimSpace(raw)
	if email == "" || len(email) > maxEmailLength {
		return email, false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || addr.Name != "" {
		return email, false
	}
	at := strings.LastIndexByte(email, '@')
	if at <= 0 {
		return email, false
	}
	domain := email[at+1:]
	first, last := strings.IndexByte(domain, '.'), strings.LastIndexByte(domain, '.')
	if first <= 0 || last >= len(domain)-1 {
		return email, false
	}
	return email, true
}

// normalizeCommunity lower-cases the community of a link and keeps it only
// if it matches [a-z0-9_-]{1,64}.
func normalizeCommunity(raw string) string {
	c := strings.ToLower(strings.TrimSpace(raw))
	if !communityPattern.MatchString(c) {
		return ""
	}
	return c
}

// filterCodes keeps the posted values that are known codes, once each, in
// the order of known.
func filterCodes(posted, known []string) []string {
	var out []string
	for _, code := range known {
		if slices.Contains(posted, code) {
			out = append(out, code)
		}
	}
	return out
}

// cleanSource trims the free-text answer, drops control characters and keeps
// at most maxSourceLength characters.
func cleanSource(raw string) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxSourceLength {
		s = strings.TrimSpace(string([]rune(s)[:maxSourceLength]))
	}
	return s
}

// truncateForDisplay shortens a re-displayed form value.
func truncateForDisplay(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func validSurveyToken(t string) bool { return surveyTokenPattern.MatchString(t) }
