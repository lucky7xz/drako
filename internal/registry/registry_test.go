package registry

import (
	"slices"
	"testing"
)

// Sorted by name: detection tries distro keys in registry order, and check
// lists the known keys in it.
func TestPlatformIsSorted(t *testing.T) {
	names := Platform.Names()
	if !slices.IsSorted(names) {
		t.Errorf("Platform is not sorted by name: %v", names)
	}
	if len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("Platform names a key twice: %v", names)
	}
}

// Every next names a key of the set, and every chain ends.
func TestPlatformChainsEnd(t *testing.T) {
	for _, k := range Platform {
		if k.Next != "" {
			if _, ok := Platform.Find(k.Next); !ok {
				t.Errorf("%s: next %q is not a key", k.Name, k.Next)
			}
		}
		chain := Platform.Chain(k.Name)
		if len(slices.Compact(slices.Clone(chain))) != len(chain) || len(chain) > len(Platform) {
			t.Errorf("%s: chain %v loops", k.Name, chain)
		}
	}
}

// Only distro keys are found from os-release, and every key has a group.
func TestPlatformGroups(t *testing.T) {
	for _, k := range Platform {
		if k.Group != Distro && k.Group != OS {
			t.Errorf("%s: group %q", k.Name, k.Group)
		}
		if k.Group == OS && len(k.IDs) > 0 {
			t.Errorf("%s: an OS key has os-release ids", k.Name)
		}
	}
}

// ProbeOrder names exactly the keys that have a probe.
func TestProbeOrder(t *testing.T) {
	for _, name := range ProbeOrder {
		if k, ok := Platform.Find(name); !ok || k.Probe == "" {
			t.Errorf("ProbeOrder names %q, which has no probe", name)
		}
	}
	for _, k := range Platform {
		if k.Probe != "" && !slices.Contains(ProbeOrder, k.Name) {
			t.Errorf("%s has probe %q but is not in ProbeOrder", k.Name, k.Probe)
		}
	}
}

func TestChain(t *testing.T) {
	cases := map[string][]string{
		"linux_debian":    {"linux_debian", "linux_generic"},
		"linux_generic":   {"linux_generic"},
		"linux_immutable": {"linux_immutable"},
		"macos":           {"macos"},
		"freebsd":         {"freebsd"},
		"plan9":           {"plan9"},
	}
	for name, want := range cases {
		if got := Platform.Chain(name); !slices.Equal(got, want) {
			t.Errorf("Chain(%q) = %v, want %v", name, got, want)
		}
	}
}
