// Package synthtest builds synthetic emulator folders for tests. The layout
// is the one of Eden and Lichii (nand/user/save/0000000000000000/<profile>/
// <TitleID>/); profile ids, TitleIDs and contents are invented. Tests never
// copy real save folders: a real emulator folder also holds keys (INV-2).
package synthtest

import (
	"os"
	"path/filepath"
	"testing"
)

// Invented profile ids and TitleIDs.
const (
	ProfileA = "6A0F3C2E9B1D4E7F8A5C3B2D1E0F9A8B"
	ProfileB = "11223344556677889900AABBCCDDEEFF"
	// TitleA and TitleB start with 04 like the two Switch 2 titles of the
	// founder; the digits are invented.
	TitleA = "0400000000AB1000"
	TitleB = "0400000000CD2000"
)

// SaveRoot is the folder under an emulator root that holds the profiles.
const SaveRoot = "nand/user/save/0000000000000000"

// SwitchSave writes a save folder appdata/<emulator>/nand/user/save/
// 0000000000000000/<profile>/<title>/ with the given files (relative '/'
// path to content) and returns the folder.
func SwitchSave(t testing.TB, appdata, emulator, profile, title string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(appdata, emulator, filepath.FromSlash(SaveRoot), profile, title)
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
	return dir
}

// EdenAndLichii builds the founder's case under appdata: Eden and Lichii
// with the same profile and the same two TitleIDs, and identical contents.
func EdenAndLichii(t testing.TB, appdata string) {
	t.Helper()
	for _, emu := range []string{"eden", "lichii"} {
		SwitchSave(t, appdata, emu, ProfileA, TitleA, map[string]string{
			"save.bin":        "progress of game A",
			"meta/system.dat": "game A metadata",
		})
		SwitchSave(t, appdata, emu, ProfileA, TitleB, map[string]string{
			"save.bin": "progress of game B",
		})
	}
}

// Env returns a Getenv that knows only APPDATA.
func Env(appdata string) func(string) string {
	return func(key string) string {
		if key == "APPDATA" {
			return appdata
		}
		return ""
	}
}
