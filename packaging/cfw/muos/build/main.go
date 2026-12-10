// Command build writes the muOS package of the SyncSave client.
//
//	go run ./packaging/cfw/muos/build -bin syncsave-linux-arm64 \
//	    -server https://syncsave.example -version 1.2.3
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	"github.com/roketag33/syncsave/packaging/cfw/muos"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fl := flag.NewFlagSet("build", flag.ContinueOnError)
	bin := fl.String("bin", "", "path of the linux/arm64 syncsave binary (required)")
	server := fl.String("server", "", "address of the SyncSave service, https:// (required)")
	pairURL := fl.String("pair-url", "", "pairing page (default: <server>/pair)")
	version := fl.String("version", "dev", "version written to the package")
	out := fl.String("out", "", "output archive (default: SyncSave-<version>-arm64.muxzip)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", fl.Args())
	}
	if *bin == "" {
		return fmt.Errorf("-bin is required")
	}
	binary, err := os.ReadFile(*bin)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := muos.Build(&buf, muos.Options{
		Binary:    binary,
		Version:   *version,
		ServerURL: *server,
		PairURL:   *pairURL,
	}); err != nil {
		return err
	}
	path := *out
	if path == "" {
		path = "SyncSave-" + *version + "-arm64.muxzip"
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
