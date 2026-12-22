package netstate

import (
	"os"
	"path/filepath"
	"testing"
)

// E06-REQ-38, AD-17: the Wi-Fi is up when a wireless interface reports up
// in sysfs; a wired link, or a wireless one down or dormant, is not.
func TestWifiUpIn(t *testing.T) {
	root := t.TempDir()
	write := func(iface, state string) {
		dir := filepath.Join(root, "class", "net", iface)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "operstate"), []byte(state), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if WifiUpIn(root) {
		t.Fatal("Wi-Fi up without interface")
	}
	write("eth0", "up\n")
	write("wlan0", "down\n")
	if WifiUpIn(root) {
		t.Fatal("Wi-Fi up with wlan0 down and a wired link up")
	}
	write("wlp1s0", "up\n")
	if !WifiUpIn(root) {
		t.Fatal("Wi-Fi down with wlp1s0 up")
	}
	write("wlp1s0", "dormant\n")
	if WifiUpIn(root) {
		t.Fatal("Wi-Fi up with wlp1s0 dormant")
	}
	// A driver that does not report its link: a console with such a driver
	// must still look for its updates.
	write("eth0", "unknown\n")
	if WifiUpIn(root) {
		t.Fatal("Wi-Fi up with a wired link of unknown state")
	}
	write("wlan0", "unknown\n")
	if !WifiUpIn(root) {
		t.Fatal("Wi-Fi down with wlan0 of unknown state")
	}
}
