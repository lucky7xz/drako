package host

import (
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/lucky7xz/drako/internal/registry"
)

// Platform detection for per-platform command variants: which variant key
// (linux_debian, macos, windows, …) describes the machine drako is running on.

// immutableKey is tried ahead of the base distro on image-managed systems.
const immutableKey = "linux_immutable"

// immutableMarkers are the files whose presence means the root filesystem is
// image-managed. Capability probes rather than a distro list: the ostree
// marker covers the whole Fedora Atomic family (Silverblue, Kinoite, Bazzite,
// Bluefin, Aurora), not just the one distro that prompted this.
var immutableMarkers = []string{
	"/run/ostree-booted",        // ostree / rpm-ostree systems
	"/usr/bin/steamos-readonly", // SteamOS: A/B read-only root, no ostree
}

// isImmutable reports whether the distro's package manager is not the way
// software gets installed here.
func isImmutable() bool {
	for _, marker := range immutableMarkers {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}

// Targets is this machine's chain: the platform keys to try, most specific
// first, ending where the registry says. Asked once per process: the host
// cannot change under us.
var Targets = sync.OnceValue(detectRuntimeTargets)

// detectRuntimeTargets builds the chain. An immutable host puts
// linux_immutable in front: brew replaces its package manager, but it is
// still a Fedora or Arch box underneath, so the base distro's chain follows
// for every cell that isn't installing something.
func detectRuntimeTargets() []string {
	switch runtime.GOOS {
	case "windows":
		return registry.Platform.Chain("windows")
	case "darwin":
		return registry.Platform.Chain("macos")
	case "linux":
		chain := registry.Platform.Chain(detectLinuxDistro())
		if isImmutable() {
			return append([]string{immutableKey}, chain...)
		}
		return chain
	default:
		return registry.Platform.Chain("linux_generic")
	}
}

// osReleasePath is where the distro describes itself; a variable so tests
// can point it elsewhere.
var osReleasePath = "/etc/os-release"

// detectLinuxDistro identifies the base distro. Termux (Android) is not
// special-cased: it lands on a Debian key or the generic fallback, and the
// only thing wrong there is sudo, which the Sudo Switch strips.
func detectLinuxDistro() string {
	data, err := os.ReadFile(osReleasePath)
	if err != nil {
		return "linux_generic"
	}
	return distroFromOSRelease(string(data))
}

// distroFromOSRelease matches ID, then each ID_LIKE entry, by prefix against
// the registry's distro keys in registry order: a URL or name that holds
// another family's keyword never decides.
func distroFromOSRelease(data string) string {
	fields := map[string]string{}
	for _, line := range strings.Split(data, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			fields[k] = strings.ToLower(strings.Trim(v, `"'`))
		}
	}
	for _, id := range append([]string{fields["ID"]}, strings.Fields(fields["ID_LIKE"])...) {
		for _, key := range registry.Platform {
			for _, kw := range key.IDs {
				if id != "" && strings.HasPrefix(id, kw) {
					return key.Name
				}
			}
		}
	}
	return "linux_generic"
}
