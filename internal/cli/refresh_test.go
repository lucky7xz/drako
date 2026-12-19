package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucky7xz/drako/internal/lair"
)

// One question per file that differs: y replaces it (the user's copy to the
// trash), anything else keeps it.
func TestRefreshBootstrapAsksPerFile(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := filepath.Join(xdg, "drako")
	if _, err := lair.RestoreBootstrap(dir); err != nil {
		t.Fatal(err)
	}
	ssh := filepath.Join(dir, "inventory", "ssh-101.profile.toml")
	tmux := filepath.Join(dir, "inventory", "tmux-101.profile.toml")
	writeFile(t, ssh, "# mine\n")
	writeFile(t, tmux, "# mine too\n")
	typeIn(t, "y\nn\n")

	var code int
	out := captureStdout(t, func() { code = HandleRefreshBootstrapCommand() })

	if code != 0 {
		t.Fatalf("exit %d; output:\n%s", code, out)
	}
	for _, want := range []string{
		"inventory/ssh-101.profile.toml differs from the shipped one. Replace it? [y/N]",
		"inventory/tmux-101.profile.toml differs from the shipped one. Replace it? [y/N]",
		"replaced 1 (yours are in " + filepath.Join(dir, "trash") + "), kept 1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if got, _ := os.ReadFile(ssh); string(got) == "# mine\n" {
		t.Error("ssh-101 was not replaced")
	}
	if got, _ := os.ReadFile(tmux); string(got) != "# mine too\n" {
		t.Error("tmux-101 was replaced although the answer was n")
	}
}

// Nothing differs: one line, no questions.
func TestRefreshBootstrapNothingToDo(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if _, err := lair.RestoreBootstrap(filepath.Join(xdg, "drako")); err != nil {
		t.Fatal(err)
	}
	var code int
	out := captureStdout(t, func() { code = HandleRefreshBootstrapCommand() })
	if code != 0 || !strings.Contains(out, "nothing to refresh") || strings.Contains(out, "[y/N]") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}

// Before drako's first run there is no folder: nothing to refresh, no error.
func TestRefreshBootstrapBeforeFirstRun(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var code int
	out := captureStdout(t, func() { code = HandleRefreshBootstrapCommand() })
	if code != 0 || !strings.Contains(out, "No drako folder yet") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}
