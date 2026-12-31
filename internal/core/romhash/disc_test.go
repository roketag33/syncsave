package romhash

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"
)

// The three byte orders of a Nintendo 64 ROM give the hash of the console's.
func TestN64ByteOrders(t *testing.T) {
	native := append([]byte{0x80, 0x37, 0x12, 0x40}, bytes.Repeat([]byte("abcdefgh"), 512)...)
	swap := func(width int) []byte {
		out := bytes.Clone(native)
		for i := 0; i+width <= len(out); i += width {
			for a, b := i, i+width-1; a < b; a, b = a+1, b-1 {
				out[a], out[b] = out[b], out[a]
			}
		}
		return out
	}
	want := md5Hex(native)
	for name, rom := range map[string][]byte{"z64": native, "v64": swap(2), "n64": swap(4)} {
		if got := Sum(RuleN64, rom); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
		got, body, err := hashBody(RuleN64, iotest.OneByteReader(bytes.NewReader(rom)), int64(len(rom)))
		if err != nil || got != want || body != int64(len(native)) {
			t.Errorf("%s, one byte at a time: %s, %d bytes, %v", name, got, body, err)
		}
	}
	for _, rom := range [][]byte{nil, []byte("not a cartridge")} {
		if _, _, err := hashBody(RuleN64, bytes.NewReader(rom), int64(len(rom))); !errors.Is(err, ErrNotN64) {
			t.Errorf("%q: %v, want ErrNotN64", rom, err)
		}
	}
}

// A game on disc has the identity of its file name, in any format and letter
// case; its tags tell a region or a disc from another.
func TestNameRule(t *testing.T) {
	id := NameHash("Invented Quest (Europe)")
	if len(id) != 32 {
		t.Fatalf("%q must have the form of a hash", id)
	}
	dir := t.TempDir()
	for _, name := range []string{"Invented Quest (Europe).chd", "invented quest (europe).CUE", "Pack.zip#Invented Quest (Europe).iso"} {
		if got, err := File(RuleName, filepath.Join(dir, name)); err != nil || got != id {
			t.Errorf("%s: %s, %v, want %s", name, got, err, id)
		}
	}
	if NameHash("Quest: Who? Me") != NameHash("Quest_ Who_ Me") {
		t.Error("the same title has two identities, on Linux and on Windows")
	}
	for _, name := range []string{"Invented Quest (USA).chd", "Invented Quest (Europe) (Disc 2).chd", "Invented Quest.chd"} {
		if got, _ := File(RuleName, filepath.Join(dir, name)); got == id {
			t.Errorf("%s has the identity of another game", name)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("the rule touched the folder: %v, %v", entries, err)
	}
}
