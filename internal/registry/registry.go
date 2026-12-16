// Package registry defines every key drako knows, one keyset per leg: its
// name, how a machine is found to have it, and the key to try after it.
// Decks, check, detection and resolution all read it; none keeps a list of
// its own.
package registry

// Groups of platform keys. A distro key names a Linux family and its native
// package manager; an OS key names an operating system as a whole.
const (
	Distro = "distro"
	OS     = "os"
)

// Key is one value on a leg.
type Key struct {
	Name  string   // as decks write it: "linux_debian"
	Group string   // Distro or OS
	IDs   []string // the /etc/os-release ids that select it, matched by prefix
	Probe string   // its native package manager, looked for on PATH (see ProbeOrder)
	Env   string   // an environment variable set only on such a machine
	Next  string   // the key to try after it; "" ends the chain
}

// Keyset is all keys of one leg.
type Keyset []Key

// Platform is the platform keyset, sorted by name. Detection tries distro
// keys in this order. linux_immutable has no ids: host finds it from the
// filesystem and puts it in front of the chain. linux_termux has none either:
// Termux has no os-release, and says so in its environment.
var Platform = Keyset{
	{Name: "freebsd", Group: OS},
	{Name: "linux_alpine", Group: Distro, IDs: []string{"alpine"}, Probe: "apk", Next: "linux_generic"},
	{Name: "linux_arch", Group: Distro, IDs: []string{"arch", "manjaro", "endeavouros", "cachy", "garuda", "omarchy"}, Probe: "pacman", Next: "linux_generic"},
	{Name: "linux_debian", Group: Distro, IDs: []string{"debian", "ubuntu", "pop", "mint", "kali", "mx", "zorin", "elementary", "neon"}, Probe: "apt", Next: "linux_generic"},
	{Name: "linux_fedora", Group: Distro, IDs: []string{"fedora", "rhel", "centos", "nobara"}, Probe: "dnf", Next: "linux_generic"},
	{Name: "linux_generic", Group: OS},
	{Name: "linux_immutable", Group: Distro},
	{Name: "linux_nixos", Group: Distro, IDs: []string{"nixos"}, Next: "linux_generic"},
	{Name: "linux_suse", Group: Distro, IDs: []string{"suse", "opensuse", "sles"}, Probe: "zypper", Next: "linux_generic"},
	{Name: "linux_termux", Group: Distro, Env: "TERMUX_VERSION", Next: "linux_generic"},
	{Name: "linux_void", Group: Distro, IDs: []string{"void"}, Probe: "xbps-install", Next: "linux_generic"},
	{Name: "macos", Group: OS},
	{Name: "windows", Group: OS},
}

// ProbeOrder is the order host looks for native package managers on PATH,
// most common first, when os-release names no family. brew and nix are
// add-ons on any distro, never probed: no key means "brew", and linux_nixos
// texts assume NixOS's own config.
var ProbeOrder = []string{"linux_debian", "linux_fedora", "linux_arch", "linux_suse", "linux_void", "linux_alpine"}

// Names lists the keyset's names, in its order.
func (ks Keyset) Names() []string {
	names := make([]string, len(ks))
	for i, k := range ks {
		names[i] = k.Name
	}
	return names
}

// Find returns the key called name.
func (ks Keyset) Find(name string) (Key, bool) {
	for _, k := range ks {
		if k.Name == name {
			return k, true
		}
	}
	return Key{}, false
}

// Chain is name, then each next in turn: the keys to try, most specific
// first. A name the keyset lacks is a chain of its own.
func (ks Keyset) Chain(name string) []string {
	chain := []string{name}
	for k, ok := ks.Find(name); ok && k.Next != ""; k, ok = ks.Find(k.Next) {
		chain = append(chain, k.Next)
		if len(chain) > len(ks) {
			break // a loop in the nexts; the registry test refuses one
		}
	}
	return chain
}
