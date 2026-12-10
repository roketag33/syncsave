package synthtest

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/imkvdb"
)

// RyujinxProfile is an invented profile of a Ryujinx fork, in its folder
// form: the high then the low half of the UserId, lower case.
const RyujinxProfile = "6a0f3c2e9b1d4e7f8a5c3b2d1e0f9a8b"

// IndexEntry is an entry of a synthetic imkvdb index.
type IndexEntry = imkvdb.SaveEntry

// AccountEntry returns the entry of the primary account save of title (16
// hex digits) for profile (32 hex digits, the folder form of Ryujinx) in
// the SaveDataId id. It fails the test on a malformed id.
func AccountEntry(t testing.TB, title, profile string, id uint64) IndexEntry {
	t.Helper()
	program, err := strconv.ParseUint(title, 16, 64)
	if err != nil || len(title) != 16 {
		t.Fatalf("title %q: %v", title, err)
	}
	if len(profile) != 32 {
		t.Fatalf("profile %q is not 32 hex digits", profile)
	}
	high, err1 := strconv.ParseUint(profile[:16], 16, 64)
	low, err2 := strconv.ParseUint(profile[16:], 16, 64)
	if err1 != nil || err2 != nil {
		t.Fatalf("profile %q is not 32 hex digits", profile)
	}
	return IndexEntry{
		ProgramID: program, UserHigh: high, UserLow: low,
		Type: imkvdb.TypeAccount, Rank: imkvdb.RankPrimary, SaveDataID: id, SpaceID: imkvdb.SpaceUser,
	}
}

// Imkvdb encodes an index in the format imkvdb.Parse reads, from invented
// entries. It is a test encoder only: the Daemon never writes an index
// (E03-REQ-21), and no fixture is copied from a console (INV-2).
func Imkvdb(entries ...IndexEntry) []byte {
	out := make([]byte, imkvdb.HeaderSize, imkvdb.HeaderSize+len(entries)*(imkvdb.EntryHeaderSize+imkvdb.KeySize+imkvdb.ValueSize))
	copy(out, imkvdb.IndexMagic)
	binary.LittleEndian.PutUint32(out[8:], uint32(len(entries)))
	for _, e := range entries {
		var head [imkvdb.EntryHeaderSize]byte
		copy(head[:], imkvdb.EntryMagic)
		binary.LittleEndian.PutUint32(head[4:], imkvdb.KeySize)
		binary.LittleEndian.PutUint32(head[8:], imkvdb.ValueSize)
		var key [imkvdb.KeySize]byte
		binary.LittleEndian.PutUint64(key[0x00:], e.ProgramID)
		binary.LittleEndian.PutUint64(key[0x08:], e.UserHigh)
		binary.LittleEndian.PutUint64(key[0x10:], e.UserLow)
		binary.LittleEndian.PutUint64(key[0x18:], e.StaticSaveDataID)
		key[0x20], key[0x21] = e.Type, e.Rank
		binary.LittleEndian.PutUint16(key[0x22:], e.Index)
		var value [imkvdb.ValueSize]byte
		binary.LittleEndian.PutUint64(value[0x00:], e.SaveDataID)
		value[0x18] = e.SpaceID
		out = append(out, head[:]...)
		out = append(out, key[:]...)
		out = append(out, value[:]...)
	}
	return out
}

// RyujinxIndex writes data as the index of the fork root (imkvdb.IndexPath)
// and returns the path of the index.
func RyujinxIndex(t testing.TB, root string, data []byte) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(imkvdb.IndexPath))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// RyujinxSave writes the save folder of an entry under the fork root,
// bis/user/save/<SaveDataId>/0, with the given files (relative '/' path to
// content), and returns the folder. It does not touch the index.
func RyujinxSave(t testing.TB, root string, e IndexEntry, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(root, "bis", "user", "save", imkvdb.SaveDataDir(e.SaveDataID), "0")
	writeFiles(t, dir, files)
	return dir
}

// EdenAltRoot is the folder under an Eden root that holds the profiles of
// its second layout.
const EdenAltRoot = "nand/user/save/account"

// EdenRawProfile returns the folder name of a profile in the second layout
// of Eden (uuid.RawString: the 16 bytes in memory order, lower case) from
// its name in the main layout (the same bytes in reverse order, upper case).
func EdenRawProfile(t testing.TB, profile string) string {
	t.Helper()
	b, err := hex.DecodeString(profile)
	if err != nil || len(b) != 16 {
		t.Fatalf("profile %q is not 32 hex digits", profile)
	}
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return strings.ToLower(hex.EncodeToString(b))
}

// EdenAltSave writes a save folder of the second layout of Eden,
// appdata/<emulator>/nand/user/save/account/<raw profile>/<title>/0, for a
// profile given in the form of the main layout, and returns the folder.
func EdenAltSave(t testing.TB, appdata, emulator, profile, title string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(appdata, emulator, filepath.FromSlash(EdenAltRoot), EdenRawProfile(t, profile), title, "0")
	writeFiles(t, dir, files)
	return dir
}

// writeFiles creates dir and writes files in it.
func writeFiles(t testing.TB, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
