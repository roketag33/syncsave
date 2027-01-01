package detect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func TestCoverCode(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	nds := synthtest.NDSROM("a game", 0)
	copy(nds[0x0C:], "ZZZE")
	n3ds := synthtest.N3DSROM(0x0004000000CD2000, true)
	copy(n3ds[0x4000+0x150:], "CTR-P-ZZZJ")
	meta := func(product, company string) []byte {
		return []byte(`<?xml version="1.0"?><menu><product_code type="string">` + product + `</product_code><company_code type="string">` + company + `</company_code></menu>`)
	}
	write("wiiu/meta/meta.xml", meta("WUP-P-AZZP", "0099"))
	write("odd/meta/meta.xml", meta("WUP-P-AZZP/..", "0099"))
	for _, c := range []struct {
		system, title, dir, file, want string
	}{
		{"nds", "", "", write("a.nds", nds), "ZZZE"},
		{"nds", "", "", write("short.nds", []byte("ZZ")), ""},
		{"nds", "", "", "", ""},
		{"nds", "", "", dir, ""},
		{"n3ds", "", "", write("a.3ds", n3ds), "ZZZJ"},
		{"n3ds", "", "", write("b.3ds", synthtest.N3DSROM(1, true)), ""},
		{"wii", "", "", write("a.wbfs", synthtest.Disc("RZZP99", 0, true, "WBFS")), "RZZP99"},
		{"gc", "GZZE99", "", "", "GZZE99"},
		{"ps3", "BLES99999-AUTOSAVE", "", "", "BLES99999"},
		{"wiiu", "", filepath.Join(dir, "wiiu"), "", "AZZP99"},
		{"wiiu", "", filepath.Join(dir, "odd"), "", ""},
		{"wiiu", "", filepath.Join(dir, "none"), "", ""},
		{"gba", "x", "", "", ""},
	} {
		emu := Emulator{Adapter: &adapters.Adapter{System: c.system}}
		if got := CoverCode(emu, Save{TitleID: c.title, Dir: c.dir}, GameFile{File: c.file}, Env{}); got != c.want {
			t.Errorf("%s %s%s: %q, want %q", c.system, filepath.Base(c.file), c.dir, got, c.want)
		}
	}
}
