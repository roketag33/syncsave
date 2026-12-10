package steam

import (
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Shortcut is one non-Steam shortcut of shortcuts.vdf.
type Shortcut struct {
	AppID         uint32
	AppName       string
	Exe           string
	LaunchOptions string
}

// GameID is the 64-bit game id Steam gives the shortcut: its 32-bit app id
// in the high half, and the type of a shortcut in the low half.
func (s Shortcut) GameID() uint64 { return GameID(s.AppID) }

// GameID returns the 64-bit game id of the shortcut of app id appid.
func GameID(appid uint32) uint64 { return uint64(appid)<<32 | 0x02000000 }

// LegacyAppID is the app id of a shortcut written without one (older
// Steam): the CRC-32 of its executable and its name, high bit set.
func LegacyAppID(exe, name string) uint32 {
	return crc32.ChecksumIEEE([]byte(exe+name)) | 0x80000000
}

// ParseShortcuts reads the shortcuts of a shortcuts.vdf document.
func ParseShortcuts(data []byte) ([]Shortcut, error) {
	root, err := Parse(data)
	if err != nil {
		return nil, err
	}
	list := root.Map("shortcuts")
	if list == nil {
		return nil, nil
	}
	var out []Shortcut
	for _, k := range list.Keys {
		m := list.Map(k)
		if m == nil {
			continue
		}
		s := Shortcut{AppName: m.String("AppName"), Exe: m.String("Exe"), LaunchOptions: m.String("LaunchOptions")}
		if id, ok := m.Uint32("appid"); ok {
			s.AppID = id
		} else {
			s.AppID = LegacyAppID(s.Exe, s.AppName)
		}
		out = append(out, s)
	}
	return out, nil
}

// ShortcutFiles returns the shortcuts.vdf of every Steam user under home, in
// the two places Steam keeps them on Linux (the first is usually a link to
// the second); each real file once, sorted.
func ShortcutFiles(home string) []string {
	var out []string
	seen := map[string]bool{}
	for _, root := range []string{
		filepath.Join(home, ".steam", "steam", "userdata"),
		filepath.Join(home, ".local", "share", "Steam", "userdata"),
	} {
		matches, _ := filepath.Glob(filepath.Join(root, "*", "config", "shortcuts.vdf"))
		slices.Sort(matches)
		for _, m := range matches {
			key := m
			if real, err := filepath.EvalSymlinks(m); err == nil {
				key = real
			}
			if !seen[key] {
				seen[key] = true
				out = append(out, m)
			}
		}
	}
	return out
}

// ErrUnreadable means a shortcuts.vdf could not be read or parsed; its
// path is never in the error, which may be logged.
var ErrUnreadable = errors.New("steam: a shortcuts.vdf file could not be read")

// Find returns the shortcut whose game id is gameID among the shortcuts of
// every Steam user under home. It only reads. found is false when none
// matches; err is ErrUnreadable when a file could not be read and none
// matched.
func Find(home string, gameID uint64) (s Shortcut, found bool, err error) {
	appid := uint32(gameID >> 32)
	for _, f := range ShortcutFiles(home) {
		data, rerr := os.ReadFile(f)
		if rerr != nil {
			err = ErrUnreadable
			continue
		}
		list, perr := ParseShortcuts(data)
		if perr != nil {
			err = ErrUnreadable
			continue
		}
		for _, sc := range list {
			if sc.AppID == appid {
				return sc, true, nil
			}
		}
	}
	return Shortcut{}, false, err
}

// Tokens splits the command of a shortcut, its executable then its launch
// options, as a POSIX shell would split words: blanks separate, double and
// single quotes group, a backslash outside single quotes escapes the next
// character. Nothing is expanded.
func Tokens(exe, options string) []string {
	return append(split(exe), split(options)...)
}

func split(s string) []string {
	var out []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped, inWord = false, true
		case r == '\\' && quote != '\'':
			escaped, inWord = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out
}
