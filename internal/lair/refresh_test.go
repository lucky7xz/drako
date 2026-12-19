package lair

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// shipped is the content this drako ships for rel.
func shipped(t *testing.T, rel string) string {
	t.Helper()
	b, err := bootstrapFS.ReadFile("bootstrap/" + rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func freshLair(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := RestoreBootstrap(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDifferingBootstrap_FreshIsCurrent(t *testing.T) {
	differ, links, err := DifferingBootstrap(freshLair(t))
	if err != nil || len(differ) != 0 || len(links) != 0 {
		t.Errorf("fresh folder: differ %v, links %v, err %v; want nothing", differ, links, err)
	}
}

// Only files that are there and differ are reported; a missing one is
// restore's business, and config.toml is the user's own.
func TestDifferingBootstrap_ReportsWhatDiffers(t *testing.T) {
	dir := freshLair(t)
	writeFile(t, filepath.Join(dir, "inventory", "ssh-101.profile.toml"), "# mine\n")
	writeFile(t, filepath.Join(dir, "specs", "admin.spec.toml"), "# mine\n")
	writeFile(t, filepath.Join(dir, "config.toml"), "x = 3\n")
	if err := os.Remove(filepath.Join(dir, "themes.toml")); err != nil {
		t.Fatal(err)
	}

	differ, _, err := DifferingBootstrap(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"inventory/ssh-101.profile.toml", "specs/admin.spec.toml"}
	if !slices.Equal(differ, want) {
		t.Errorf("differ = %v, want %v", differ, want)
	}
}

// A shipped deck the user equipped is found in the config root.
func TestDifferingBootstrap_FindsAnEquippedDeck(t *testing.T) {
	dir := freshLair(t)
	if err := os.Rename(filepath.Join(dir, "inventory", "tmux-101.profile.toml"), filepath.Join(dir, "tmux-101.profile.toml")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "tmux-101.profile.toml"), "# mine\n")

	differ, _, err := DifferingBootstrap(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(differ, []string{"tmux-101.profile.toml"}) {
		t.Errorf("differ = %v, want the equipped deck", differ)
	}
}

// A linked file (a dotfiles repo) is reported apart and never replaced.
func TestDifferingBootstrap_LinksAreLeftAlone(t *testing.T) {
	dir := freshLair(t)
	deck := filepath.Join(dir, "inventory", "jukebox.profile.toml")
	if err := os.Remove(deck); err != nil {
		t.Fatal(err)
	}
	outside := linkOut(t, dir, filepath.Join("inventory", "jukebox.profile.toml"), "# mine\n", false)

	differ, links, err := DifferingBootstrap(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(differ) != 0 || !slices.Equal(links, []string{"inventory/jukebox.profile.toml"}) {
		t.Errorf("differ %v, links %v; want only the link", differ, links)
	}
	if err := RefreshBootstrapFile(dir, "inventory/jukebox.profile.toml"); err == nil {
		t.Error("a link was replaced")
	}
	if got, _ := os.ReadFile(outside); string(got) != "# mine\n" {
		t.Errorf("the link's target became %q", got)
	}
}

// Replacing puts the shipped version in place and the user's copy in the
// trash; an equipped deck stays equipped.
func TestRefreshBootstrapFile_TrashFirst(t *testing.T) {
	dir := freshLair(t)
	if err := os.Rename(filepath.Join(dir, "inventory", "ssh-101.profile.toml"), filepath.Join(dir, "ssh-101.profile.toml")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "ssh-101.profile.toml"), "# mine\n")

	if err := RefreshBootstrapFile(dir, "ssh-101.profile.toml"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "ssh-101.profile.toml")); string(got) != shipped(t, "inventory/ssh-101.profile.toml") {
		t.Error("the equipped deck is not the shipped one")
	}
	if _, err := os.Stat(filepath.Join(dir, "inventory", "ssh-101.profile.toml")); err == nil {
		t.Error("a second copy appeared in the inventory")
	}
	trash, _ := os.ReadDir(filepath.Join(dir, "trash"))
	if len(trash) != 1 || !strings.HasPrefix(trash[0].Name(), "ssh-101.profile.toml.") {
		t.Fatalf("trash = %v, want the user's deck", trash)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "trash", trash[0].Name())); string(got) != "# mine\n" {
		t.Errorf("the trash holds %q, want the user's copy", got)
	}
	if differ, _, _ := DifferingBootstrap(dir); len(differ) != 0 {
		t.Errorf("still differs after refresh: %v", differ)
	}
}

// Only files drako ships can be refreshed.
func TestRefreshBootstrapFile_RefusesOthers(t *testing.T) {
	dir := freshLair(t)
	for _, name := range []string{"config.toml", "inventory/mine.profile.toml", "../ssh-101.profile.toml"} {
		if err := RefreshBootstrapFile(dir, name); err == nil {
			t.Errorf("RefreshBootstrapFile(%q) did not refuse", name)
		}
	}
}
