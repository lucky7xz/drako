package host

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/lucky7xz/drako/internal/proc"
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

// mountinfoPath is the kernel's list of this process's mounts, and usrDir
// the directory whose mount decides; variables so tests can point them
// elsewhere.
var (
	mountinfoPath = "/proc/self/mountinfo"
	usrDir        = "/usr"
)

// isImmutable reports whether the distro's package manager is not the way
// software gets installed here: a marker says so, or /usr is mounted
// read-only. The read-only check covers what the markers miss (openSUSE
// Aeon, Kalpa, MicroOS) and what comes next. Without a /usr it does not
// apply: Android mounts / read-only, and Termux lives in its own prefix.
func isImmutable() bool {
	for _, marker := range immutableMarkers {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	if _, err := os.Stat(usrDir); err != nil {
		return false
	}
	data, err := os.ReadFile(mountinfoPath)
	if err != nil {
		return false
	}
	return usrReadOnly(string(data))
}

// usrReadOnly reports whether the mount holding /usr is read-only. The one
// holding it is a mount at /usr, else the one at /; of several at the same
// point the last, which lies on top. Only the mount's own options count:
// the filesystem's (after " - ") say nothing about this mount.
func usrReadOnly(mountinfo string) bool {
	best, ro := "", false
	for _, line := range strings.Split(mountinfo, "\n") {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		point, opts := f[4], f[5]
		if point != "/" && point != "/usr" || len(point) < len(best) {
			continue
		}
		best, ro = point, slices.Contains(strings.Split(opts, ","), "ro")
	}
	return ro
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
	case "freebsd":
		return registry.Platform.Chain("freebsd")
	case "linux", "android": // a drako built in Termux reports android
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

// detectLinuxDistro identifies the base distro: from the environment (Termux,
// which has no os-release and an apt of its own), else from os-release, else
// from the native package manager on PATH.
func detectLinuxDistro() string {
	for _, key := range registry.Platform {
		if key.Env != "" && os.Getenv(key.Env) != "" {
			return key.Name
		}
	}
	if data, err := os.ReadFile(osReleasePath); err == nil {
		if key := distroFromOSRelease(string(data)); key != "linux_generic" {
			return key
		}
	}
	return distroFromPath()
}

// distroFromPath names the distro by the first native package manager found
// on PATH, in registry.ProbeOrder; linux_generic when there is none.
func distroFromPath() string {
	for _, name := range registry.ProbeOrder {
		if key, ok := registry.Platform.Find(name); ok {
			if _, err := proc.LookPath(key.Probe); err == nil {
				return key.Name
			}
		}
	}
	return "linux_generic"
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
