package muos

// Installation of a verified muOS package on the console (story 6.4).
//
// The Daemon of the console downloads the .muxzip named by the signed
// manifest, checks its size and its SHA-256 (package releasesign), then
// calls Install. Install checks the content of the package before it writes
// anything (a later package may hold more files, or fewer: see
// readPackage), then replaces the files of the application folder by a
// transaction of renames that a power cut at any instant leaves with the
// old version or the new one, whole:
//
//  1. Recover finishes or undoes an earlier transaction;
//  2. every known entry of the package but syncsave.conf (written only when
//     it is absent: the player may have edited it) goes to <dest>.new,
//     synced;
//  3. the binary in place is copied to syncsave.old (a temporary file,
//     synced, then renamed), unless it is the new binary already: the
//     shell scripts put it back if the binary ever goes missing or empty;
//  4. the journal .update-commit, written whole by a rename, lists the
//     entries: it is the commit point;
//  5. each <dest>.new is renamed to <dest>, the binary last;
//  6. the journal is removed.
//
// Recover, run by the Daemon at start and before each installation,
// finishes the renames when the journal is there and removes the .new
// files left otherwise. Nothing outside the files this binary knows is ever
// written: neither the state folder (state.json, the vault, the queue),
// nor run/, nor syncsave.conf once it exists, nor any save folder (INV-3).

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// Journal is the commit journal of an installation, in the application
	// folder: present, the renames it lists must be finished.
	Journal = ".update-commit"
	// OldBinary is the copy of the binary in place before the last
	// installation, in the application folder.
	OldBinary = "syncsave.old"
	// binaryName is the Daemon in the application folder.
	binaryName = "syncsave"
	// confName is the configuration of the package, kept once it exists.
	confName = "syncsave.conf"
	// versionName holds the version of the package.
	versionName = "VERSION"
	// newSuffix marks a file of the package written, not yet in place.
	newSuffix = ".new"
	// tmpSuffix marks a file being written before its rename.
	tmpSuffix = ".tmp"
	// initRel is the boot hook, relative to the application folder.
	// [HYPOTHÈSE : the application folder lies two levels under the MUOS
	// folder, whose init folder holds the boot hooks, as AppDir and
	// InitScript say; the hook is replaced only when that folder exists.]
	initRel = "../../init/syncsave-init.sh"
)

// Bounds of a package, unknown entries included.
const (
	// maxEntryBytes bounds one entry of a package once inflated.
	maxEntryBytes = 256 << 20
	// maxEntries bounds the entries of a package.
	maxEntries = 256
)

// required are the entries without which the new version cannot start, or
// cannot be checked: the binary and VERSION. Any other entry may be absent
// from a later package.
var required = []string{AppDir + "/" + binaryName, AppDir + "/" + versionName}

// ErrInvalidPackage is the cause of every refusal of the content of a
// package: a required entry missing, an entry repeated, malformed or too
// large, too many entries, a VERSION other than the version of the manifest,
// or a binary that is not an ELF executable for arm64. Nothing is written
// then.
var ErrInvalidPackage = errors.New("muos: invalid package")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPackage, fmt.Sprintf(format, args...))
}

// fault, set by the tests only, is called after each step of Install; an
// error stops Install there, as a power cut would.
var fault func(step string) error

func step(name string) error {
	if fault == nil {
		return nil
	}
	return fault(name)
}

// entry is one file of the package and its place on the console.
type entry struct {
	// name is the name of the entry in the archive.
	name string
	// rel is its path relative to the application folder, with slashes.
	rel  string
	mode fs.FileMode
}

// entries returns the files of a package, in archive order, as Files
// builds them: the list of Files is the only one.
func entries() []entry {
	files, err := Files(Options{Binary: []byte{0}, Version: "0", ServerURL: "https://localhost"})
	if err != nil {
		panic("muos: " + err.Error())
	}
	out := make([]entry, 0, len(files))
	for _, f := range files {
		rel := strings.TrimPrefix(f.Name, AppDir+"/")
		if f.Name == InitScript {
			rel = initRel
		}
		out = append(out, entry{name: f.Name, rel: rel, mode: f.Mode})
	}
	return out
}

// dest is the path of rel in appDir.
func dest(appDir, rel string) string {
	return filepath.Join(appDir, filepath.FromSlash(rel))
}

// CheckBinary checks that data is an ELF executable for arm64, the system
// of the console: 64 bits, little endian, an executable or a
// position-independent one, machine AArch64.
func CheckBinary(data []byte) error {
	const (
		elfClass64  = 2
		elfDataLSB  = 1
		elfExec     = 2
		elfDyn      = 3
		elfAArch64  = 183
		elfHdrBytes = 64
	)
	if len(data) < elfHdrBytes || !bytes.HasPrefix(data, []byte("\x7fELF")) {
		return invalid("the binary is not an ELF file")
	}
	if data[4] != elfClass64 || data[5] != elfDataLSB {
		return invalid("the binary is not a 64-bit little-endian ELF file")
	}
	if t := binary.LittleEndian.Uint16(data[16:]); t != elfExec && t != elfDyn {
		return invalid("the binary is not an executable")
	}
	if m := binary.LittleEndian.Uint16(data[18:]); m != elfAArch64 {
		return invalid("the binary is not built for arm64")
	}
	return nil
}

// validEntryName reports whether name is a clean relative path with slashes:
// no "..", no leading nor trailing slash, no backslash.
func validEntryName(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsRune(name, 0x5C)
}

// readPackage reads and checks the package at pkg, and returns the content
// of each entry this binary knows (those of Files) by name.
//
// A console updates by itself and has no other way: the rules must let in
// the packages of versions made after this binary. Only the required entries
// must be there; a known entry that is absent is left out of the result, and
// Install keeps the file in place. An unknown entry is ignored: it is never
// inflated nor written, the new version brings what it needs from its own
// binary. Every entry, unknown ones included, appears once, is a regular
// file under a clean relative name and announces maxEntryBytes at most;
// there are maxEntries at most. VERSION equals version and the binary is
// built for arm64.
func readPackage(pkg, version string) (map[string][]byte, error) {
	zr, err := zip.OpenReader(pkg)
	if err != nil {
		return nil, invalid("not a zip archive")
	}
	defer zr.Close()
	if len(zr.File) > maxEntries {
		return nil, invalid("%d entries, at most %d", len(zr.File), maxEntries)
	}
	known := map[string]bool{}
	for _, e := range entries() {
		known[e.name] = true
	}
	seen := map[string]bool{}
	got := map[string][]byte{}
	for _, f := range zr.File {
		switch {
		case !validEntryName(f.Name):
			return nil, invalid("entry %q has an invalid name", f.Name)
		case seen[f.Name]:
			return nil, invalid("entry %q is repeated", f.Name)
		case !f.Mode().IsRegular():
			return nil, invalid("entry %q is not a regular file", f.Name)
		case f.UncompressedSize64 > maxEntryBytes:
			return nil, invalid("entry %q is too large", f.Name)
		}
		seen[f.Name] = true
		if !known[f.Name] {
			continue
		}
		data, err := inflate(f)
		if err != nil {
			return nil, err
		}
		got[f.Name] = data
	}
	for _, name := range required {
		if got[name] == nil {
			return nil, invalid("entry %q is missing", name)
		}
	}
	if v := strings.TrimSpace(string(got[AppDir+"/"+versionName])); v != version {
		return nil, invalid("VERSION %q is not the version of the manifest", v)
	}
	if err := CheckBinary(got[AppDir+"/"+binaryName]); err != nil {
		return nil, err
	}
	return got, nil
}

// inflate inflates one entry, at most maxEntryBytes; an empty entry gives
// an empty, non-nil slice.
func inflate(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, invalid("entry %q cannot be read", f.Name)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxEntryBytes+1))
	if err != nil {
		return nil, invalid("entry %q cannot be read", f.Name)
	}
	if len(data) > maxEntryBytes {
		return nil, invalid("entry %q is too large", f.Name)
	}
	if data == nil {
		data = []byte{}
	}
	return data, nil
}

// Install replaces the files of the application folder appDir by those of
// the verified package at pkg, of the given version (the version of the
// signed manifest). The content is checked before anything is written
// (ErrInvalidPackage). A failure or a cut at any step leaves, once Recover
// has run, every file of the package old or every file new; a file the
// package does not hold is left as it is.
func Install(appDir, pkg, version string) error {
	if err := Recover(appDir); err != nil {
		return err
	}
	content, err := readPackage(pkg, version)
	if err != nil {
		return err
	}

	// The entries to write, the binary last. A known entry that the package
	// does not hold keeps the file in place.
	var plan []entry
	var bin *entry
	for _, e := range entries() {
		if _, ok := content[e.name]; !ok {
			continue
		}
		switch {
		case e.rel == initRel:
			if fi, err := os.Stat(filepath.Dir(dest(appDir, e.rel))); err != nil || !fi.IsDir() {
				continue
			}
		case e.rel == confName:
			if _, err := os.Lstat(dest(appDir, e.rel)); err == nil {
				continue
			}
		case e.rel == binaryName:
			b := e
			bin = &b
			continue
		}
		plan = append(plan, e)
	}
	plan = append(plan, *bin)

	// 2. The new files beside the old ones.
	for _, e := range plan {
		p := dest(appDir, e.rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fmt.Errorf("muos: the folder of a file cannot be created: %w", pathless(err))
		}
		if err := writeSynced(p+newSuffix, content[e.name], e.mode); err != nil {
			return err
		}
		if err := step("new:" + e.rel); err != nil {
			return err
		}
	}

	// 3. The binary in place, kept as syncsave.old. A binary in place equal
	// to the new one (the same version installed again, after a cut or by
	// a Daemon run from syncsave.old) is not copied: syncsave.old keeps the
	// binary of the previous version, the only one known to run.
	binPath := dest(appDir, binaryName)
	if old, err := os.ReadFile(binPath); err == nil && len(old) > 0 && !bytes.Equal(old, content[bin.name]) {
		oldPath := dest(appDir, OldBinary)
		if err := writeSynced(oldPath+tmpSuffix, old, 0o755); err != nil {
			return err
		}
		if err := os.Rename(oldPath+tmpSuffix, oldPath); err != nil {
			return fmt.Errorf("muos: the old binary cannot be kept: %w", pathless(err))
		}
		syncDir(appDir)
	}
	if err := step("old"); err != nil {
		return err
	}

	// 4. The journal: the commit point.
	var journal strings.Builder
	for _, e := range plan {
		journal.WriteString(e.rel + "\n")
	}
	jPath := dest(appDir, Journal)
	if err := writeSynced(jPath+tmpSuffix, []byte(journal.String()), 0o644); err != nil {
		return err
	}
	if err := os.Rename(jPath+tmpSuffix, jPath); err != nil {
		return fmt.Errorf("muos: the journal cannot be written: %w", pathless(err))
	}
	syncDir(appDir)
	if err := step("journal"); err != nil {
		return err
	}

	// 5 and 6. The renames, then the journal goes.
	rels := make([]string, len(plan))
	for i, e := range plan {
		rels[i] = e.rel
	}
	return commit(appDir, rels, step)
}

// commit renames each <dest>.new of rels to <dest>, in order, then removes
// the journal. A .new already renamed is skipped, so that commit can run
// again after a cut.
func commit(appDir string, rels []string, after func(string) error) error {
	for _, rel := range rels {
		p := dest(appDir, rel)
		if _, err := os.Lstat(p + newSuffix); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.Rename(p+newSuffix, p); err != nil {
			return fmt.Errorf("muos: a new file cannot take its place: %w", pathless(err))
		}
		syncDir(filepath.Dir(p))
		if err := after("rename:" + rel); err != nil {
			return err
		}
	}
	if err := os.Remove(dest(appDir, Journal)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("muos: the journal cannot be removed: %w", pathless(err))
	}
	syncDir(appDir)
	return nil
}

// Pending reports whether the journal of an installation is in appDir: a
// cut stopped the renames after the commit point, and Recover will finish
// them. The Daemon that finds it at start runs an old binary beside new
// files: once Recover has run, it runs the installed binary instead.
func Pending(appDir string) bool {
	_, err := os.Lstat(dest(appDir, Journal))
	return err == nil
}

// Recover finishes or undoes an installation that a cut stopped: with the
// journal, the renames it lists are finished; without it, the new files
// left are removed. It writes nothing else. A folder without any trace of
// an installation is left as it is.
func Recover(appDir string) error {
	known := map[string]bool{}
	for _, e := range entries() {
		known[e.rel] = true
	}
	jPath := dest(appDir, Journal)
	data, err := os.ReadFile(jPath)
	switch {
	case err == nil:
		var rels []string
		sc := bufio.NewScanner(bytes.NewReader(data))
		for sc.Scan() {
			// Only a file of the package: a journal never names another.
			if rel := strings.TrimSpace(sc.Text()); known[rel] {
				rels = append(rels, rel)
			}
		}
		if err := commit(appDir, rels, func(string) error { return nil }); err != nil {
			return err
		}
	case errors.Is(err, fs.ErrNotExist):
		for rel := range known {
			if err := removeIfExists(dest(appDir, rel) + newSuffix); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("muos: the journal cannot be read: %w", pathless(err))
	}
	for _, p := range []string{jPath + tmpSuffix, dest(appDir, OldBinary) + tmpSuffix} {
		if err := removeIfExists(p); err != nil {
			return err
		}
	}
	return nil
}

func removeIfExists(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("muos: a file left by an update cannot be removed: %w", pathless(err))
	}
	return nil
}

// writeSynced writes data to a new or truncated file p with mode, synced
// to disk. The card of a console is often exFAT, which keeps no mode: a
// failed chmod is not an error.
func writeSynced(p string, data []byte, mode fs.FileMode) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("muos: a file cannot be created: %w", pathless(err))
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("muos: a file cannot be written: %w", pathless(err))
	}
	_ = os.Chmod(p, mode)
	return nil
}

// syncDir syncs a folder so that a rename in it survives a power cut; a
// system that cannot sync a folder (Windows) is not an error.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

// pathless drops the path that an *fs.PathError or an *os.LinkError
// repeats: the errors of an update never hold a path.
func pathless(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err
	}
	return err
}
