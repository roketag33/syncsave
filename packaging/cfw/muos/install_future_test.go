package muos

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"testing"
)

// A console updates by itself: the first published version must accept the
// packages of every later one, whatever files they add or drop.

// future returns the entries of a package made after this binary: the files
// named by without are gone, and more are there that this binary does not
// know, some of them at places it must never write.
func future(t *testing.T, bin []byte, without ...string) []File {
	t.Helper()
	files, err := Files(Options{Binary: bin, Version: "0.3.0", ServerURL: "https://saves.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	files = slices.DeleteFunc(files, func(f File) bool { return slices.Contains(without, f.Name) })
	return append(files,
		File{Name: AppDir + "/hooks/other-wrapper.sh", Mode: 0o755, Data: []byte("#!/bin/sh")},
		File{Name: AppDir + "/glyph/syncsave.png", Mode: 0o644, Data: []byte("png")},
		File{Name: AppDir + "/state/state.json", Mode: 0o644, Data: []byte("{}")},
		File{Name: AppDir + "/" + Journal, Mode: 0o644, Data: []byte("syncsave")},
		File{Name: AppDir + "/syncsave.new", Mode: 0o755, Data: []byte("other")},
		File{Name: "mnt/sdcard/saves/game.srm", Mode: 0o644, Data: []byte("other save")},
		File{Name: "etc/init.d/syncsave", Mode: 0o755, Data: []byte("x")},
	)
}

// optionalEntries are the entries a later package may do without.
var optionalEntries = []string{
	AppDir + "/mux_launch.sh", AppDir + "/syncsave.conf", AppDir + "/hooks/retroarch-wrapper.sh",
	AppDir + "/hooks/halt-wrapper.sh", InitScript,
}

// replaced returns the card before once files are installed on c: the known
// files of the package but the edited configuration are new, the rest is as
// it was.
func (c *console) replaced(before map[string]string, files []File) map[string]string {
	want := maps.Clone(before)
	for _, f := range files {
		if _, known := c.oldFiles[f.Name]; known && f.Name != AppDir+"/"+confName {
			want[f.Name] = string(f.Data)
		}
	}
	return want
}

// The known files of the package are replaced, those it does not hold stay
// as they were, the unknown ones are never written, and nothing else changes
// (INV-3): for each optional file gone alone, and for all of them at once.
func TestInstallTakesAPackageOfTheFuture(t *testing.T) {
	cases := map[string][]string{"none gone": nil, "all gone": optionalEntries}
	for _, name := range optionalEntries {
		cases[name+" gone"] = []string{name}
	}
	newBin := arm64Binary("daemon 0.3.0")
	for label, without := range cases {
		c := newConsole(t)
		files := future(t, newBin, without...)
		pkg := c.writePackage(t, zipOf(t, files))
		want := c.replaced(snapshot(t, c.root), files)
		want[AppDir+"/"+OldBinary] = string(c.oldBin)

		if err := Install(c.app, pkg, "0.3.0"); err != nil {
			t.Errorf("%s: Install: %v", label, err)
			continue
		}
		got := snapshot(t, c.root)
		for p := range got {
			if w, ok := want[p]; !ok || got[p] != w {
				t.Errorf("%s: %s = %q, want %q (expected there: %v)", label, p, got[p], w, ok)
			}
		}
		for p := range want {
			if _, ok := got[p]; !ok {
				t.Errorf("%s: %s is gone", label, p)
			}
		}
	}
}

// Coupure: an installation of such a package stopped at any step, then
// Recover, leaves the files it replaces all old or all new, and the others
// as they were.
func TestInstallCutOnAPackageOfTheFuture(t *testing.T) {
	files := future(t, arm64Binary("daemon 0.3.0"), AppDir+"/hooks/halt-wrapper.sh", InitScript)
	t.Cleanup(func() { fault = nil })

	var steps []string
	fault = func(s string) error { steps = append(steps, s); return nil }
	whole := newConsole(t)
	err := Install(whole.app, whole.writePackage(t, zipOf(t, files)), "0.3.0")
	fault = nil
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !slices.Contains(steps, "journal") {
		t.Fatalf("steps %q", steps)
	}
	committed := false
	for _, cut := range steps {
		committed = committed || cut == "journal"
		c := newConsole(t)
		pkg := c.writePackage(t, zipOf(t, files))
		want := snapshot(t, c.root)
		if committed {
			want = c.replaced(want, files)
		}
		fault = func(s string) error {
			if s == cut {
				return errCut
			}
			return nil
		}
		err := Install(c.app, pkg, "0.3.0")
		fault = nil
		if !errors.Is(err, errCut) {
			t.Fatalf("cut after %s: Install = %v", cut, err)
		}
		if err := Recover(c.app); err != nil {
			t.Fatalf("cut after %s: Recover = %v", cut, err)
		}
		got := snapshot(t, c.root)
		// Before the commit, the copy of the old binary may be there or not.
		delete(got, AppDir+"/"+OldBinary)
		if !maps.Equal(got, want) {
			t.Errorf("cut after %s: the files are neither all old nor all new", cut)
		}
	}
}

// The unknown entries keep the bounds of the others: size, number, one
// regular file by clean relative name. Nothing is written otherwise.
func TestUnknownEntriesAreBounded(t *testing.T) {
	bin := arm64Binary("daemon 0.3.0")
	many := future(t, bin)
	for i := len(many); i < maxEntries; i++ {
		many = append(many, File{Name: fmt.Sprintf("%s/extra/%d", AppDir, i), Mode: 0o644})
	}
	c := newConsole(t)
	if err := Install(c.app, c.writePackage(t, zipOf(t, many)), "0.3.0"); err != nil {
		t.Errorf("%d entries: Install = %v", len(many), err)
	}

	with := func(f ...File) []byte { return zipOf(t, append(future(t, bin), f...)) }
	extra := File{Name: AppDir + "/extra", Mode: 0o644, Data: []byte("x")}
	cases := map[string][]byte{
		"too many entries": zipOf(t, append(slices.Clone(many), extra)),
		"repeated":         with(extra, extra),
		"symbolic link":    with(File{Name: extra.Name, Mode: fs.ModeSymlink | 0o777, Data: []byte("/etc/passwd")}),
		"folder":           with(File{Name: extra.Name + "/", Mode: fs.ModeDir | 0o755}),
		"absolute name":    with(File{Name: "/etc/passwd", Mode: 0o644}),
		"name climbing up": with(File{Name: AppDir + "/../extra", Mode: 0o644}),
		"backslash":        with(File{Name: AppDir + "/.." + string(rune(0x5C)) + "extra", Mode: 0o644}),
		"too large":        oversized(t, extra.Name),
	}
	for name, data := range cases {
		c := newConsole(t)
		pkg := c.writePackage(t, data)
		before := snapshot(t, c.root)
		if err := Install(c.app, pkg, "0.3.0"); !errors.Is(err, ErrInvalidPackage) {
			t.Errorf("%s: Install = %v, want ErrInvalidPackage", name, err)
		}
		if !maps.Equal(before, snapshot(t, c.root)) {
			t.Errorf("%s: files written", name)
		}
	}
}

// oversized returns a valid package with one more entry, name, whose header
// announces one byte more than the bound.
func oversized(t *testing.T, name string) []byte {
	t.Helper()
	files := future(t, arm64Binary("daemon 0.3.0"))
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.Name, Method: zip.Deflate}
		h.SetMode(f.Mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.Data); err != nil {
			t.Fatal(err)
		}
	}
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, UncompressedSize64: maxEntryBytes + 1}
	h.SetMode(0o644)
	if _, err := zw.CreateRaw(h); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
