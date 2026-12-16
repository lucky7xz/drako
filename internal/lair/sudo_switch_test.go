package lair

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/lucky7xz/drako/internal/profile"
)

// The anchor the Sudo Switch uses: a word only counts when it starts a command.
const sudoSwitchAnchor = `(^ *|[";|&(] *|(^ *|[^a-zA-Z])(then|else|elif|if) +)`

var (
	startsWithSudo = regexp.MustCompile(`(?m)` + sudoSwitchAnchor + `sudo [a-zA-Z]`)
	startsWithDoas = regexp.MustCompile(`(?m)` + sudoSwitchAnchor + `doas [a-zA-Z]`)
)

// A sample deck with every place a sudo can start a command, and the places
// it must be left alone: a description, a flag form, a word that ends in sudo.
const sudoSample = `[[commands]]
name = "Sample"
items = [
  { name = "one", description = "uses sudo to install", command = "sudo apt update" },
  { name = "two", command = '''
sudo pacman -S x
if sudo true; then sudo ls; fi
echo hi | sudo tee /x && sudo rm /x
for t in a b; do
    sudo apk add "$t"
done
sudo -e /etc/hosts
pseudo apt
''' },
]
`

func sudoSampleWith(word string) string {
	if word == "" {
		return strings.NewReplacer(
			`"sudo apt update"`, `"apt update"`,
			"\nsudo pacman", "\npacman",
			"if sudo true; then sudo ls", "if true; then ls",
			"| sudo tee /x && sudo rm", "| tee /x && rm",
			"    sudo apk", "    apk",
		).Replace(sudoSample)
	}
	return strings.NewReplacer(
		`"sudo apt update"`, `"`+word+` apt update"`,
		"\nsudo pacman", "\n"+word+" pacman",
		"if sudo true; then sudo ls", "if "+word+" true; then "+word+" ls",
		"| sudo tee /x && sudo rm", "| "+word+" tee /x && "+word+" rm",
		"    sudo apk", "    "+word+" apk",
	).Replace(sudoSample)
}

// The Sudo Switch rewrites every deck in the config folder, the Core deck that
// holds it included. It runs here on a copy of every shipped deck plus the
// sample, under each shell a deck may run in: sudo → doas → sudo must give
// back every file byte for byte, and its own script must never change.
func TestSudoSwitch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs the Linux variant under a POSIX shell")
	}
	core, err := bootstrapFS.ReadFile("bootstrap/core.profile.toml")
	if err != nil {
		t.Fatalf("embedded core profile missing: %v", err)
	}
	script := sudoSwitchScript(t, core)

	for _, shell := range []string{"bash", "sh", "zsh", "busybox"} {
		t.Run(shell, func(t *testing.T) {
			bin, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("%s not installed", shell)
			}
			testSudoSwitchUnder(t, shell, bin, script)
		})
	}
}

func testSudoSwitchUnder(t *testing.T, shell, bin, script string) {
	home := t.TempDir()
	cfg := filepath.Join(home, ".config", "drako")
	err := fs.WalkDir(bootstrapFS, "bootstrap", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".toml") {
			return err
		}
		raw, err := bootstrapFS.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join(cfg, filepath.FromSlash(strings.TrimPrefix(path, "bootstrap/")))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, raw, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	sample := filepath.Join(cfg, "inventory", "sample.profile.toml")
	if err := os.MkdirAll(filepath.Dir(sample), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sample, []byte(sudoSample), 0o644); err != nil {
		t.Fatal(err)
	}
	orig := sudoSwitchDecks(t, cfg)
	sudoBefore := 0
	for _, raw := range orig {
		sudoBefore += len(startsWithSudo.FindAllString(raw, -1))
	}

	// date gives each run its own backup name, in order. A function, because
	// busybox sh runs its own date before any on PATH.
	counter := filepath.Join(t.TempDir(), "date.n")
	date := `date() { dn=$(cat "` + counter + `" 2>/dev/null || echo 0); dn=$((dn + 1)); echo $dn > "` + counter + `"; printf '20260101-%06d\n' $dn; }` + "\n"
	path := os.Getenv("PATH")
	argv := []string{bin, "-c", date + script}
	if shell == "busybox" {
		// Only busybox's own tools, as on Alpine.
		applets := t.TempDir()
		for _, a := range []string{"sh", "sed", "grep", "find", "sort", "awk", "wc", "tr", "cp", "mkdir", "ls", "dirname", "cat"} {
			if err := os.Symlink(bin, filepath.Join(applets, a)); err != nil {
				t.Fatal(err)
			}
		}
		path = applets
		argv = []string{bin, "sh", "-c", date + script}
	}
	run := func(input string) string {
		t.Helper()
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = []string{"PATH=" + path, "HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("input %q: %v\n%s", input, err, out)
		}
		return string(out)
	}
	backups := func() []string {
		m, _ := filepath.Glob(filepath.Join(cfg, "sudo-backup-*"))
		return m
	}
	same := func(step string, want map[string]string) {
		t.Helper()
		got := sudoSwitchDecks(t, cfg)
		for rel, w := range want {
			if got[rel] != w {
				t.Errorf("%s: %s differs from the original", step, rel)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: %d decks, want %d", step, len(got), len(want))
		}
	}
	countAll := func(re *regexp.Regexp) int {
		n := 0
		for _, raw := range sudoSwitchDecks(t, cfg) {
			n += len(re.FindAllString(raw, -1))
		}
		return n
	}
	ownScript := func(step string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(cfg, "core.profile.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if got := sudoSwitchScript(t, raw); got != script {
			t.Errorf("%s: the Sudo Switch changed its own script", step)
		}
	}
	sampleIs := func(step, want string) {
		t.Helper()
		got, _ := os.ReadFile(sample)
		if string(got) != want {
			t.Errorf("%s: sample deck is\n%s\nwant\n%s", step, got, want)
		}
	}

	// 5) cancel and 2) with no doas anywhere change nothing.
	if out := run("5\n"); !strings.Contains(out, "Cancelled.") {
		t.Errorf("cancel: %s", out)
	}
	if out := run("2\n"); !strings.Contains(out, "Nothing to change.") {
		t.Errorf("sudo with no doas: %s", out)
	}
	same("nothing to change", orig)
	if len(backups()) != 0 {
		t.Fatalf("nothing changed, yet a backup was made: %v", backups())
	}

	// 1) sudo → doas.
	out := run("1\n")
	if !strings.Contains(out, "📦 Backup: sudo-backup-20260101-000001") {
		t.Errorf("use doas: no backup line\n%s", out)
	}
	sampleIs("use doas", sudoSampleWith("doas"))
	if n := countAll(startsWithSudo); n != 0 {
		t.Errorf("use doas: %d commands still start with sudo", n)
	}
	if n := countAll(startsWithDoas); n != sudoBefore {
		t.Errorf("use doas: %d commands start with doas, want %d", n, sudoBefore)
	}
	ownScript("use doas")
	// The backup holds exactly the decks that had a sudo, as they were.
	bk := filepath.Join(cfg, "sudo-backup-20260101-000001")
	for rel, raw := range orig {
		got, err := os.ReadFile(filepath.Join(bk, rel))
		if startsWithSudo.MatchString(raw) != (err == nil) {
			t.Errorf("use doas: %s in the backup: %v, holds a sudo: %v", rel, err == nil, startsWithSudo.MatchString(raw))
		}
		if err == nil && string(got) != raw {
			t.Errorf("use doas: backup of %s differs from the original", rel)
		}
	}

	// 2) doas → sudo gives back every file byte for byte.
	run("2\n")
	same("use sudo again", orig)

	// 3) removes both: the sample holds one of each to start with.
	mixed := strings.Replace(sudoSample, "\nsudo pacman", "\ndoas pacman", 1)
	if err := os.WriteFile(sample, []byte(mixed), 0o644); err != nil {
		t.Fatal(err)
	}
	run("3\n")
	sampleIs("remove both", sudoSampleWith(""))
	if n := countAll(startsWithSudo) + countAll(startsWithDoas); n != 0 {
		t.Errorf("remove both: %d commands still start with sudo or doas", n)
	}
	ownScript("remove both")

	// 4) restores the newest backup, the one taken before 3.
	if got := len(backups()); got != 3 {
		t.Errorf("%d backups, want 3: %v", got, backups())
	}
	out = run("4\n1\n")
	if !strings.Contains(out, "✅ Restored sudo-backup-20260101-000003") {
		t.Errorf("restore: %s", out)
	}
	want := map[string]string{}
	for rel, raw := range orig {
		want[rel] = raw
	}
	want[filepath.Join("inventory", "sample.profile.toml")] = mixed
	same("restore", want)
}

// sudoSwitchScript is the Sudo Switch's Linux text in a Core deck.
func sudoSwitchScript(t *testing.T, raw []byte) string {
	t.Helper()
	pf, _, err := profile.Decode(raw, []string{"linux_generic"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pf.Commands {
		for _, it := range c.Items {
			if it.Name == "🚨 Sudo Switch" {
				return it.Command
			}
		}
	}
	t.Fatal("no Sudo Switch item")
	return ""
}

// sudoSwitchDecks maps every deck under cfg, backups left out, to its text.
func sudoSwitchDecks(t *testing.T, cfg string) map[string]string {
	t.Helper()
	decks := map[string]string{}
	err := filepath.WalkDir(cfg, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(cfg, path)
		if d.IsDir() && strings.HasPrefix(rel, "sudo-backup-") {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".toml") {
			return nil
		}
		raw, err := os.ReadFile(path)
		decks[rel] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return decks
}
