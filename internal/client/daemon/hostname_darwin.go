package daemon

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// defaultHostname is the name the player gave their Mac, the one of its
// settings. The name of the host is made from it for the network, as
// "Mac-of-Somebody.local".
func defaultHostname() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--get", "ComputerName").Output()
	if name := strings.TrimSpace(string(out)); err == nil && name != "" {
		return name, nil
	}
	return os.Hostname()
}
