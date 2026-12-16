package multiplex

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func cells(n int) []Command {
	out := make([]Command, n)
	for i := range out {
		out[i] = Command{
			Name: fmt.Sprintf("cell %d", i+1),
			Argv: []string{"bash", "-lc", fmt.Sprintf("echo %d", i+1)},
		}
	}
	return out
}

// scriptPaths mirrors what Launch writes, so plan tests see the real filenames.
func scriptPaths(cmds []Command, dir string) []string {
	out := make([]string, len(cmds))
	for i, c := range cmds {
		out[i] = filepath.Join(dir, scriptName(i, c))
	}
	return out
}

func planFor(t *testing.T, cmds []Command, tabs []int, inside bool) Session {
	t.Helper()
	s, err := Plan("drako-1", cmds, tabs, scriptPaths(cmds, "/tmp/x"), inside)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// subcommands splits one tmux call into its ";"-chained commands, verb first.
func subcommands(step []string) [][]string {
	var out [][]string
	cur := []string{}
	for _, a := range step[1:] {
		if a == ";" {
			out, cur = append(out, cur), []string{}
			continue
		}
		cur = append(cur, a)
	}
	return append(out, cur)
}

// stepVerbs lists every tmux command the plan runs, in order, for shape assertions.
func stepVerbs(s Session) []string {
	var verbs []string
	for _, step := range s.Steps {
		if len(step) < 2 || step[0] != "tmux" {
			verbs = append(verbs, "INVALID:"+strings.Join(step, " "))
			continue
		}
		for _, sub := range subcommands(step) {
			verbs = append(verbs, sub[0])
		}
	}
	return verbs
}

func wantVerbs(t *testing.T, s Session, want ...string) {
	t.Helper()
	got := stepVerbs(s)
	if len(got) != len(want) {
		t.Fatalf("steps = %v, want verbs %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("step %d = %q, want %q (all: %v)", i, got[i], want[i], got)
		}
	}
}

func TestPlan_SingleCommand(t *testing.T) {
	s := planFor(t, cells(1), []int{1}, false)
	wantVerbs(t, s, "new-session", "attach-session")
	if !s.Attach {
		t.Error("outside tmux, the last step hands the terminal over")
	}
	if !strings.Contains(strings.Join(s.Steps[0], " "), "/tmp/x/") {
		t.Errorf("new-session must run the script by its full path: %v", s.Steps[0])
	}
}

// One tab holding every cell: the session's first window, then a split per
// extra cell.
func TestPlan_OneTabOfFourPanes(t *testing.T) {
	s := planFor(t, cells(4), []int{4}, false)
	wantVerbs(t, s, "new-session", "split-window", "split-window", "split-window", "attach-session")
}

// A tmux tab is split as a herdr tab is: ② to the right of ①, full height
// until ④ goes beneath it; ③ beneath ①.
func TestPlan_SplitsATabAsHerdrDoes(t *testing.T) {
	want := [][]string{
		{"split-window", "-h", "-t", "drako-1:.{top-left}"},
		{"split-window", "-v", "-t", "drako-1:.{top-left}"},
		{"split-window", "-v", "-t", "drako-1:.{top-right}"},
	}
	for n := 1; n <= PanesPerTab; n++ {
		var got [][]string
		for _, sub := range subcommands(planFor(t, cells(n), []int{n}, false).Steps[0]) {
			if sub[0] == "split-window" {
				got = append(got, sub[:4])
			}
		}
		if !slices.EqualFunc(got, want[:n-1], slices.Equal) {
			t.Errorf("a tab of %d panes splits %v, want %v", n, got, want[:n-1])
		}
	}
}

// Every pane paneTree splits must have a corner tmux can name it by.
func TestTmuxCorner_NamesEverySplitPane(t *testing.T) {
	for _, sp := range paneTree {
		if sp.parent >= len(tmuxCorner) {
			t.Errorf("paneTree splits pane %d, which tmuxCorner cannot name", sp.parent)
		}
	}
}

// Five cells used to explode into five windows. The vector decides now, so
// [4 1] is two tabs — four side by side, then one.
func TestPlan_TwoTabsFromFiveCells(t *testing.T) {
	s := planFor(t, cells(5), []int{4, 1}, false)
	wantVerbs(t, s, "new-session", "split-window", "split-window", "split-window",
		"new-window", "select-window", "attach-session")
	// A one-pane tab needs no split.
	if slices.Contains(s.Steps[1], "split-window") {
		t.Errorf("a single-pane tab must not be split: %v", s.Steps[1])
	}
	// Each new window takes focus; the batch opens on its first tab, as in herdr.
	if sel := s.Steps[2]; !slices.Equal(sel, []string{"tmux", "select-window", "-t", "drako-1:{start}"}) {
		t.Errorf("the attach must land on the first tab, got %v", sel)
	}
}

// A tab holds several cells, so it is named after all of them — the identity a
// pane cannot carry.
func TestPlan_TabsAreNamedAfterTheirCells(t *testing.T) {
	s := planFor(t, cells(5), []int{4, 1}, false)
	if first := strings.Join(s.Steps[0], " "); !strings.Contains(first, "cell 1·cell 2·cell 3·cell 4") {
		t.Errorf("the first tab must be named after its four cells: %v", s.Steps[0])
	}
	if second := strings.Join(s.Steps[1], " "); !strings.Contains(second, "cell 5") {
		t.Errorf("the second tab must be named after its cell: %v", s.Steps[1])
	}
}

// tmux ends a command at any argument ending in ";", so a name's own trailing
// ";" goes as "\;", which tmux turns back into ";".
func TestPlan_EscapesATabNameEndingInASemicolon(t *testing.T) {
	cmds := cells(1)
	cmds[0].Name = "build;"
	step := planFor(t, cmds, []int{1}, false).Steps[0]
	if i := slices.Index(step, "-n"); i < 0 || step[i+1] != `build\;` {
		t.Errorf("the name must reach tmux as build\\;, got %v", step)
	}
}

// tmux expands formats in a window name (#W, #{…}, #(cmd) runs a shell job),
// so every "#" goes doubled and the name shows as written.
func TestPlan_EscapesHashesInATabName(t *testing.T) {
	cmds := cells(1)
	cmds[0].Name = "C# #{session_name} #(touch x)"
	step := planFor(t, cmds, []int{1}, false).Steps[0]
	if i := slices.Index(step, "-n"); i < 0 || step[i+1] != "C## ##{session_name} ##(touch x)" {
		t.Errorf("every # must reach tmux doubled, got %v", step)
	}
}

// Inside tmux the batch gets its own windows; drako's pane is never split.
func TestPlan_InsideTmuxMakesItsOwnTabs(t *testing.T) {
	s := planFor(t, cells(3), []int{3}, true)
	wantVerbs(t, s, "new-window", "split-window", "split-window")
	if s.Attach {
		t.Error("nested launch must not attach (drako already owns a pane)")
	}
	// No session by name: the steps join the session drako is already in, and
	// a split names only a corner of the window just made.
	for _, step := range s.Steps {
		for i, a := range step {
			if a == "-t" && !strings.HasPrefix(step[i+1], "{") {
				t.Errorf("a nested step must not target a session by name: %v", step)
			}
		}
	}
}

func TestPlan_InsideTmuxTwoTabs(t *testing.T) {
	s := planFor(t, cells(6), []int{4, 2}, true)
	wantVerbs(t, s, "new-window", "split-window", "split-window", "split-window",
		"new-window", "split-window")
}

// The vector and the cells must agree, or panes would be dropped or invented.
func TestPlan_RejectsATabVectorThatMissesCells(t *testing.T) {
	cmds := cells(4)
	for _, tabs := range [][]int{nil, {3}, {5}, {2, 3}, {4, 0, 1}} {
		if _, err := Plan("s", cmds, tabs, scriptPaths(cmds, "/tmp/x"), false); err == nil {
			t.Errorf("tabs %v does not lay out 4 cells, want an error", tabs)
		}
	}
	// Any vector that does add up is accepted, however it splits them.
	for _, tabs := range [][]int{{4}, {2, 2}, {1, 1, 1, 1}} {
		if _, err := Plan("s", cmds, tabs, scriptPaths(cmds, "/tmp/x"), false); err != nil {
			t.Errorf("tabs %v lays out 4 cells, got %v", tabs, err)
		}
	}
}

// Plan is handed the scripts rather than deriving them, so a caller that
// passes the wrong number is a bug worth catching rather than an index panic.
func TestPlan_RejectsAScriptPerCellMismatch(t *testing.T) {
	if _, err := Plan("s", cells(3), []int{3}, []string{"/tmp/x/a.sh"}, false); err == nil {
		t.Error("three cells with one script must be rejected")
	}
}

// Panes run `sh <path>` as separate arguments, no shell line: an odd TMPDIR
// stays inert, and a noexec mount is fine because sh only reads the script.
func TestPlan_PanesRunTheScriptThroughShWithoutAShellLine(t *testing.T) {
	paths := scriptPaths(cells(3), "/tmp/my tmp;$(x)")
	s, err := Plan("drako-1", cells(3), []int{2, 1}, paths, false)
	if err != nil {
		t.Fatal(err)
	}
	var runs [][]string
	for _, step := range s.Steps {
		for _, sub := range subcommands(step) {
			if v := sub[0]; v == "new-session" || v == "new-window" || v == "split-window" {
				runs = append(runs, sub[len(sub)-2:])
			}
		}
	}
	if len(runs) != 3 {
		t.Fatalf("got %d pane-creating steps, want 3: %v", len(runs), s.Steps)
	}
	for i, r := range runs {
		if !slices.Equal(r, []string{"sh", paths[i]}) {
			t.Errorf("pane %d runs %q, want [sh %s]", i, r, paths[i])
		}
	}
}
