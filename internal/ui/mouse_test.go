package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func send(t *testing.T, a *App, msg tea.Msg) {
	t.Helper()
	_, cmd := a.Update(msg)
	drain(t, a, cmd)
}

func clickAt(t *testing.T, a *App, x, y int) {
	t.Helper()
	send(t, a, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func wheelAt(t *testing.T, a *App, x, y int, b tea.MouseButton) {
	t.Helper()
	send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: b})
}

// find is the cell where text is drawn, looking in the left pane below the
// header unless the header is asked for.
func find(t *testing.T, a *App, text string, header bool) (x, y int) {
	t.Helper()
	leftW, _, _ := a.geometry()
	for row, line := range strings.Split(screen(a), "\n") {
		if (row == 0) != header {
			continue
		}
		if !header {
			line = ansi.Cut(line, 0, leftW)
		}
		if at := strings.Index(line, text); at >= 0 {
			return ansi.StringWidth(line[:at]), row
		}
	}
	t.Fatalf("%q not on screen:\n%s", text, screen(a))
	return 0, 0
}

func clickText(t *testing.T, a *App, text string) {
	t.Helper()
	x, y := find(t, a, text, false)
	clickAt(t, a, x, y)
}

func selectedBranch(t *testing.T, a *App) string {
	t.Helper()
	b, ok := a.br.selected()
	if !ok {
		t.Fatal("no branch selected")
	}
	return b.Name
}

func currentBranch(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(gitIn(t, dir, "branch", "--show-current"))
}

// selectOther moves the selection off name, so a click on it has work to do.
func selectOther(t *testing.T, a *App, name string) {
	t.Helper()
	for _, k := range []string{"g", "G"} {
		press(t, a, k)
		if selectedBranch(t, a) != name {
			return
		}
	}
	t.Fatalf("nothing but %q to select", name)
}

func TestMouseTabs(t *testing.T) {
	a, _ := startApp(t)
	for _, tab := range []struct {
		label string
		view  viewID
	}{{"3 Log", viewLog}, {"2 Status", viewStatus}, {"6 Worktrees", viewWorktrees}, {"7 Tags", viewTags}, {"1 Branches", viewBranches}} {
		x, y := find(t, a, tab.label, true)
		clickAt(t, a, x, y)
		if a.view != tab.view {
			t.Errorf("click %q: view = %d", tab.label, a.view)
		}
	}
}

func TestMouseTabWhileFiltering(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "/", "m")
	x, y := find(t, a, "3 Log", true)
	clickAt(t, a, x, y)
	if a.view != viewLog || a.br.list.filtering || a.br.list.filter != "m" {
		t.Errorf("view=%d filtering=%v filter=%q", a.view, a.br.list.filtering, a.br.list.filter)
	}
}

func TestMouseSelectsRow(t *testing.T) {
	a, dir := startApp(t)
	selectOther(t, a, "feature")
	a.enterDetail()
	clickText(t, a, "feature")
	if got := selectedBranch(t, a); got != "feature" {
		t.Errorf("selected %q", got)
	}
	if a.detailFocus {
		t.Error("the list was not focused")
	}
	if !strings.Contains(a.dt.title, "feature") {
		t.Errorf("detail title %q", a.dt.title)
	}
	if got := currentBranch(t, dir); got != "main" {
		t.Errorf("one click switched to %q", got)
	}
}

// The banner of an operation in progress pushes the panes down a row.
func TestMouseSelectsRowBelowBanner(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "feature")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "ahead")
	gitIn(t, dir, "switch", "-q", "main")
	gitIn(t, dir, "merge", "-q", "--no-ff", "--no-commit", "feature")
	press(t, a, "r")
	if a.bannerText() == "" {
		t.Fatal("no banner")
	}
	selectOther(t, a, "feature")
	clickText(t, a, "feature")
	if got := selectedBranch(t, a); got != "feature" {
		t.Errorf("selected %q", got)
	}
}

func TestMouseDoubleClickSwitches(t *testing.T) {
	a, dir := startApp(t)
	x, y := find(t, a, "feature", false)
	clickAt(t, a, x, y)
	clickAt(t, a, x, y)
	if got := currentBranch(t, dir); got != "feature" {
		t.Errorf("on %q", got)
	}
}

func TestMouseNoDoubleClick(t *testing.T) {
	cases := map[string]func(a *App, x, y int) (int, int){
		"too slow": func(a *App, x, y int) (int, int) {
			a.lastClick.at = a.lastClick.at.Add(-doubleClickTime - time.Millisecond)
			return x, y
		},
		"another cell": func(_ *App, x, y int) (int, int) { return x + 1, y },
		"a key between": func(a *App, x, y int) (int, int) {
			a.Update(keyMsg("tab"))
			return x, y
		},
		"another item under the pointer": func(a *App, x, y int) (int, int) {
			a.lastClick.id = "refs/heads/gone"
			return x, y
		},
	}
	for name, between := range cases {
		t.Run(name, func(t *testing.T) {
			a, dir := startApp(t)
			x, y := find(t, a, "feature", false)
			clickAt(t, a, x, y)
			x, y = between(a, x, y)
			clickAt(t, a, x, y)
			if got := currentBranch(t, dir); got != "main" {
				t.Errorf("switched to %q", got)
			}
		})
	}
}

// A double click below the list or on a heading must not act on the selection.
func TestMouseDoubleClickOnNothing(t *testing.T) {
	a, dir := startApp(t)
	clickText(t, a, "feature")
	a.lastClick = click{}
	_, _, bodyH := a.geometry()
	for _, y := range []int{1, bodyH - 1} { // top border, an empty row
		clickAt(t, a, 3, y)
		clickAt(t, a, 3, y)
	}
	if a.br.list.skipped(a.br.list.idx[0]) {
		clickAt(t, a, 3, 2)
		clickAt(t, a, 3, 2)
	}
	if got := currentBranch(t, dir); got != "main" {
		t.Errorf("switched to %q", got)
	}
}

func TestMouseWheel(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "a.txt", strings.Repeat("line\n", 200)); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2")

	leftW, _, _ := a.geometry()
	wheelAt(t, a, leftW+5, 5, tea.MouseWheelDown)
	if got := a.dt.vp.YOffset(); got != wheelLines {
		t.Errorf("diff offset %d", got)
	}
	wheelAt(t, a, leftW+5, 5, tea.MouseWheelUp)
	if got := a.dt.vp.YOffset(); got != 0 {
		t.Errorf("diff offset %d after scrolling back", got)
	}

	press(t, a, "1", "g")
	before := selectedBranch(t, a)
	wheelAt(t, a, 5, 5, tea.MouseWheelDown)
	after := selectedBranch(t, a)
	if after == before {
		t.Errorf("wheel did not move from %q", before)
	}
	wheelAt(t, a, 5, 0, tea.MouseWheelUp) // the header
	if got := selectedBranch(t, a); got != after {
		t.Errorf("wheel over the header moved to %q", got)
	}
	wheelAt(t, a, 5, 5, tea.MouseWheelUp)
	if got := selectedBranch(t, a); got != before {
		t.Errorf("wheel up: %q", got)
	}
}

// Moving the file list leaves hunk mode, so no hunk key lands on another file.
func TestMouseWheelLeavesHunkMode(t *testing.T) {
	a, dir := startApp(t)
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := writeFile(dir, name, "x\n"); err != nil {
			t.Fatal(err)
		}
	}
	press(t, a, "r", "2", "tab")
	if !a.detailFocus {
		t.Fatal("not in the diff pane")
	}
	wheelAt(t, a, 5, 5, tea.MouseWheelDown)
	if a.detailFocus {
		t.Error("still in the diff pane")
	}
}

func TestMouseClickFocusesDetail(t *testing.T) {
	a, _ := startApp(t)
	leftW, _, _ := a.geometry()
	clickAt(t, a, leftW, 5) // border
	if a.detailFocus {
		t.Error("a border took the click")
	}
	clickAt(t, a, leftW+5, 5)
	if !a.detailFocus {
		t.Error("not focused")
	}
}

// Compare draws a heading above its list.
func TestMouseCompareRow(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "feature")
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := writeFile(dir, name, "x\n"); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "two files")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	clickText(t, a, "feature")
	press(t, a, "v")
	if a.view != viewCompare {
		t.Fatalf("view %d", a.view)
	}
	clickText(t, a, "two.txt")
	if got := a.dt.title; !strings.Contains(got, "two.txt") {
		t.Errorf("selected %q", got)
	}
}

func TestMouseIgnoredByOverlays(t *testing.T) {
	for name, open := range map[string]string{"modal": "n", "palette": ":"} {
		t.Run(name, func(t *testing.T) {
			a, _ := startApp(t)
			selectOther(t, a, "feature")
			x, y := find(t, a, "feature", false)
			tx, ty := find(t, a, "3 Log", true)
			press(t, a, open)
			before := selectedBranch(t, a)
			clickAt(t, a, x, y)
			clickAt(t, a, tx, ty)
			wheelAt(t, a, x, y, tea.MouseWheelDown)
			if a.view != viewBranches || selectedBranch(t, a) != before {
				t.Errorf("view=%d selected=%q", a.view, selectedBranch(t, a))
			}
			if (a.modal == nil) == (a.pal == nil) {
				t.Error("the overlay closed")
			}
		})
	}
}

func TestMouseHelp(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "?")
	wheelAt(t, a, 5, 5, tea.MouseWheelDown)
	if a.helpVP.YOffset() == 0 {
		t.Error("help did not scroll")
	}
	clickAt(t, a, 5, 5)
	if !a.help {
		t.Error("a click closed the help")
	}
}

func TestMouseToggle(t *testing.T) {
	a, _ := startApp(t)
	if a.View().MouseMode != tea.MouseModeCellMotion {
		t.Error("mouse is not on by default")
	}
	selectOther(t, a, "feature")
	x, y := find(t, a, "feature", false)
	press(t, a, "ctrl+o")
	if a.View().MouseMode != tea.MouseModeNone || a.info != "mouse off" {
		t.Errorf("mode=%v info=%q", a.View().MouseMode, a.info)
	}
	clickAt(t, a, x, y)
	if got := selectedBranch(t, a); got == "feature" {
		t.Errorf("selected %q with the mouse off", got)
	}
	press(t, a, "ctrl+o")
	clickAt(t, a, x, y)
	if got := selectedBranch(t, a); got != "feature" || a.info != "mouse on" {
		t.Errorf("selected %q info=%q", got, a.info)
	}
}

func TestMouseSetting(t *testing.T) {
	defer func(v bool) { mouseDefault = v }(mouseDefault)
	for v, want := range map[string]bool{"": true, "on": true, "off": false} {
		SetMouse(v)
		if a := New(t.TempDir()); a.mouse != want {
			t.Errorf("SetMouse(%q): mouse = %v", v, a.mouse)
		}
	}
}

func TestMouseClickWhileFiltering(t *testing.T) {
	a, dir := startApp(t)
	selectOther(t, a, "feature")
	press(t, a, "/", "a")
	clickText(t, a, "feature")
	if got := selectedBranch(t, a); got != "feature" || !a.br.list.filtering {
		t.Errorf("selected %q filtering=%v", got, a.br.list.filtering)
	}
	// As with enter, a double click only accepts the filter.
	x, y := find(t, a, "feature", false)
	clickAt(t, a, x, y)
	if a.br.list.filtering || currentBranch(t, dir) != "main" {
		t.Errorf("filtering=%v branch=%q", a.br.list.filtering, currentBranch(t, dir))
	}
}

// Rebase and fixup draw a heading above their commits too.
func TestMouseRebaseRow(t *testing.T) {
	a, _ := startRebaseFlow(t)
	press(t, a, "i")
	if a.view != viewRebase {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
	for _, subject := range []string{"two", "three", "one"} {
		clickText(t, a, "  "+subject)
		if got, ok := a.rb.selected(); !ok || got.Commit.Subject != subject {
			t.Errorf("clicked %q, selected %q", subject, got.Commit.Subject)
		}
		a.lastClick = click{}
	}
}

// While a rebase runs the plan must stay put, whatever is clicked.
func TestMouseWhilePlanRuns(t *testing.T) {
	a, _ := startRebaseFlow(t)
	press(t, a, "i")
	if a.view != viewRebase {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
	x, y := find(t, a, "  two", false)
	tx, ty := find(t, a, "3 Log", true)
	a.rb.running = true
	before := a.rb.list.cursor
	clickAt(t, a, x, y)
	wheelAt(t, a, x, y, tea.MouseWheelDown)
	clickAt(t, a, tx, ty)
	if a.view != viewRebase || !a.rb.running || a.rb.list.cursor != before {
		t.Errorf("view=%d running=%v cursor %d -> %d", a.view, a.rb.running, before, a.rb.list.cursor)
	}
}

// Stash apply has no confirm: the double click must hit the stash it shows.
func TestMouseDoubleClickAppliesStash(t *testing.T) {
	a, dir := startApp(t)
	for _, name := range []string{"older", "newer"} {
		if err := writeFile(dir, name+".txt", "x\n"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "stash", "push", "-q", "-u", "-m", name)
	}
	press(t, a, "r", "4")
	x, y := find(t, a, "older", false)
	clickAt(t, a, x, y)
	clickAt(t, a, x, y)
	if got := readFile(t, dir, "older.txt"); got != "x\n" {
		t.Errorf("older.txt = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "newer.txt")); !os.IsNotExist(err) {
		t.Errorf("the other stash was applied: %v", err)
	}
}

// The diff pane's keys must not end up in a filter left open.
func TestMouseDetailClickAcceptsFilter(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "/", "a")
	leftW, _, _ := a.geometry()
	clickAt(t, a, leftW+5, 5)
	if !a.detailFocus || a.br.list.filtering || a.br.list.filter != "a" {
		t.Errorf("focus=%v filtering=%v filter=%q", a.detailFocus, a.br.list.filtering, a.br.list.filter)
	}
}

func TestMouseToggleOverHelpAndFilter(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "?", "ctrl+o")
	if a.mouse || !a.help {
		t.Errorf("help: mouse=%v help=%v", a.mouse, a.help)
	}
	press(t, a, "esc", "/", "a", "ctrl+o")
	if !a.mouse || !a.br.list.filtering || a.br.list.filter != "a" {
		t.Errorf("filter: mouse=%v filtering=%v filter=%q", a.mouse, a.br.list.filtering, a.br.list.filter)
	}
}
