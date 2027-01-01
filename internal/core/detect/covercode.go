package detect

import (
	"encoding/xml"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/roketag33/syncsave/internal/core/gameicon"
	"github.com/roketag33/syncsave/internal/core/savefs"
)

var (
	wiiUProduct = regexp.MustCompile(`^WUP-[A-Z]-([A-Z0-9]{4})$`)
	wiiUCompany = regexp.MustCompile(`^00([A-Z0-9]{2})$`)
)

// CoverCode reads the code that the maker gave a game, for its cover: in the
// header of its file, in its id, or beside its save. "" when the device does not
// tell it: it is never guessed from a name.
func CoverCode(emu Emulator, s Save, g GameFile, env Env) string {
	fsys := savefs.Or(env.FS)
	header := func(parse func(io.ReaderAt) string) string {
		if g.File == "" {
			return ""
		}
		if info, err := fsys.Stat(g.File); err != nil || !info.Mode().IsRegular() {
			return ""
		}
		r, err := fsys.Open(g.File)
		if err != nil {
			return ""
		}
		defer r.Close()
		at, ok := r.(io.ReaderAt)
		if !ok {
			return ""
		}
		return parse(at)
	}
	switch emu.Adapter.System {
	case "nds":
		return header(func(r io.ReaderAt) string {
			b := make([]byte, 4)
			if _, err := r.ReadAt(b, 0x0C); err != nil {
				return ""
			}
			return string(b)
		})
	case systemN3DS:
		return header(gameicon.N3DSCode)
	case "wii":
		return header(func(r io.ReaderAt) string {
			code, _ := strings.CutPrefix(discID(r), "wii:")
			return code
		})
	case "gc":
		return s.TitleID
	case "ps3":
		return s.TitleID[:min(len(s.TitleID), 9)]
	case "wiiu":
		raw, err := readBounded(fsys, filepath.Join(s.Dir, "meta", "meta.xml"), 1<<20)
		if err != nil {
			return ""
		}
		var meta struct {
			Product string `xml:"product_code"`
			Company string `xml:"company_code"`
		}
		if xml.Unmarshal(raw, &meta) != nil {
			return ""
		}
		p, c := wiiUProduct.FindStringSubmatch(meta.Product), wiiUCompany.FindStringSubmatch(meta.Company)
		if p == nil || c == nil {
			return ""
		}
		return p[1] + c[1]
	}
	return ""
}
