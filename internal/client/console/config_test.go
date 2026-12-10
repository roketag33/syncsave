package console

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseConfig(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want Config
	}{
		{
			name: "defaults",
			in:   "server=https://saves.example.net\n",
			want: Config{Server: "https://saves.example.net", PairURL: "https://saves.example.net/pair", ButtonLayout: "nintendo", Lang: "en"},
		},
		{
			name: "trailing slash of the server",
			in:   "server = https://saves.example.net/ \n",
			want: Config{Server: "https://saves.example.net/", PairURL: "https://saves.example.net/pair", ButtonLayout: "nintendo", Lang: "en"},
		},
		{
			name: "every key, comments and blank lines",
			in: "# the console\n\nserver=https://a.example\npair_url=https://a.example/link\nbutton_layout=xbox\nlang=fr\n" +
				"key_south=0x131\nkey_menu=316\nunknown=1\n",
			want: Config{Server: "https://a.example", PairURL: "https://a.example/link", ButtonLayout: "xbox", Lang: "fr",
				Keys: map[string]uint16{"key_south": 0x131, "key_menu": 316}},
		},
		{
			name: "invalid layout and unsupported language",
			in:   "server=https://a.example\nbutton_layout=sega\nlang=de\n",
			want: Config{Server: "https://a.example", PairURL: "https://a.example/pair", ButtonLayout: "nintendo", Lang: "en"},
		},
		{
			name: "layout and language case ignored, quoted value",
			in:   "server=\"https://a.example\"\nbutton_layout=XBOX\nlang=ES\n",
			want: Config{Server: "https://a.example", PairURL: "https://a.example/pair", ButtonLayout: "xbox", Lang: "es"},
		},
		{
			name: "no server",
			in:   "",
			want: Config{ButtonLayout: "nintendo", Lang: "en"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseConfig(strings.NewReader(tt.in))
			if err != nil {
				t.Fatalf("ParseConfig: %v", err)
			}
			if got.Server != tt.want.Server || got.PairURL != tt.want.PairURL || got.ButtonLayout != tt.want.ButtonLayout || got.Lang != tt.want.Lang {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if len(got.Keys) != len(tt.want.Keys) {
				t.Fatalf("keys %v, want %v", got.Keys, tt.want.Keys)
			}
			for k, v := range tt.want.Keys {
				if got.Keys[k] != v {
					t.Errorf("key %s = %#x, want %#x", k, got.Keys[k], v)
				}
			}
		})
	}
}

func TestParseConfigErrors(t *testing.T) {
	for _, in := range []string{"server\n", "key_east=banana\n", "key_east=70000\n"} {
		if _, err := ParseConfig(strings.NewReader(in)); err == nil {
			t.Errorf("ParseConfig(%q) succeeded", in)
		}
	}
}

func TestReadConfig(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadConfig(filepath.Join(dir, ConfigFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v, want fs.ErrNotExist", err)
	}
	path := filepath.Join(dir, ConfigFile)
	if err := os.WriteFile(path, []byte("server=https://a.example\nlang=es\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := ReadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != "https://a.example" || cfg.Lang != "es" || cfg.PairURL != "https://a.example/pair" {
		t.Errorf("ReadConfig = %+v", cfg)
	}
}
