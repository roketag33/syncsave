package releases_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/server/releases"
)

// file returns the manifest entry of content.
func file(kind, target, name string, content []byte) releasesign.File {
	sum := sha256.Sum256(content)
	return releasesign.File{Kind: kind, Target: target, Name: name, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
}

// publish writes into dir the envelope of a manifest naming files, signed
// by a key made in memory, and returns it. The binaries are not written.
func publish(t *testing.T, dir string, files ...releasesign.File) []byte {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	env, err := releasesign.Sign(releasesign.Manifest{Format: releasesign.ManifestFormat, Version: "0.3.0", Files: files}, priv)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, releasesign.ManifestFileName), env)
	return env
}

func write(t *testing.T, name string, content []byte) {
	t.Helper()
	if err := os.WriteFile(name, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

var (
	daemonBytes  = []byte("daemon 0.3.0 for linux\n")
	desktopBytes = []byte("installer 0.3.0 for windows\x00\xff")
)

// release publishes a daemon and a desktop file in a new folder.
func release(t *testing.T) (dir string, env []byte) {
	t.Helper()
	dir = t.TempDir()
	env = publish(t, dir,
		file(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, "syncsave-0.3.0-linux-amd64", daemonBytes),
		file(releasesign.KindDesktop, releasesign.TargetWindowsAMD64, "SyncSave_0.3.0_x64-setup.exe", desktopBytes))
	write(t, filepath.Join(dir, "syncsave-0.3.0-linux-amd64"), daemonBytes)
	write(t, filepath.Join(dir, "SyncSave_0.3.0_x64-setup.exe"), desktopBytes)
	return dir, env
}

// read opens name and returns its size and bytes.
func read(t *testing.T, d *releases.Dir, name string) (int64, []byte, error) {
	t.Helper()
	f, size, err := d.Open(context.Background(), name)
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return size, b, nil
}

func notFound(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, releases.ErrNotFound) {
		t.Errorf("%s: %v, want ErrNotFound", what, err)
	}
}

// E04-REQ-30: the manifest is returned byte for byte, and each file it
// names with its size.
func TestManifestAndFiles(t *testing.T) {
	dir, env := release(t)
	d := releases.New(dir)
	got, err := d.Manifest(context.Background())
	if err != nil || !bytes.Equal(got, env) {
		t.Fatalf("Manifest: %d bytes, %v; want the %d published bytes", len(got), err, len(env))
	}
	for name, want := range map[string][]byte{
		"syncsave-0.3.0-linux-amd64":   daemonBytes,
		"SyncSave_0.3.0_x64-setup.exe": desktopBytes,
	} {
		size, b, err := read(t, d, name)
		if err != nil || size != int64(len(want)) || !bytes.Equal(b, want) {
			t.Errorf("%s: size %d, %q, %v; want %d bytes %q", name, size, b, err, len(want), want)
		}
	}
	// The file is seekable, for the requests of a range.
	f, _, err := d.Open(context.Background(), "syncsave-0.3.0-linux-amd64")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Seek(7, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(f); !bytes.Equal(b, daemonBytes[7:]) {
		t.Errorf("after a seek: %q", b)
	}
}

// E04-REQ-30: nothing published, an unknown name, a name the manifest does
// not hold or whose file is missing: ErrNotFound.
func TestNotFound(t *testing.T) {
	ctx := context.Background()

	missing := releases.New(filepath.Join(t.TempDir(), "absent"))
	_, err := missing.Manifest(ctx)
	notFound(t, "no folder: manifest", err)
	_, _, err = missing.Open(ctx, "syncsave-0.3.0-linux-amd64")
	notFound(t, "no folder: file", err)

	emptyDir := t.TempDir()
	write(t, filepath.Join(emptyDir, "syncsave-0.3.0-linux-amd64"), daemonBytes)
	empty := releases.New(emptyDir)
	_, err = empty.Manifest(ctx)
	notFound(t, "no manifest: manifest", err)
	_, _, err = empty.Open(ctx, "syncsave-0.3.0-linux-amd64")
	notFound(t, "no manifest: file", err)

	dir, _ := release(t)
	write(t, filepath.Join(dir, "notes.txt"), []byte("left here"))
	d := releases.New(dir)
	for _, name := range []string{
		"notes.txt",                  // in the folder, not in the manifest
		releasesign.ManifestFileName, // the envelope is served by its own route
		"", ".", "..", "../etc/passwd", "a/b", `a\b`, ".hidden",
		"syncsave-0.3.0-linux-amd64/", "/syncsave-0.3.0-linux-amd64",
	} {
		_, _, err := read(t, d, name)
		notFound(t, "name "+name, err)
	}

	// Named by the manifest, but missing or not a regular file.
	if err := os.Remove(filepath.Join(dir, "syncsave-0.3.0-linux-amd64")); err != nil {
		t.Fatal(err)
	}
	_, _, err = read(t, d, "syncsave-0.3.0-linux-amd64")
	notFound(t, "missing file", err)
	if err := os.Mkdir(filepath.Join(dir, "syncsave-0.3.0-linux-amd64"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, err = read(t, d, "syncsave-0.3.0-linux-amd64")
	notFound(t, "folder named by the manifest", err)

	// A manifest that does not read names no file; its bytes are still
	// returned as they are (the Daemon refuses them).
	broken := t.TempDir()
	write(t, filepath.Join(broken, releasesign.ManifestFileName), []byte(`{"format":"other"}`))
	write(t, filepath.Join(broken, "syncsave-0.3.0-linux-amd64"), daemonBytes)
	b := releases.New(broken)
	if got, err := b.Manifest(ctx); err != nil || string(got) != `{"format":"other"}` {
		t.Errorf("broken manifest: %q, %v", got, err)
	}
	_, _, err = read(t, b, "syncsave-0.3.0-linux-amd64")
	notFound(t, "broken manifest: file", err)

	// manifest.json that is a folder.
	odd := t.TempDir()
	if err := os.Mkdir(filepath.Join(odd, releasesign.ManifestFileName), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = releases.New(odd).Manifest(ctx)
	notFound(t, "manifest.json is a folder", err)
}

// A manifest.json larger than the bound is an error, not an absence, and
// the error names no path.
func TestManifestTooLarge(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, releasesign.ManifestFileName), bytes.Repeat([]byte(" "), releasesign.MaxEnvelopeBytes+1))
	d := releases.New(dir)
	_, err := d.Manifest(context.Background())
	if err == nil || errors.Is(err, releases.ErrNotFound) {
		t.Fatalf("Manifest: %v, want an error other than ErrNotFound", err)
	}
	if strings.Contains(err.Error(), dir) {
		t.Errorf("the error names the folder: %v", err)
	}
	if _, _, err := d.Open(context.Background(), "syncsave-0.3.0-linux-amd64"); err == nil || errors.Is(err, releases.ErrNotFound) {
		t.Errorf("Open: %v, want an error other than ErrNotFound", err)
	}
}

// E04-REQ-30: a symbolic link that leads out of the folder is never
// followed, even when the manifest names it; a link inside the folder is.
func TestLinksStayInTheFolder(t *testing.T) {
	outside := t.TempDir()
	secret := []byte("a file outside the release folder")
	write(t, filepath.Join(outside, "secret"), secret)
	write(t, filepath.Join(outside, releasesign.ManifestFileName), []byte("{}"))

	dir := t.TempDir()
	publish(t, dir,
		file(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, "escape", secret),
		file(releasesign.KindDesktop, releasesign.TargetLinuxAMD64, "relative", secret),
		file(releasesign.KindDaemon, releasesign.TargetWindowsAMD64, "inside", daemonBytes))
	write(t, filepath.Join(dir, "real"), daemonBytes)
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "escape")); err != nil {
		t.Skipf("cannot make a symbolic link here: %v", err)
	}
	if err := os.Symlink(filepath.Join("..", filepath.Base(outside), "secret"), filepath.Join(dir, "relative")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(dir, "inside")); err != nil {
		t.Fatal(err)
	}
	d := releases.New(dir)
	_, b, err := read(t, d, "escape")
	notFound(t, "absolute link out of the folder", err)
	if bytes.Equal(b, secret) {
		t.Error("the file outside the folder was served")
	}
	_, _, err = read(t, d, "relative")
	notFound(t, "relative link out of the folder", err)
	if size, b, err := read(t, d, "inside"); err != nil || size != int64(len(daemonBytes)) || !bytes.Equal(b, daemonBytes) {
		t.Errorf("link inside the folder: size %d, %q, %v", size, b, err)
	}

	// manifest.json itself as a link out of the folder.
	linked := t.TempDir()
	if err := os.Symlink(filepath.Join(outside, releasesign.ManifestFileName), filepath.Join(linked, releasesign.ManifestFileName)); err != nil {
		t.Fatal(err)
	}
	_, err = releases.New(linked).Manifest(context.Background())
	notFound(t, "manifest.json linked out of the folder", err)
}

func TestCanceledContext(t *testing.T) {
	dir, _ := release(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := releases.New(dir)
	if _, err := d.Manifest(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Manifest: %v", err)
	}
	if _, _, err := d.Open(ctx, "syncsave-0.3.0-linux-amd64"); !errors.Is(err, context.Canceled) {
		t.Errorf("Open: %v", err)
	}
}

// Story 4.7: Published returns a release whose signature a trusted key
// matches, with the files the folder holds at the size of the manifest.
func TestPublished(t *testing.T) {
	ctx := context.Background()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keys := releasesign.NewKeySet(pub)
	dir := t.TempDir()
	d := releases.New(dir)
	if _, err := d.Published(ctx, keys); !errors.Is(err, releases.ErrNotFound) {
		t.Errorf("empty folder: %v, want ErrNotFound", err)
	}
	if _, err := releases.New(filepath.Join(dir, "none")).Published(ctx, keys); !errors.Is(err, releases.ErrNotFound) {
		t.Errorf("no folder: %v, want ErrNotFound", err)
	}

	content := []byte("a file of eighteen")
	m := releasesign.Manifest{Format: releasesign.ManifestFormat, Version: "0.3.0", Files: []releasesign.File{
		file(releasesign.KindDecky, releasesign.TargetLinuxAMD64, "plugin.zip", content),
		file(releasesign.KindDesktop, releasesign.TargetLinuxAMD64, "absent", content),
		file(releasesign.KindDesktop, releasesign.TargetWindowsAMD64, "short", content),
		file(releasesign.KindMuOS, releasesign.TargetLinuxARM64, "long", content),
		file(releasesign.KindDaemon, releasesign.TargetLinuxAMD64, "folder", content),
	}}
	env, err := releasesign.Sign(m, priv)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, releasesign.ManifestFileName), env)
	write(t, filepath.Join(dir, "plugin.zip"), content)
	write(t, filepath.Join(dir, "short"), content[:4])
	write(t, filepath.Join(dir, "long"), append(bytes.Clone(content), 'x'))
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := d.Published(ctx, keys)
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != "0.3.0" || len(p.Files) != 1 || p.Files[0] != m.Files[0] {
		t.Errorf("Published = %+v, want plugin.zip alone", p)
	}
	if got := strings.Join(p.Missing, " "); got != "absent folder long short" {
		t.Errorf("Missing = %q", got)
	}
	// E04-REQ-121: the public route serves the new kind.
	if _, b, err := read(t, d, "plugin.zip"); err != nil || !bytes.Equal(b, content) {
		t.Errorf("Open(plugin.zip) = %q, %v", b, err)
	}

	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		keys *releasesign.KeySet
		code string
	}{
		"unknown key": {releasesign.NewKeySet(otherPub), releasesign.CodeUntrustedKey},
		"no key":      {releasesign.NewKeySet(), releasesign.CodeNoTrustedKey},
		"nil keys":    {nil, releasesign.CodeNoTrustedKey},
	} {
		p, err := d.Published(ctx, c.keys)
		if releasesign.CodeOf(err) != c.code || p.Version != "" || p.Files != nil {
			t.Errorf("%s: %+v, %v; want code %s and nothing", name, p, err, c.code)
		}
	}
}
