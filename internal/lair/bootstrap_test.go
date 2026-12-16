package lair

import (
	"strings"
	"testing"
)

// The embedded core deck must fully resolve on every platform drako ships
// variants for: each cell either runs something or opens a folder whose items
// all run something. A "[no command variant …]" note in any description means
// a platform was forgotten in bootstrap/core.profile.toml.
func TestEmbeddedCoreDeckResolvesEverywhere(t *testing.T) {
	deck, err := bootstrapFS.ReadFile("bootstrap/core.profile.toml")
	if err != nil {
		t.Fatalf("embedded core deck missing: %v", err)
	}

	// Install cells name their package manager, so an unknown distro gets
	// none of them: drako says "no command" instead of guessing.
	installs := map[string]bool{
		"🔄 System Update": true, "Clean Packages": true,
		"Install common tools": true, "Install micro": true, "Install Flatpak": true,
	}

	targets := []string{
		"linux_debian", "linux_arch", "linux_fedora", "linux_suse", "linux_void",
		"linux_nixos", "linux_alpine", "linux_termux", "linux_immutable", "linux_generic", "macos", "windows",
		// Not freebsd: shipped decks carry no freebsd texts until they are tested there.
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			pinPlatform(t, target)
			if target == "linux_immutable" { // on an unknown base
				pinPlatformChain(t, target, "linux_generic")
			}
			p, err := decodeFor(string(deck))
			if err != nil {
				t.Fatalf("core deck does not parse: %v", err)
			}
			if len(p.Commands) == 0 {
				t.Fatal("core deck decoded to zero commands")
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
