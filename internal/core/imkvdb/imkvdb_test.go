package imkvdb_test

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/roketag33/syncsave/internal/core/imkvdb"
	"github.com/roketag33/syncsave/internal/synthtest"
)

func entries(t *testing.T) []synthtest.IndexEntry {
	return []synthtest.IndexEntry{
		synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1),
		synthtest.AccountEntry(t, synthtest.TitleB, synthtest.RyujinxProfile, 2),
	}
}

// E03-REQ-20: an index of two entries gives them back, field by field.
func TestParseTwoEntries(t *testing.T) {
	want := entries(t)
	data := synthtest.Imkvdb(want...)
	if len(data) != 12+2*(12+0x40+0x40) {
		t.Fatalf("encoded %d bytes", len(data))
	}
	got, err := imkvdb.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, e := range got {
		if !e.AccountSave() {
			t.Errorf("%+v is not an account save", e)
		}
	}
	if p := imkvdb.Profile(got[0].UserHigh, got[0].UserLow); p != synthtest.RyujinxProfile {
		t.Errorf("profile %q", p)
	}
	if title := imkvdb.Title(got[1].ProgramID); title != synthtest.TitleB {
		t.Errorf("title %q", title)
	}
	if d := imkvdb.SaveDataDir(got[1].SaveDataID); d != "0000000000000002" {
		t.Errorf("dir %q", d)
	}
	if p := imkvdb.Profile(1, 0); p != "00000000000000010000000000000000" {
		t.Errorf("default profile %q", p)
	}
}

// An index of no entry is valid.
func TestParseEmptyIndex(t *testing.T) {
	got, err := imkvdb.Parse(synthtest.Imkvdb())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// Only the primary account saves of the user partition are kept by
// AccountSave; every entry is still returned.
func TestAccountSaveFiltersTypes(t *testing.T) {
	base := synthtest.AccountEntry(t, synthtest.TitleA, synthtest.RyujinxProfile, 1)
	for name, change := range map[string]func(*synthtest.IndexEntry){
		"system type": func(e *synthtest.IndexEntry) { e.Type = 0 },
		"device type": func(e *synthtest.IndexEntry) { e.Type = 3 },
		"temporary":   func(e *synthtest.IndexEntry) { e.Type = 6 },
		"secondary":   func(e *synthtest.IndexEntry) { e.Rank = 1 },
		"index":       func(e *synthtest.IndexEntry) { e.Index = 1 },
		"system":      func(e *synthtest.IndexEntry) { e.SpaceID = 0 },
		"sd card":     func(e *synthtest.IndexEntry) { e.SpaceID = 2 },
		"static id":   func(e *synthtest.IndexEntry) { e.StaticSaveDataID = 0x8000000000000010 },
	} {
		e := base
		change(&e)
		got, err := imkvdb.Parse(synthtest.Imkvdb(base, e))
		if err != nil || len(got) != 2 {
			t.Fatalf("%s: %+v, %v", name, got, err)
		}
		if !got[0].AccountSave() || got[1].AccountSave() {
			t.Errorf("%s: kept %v, %v", name, got[0].AccountSave(), got[1].AccountSave())
		}
	}
}

// E03-REQ-25: a truncated index, or one of an unknown format, is refused
// with its error.
func TestParseRefusesBadIndexes(t *testing.T) {
	good := synthtest.Imkvdb(entries(t)...)
	with := func(change func([]byte) []byte) []byte {
		return change(append([]byte(nil), good...))
	}
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"empty file":      {nil, imkvdb.ErrTruncated},
		"short header":    {good[:11], imkvdb.ErrTruncated},
		"cut in a key":    {good[:12+12+0x20], imkvdb.ErrTruncated},
		"cut in a header": {good[:12+6], imkvdb.ErrTruncated},
		"last byte cut":   {good[:len(good)-1], imkvdb.ErrTruncated},
		"wrong magic": {with(func(b []byte) []byte {
			copy(b, "IMKW")
			return b
		}), imkvdb.ErrUnknownFormat},
		"wrong entry magic": {with(func(b []byte) []byte {
			copy(b[12:], "IMEX")
			return b
		}), imkvdb.ErrUnknownFormat},
		"key size": {with(func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[12+4:], 0x20)
			return b
		}), imkvdb.ErrUnknownFormat},
		"value size": {with(func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[12+8:], 0x80)
			return b
		}), imkvdb.ErrUnknownFormat},
		"extra bytes": {with(func(b []byte) []byte {
			return append(b, 0)
		}), imkvdb.ErrUnknownFormat},
		"count too small": {with(func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[8:], 1)
			return b
		}), imkvdb.ErrUnknownFormat},
		"count too large": {with(func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[8:], 3)
			return b
		}), imkvdb.ErrTruncated},
		"huge count": {with(func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[8:], 0xFFFFFFFF)
			return b
		}), imkvdb.ErrTruncated},
	} {
		got, err := imkvdb.Parse(c.data)
		if !errors.Is(err, c.want) || got != nil {
			t.Errorf("%s: %+v, %v, want %v", name, got, err, c.want)
		}
	}
}
