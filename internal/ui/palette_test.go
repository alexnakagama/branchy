package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// selectedAction is the name of the action under the palette cursor.
func selectedAction(t *testing.T, a *App) string {
	t.Helper()
	if a.pal == nil {
		t.Fatal("the palette is closed")
	}
	i := a.pal.list.selected()
	if i < 0 {
		return ""
	}
	return a.pal.items[i].act.name
}

func TestPaletteRunsAction(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":")
	mustContain(t, a, "type to search", "Switch to branch", "esc close")
	typeText(t, a, "go to stash")
	if got := selectedAction(t, a); got != "Go to Stash" {
		t.Fatalf("selected %q", got)
	}
	press(t, a, "enter")
	if a.pal != nil || a.view != viewStash {
		t.Fatalf("palette open: %v, view %d", a.pal != nil, a.view)
	}
}

func TestPaletteOpensPrompt(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "ctrl+p")
	typeText(t, a, "new branch")
	press(t, a, "enter")
	if a.pal != nil || a.modal == nil || a.modal.prompt == nil {
		t.Fatal("no prompt")
	}
	mustContain(t, a, "New branch from HEAD")
}

func TestPaletteWhileFiltering(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "/", ":")
	if a.pal != nil || a.br.list.filter != ":" {
		t.Fatalf("`:` must be filter text, filter %q", a.br.list.filter)
	}
	press(t, a, "backspace", "ctrl+p")
	if a.pal == nil {
		t.Fatal("ctrl+p did not open the palette")
	}
	press(t, a, "esc")
	if a.pal != nil || !a.br.list.filtering {
		t.Fatal("esc must go back to the filter")
	}
	// Running an action ends the filter, so its key is not typed into it.
	press(t, a, "ctrl+p")
	typeText(t, a, "new branch")
	press(t, a, "enter")
	if a.br.list.filter != "" || a.modal == nil {
		t.Fatalf("filter %q, modal %v", a.br.list.filter, a.modal != nil)
	}
}

func TestPaletteUnavailable(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":")
	typeText(t, a, "continue")
	mustContain(t, a, "Continue operation · no operation in progress")
	press(t, a, "enter")
	if a.pal == nil || a.info != "" || a.err != "" {
		t.Fatalf("enter on a dimmed action must do nothing: info %q, err %q", a.info, a.err)
	}
	typeText(t, a, "zzz")
	mustContain(t, a, "No matching command.")
	press(t, a, "enter", "esc")
	if a.pal != nil {
		t.Fatal("esc did not close the palette")
	}
}

func TestPaletteFromDetailPane(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "new.txt", "x\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "tab")
	if !a.detailFocus {
		t.Fatal("detail pane not focused")
	}
	press(t, a, ":")
	typeText(t, a, "stage or unstage")
	press(t, a, "enter")
	if e, ok := a.st.selected(); !ok || e.sec != secStaged {
		t.Fatalf("the file was not staged: %q %q", a.err, screen(a))
	}
}

func TestPaletteMovesAndCloses(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "?", "ctrl+p")
	if a.help || a.pal == nil {
		t.Fatal("ctrl+p must replace help with the palette")
	}
	first := selectedAction(t, a)
	press(t, a, "down")
	second := selectedAction(t, a)
	press(t, a, "ctrl+n", "ctrl+p", "up")
	if got := selectedAction(t, a); first == second || got != first {
		t.Fatalf("moved %q, %q, back to %q", first, second, got)
	}
	// j and q are text here.
	typeText(t, a, "qj")
	if a.pal.query != "qj" {
		t.Fatalf("query %q", a.pal.query)
	}
	for range paletteMaxQuery + 5 {
		press(t, a, "x")
	}
	if n := len([]rune(a.pal.query)); n != paletteMaxQuery {
		t.Fatalf("query is %d runes", n)
	}
}

// A confirm that finishes loading under the palette must not take the keys
// typed into it.
func TestPaletteDropsLateDialog(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":")
	ran := false
	a.confirmDialog(confirmSpec{body: dialogBody{dText("late?")}}, func() tea.Cmd { ran = true; return nil })
	a.Update(tea.FocusMsg{})
	if a.modal != nil || a.pal == nil || a.info != paletteDropped {
		t.Fatalf("modal %v, info %q", a.modal != nil, a.info)
	}
	press(t, a, "y")
	if ran || a.pal.query != "y" {
		t.Fatal("the key reached the dialog")
	}
}

func TestPaletteFollowsState(t *testing.T) {
	a, _ := startApp(t)
	a.busy = "fetch"
	press(t, a, ":")
	typeText(t, a, "new branch")
	mustContain(t, a, "busy: fetch is running")
	press(t, a, "enter")
	if a.pal == nil || a.modal != nil {
		t.Fatal("ran while busy")
	}
	a.Update(opDoneMsg{name: "fetch"})
	if got := selectedAction(t, a); got != "New branch from HEAD" || strings.Contains(screen(a), "busy:") {
		t.Fatalf("stale palette, selected %q:\n%s", got, screen(a))
	}
}

func TestPaletteSortsAvailableFirst(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":")
	typeText(t, a, "o")
	unavailable := false
	for _, it := range a.pal.items {
		if it.reason != "" {
			unavailable = true
		} else if unavailable {
			t.Fatalf("%q is listed after an unavailable action", it.act.name)
		}
	}
}

func TestPaletteFitsSmallTerminal(t *testing.T) {
	a, _ := startApp(t)
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	press(t, a, ":")
	check := func() {
		t.Helper()
		lines := strings.Split(screen(a), "\n")
		if len(lines) != minHeight || slices.ContainsFunc(lines, func(l string) bool { return lipgloss.Width(l) > minWidth }) {
			t.Fatalf("does not fit %dx%d:\n%s", minWidth, minHeight, screen(a))
		}
		mustContain(t, a, "esc close")
	}
	check()
	for range 40 {
		press(t, a, "down")
	}
	check()
	mustContain(t, a, "Quit")

	a.Update(tea.WindowSizeMsg{Width: minWidth - 1, Height: minHeight})
	if a.pal != nil {
		t.Fatal("an invisible palette stayed open")
	}
	press(t, a, ":")
	if a.pal != nil {
		t.Fatal("opened on a terminal that is too small")
	}
}

func TestPaletteInRebaseViews(t *testing.T) {
	a, _ := startApp(t)
	a.view, a.rb.fixup = viewRebase, true
	press(t, a, ":")
	if a.pal == nil {
		t.Fatal("`:` is swallowed in fixup mode")
	}
	press(t, a, "esc")
	a.rb.fixup, a.rb.running = false, true
	press(t, a, ":")
	if a.pal == nil {
		t.Fatal("`:` is swallowed while the plan runs")
	}
}

// pressThenPalette presses k and opens the palette before its result arrives.
func pressThenPalette(t *testing.T, a *App, k string) {
	t.Helper()
	_, cmd := a.Update(keyMsg(k))
	a.Update(keyMsg(":"))
	if a.pal == nil {
		t.Fatal("the palette did not open")
	}
	drain(t, a, cmd)
	if a.modal != nil {
		t.Fatal("a dialog opened under the palette")
	}
}

func TestPaletteKeepsRejectedPushNews(t *testing.T) {
	a, dir, bare := tracked(t)
	pushFromElsewhere(t, bare, "their work")
	commitIn(t, dir, "mine.txt", "mine.txt\n", "my work")
	press(t, a, "r")
	pressThenPalette(t, a, "P")
	if !strings.HasPrefix(a.err, rejectedPrefix) || !strings.Contains(a.err, "origin/main") {
		t.Errorf("err=%q info=%q", a.err, a.info)
	}
	if a.br.rejected != "" || a.br.rebaseOnto != "" || a.busy != "" {
		t.Errorf("left over: rejected %q, onto %q, busy %q", a.br.rejected, a.br.rebaseOnto, a.busy)
	}
}

// The same when the palette opens while the rebase preview is loading.
func TestPaletteDuringRejectedPreview(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":")
	a.br.rejected = "main"
	a.Update(integrateMsg{kind: kindRebase, head: "main", branch: git.Branch{Name: "origin/main"},
		in: git.Integration{Incoming: 1, Outgoing: 1}})
	if a.modal != nil || a.err != rebaseLater("origin/main") {
		t.Errorf("modal=%v err=%q", a.modal != nil, a.err)
	}
}

func TestPaletteKeepsAmbiguousRemoteNews(t *testing.T) {
	a, dir := startIsolated(t)
	bareRemote(t, dir, "origin")
	bareRemote(t, dir, "upstream")
	pressThenPalette(t, a, "P")
	if !strings.Contains(a.err, "nothing pushed") {
		t.Errorf("err=%q info=%q", a.err, a.info)
	}
}

func TestPaletteKeepsSwitchError(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "a.txt", "feature\n", "feature change")
	gitIn(t, dir, "switch", "-q", "main")
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "1")
	pressThenPalette(t, a, "enter")
	if a.err == "" || a.sh.pendingOffer != nil {
		t.Errorf("err=%q info=%q", a.err, a.info)
	}
}

func TestPaletteHoldsBackScanAndRefresh(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":")
	if a.quiet() {
		t.Error("auto-refresh must wait for the palette")
	}
	a.Update(rebaseScanMsg{})
	if a.view != viewBranches || a.pal == nil || !strings.Contains(a.info, "press i again") {
		t.Errorf("view %d, info %q", a.view, a.info)
	}
}

// A view that changes underneath leaves a usable palette, even with fewer rows.
func TestPaletteSurvivesViewChange(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":")
	for range 30 {
		press(t, a, "down")
	}
	a.view, a.rb.running = viewRebase, true
	a.Update(tea.FocusMsg{})
	if got := selectedAction(t, a); got == "" {
		t.Error("nothing selected")
	}
	mustContain(t, a, "Quit")
}

func TestPaletteKeepsSelectionOnItsAction(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, ":", "down", "down", "down")
	want := selectedAction(t, a)
	a.Update(tea.FocusMsg{})
	if got := selectedAction(t, a); got != want {
		t.Errorf("selection moved from %q to %q", want, got)
	}
}

func TestPaletteShowsEndOfLongQuery(t *testing.T) {
	a, _ := startApp(t)
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	a.op = git.OpRebase // the banner takes a row
	a.Update(tea.FocusMsg{})
	press(t, a, ":")
	typeText(t, a, strings.Repeat("a", 58)+"END")
	mustContain(t, a, "END▏", "esc close")
	if n := len(strings.Split(screen(a), "\n")); n != minHeight {
		t.Errorf("%d lines:\n%s", n, screen(a))
	}
}
