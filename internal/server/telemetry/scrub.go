package telemetry

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaxMessageRunes caps a message kept or passed on by the relay.
const MaxMessageRunes = 2000

// PathPlaceholder replaces every personal path.
const PathPlaceholder = "<path>"

// pathRest matches the rest of a path after its personal root: segments
// separated by slashes or backslashes. A segment may hold spaces (a user
// named "Jane Doe", a folder "My Games"), so a path runs until a quote, a
// colon, a line break or a character no file name holds. Scrubbing a few
// words too many is the price of never leaving a part of a name behind.
const pathRest = `(?:[\\/]+[^\\/\r\n\t"'<>|:*?]*)*`

// The personal paths (INV-19). Each pattern keeps in group 1 what comes
// before the path, so that only the path is replaced.
var personalPaths = []*regexp.Regexp{
	// Windows profiles: C:\Users\name\..., C:/Users/name/..., C:\\Users\\name
	// (escaped in JSON).
	regexp.MustCompile(`(?i)(^|[^A-Za-z0-9])[a-z]:[\\/]+(?:users|documents and settings)` + pathRest),
	// UNC paths: \\host\share\...
	regexp.MustCompile(`(^|[^\\])\\\\[^\\/\s"'<>|]+` + pathRest),
	// Windows profiles without a drive: \Users\name\... on the current
	// drive.
	regexp.MustCompile(`(?i)(^|[^A-Za-z0-9:\\/])\\(?:users|documents and settings)[\\/]+[^\\/\r\n\t"'<>|:*?]+` + pathRest),
	// Variables of the Windows profile: %USERPROFILE%\..., %APPDATA%\...
	regexp.MustCompile(`(?i)(^|[^A-Za-z0-9%])%(?:userprofile|homepath|homedrive|appdata|localappdata|onedrive|username)%` + pathRest),
	// POSIX homes and removable media, with at least one segment:
	// /home/name, /Users/name, /root/..., /var/home/name (Silverblue),
	// /run/media/name, /media/name (Debian, Ubuntu), Android
	// /storage/emulated/0, /mnt/...
	regexp.MustCompile(`(^|[^A-Za-z0-9_.~-])/(?:home|Users|root|var/home|run/media|media|storage/emulated|mnt)(?:/[^/\r\n\t"'<>|:*?]*)+`),
	// The home of the user written ~/... or ~name/...
	regexp.MustCompile(`(^|[\s"'(=\[,;])~[A-Za-z0-9._-]*/[^/\r\n\t"'<>|:*?]*(?:/[^/\r\n\t"'<>|:*?]*)*`),
}

// ScrubPaths replaces the personal paths of s with <path>: Windows profiles
// (X:\Users\..., X:/Users/..., UNC \\host\...), POSIX homes (/home/...,
// /Users/..., /root/..., /var/home/..., /run/media/..., /storage/emulated/...,
// /mnt/...), ~/... and the variables of the Windows profile such as
// %USERPROFILE%. It then cuts the result at MaxMessageRunes characters and
// drops invalid UTF-8.
func ScrubPaths(s string) string {
	s = strings.ToValidUTF8(s, "")
	for _, re := range personalPaths {
		s = re.ReplaceAllString(s, "${1}"+PathPlaceholder)
	}
	if utf8.RuneCountInString(s) > MaxMessageRunes {
		n := 0
		for i := range s {
			if n == MaxMessageRunes {
				s = s[:i]
				break
			}
			n++
		}
	}
	return s
}
