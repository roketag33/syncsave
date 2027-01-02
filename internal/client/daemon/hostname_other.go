//go:build !darwin

package daemon

import "os"

func defaultHostname() (string, error) { return os.Hostname() }
