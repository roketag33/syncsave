package procs

import "testing"

func TestBundleFolder(t *testing.T) {
	for exe, want := range map[string]string{
		"/Applications/Dolphin.app/Contents/MacOS/DolphinQt":                                 "/Applications",
		"/Users/a/Games/mGBA.app/Contents/MacOS/mGBA":                                        "/Users/a/Games",
		"/usr/local/bin/mgba":                                                                "/usr/local/bin",
		"/private/var/folders/x/T/AppTranslocation/1-2/d/melonDS.app/Contents/MacOS/melonDS": "",
	} {
		if got := bundleFolder(exe); got != want {
			t.Errorf("bundleFolder(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestHas(t *testing.T) {
	set := map[string]bool{}
	add(set, "Dolphin")
	set["zelda64recompile"+cutName] = true
	for name, want := range map[string]bool{
		"dolphin": true, "Dolphin": true, "DolphinQt": false,
		"Zelda64Recompiled": true, "zelda64recompile": false, "visualboyadvance-m": false,
	} {
		if got := Has(set, name); got != want {
			t.Errorf("Has(%q) = %v, want %v", name, got, want)
		}
	}
}
