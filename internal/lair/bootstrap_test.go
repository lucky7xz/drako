package lair

import (
	"slices"
	"strings"
	"testing"
)

// Every Linux key a shipped deck carries texts for. Not freebsd: shipped decks
// carry no freebsd texts until they are tested there.
var linuxTargets = []string{
	"linux_debian", "linux_arch", "linux_fedora", "linux_suse", "linux_void",
	"linux_nixos", "linux_alpine", "linux_termux", "linux_immutable", "linux_generic",
}

// The embedded core deck must fully resolve on every platform drako ships
// variants for: each cell either runs something or opens a folder whose items
// all run something. A "[no command variant …]" note in any description means
// a platform was forgotten in bootstrap/core.profile.toml.
func TestEmbeddedCoreDeckResolvesEverywhere(t *testing.T) {
	checkDeckResolves(t, "bootstrap/core.profile.toml", slices.Concat(linuxTargets, []string{"macos", "windows"}), map[string]bool{
		"🔄 System Update": true, "Clean Packages": true,
		"Install common tools": true, "Install micro": true, "Install Flatpak": true,
	})
}

// ssh-101 is Linux-first, with no macOS or Windows texts; on Linux it must
// resolve as fully as the core deck.
func TestEmbeddedSSHDeckResolvesOnLinux(t *testing.T) {
	checkDeckResolves(t, "bootstrap/inventory/ssh-101.profile.toml", linuxTargets, map[string]bool{
		"Install Server": true, "Install Client Tools": true, "Install Fail2ban": true,
	})
}

// jukebox carries macOS texts but no Windows ones.
func TestEmbeddedJukeboxDeckResolves(t *testing.T) {
	checkDeckResolves(t, "bootstrap/inventory/jukebox.profile.toml", slices.Concat(linuxTargets, []string{"macos"}), map[string]bool{
		"🧰 Install cliamp": true, "🔌 No sound?": true, "🧩 Extras": true,
	})
}

// distrobox says on macOS and Windows that it is Linux-only.
func TestEmbeddedDistroboxDeckResolvesEverywhere(t *testing.T) {
	checkDeckResolves(t, "bootstrap/inventory/distrobox.profile.toml", slices.Concat(linuxTargets, []string{"macos", "windows"}), map[string]bool{
		"🧰 Install": true, "🚨 Uninstall": true,
	})
}

// checkDeckResolves decodes the embedded deck at path for each target. Install
// cells name their package manager, so an unknown distro (linux_generic) gets
// none of them: drako says "no command" instead of guessing. Every other cell
// must run something everywhere.
func checkDeckResolves(t *testing.T, path string, targets []string, installs map[string]bool) {
	t.Helper()
	deck, err := bootstrapFS.ReadFile(path)
	if err != nil {
		t.Fatalf("embedded deck missing: %v", err)
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			pinPlatform(t, target)
			if target == "linux_immutable" { // on an unknown base
				pinPlatformChain(t, target, "linux_generic")
			}
			p, err := decodeFor(string(deck))
			if err != nil {
				t.Fatalf("%s does not parse: %v", path, err)
			}
			if len(p.Commands) == 0 {
				t.Fatalf("%s decoded to zero commands", path)
			}
			check := func(name, command, description string) {
				name = strings.TrimSpace(name)
				unresolved := strings.Contains(description, "no command variant")
				if target == "linux_generic" && installs[name] {
					if !unresolved || strings.TrimSpace(command) != "" {
						t.Errorf("%q resolves on an unknown distro; an install cell must not guess", name)
					}
					return
				}
				if unresolved || strings.TrimSpace(command) == "" {
					t.Errorf("%q has no command on %s", name, target)
				}
			}
			for _, c := range p.Commands {
				if len(c.Items) == 0 {
					check(c.Name, c.Command, c.Description)
				}
				for _, it := range c.Items {
					check(it.Name, it.Command, it.Description)
				}
			}
		})
	}
}
