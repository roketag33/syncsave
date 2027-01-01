//go:build linux

package procs

import "testing"

func TestProgramOfAnAppImageAndOfAFlatpak(t *testing.T) {
	env := []string{"APPIMAGE=/home/p/Apps/Eden.AppImage", "APPDIR=/tmp/.mount_Eden"}
	if got := appImageOf("/tmp/.mount_Eden/usr/bin/eden", env); got != "/home/p/Apps/Eden.AppImage" {
		t.Errorf("%q", got)
	}
	// Started from an AppImage, and not in it.
	if got := appImageOf("/usr/bin/dolphin-emu", env); got != "/usr/bin/dolphin-emu" {
		t.Errorf("%q", got)
	}
	info := "[Application]\nname=org.DolphinEmu.dolphin-emu\nruntime=x\n\n[Instance]\nname=other.app.id\n"
	if got := flatpakOf(info); got != "flatpak:org.DolphinEmu.dolphin-emu" {
		t.Errorf("%q", got)
	}
	for _, bad := range []string{"", "[Application]\nname=--command=sh\n", "[Instance]\nname=a.b.c\n", "[Application]\nname=a b.c.d\n"} {
		if got := flatpakOf(bad); got != "" {
			t.Errorf("%q gives %q", bad, got)
		}
	}
}
