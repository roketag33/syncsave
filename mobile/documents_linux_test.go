package mobile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/roketag33/syncsave/internal/core/adapters"
	"github.com/roketag33/syncsave/internal/core/detect"
	"github.com/roketag33/syncsave/internal/core/savefs/conform"
	"github.com/roketag33/syncsave/internal/synthtest"
)

// fakeDocuments serves a folder as the Kotlin driver does: descriptors, and
// errors that only carry a message.
type fakeDocuments struct{ root string }

func (d fakeDocuments) at(p string) string { return filepath.Join(d.root, filepath.FromSlash(p)) }

func message(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, os.ErrNotExist):
		return errors.New("absent: no such document")
	}
	return errors.New("failed: " + err.Error())
}

func (d fakeDocuments) List(p string, into *Listing) error {
	entries, err := os.ReadDir(d.at(p))
	if err != nil {
		return message(err)
	}
	for i := len(entries) - 1; i >= 0; i-- { // a provider gives no order
		fi, err := entries[i].Info()
		if err != nil {
			return message(err)
		}
		into.Add(entries[i].Name(), entries[i].IsDir(), fi.Size(), fi.ModTime().UnixMilli())
	}
	return nil
}

func descriptor(f *os.File, err error) (int32, error) {
	if err != nil {
		return -1, message(err)
	}
	defer f.Close()
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	return int32(fd), message(err)
}

func (d fakeDocuments) OpenRead(p string) (int32, error) { return descriptor(os.Open(d.at(p))) }

func (d fakeDocuments) Create(p string) (int32, error) {
	return descriptor(os.OpenFile(d.at(p), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644))
}

func (d fakeDocuments) CreateFolder(p string) error { return message(os.Mkdir(d.at(p), 0o755)) }

func (d fakeDocuments) Rename(from, to string) error {
	if _, err := os.Lstat(d.at(to)); err == nil {
		return errors.New("failed: the name is in use")
	}
	return message(os.Rename(d.at(from), d.at(to)))
}

func (d fakeDocuments) Delete(p string) error { return message(os.Remove(d.at(p))) }

func (d fakeDocuments) Identify(p string) (string, error) { return d.at(p), nil }

func fakeTarget(t *testing.T) *conform.Target {
	d := fakeDocuments{root: t.TempDir()}
	return &conform.Target{FS: FS(d), Root: "/", Local: t.TempDir(), Logf: t.Logf,
		Outside: func(name string, data []byte) error { return os.WriteFile(d.at(name), data, 0o644) }}
}

func TestDocumentsConform(t *testing.T) {
	target := fakeTarget(t)
	for _, c := range conform.Cases() {
		t.Run(c.Name, func(t *testing.T) {
			if err := c.Run(target); err != nil {
				t.Error(err)
			}
		})
	}
	for _, kind := range []string{conform.KindFolder, conform.KindFile} {
		if err := errors.Join(conform.Crash(target, kind), conform.Random(target, kind, 1, 100)); err != nil {
			t.Error(err)
		}
	}
}

// Detection finds in an authorised folder the saves it finds on the file
// system, under the same keys (AD-08).
func TestDetectInDocuments(t *testing.T) {
	appdata := t.TempDir()
	synthtest.EdenAndLichii(t, appdata)
	catalog, err := adapters.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	host, err := detect.Detect(catalog, detect.Env{OS: "linux", ManualRoots: map[string]string{"eden": filepath.Join(appdata, "eden")}})
	if err != nil {
		t.Fatal(err)
	}
	docs, err := detect.Detect(catalog, detect.Env{OS: "android", FS: FS(fakeDocuments{root: filepath.Join(appdata, "eden")}), ManualRoots: map[string]string{"eden": "/"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(host.Emulators) != 1 || len(docs.Emulators) != 1 || len(host.Emulators[0].Saves) == 0 {
		t.Fatalf("found %+v and %+v", host, docs)
	}
	want, got := host.Emulators[0].Saves, docs.Emulators[0].Saves
	if len(want) != len(got) {
		t.Fatalf("%d saves, want %d", len(got), len(want))
	}
	for i := range want {
		if want[i].Key != got[i].Key || want[i].ProfileID != got[i].ProfileID {
			t.Errorf("save %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A listing that names two entries alike, or an entry outside the folder,
// is refused whole.
func TestListingRefused(t *testing.T) {
	for _, names := range [][]string{{"a", "a"}, {"../a"}, {""}, {".."}, {"a/b"}} {
		if _, err := FS(listed(names)).ReadDir("/"); err == nil {
			t.Errorf("%q accepted", names)
		}
	}
}

type listed []string

func (l listed) List(_ string, into *Listing) error {
	for _, n := range l {
		into.Add(n, false, 0, 0)
	}
	return nil
}
func (listed) OpenRead(string) (int32, error)  { return -1, errors.New("unused") }
func (listed) Create(string) (int32, error)    { return -1, errors.New("unused") }
func (listed) CreateFolder(string) error       { return errors.New("unused") }
func (listed) Rename(string, string) error     { return errors.New("unused") }
func (listed) Delete(string) error             { return errors.New("unused") }
func (listed) Identify(string) (string, error) { return "", errors.New("unused") }
