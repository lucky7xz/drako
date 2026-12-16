package host

import "testing"

// The distro comes from ID, then each ID_LIKE entry, by prefix: another family's
// keyword in a URL or name never decides, and every call agrees.
func TestDistroFromOSRelease(t *testing.T) {
	cases := map[string]string{
		"ID=pop\nID_LIKE=\"ubuntu debian\"\nHOME_URL=\"https://pop.system76.com\"\n": "linux_debian",
		"ID=fedora\nHOME_URL=\"https://archive.fedoraproject.org/\"\n":               "linux_fedora",
		"ID=cachyos\nID_LIKE=arch\n":                                                 "linux_arch",
		"ID=\"opensuse-tumbleweed\"\nID_LIKE=\"opensuse suse\"\n":                    "linux_suse",
		"ID=bazzite\nID_LIKE=\"fedora\"\nVARIANT_ID=bazzite-deck\n":                  "linux_fedora",
		"ID=plan9\nNAME=\"popular archive\"\n":                                       "linux_generic",
		// Mint's ID is linuxmint, which the "mint" keyword never matches by
		// prefix: ID_LIKE decides, for Mint and LMDE alike.
		"ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n":   "linux_debian",
		"ID=linuxmint\nID_LIKE=debian\n":              "linux_debian",
		"ID=nobara\nID_LIKE=\"rhel centos fedora\"\n": "linux_fedora",
		"ID=steamos\nID_LIKE=arch\n":                  "linux_arch",
		"":                                            "linux_generic",
		"ID=alpine\n":                                 "linux_alpine",
		"ID=postmarketos\nID_LIKE=alpine\n":           "linux_alpine",
		// Made up, to pin the order: ID before ID_LIKE, and ID_LIKE entries in
		// the order written.
		"ID=ubuntu\nID_LIKE=arch\n":       "linux_debian",
		"ID=foo\nID_LIKE=\"suse arch\"\n": "linux_suse",
	}
	for content, want := range cases {
		for range 200 { // map order must not matter
			if got := distroFromOSRelease(content); got != want {
				t.Errorf("os-release %q: got %s, want %s", content, got, want)
				break
			}
		}
	}
}
