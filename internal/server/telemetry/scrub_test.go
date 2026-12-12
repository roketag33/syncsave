package telemetry

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// E02-REQ-64, INV-19: every personal path leaves a message before it is
// kept or passed on; the rest of the message stays readable. Backslashes
// are written in raw string literals.
func TestScrubPathsRemovesPersonalPaths(t *testing.T) {
	cases := []struct{ in, want string }{
		{`open C:\Users\alex\AppData\Roaming\eden\nand\user\save: access denied`, `open <path>: access denied`},
		{`open c:\users\Alex Doe\Saved Games\x.sav: denied`, `open <path>: denied`},
		{`stat C:/Users/alex/AppData/Roaming/lichii: not found`, `stat <path>: not found`},
		{`{"path":"C:\\Users\\alex\\AppData"}`, `{"path":"<path>"}`},
		{`copy \\nas\share\alex\saves failed`, `copy <path>`},
		{`%USERPROFILE%\Saved Games\eden`, `<path>`},
		{`under %APPDATA%\eden: locked`, `under <path>: locked`},
		{`read /home/alex/.local/share/eden/x: permission denied`, `read <path>: permission denied`},
		{`read /var/home/alex/.var/app/x: no such file`, `read <path>: no such file`},
		{`open /Users/alex/Library/Application Support/Ryujinx: denied`, `open <path>: denied`},
		{`open /root/.config/syncsave: denied`, `open <path>: denied`},
		{`open /run/media/alex/SD/roms: denied`, `open <path>: denied`},
		{`open /media/alex/SD/roms: denied`, `open <path>: denied`},
		{`open \Users\alex\AppData\eden: denied`, `open <path>: denied`},
		{`read "\Users\alex\Saved Games\x.sav" failed`, `read "<path>" failed`},
		{`open \Documents and Settings\alex\x: denied`, `open <path>: denied`},
		{`open /storage/emulated/0/Android/data: denied`, `open <path>: denied`},
		{`open /mnt/mmc/MUOS/save: denied`, `open <path>: denied`},
		{`open ~/.config/eden: denied`, `open <path>: denied`},
		{`open "~alex/saves": denied`, `open "<path>": denied`},
	}
	for _, c := range cases {
		got := ScrubPaths(c.in)
		if got != c.want {
			t.Errorf("ScrubPaths(%q) = %q, want %q", c.in, got, c.want)
		}
		if strings.Contains(strings.ToLower(got), "alex") {
			t.Errorf("ScrubPaths(%q) = %q still names the user", c.in, got)
		}
	}
}

func TestScrubPathsKeepsTheRest(t *testing.T) {
	for _, s := range []string{
		"timeout after 5 s",
		"about ~5 s left",
		"POST /v1/commits answered 500",
		"open /rootfs/etc: denied",
		"GET https://example.test/home/page failed",
		"code storage_auth_failed",
	} {
		if got := ScrubPaths(s); got != s {
			t.Errorf("ScrubPaths(%q) = %q, want it unchanged", s, got)
		}
	}
}

func TestScrubPathsTruncates(t *testing.T) {
	if got := ScrubPaths(strings.Repeat("a", 3000)); utf8.RuneCountInString(got) != MaxMessageRunes {
		t.Errorf("ASCII: %d characters, want %d", utf8.RuneCountInString(got), MaxMessageRunes)
	}
	got := ScrubPaths(strings.Repeat("é", 2500))
	if utf8.RuneCountInString(got) != MaxMessageRunes || !utf8.ValidString(got) {
		t.Errorf("UTF-8: %d characters, valid %v", utf8.RuneCountInString(got), utf8.ValidString(got))
	}
	if got := ScrubPaths("a\xffb"); got != "ab" {
		t.Errorf("invalid UTF-8: %q", got)
	}
}
