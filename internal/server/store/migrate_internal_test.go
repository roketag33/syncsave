package store

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadMigrationsSortsByVersion(t *testing.T) {
	fsys := fstest.MapFS{
		"0002_second.sql": {Data: []byte("SELECT 2;")},
		"0001_first.sql":  {Data: []byte("SELECT 1;")},
		"README.md":       {Data: []byte("ignored")},
	}
	got, err := loadMigrations(fsys)
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	if len(got) != 2 || got[0].version != 1 || got[0].name != "first" || got[1].version != 2 {
		t.Fatalf("unexpected migrations: %+v", got)
	}
	if got[1].sql != "SELECT 2;" {
		t.Errorf("sql = %q", got[1].sql)
	}
}

func TestLoadMigrationsRejectsBadNames(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"no prefix":         {"waitlist.sql": {Data: []byte("x")}},
		"short prefix":      {"1_waitlist.sql": {Data: []byte("x")}},
		"not a number":      {"abcd_waitlist.sql": {Data: []byte("x")}},
		"zero":              {"0000_waitlist.sql": {Data: []byte("x")}},
		"no name":           {"0001_.sql": {Data: []byte("x")}},
		"duplicate version": {"0001_a.sql": {Data: []byte("x")}, "0001_b.sql": {Data: []byte("y")}},
		"empty":             {},
	}
	for name, fsys := range cases {
		if _, err := loadMigrations(fsys); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestEmbeddedMigrations(t *testing.T) {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	got, err := loadMigrations(sub)
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	if got[0].version != 1 || got[0].name != "waitlist" {
		t.Fatalf("first migration = %04d_%s, want 0001_waitlist", got[0].version, got[0].name)
	}
	for i, m := range got {
		if m.version != i+1 {
			t.Errorf("migration %04d_%s: versions must follow each other from 0001", m.version, m.name)
		}
		// Migrations are additive within a minor version (arch-spine conventions).
		upper := strings.ToUpper(m.sql)
		for _, word := range []string{"DROP TABLE", "DROP COLUMN", "RENAME"} {
			if strings.Contains(upper, word) {
				t.Errorf("migration %04d_%s contains %q: migrations must be additive", m.version, m.name, word)
			}
		}
	}
}
