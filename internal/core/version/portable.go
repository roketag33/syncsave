package version

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrNotPortable reports a manifest path that one of the systems of a Player
// cannot hold as it is (contracts/archive/version-format.md, "Portabilité
// des chemins"): a Version must be writable on Windows as well as on Linux.
var ErrNotPortable = errors.New("file path is not portable")

// reservedNames are the device names of Windows: a segment whose part
// before the first dot is one of them, case ignored, is refused. The
// superscript digits are devices as well on current Windows.
var reservedNames = func() map[string]bool {
	m := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}
	for _, d := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
		m["COM"+d] = true
		m["LPT"+d] = true
	}
	return m
}()

// forbiddenChars cannot appear in a Windows file name.
const forbiddenChars = `:<>"|?*`

// CheckPortable checks that every path can be written as it is on Windows
// and on Linux: no segment is a reserved Windows device name (CON, PRN,
// AUX, NUL, COM1 to COM9, LPT1 to LPT9, with or without extension, case
// ignored), holds ':', '<', '>', '"', '|', '?', '*' or a control character,
// or ends with a dot or a space; and no two paths, nor two of their
// folders, are equal once case is ignored. Empty, "." and ".." segments are
// left to ValidPath.
func CheckPortable(paths []string) error {
	folded := make(map[string]string, len(paths))
	for _, p := range paths {
		for _, seg := range strings.Split(p, "/") {
			if err := checkSegment(seg); err != nil {
				return fmt.Errorf("%w: %q %s", ErrNotPortable, p, err)
			}
		}
		// The path and each of its folders: two of them that differ only by
		// case would land in the same place on Windows.
		for prefix := p; prefix != ""; {
			key := strings.ToUpper(prefix)
			if prev, ok := folded[key]; ok {
				if prev != prefix {
					return fmt.Errorf("%w: %q and %q differ only by case", ErrNotPortable, prev, prefix)
				}
				break // its folders are already recorded
			}
			folded[key] = prefix
			i := strings.LastIndexByte(prefix, '/')
			if i < 0 {
				break
			}
			prefix = prefix[:i]
		}
	}
	return nil
}

type segmentError string

func (e segmentError) Error() string { return string(e) }

func checkSegment(seg string) error {
	if seg == "" || seg == "." || seg == ".." {
		return nil
	}
	for _, r := range seg {
		if unicode.IsControl(r) {
			return segmentError("holds a control character")
		}
		if strings.ContainsRune(forbiddenChars, r) {
			return segmentError(fmt.Sprintf("holds %q", r))
		}
	}
	if last := seg[len(seg)-1]; last == '.' || last == ' ' {
		return segmentError("has a segment that ends with a dot or a space")
	}
	base := seg
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if reservedNames[strings.ToUpper(strings.TrimRight(base, " "))] {
		return segmentError("has a segment that is a reserved Windows name")
	}
	return nil
}
