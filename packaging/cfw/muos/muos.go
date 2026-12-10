// Package muos builds the muOS package of the SyncSave client: a .muxzip
// archive that installs the application folder and its boot hook.
//
// [HYPOTHÈSE : a .muxzip is a plain zip whose entry names are absolute paths
// of the console without their leading slash, extracted from / by the muOS
// archive manager; to confirm on a real console.]
//
// The archive holds nothing but the application folder and the boot hook
// (E06-REQ-06): every entry lies under AppDir or equals InitScript.
package muos

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"strings"
	"text/template"
	"time"
)

const (
	// AppDir is the application folder on the console, without the leading
	// slash. [HYPOTHÈSE : muOS lists its applications under
	// /mnt/mmc/MUOS/application.]
	AppDir = "mnt/mmc/MUOS/application/SyncSave"
	// InitScript is the boot hook on the console, without the leading
	// slash. [HYPOTHÈSE : muOS runs the scripts of /mnt/mmc/MUOS/init at
	// boot.]
	InitScript = "mnt/mmc/MUOS/init/syncsave-init.sh"
)

var (
	//go:embed mux_launch.sh
	muxLaunch []byte
	//go:embed init/syncsave-init.sh
	initScript []byte
	//go:embed hooks/retroarch-wrapper.sh
	retroarchWrapper []byte
	//go:embed hooks/halt-wrapper.sh
	haltWrapper []byte
	//go:embed syncsave.conf.tmpl
	confTemplate string
)

// modTime is fixed so that two builds of the same inputs give the same bytes.
var modTime = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// Options are the inputs of a package build.
type Options struct {
	// Binary is the linux/arm64 SyncSave client.
	Binary []byte
	// Version is written to the VERSION file of the application folder.
	Version string
	// ServerURL is the address of the SyncSave service the console talks to.
	ServerURL string
	// PairURL is the page where the player types the pairing code; it
	// defaults to ServerURL + "/pair".
	PairURL string
}

// File is one entry of the archive.
type File struct {
	Name string
	Mode fs.FileMode
	Data []byte
}

// Files validates the options and returns the entries of the archive, in
// archive order.
func Files(o Options) ([]File, error) {
	if len(o.Binary) == 0 {
		return nil, errors.New("muos: empty binary")
	}
	version := strings.TrimSpace(o.Version)
	if version == "" {
		return nil, errors.New("muos: empty version")
	}
	if strings.ContainsAny(version, "\r\n") {
		return nil, errors.New("muos: version spans several lines")
	}
	server, err := checkURL("server", o.ServerURL)
	if err != nil {
		return nil, err
	}
	server = strings.TrimRight(server, "/")
	pair := o.PairURL
	if pair == "" {
		// [HYPOTHÈSE : the web account space takes the pairing code at
		// /pair.]
		pair = server + "/pair"
	}
	if pair, err = checkURL("pair URL", pair); err != nil {
		return nil, err
	}

	tmpl, err := template.New("syncsave.conf").Option("missingkey=error").Parse(lf(confTemplate))
	if err != nil {
		return nil, fmt.Errorf("muos: parse configuration template: %w", err)
	}
	var conf bytes.Buffer
	if err := tmpl.Execute(&conf, struct{ ServerURL, PairURL string }{server, pair}); err != nil {
		return nil, fmt.Errorf("muos: render configuration: %w", err)
	}

	return []File{
		{Name: AppDir + "/mux_launch.sh", Mode: 0o755, Data: []byte(lf(string(muxLaunch)))},
		{Name: AppDir + "/syncsave", Mode: 0o755, Data: o.Binary},
		{Name: AppDir + "/syncsave.conf", Mode: 0o644, Data: conf.Bytes()},
		{Name: AppDir + "/hooks/retroarch-wrapper.sh", Mode: 0o755, Data: []byte(lf(string(retroarchWrapper)))},
		{Name: AppDir + "/hooks/halt-wrapper.sh", Mode: 0o755, Data: []byte(lf(string(haltWrapper)))},
		{Name: AppDir + "/VERSION", Mode: 0o644, Data: []byte(version + "\n")},
		{Name: InitScript, Mode: 0o755, Data: []byte(lf(string(initScript)))},
	}, nil
}

// Build writes the .muxzip archive to w.
func Build(w io.Writer, o Options) error {
	files, err := Files(o)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: modTime}
		h.SetMode(f.Mode)
		fw, err := zw.CreateHeader(h)
		if err != nil {
			return fmt.Errorf("muos: add %s: %w", f.Name, err)
		}
		if _, err := fw.Write(f.Data); err != nil {
			return fmt.Errorf("muos: write %s: %w", f.Name, err)
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("muos: close archive: %w", err)
	}
	return nil
}

// checkURL accepts https addresses, and http ones to a loopback host for
// tests only. It returns the address unchanged.
func checkURL(what, raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("muos: empty %s", what)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("muos: invalid %s: %w", what, err)
	}
	if u.Host == "" || u.User != nil {
		return "", fmt.Errorf("muos: invalid %s %q", what, raw)
	}
	switch u.Scheme {
	case "https":
		return raw, nil
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return raw, nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return raw, nil
		}
		return "", fmt.Errorf("muos: %s %q must use https", what, raw)
	default:
		return "", fmt.Errorf("muos: %s %q must use https", what, raw)
	}
}

// lf turns CRLF line endings into LF, so that a Windows checkout can never
// ship a script the console shell refuses.
func lf(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}
