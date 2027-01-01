package main

import (
	"context"
	"flag"
	"time"

	"github.com/roketag33/syncsave/internal/client/localapi"
	"github.com/roketag33/syncsave/internal/client/macapp"
)

// runInstallApp is syncsave install-app, which the Daemon of the application of
// macOS runs from a copy of itself to replace that application (package
// macapp). The player never runs it: the usage does not name it.
func runInstallApp(args []string, d deps) int {
	fs := flag.NewFlagSet("syncsave install-app", flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	var i macapp.Install
	fs.StringVar(&i.App, "app", "", "application in place")
	fs.StringVar(&i.Next, "next", "", "new application, beside it")
	fs.StringVar(&i.Version, "version", "", "version of the new application")
	fs.StringVar(&i.StateDir, "state-dir", "", "state folder")
	fs.BoolVar(&i.Background, "background", false, "start the application without its window")
	if code, ok := parse(fs, args, 0, 0, d); !ok {
		return code
	}
	i.Logger = newLogger(d.Stderr).With("component", "install-app")
	if d.GOOS != "darwin" || i.App == "" || i.Next == "" || i.Version == "" || i.StateDir == "" {
		i.Logger.Error("nothing to install")
		return 2
	}
	i.Serves = func(ctx context.Context) bool {
		c, err := localapi.Dial(i.StateDir, nil)
		if err != nil {
			return false
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		_, err = c.Launches(ctx)
		return err == nil
	}
	// The answer to the application that asked for the update leaves first.
	time.Sleep(time.Second)
	if err := macapp.Run(d.Context, i); err != nil {
		i.Logger.Error("the application was not replaced", "reason", err.Error())
		return 1
	}
	return 0
}
