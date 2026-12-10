package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHunkLineMode(t *testing.T) {
	a, _ := hunkApp(t)
	press(t, a, "tab", "v")
	s := &a.st.hunk
	if !s.lines {
		t.Fatalf("v must enter line mode, err=%q", a.err)
	}
	// hunk 1 is: @@, " line 1", "-line 2", "+LINE 2", context
	check := func(step string, cur, anchor int) {
		t.Helper()
		if !s.lines || s.cur != cur || s.anchor != anchor {
			t.Errorf("%s: lines=%v cur=%d anchor=%d, want cur=%d anchor=%d", step, s.lines, s.cur, s.anchor, cur, anchor)
		}
	}
	check("enter", 2, 2)
	press(t, a, "k")
	check("k stops at the first changed line", 2, 2)
	press(t, a, "j")
	check("j", 3, 3)
	press(t, a, "down")
	check("down skips context", 3, 3)
	press(t, a, "up")
	check("up", 2, 2)
	press(t, a, "J")
	check("J extends", 3, 2)
	press(t, a, "K")
	check("K shrinks", 2, 2)

	press(t, a, "esc")
	if s.lines || !a.hunkMode() {
		t.Errorf("esc must go back to hunk mode: lines=%v hunkMode=%v", s.lines, a.hunkMode())
	}
	press(t, a, "v", "v")
	if s.lines {
		t.Error("v must toggle line mode off")
	}
	press(t, a, "v", "n")
	if s.lines || s.sel != 1 {
		t.Errorf("n must leave line mode and move: lines=%v sel=%d", s.lines, s.sel)
	}
	press(t, a, "v", "N")
	if s.lines || s.sel != 0 {
		t.Errorf("N must leave line mode and move: lines=%v sel=%d", s.lines, s.sel)
	}
	press(t, a, "v", "tab", "tab")
	if s.lines {
		t.Error("leaving the pane must end line mode")
	}
}

func TestHunkLineModeEndsWhenTheHunkChanges(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "tab", "v")
	changed := strings.Replace(numberedLines(40), "line 2\n", "other\n", 1)
	if err := writeFile(dir, "f.txt", changed); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r")
	if a.st.hunk.lines {
		t.Error("a hunk that changed must end line mode")
	}
}

func TestHunkLineModeRefusedForUntracked(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "u.txt", "u\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "tab", "v")
	if a.st.hunk.lines || !strings.Contains(a.err, "untracked") {
		t.Errorf("lines=%v err=%q", a.st.hunk.lines, a.err)
	}
}

func TestHunkLineModePaint(t *testing.T) {
	a, _ := hunkApp(t)
	press(t, a, "tab", "v")
	mustContain(t, a, "hunk 1/3 · lines 2–2", "▌@@", "┃")
	if n := strings.Count(screen(a), "┃"); n != 1 {
		t.Errorf("one line selected, %d marked:\n%s", n, screen(a))
	}
	press(t, a, "J")
	mustContain(t, a, "lines 2–3")
	if n := strings.Count(screen(a), "┃"); n != 2 {
		t.Errorf("two lines selected, %d marked:\n%s", n, screen(a))
	}
	press(t, a, "esc")
	if s := screen(a); strings.Contains(s, "┃") || strings.Contains(s, "· lines") {
		t.Errorf("esc must remove the line mark:\n%s", s)
	}

	// a short pane follows the cursor both ways
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 15})
	press(t, a, "tab", "tab", "v")
	a.dt.vp.GotoBottom()
	press(t, a, "j")
	mustContain(t, a, "┃")
	a.dt.vp.GotoTop()
	press(t, a, "k")
	mustContain(t, a, "┃")
}

func TestHunkLineStageAndUnstage(t *testing.T) {
	a, dir := hunkApp(t)
	before := readFile(t, dir, "f.txt")
	press(t, a, "tab", "v", "j", "space") // only "+LINE 2"
	if a.err != "" {
		t.Fatalf("err = %q", a.err)
	}
	staged := gitIn(t, dir, "diff", "--cached")
	if !strings.Contains(staged, "\n+LINE 2\n") || strings.Contains(staged, "\n-line 2\n") || strings.Contains(staged, "LINE 20") {
		t.Errorf("wrong lines staged:\n%s", staged)
	}
	if a.st.hunk.lines || !a.hunkMode() {
		t.Errorf("a changed hunk goes back to hunk mode: lines=%v hunkMode=%v", a.st.hunk.lines, a.hunkMode())
	}

	// unstage it from the staged section
	gitIn(t, dir, "add", "f.txt")
	press(t, a, "tab", "r", "tab", "v", "J", "space")
	if a.err != "" {
		t.Fatalf("err = %q", a.err)
	}
	staged = gitIn(t, dir, "diff", "--cached")
	if strings.Contains(staged, "\n+LINE 2\n") || !strings.Contains(staged, "LINE 20") || !strings.Contains(staged, "LINE 39") {
		t.Errorf("wrong lines unstaged:\n%s", staged)
	}
	if readFile(t, dir, "f.txt") != before {
		t.Error("unstage must keep the work tree")
	}
}

func TestHunkLineDiscardNeedsConfirmAndDefaultsToCancel(t *testing.T) {
	a, dir := hunkApp(t)
	before := readFile(t, dir, "f.txt")
	press(t, a, "tab", "v", "j", "x")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("x must open a confirm modal")
	}
	mustContain(t, a, "Discard lines 3–3 of hunk 1/3 of f.txt?")
	press(t, a, "enter") // default focus is Cancel
	if a.modal != nil || readFile(t, dir, "f.txt") != before {
		t.Fatal("enter on the default focus must cancel")
	}
	press(t, a, "x", "y")
	want := strings.Replace(before, "LINE 2\n", "", 1)
	if got := readFile(t, dir, "f.txt"); got != want {
		t.Errorf("wrong lines discarded:\n%s", got)
	}
}

func TestHunkLineDiscardRefusedInStagedSection(t *testing.T) {
	a, dir := hunkApp(t)
	gitIn(t, dir, "add", "f.txt")
	press(t, a, "r", "tab", "v", "x")
	if a.modal != nil || !strings.Contains(a.err, "unstaged") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}

func TestHunkLineMutationRefusedWhileBusy(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "tab", "v")
	a.busy = "fetch"
	press(t, a, "space")
	if !strings.Contains(a.err, "busy") || gitIn(t, dir, "diff", "--cached") != "" {
		t.Errorf("err=%q", a.err)
	}
	press(t, a, "x")
	if a.modal != nil {
		t.Error("discard must not open a modal while busy")
	}
	a.busy = ""
}

func TestHunkLineStaleDiffIsRefusedAndReloaded(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "tab", "v")
	// the file changes behind branchy's back
	if err := writeFile(dir, "f.txt", strings.Replace(numberedLines(40), "line 2\n", "other\n", 1)); err != nil {
		t.Fatal(err)
	}
	press(t, a, "space")
	if !strings.Contains(a.err, "not applied") {
		t.Errorf("err = %q", a.err)
	}
	if got := gitIn(t, dir, "diff", "--cached"); got != "" {
		t.Errorf("index changed: %s", got)
	}
	if a.st.hunk.lines {
		t.Error("the reload must end line mode")
	}
}

func TestHunkModeSplit(t *testing.T) {
	a, dir := hunkApp(t)
	_, cmd := a.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	drain(t, a, cmd)
	press(t, a, "tab", "v")
	if !a.st.hunk.lines {
		t.Fatalf("v must enter line mode, err=%q", a.err)
	}
	press(t, a, "|")
	if !a.dt.split || a.st.hunk.lines {
		t.Fatalf("going split must end line mode: split=%v lines=%v", a.dt.split, a.st.hunk.lines)
	}
	press(t, a, "v")
	if a.st.hunk.lines || !a.hunkMode() || a.err != "line mode needs the unified diff (|)" {
		t.Fatalf("lines=%v hunkMode=%v err=%q", a.st.hunk.lines, a.hunkMode(), a.err)
	}

	press(t, a, "n")
	h := a.st.hunk.patch.Hunks[1]
	first, last := a.dt.rowsOf(hunkRange{h.Start, h.Start + len(h.Lines)})
	var marked int
	for _, l := range strings.Split(ansi.Strip(a.dt.vp.View()), "\n") {
		if strings.HasPrefix(l, "▌") {
			marked++
		}
	}
	// The -/+ pair shares a row, so the hunk is one row shorter than its lines.
	if want := len(h.Lines) - 1; marked != want || last-first+1 != want {
		t.Fatalf("%d rows marked, rows %d-%d, want %d", marked, first, last, want)
	}
	press(t, a, "space")
	staged := gitIn(t, dir, "diff", "--cached")
	if !strings.Contains(staged, "+LINE 20") || strings.Contains(staged, "+LINE 2\n") || strings.Contains(staged, "+LINE 39") {
		t.Fatalf("staged:\n%s", staged)
	}
}
