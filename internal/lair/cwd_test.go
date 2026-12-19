package lair

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// --cwd-file writes only a cwd.* file directly in drako's folder; a relative
// name means that folder, never the one drako starts or ends in.
func TestCwdName(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name, arg, want string // want "" means refused
	}{
		{"absolute, inside", filepath.Join(dir, "cwd.ab12"), "cwd.ab12"},
		{"relative name", "cwd.ab12", "cwd.ab12"},
		{"relative with ./", "./cwd.ab12", "cwd.ab12"},
		{"outside", filepath.Join(t.TempDir(), "cwd.ab12"), ""},
		{"climbs out", "../cwd.ab12", ""},
		{"climbs out after a folder", "a/../../cwd.ab12", ""},
		{"absolute, climbs out", filepath.Join(dir, "..", "cwd.ab12"), ""},
		{"in a subfolder", filepath.Join(dir, "inventory", "cwd.ab12"), ""},
		{"the settings", filepath.Join(dir, "config.toml"), ""},
		{"a deck", "core.profile.toml", ""},
		{"a log", "drako.log", ""},
		{"the folder itself", dir, ""},
		{"prefix only", "cwd.", ""},
		{"no dot", "cwdab12", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CwdName(dir, tt.arg)
			if tt.want == "" {
				if err == nil {
					t.Errorf("CwdName(%q) = %q, want refused", tt.arg, got)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("CwdName(%q) = %q, %v; want %q", tt.arg, got, err, tt.want)
			}
		})
	}
}

// The wrapper makes the file first (mktemp); drako replaces what is there,
// private to the user.
func TestWriteCwdReplacesTheFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "cwd.ab12"), "")
	if err := WriteCwd(dir, "cwd.ab12", "/home/you/work"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "cwd.ab12")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "/home/you/work" {
		t.Errorf("wrote %q", got)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", info.Mode().Perm())
	}
}

// A cwd.* link leading out becomes a plain file; what it pointed at stays.
func TestWriteCwdDoesNotFollowALinkOut(t *testing.T) {
	dir := t.TempDir()
	outside := linkOut(t, dir, "cwd.ab12", "keep me", false)
	if err := WriteCwd(dir, "cwd.ab12", "/home/you/work"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(outside); string(got) != "keep me" {
		t.Errorf("the link's target became %q", got)
	}
	info, err := os.Lstat(filepath.Join(dir, "cwd.ab12"))
	if err != nil || !info.Mode().IsRegular() {
		t.Errorf("cwd.ab12 is not a plain file: %v, %v", info, err)
	}
}

// WriteCwd checks the name again: nothing but a cwd.* name in the folder.
func TestWriteCwdRefusesOtherNames(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "config.toml"), "x = 3\n")
	for _, name := range []string{"config.toml", "../cwd.ab12", filepath.Join("inventory", "cwd.ab12")} {
		if err := WriteCwd(dir, name, "/tmp"); err == nil {
			t.Errorf("WriteCwd(%q) wrote", name)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "config.toml")); string(got) != "x = 3\n" {
		t.Errorf("config.toml became %q", got)
	}
}
