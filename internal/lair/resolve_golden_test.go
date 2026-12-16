package lair

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/lucky7xz/drako/internal/profile"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata golden files")

// goldenChains is every chain host can hand the loader today, written out by
// hand: the golden pins resolution, so it must not follow the code it pins.
var goldenChains = [][]string{
	{"linux_debian", "linux_generic"}, {"linux_arch", "linux_generic"},
	{"linux_fedora", "linux_generic"}, {"linux_suse", "linux_generic"},
	{"linux_void", "linux_generic"}, {"linux_nixos", "linux_generic"},
	{"linux_alpine", "linux_generic"}, {"linux_termux", "linux_generic"},
	{"linux_generic"},
	{"linux_immutable", "linux_debian", "linux_generic"}, {"linux_immutable", "linux_arch", "linux_generic"},
	{"linux_immutable", "linux_fedora", "linux_generic"}, {"linux_immutable", "linux_suse", "linux_generic"},
	{"linux_immutable", "linux_void", "linux_generic"}, {"linux_immutable", "linux_nixos", "linux_generic"},
	{"linux_immutable", "linux_alpine", "linux_generic"},
	{"linux_immutable", "linux_generic"},
	{"macos"}, {"windows"}, {"freebsd"},
}

var goldenShort = map[string]string{
	"linux_debian": "deb", "linux_arch": "arch", "linux_fedora": "fed",
	"linux_suse": "suse", "linux_void": "void", "linux_nixos": "nix",
	"linux_alpine": "alp", "linux_termux": "tmx", "freebsd": "bsd",
	"linux_immutable": "imm", "linux_generic": "gen", "macos": "mac", "windows": "win",
}

// newGroup reports whether chain i starts a new group of columns: plain
// Linux, then immutable, then the other OSes.
func newGroup(i int) bool {
	group := func(chain []string) string {
		switch chain[0] {
		case "linux_immutable":
			return "immutable"
		case "macos", "windows", "freebsd":
			return "os"
		}
		return "linux"
	}
	return i > 0 && group(goldenChains[i]) != group(goldenChains[i-1])
}

func short(key string) string {
	if s, ok := goldenShort[key]; ok {
		return s
	}
	return key
}

// TestResolutionGolden pins which platform key every command text of every
// shipped deck lands on, under every chain. A change to detection, chains or
// pick shows up as a diff of testdata/resolve.golden; one made on purpose is
// accepted with -update.
func TestResolutionGolden(t *testing.T) {
	var decks []string
	for _, pattern := range []string{"bootstrap/*.profile.toml", "bootstrap/inventory/*.profile.toml"} {
		found, err := fs.Glob(bootstrapFS, pattern)
		if err != nil {
			t.Fatal(err)
		}
		decks = append(decks, found...)
	}
	if len(decks) == 0 {
		t.Fatal("no shipped decks found")
	}

	var b strings.Builder
	b.WriteString("# Which platform key each command text of a shipped deck resolves to, per chain.\n")
	b.WriteString("# Regenerate: go test ./internal/lair -run TestResolutionGolden -update\n")
	b.WriteString("# Value: the key whose text runs; - = no command. Plain strings are only counted.\n")
	b.WriteString("# Chains: each key alone; i+ = linux_immutable in front of it.\n")
	var header strings.Builder
	header.WriteString("#\n#        ")
	for i, chain := range goldenChains {
		if newGroup(i) {
			header.WriteString("| ")
		}
		label := short(chain[0])
		if chain[0] == "linux_immutable" {
			label = "i+" + short(chain[1])
		}
		fmt.Fprintf(&header, "%-7s", label)
	}
	b.WriteString(strings.TrimRight(header.String(), " ") + "\n")

	for _, path := range decks {
		raw, err := bootstrapFS.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		writeDeckGolden(t, &b, strings.TrimPrefix(path, "bootstrap/"), raw)
	}

	got := b.String()
	golden := filepath.Join("testdata", "resolve.golden")
	if *updateGolden {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if got != string(want) {
		gl, wl := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := 0; i < max(len(gl), len(wl)); i++ {
			var g, w string
			if i < len(gl) {
				g = gl[i]
			}
			if i < len(wl) {
				w = wl[i]
			}
			if g != w {
				t.Fatalf("resolution changed at %s line %d:\n got: %s\nwant: %s\n(intended? rerun with -update and review the diff)", golden, i+1, g, w)
			}
		}
	}
}

// writeDeckGolden writes one row per variant table in the deck: its address,
// the key it lands on under each chain, and its name.
func writeDeckGolden(t *testing.T, b *strings.Builder, name string, raw []byte) {
	t.Helper()
	var doc struct {
		Commands []map[string]any `toml:"commands"`
	}
	if _, err := toml.Decode(string(raw), &doc); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	resolved := make([]profile.File, len(goldenChains))
	for i, chain := range goldenChains {
		pf, problems, err := profile.Decode(raw, chain)
		if err != nil || len(problems) > 0 {
			t.Fatalf("%s under %v: %v %v", name, chain, err, problems)
		}
		if len(pf.Commands) != len(doc.Commands) {
			t.Fatalf("%s: %d cells decoded, %d written", name, len(pf.Commands), len(doc.Commands))
		}
		resolved[i] = pf
	}

	var rows []string
	tables, plain := 0, 0
	row := func(addr, cellName string, variants any, text func(i int) string) {
		switch v := variants.(type) {
		case string:
			plain++
		case map[string]any:
			tables++
			var r strings.Builder
			fmt.Fprintf(&r, "  %-6s ", addr)
			for i, chain := range goldenChains {
				if newGroup(i) {
					r.WriteString("| ")
				}
				fmt.Fprintf(&r, "%-7s", landedOn(v, chain, text(i)))
			}
			r.WriteString(strings.TrimSpace(cellName))
			rows = append(rows, strings.TrimRight(r.String(), " "))
		}
	}
	for c, written := range doc.Commands {
		cell := resolved[0].Commands[c]
		row(cell.Address(), cell.Name, written["command"], func(i int) string { return resolved[i].Commands[c].Command })
		for n, item := range writtenItems(written["items"]) {
			row(cell.ItemAddress(n+1), cell.Items[n].Name, item["command"], func(i int) string { return resolved[i].Commands[c].Items[n].Command })
		}
	}
	fmt.Fprintf(b, "\n%s: %d variant tables, %d plain\n", name, tables, plain)
	for _, r := range rows {
		b.WriteString(r + "\n")
	}
}

// landedOn names the key whose text was picked: the first key of the chain
// that holds it. Keys with identical text are told apart
// by chain order alone; that is enough, since they run the same thing.
func landedOn(variants map[string]any, chain []string, text string) string {
	if text == "" {
		return "-"
	}
	for _, k := range chain {
		if s, _ := variants[k].(string); s == text {
			return short(k)
		}
	}
	var keys []string
	for k, v := range variants {
		if s, _ := v.(string); s == text {
			keys = append(keys, short(k))
		}
	}
	if len(keys) == 0 {
		return "?"
	}
	slices.Sort(keys)
	return strings.Join(keys, "|")
}

// writtenItems normalizes the two shapes a dropdown's items decode to.
func writtenItems(v any) []map[string]any {
	switch t := v.(type) {
	case []map[string]any:
		return t
	case []any:
		var out []map[string]any
		for _, e := range t {
			if m, ok := e.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}
