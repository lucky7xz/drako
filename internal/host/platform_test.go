package host

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/lucky7xz/drako/internal/registry"
)

// pinMarkers swaps the immutability probes for paths a test controls.
func pinMarkers(t *testing.T, markers ...string) {
	t.Helper()
	orig := immutableMarkers
	immutableMarkers = markers
	t.Cleanup(func() { immutableMarkers = orig })
}

// Immutability is probed from the filesystem rather than matched against a
// distro list, so one marker covers a whole family: /run/ostree-booted is
// every Fedora Atomic image, not just the one that prompted this.
func TestIsImmutableDetectsEachMarker(t *testing.T) {
	for _, name := range []string{"ostree-booted", "steamos-readonly"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, name)
			if err := os.WriteFile(marker, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			// Present alongside one that does not exist: any marker is enough.
			pinMarkers(t, filepath.Join(dir, "absent"), marker)

			if !isImmutable() {
				t.Error("isImmutable() = false with the marker present")
			}
		})
	}
}

func TestIsImmutableFalseWithoutMarkers(t *testing.T) {
	pinMarkers(t, filepath.Join(t.TempDir(), "absent"))
	pinMountinfo(t, mountsUbuntu)

	if isImmutable() {
		t.Error("isImmutable() = true with no marker present")
	}
}

// pinMountinfo points the read-only probe at mounts a test writes, and at a
// /usr that exists.
func pinMountinfo(t *testing.T, mounts string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "mountinfo")
	if err := os.WriteFile(path, []byte(mounts), 0o644); err != nil {
		t.Fatal(err)
	}
	origInfo, origUsr := mountinfoPath, usrDir
	mountinfoPath, usrDir = path, dir
	t.Cleanup(func() { mountinfoPath, usrDir = origInfo, origUsr })
}

// Mount tables shaped after each system's (written for these tests, not
// captured): mount id, parent, device, root, mount point, mount options, then
// the filesystem's own after " - ".
const (
	// The filesystem's errors=remount-ro must not read as a read-only mount.
	mountsUbuntu = `26 1 259:2 / / rw,relatime shared:1 - ext4 /dev/nvme0n1p2 rw,errors=remount-ro
27 26 0:5 / /dev rw,nosuid shared:2 - devtmpfs udev rw
`
	// ostree before composefs: / writable, /usr a read-only bind mount.
	mountsSilverblue = `63 1 0:33 /root/ostree/deploy/fedora/deploy/abc.0 / rw,relatime shared:1 - btrfs /dev/sda3 rw,seclabel
64 63 0:33 /root/ostree/deploy/fedora/deploy/abc.0/usr /usr ro,relatime shared:2 - btrfs /dev/sda3 rw,seclabel
`
	// ostree with composefs: / itself read-only.
	mountsComposefs = `71 1 0:31 / / ro,relatime shared:1 - overlay composefs ro,lowerdir=/run/ostree/.private/cfsroot-lower
`
	mountsSteamOS = `25 1 259:5 / / ro,relatime shared:1 - btrfs /dev/nvme0n1p4 rw,ssd
`
	mountsAeon = `63 1 0:30 /@/.snapshots/12/snapshot / ro,relatime shared:1 - btrfs /dev/vda3 rw,ssd,subvol=/@/.snapshots/12/snapshot
`
	// Only the store is read-only; /usr sits on the writable root.
	mountsNixOS = `24 1 254:1 / / rw,relatime shared:1 - ext4 /dev/disk/by-label/nixos rw
25 24 254:1 /nix/store /nix/store ro,relatime shared:2 - ext4 /dev/disk/by-label/nixos rw
`
)

func TestUsrReadOnly(t *testing.T) {
	cases := map[string]struct {
		mounts string
		want   bool
	}{
		"ubuntu":     {mountsUbuntu, false},
		"silverblue": {mountsSilverblue, true},
		"composefs":  {mountsComposefs, true},
		"steamos":    {mountsSteamOS, true},
		"aeon":       {mountsAeon, true},
		"nixos":      {mountsNixOS, false},
		"empty":      {"", false},
		// A read-only mount below /usr says nothing about /usr.
		"usr/local ro": {mountsUbuntu + "30 26 259:3 / /usr/local ro,relatime - ext4 /dev/sdb1 rw\n", false},
		// A writable /usr over a read-only root: /usr decides.
		"usr rw over ro root": {mountsSteamOS + "30 25 259:3 / /usr rw,relatime - ext4 /dev/sdb1 rw\n", false},
		// Remounted on top: the last mount at a point is the one in use.
		"root remounted rw": {mountsSteamOS + "40 1 259:5 / / rw,relatime - btrfs /dev/nvme0n1p4 rw\n", false},
	}
	for name, c := range cases {
		if got := usrReadOnly(c.mounts); got != c.want {
			t.Errorf("%s: usrReadOnly = %v, want %v", name, got, c.want)
		}
	}
}

// Atomic SUSE has no marker: the read-only /usr alone makes it immutable.
func TestIsImmutableFromReadOnlyUsr(t *testing.T) {
	pinMarkers(t, filepath.Join(t.TempDir(), "absent"))
	pinMountinfo(t, mountsAeon)

	if !isImmutable() {
		t.Error("isImmutable() = false with /usr mounted read-only")
	}
}

// Android mounts / read-only, but has no /usr: Termux is not immutable.
func TestIsImmutableNeedsAUsr(t *testing.T) {
	pinMarkers(t, filepath.Join(t.TempDir(), "absent"))
	pinMountinfo(t, mountsSteamOS)
	usrDir = filepath.Join(t.TempDir(), "absent")

	if isImmutable() {
		t.Error("isImmutable() = true on a host without /usr")
	}
}

// The immutable key is an override, not a replacement: it goes in front of
// the base distro's chain, so cells that aren't installing anything still
// resolve.
func TestDetectRuntimeTargetsChain(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("chain shape is linux-specific")
	}

	pinMarkers(t, filepath.Join(t.TempDir(), "absent"))
	pinMountinfo(t, mountsUbuntu)
	plain := detectRuntimeTargets()
	if want := registry.Platform.Chain(plain[0]); !slices.Equal(plain, want) {
		t.Fatalf("plain host targets = %v, want the base distro's chain %v", plain, want)
	}
	if plain[len(plain)-1] != "linux_generic" {
		t.Errorf("plain host targets = %v, want them to end in linux_generic", plain)
	}

	dir := t.TempDir()
	marker := filepath.Join(dir, "ostree-booted")
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	pinMarkers(t, marker)

	got := detectRuntimeTargets()
	if want := append([]string{immutableKey}, plain...); !slices.Equal(got, want) {
		t.Errorf("immutable host targets = %v, want %v", got, want)
	}
}

// No /etc/os-release at all: the generic fallback.
func TestDistroWithoutOSRelease(t *testing.T) {
	orig := osReleasePath
	osReleasePath = filepath.Join(t.TempDir(), "absent")
	t.Cleanup(func() { osReleasePath = orig })

	if got := detectLinuxDistro(); got != "linux_generic" {
		t.Errorf("detectLinuxDistro() without os-release = %q, want linux_generic", got)
	}
}

// Termux is no longer special-cased: it lands on a Debian key or the generic
// fallback, where sudo is the only thing wrong and the Sudo Switch strips it.
func TestTermuxIsNotSpecialCased(t *testing.T) {
	t.Setenv("TERMUX_VERSION", "0.118.0")
	t.Setenv("PREFIX", "/data/data/com.termux/files/usr")

	if got := detectLinuxDistro(); got == "linux_termux" {
		t.Errorf("detectLinuxDistro() = %q, want the base distro or linux_generic", got)
	}
}

// Whatever this package can answer must be a registry key.
func TestTargetsUseOnlyRegistryKeys(t *testing.T) {
	known := registry.Platform.Names()
	for _, key := range []string{immutableKey, "linux_generic", "macos", "windows"} {
		if !slices.Contains(known, key) {
			t.Errorf("host can answer %q, which is not a registry key", key)
		}
	}
}
