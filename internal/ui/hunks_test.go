package ui

import (
	"fmt"
	"strings"
	"testing"
)

func numberedLines(n int) string {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	return sb.String()
}

// hunkApp commits a 40-line file, changes lines 2, 20 and 39, and opens the
// Status view on it.
func hunkApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startApp(t)
	if err := writeFile(dir, "f.txt", numberedLines(40)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "f.txt")
	gitIn(t, dir, "commit", "-q", "-m", "f")
	changed := strings.NewReplacer("line 2\n", "LINE 2\n", "line 20\n", "LINE 20\n", "line 39\n", "LINE 39\n").Replace(numberedLines(40))
	if err := writeFile(dir, "f.txt", changed); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2")
	if e, ok := a.st.selected(); !ok || e.file.Path != "f.txt" || e.sec != secUnstaged {
		t.Fatalf("selected = %+v ok=%v", e, ok)
	}
	if !a.patchReady() {
		t.Fatalf("patch not loaded: %+v", a.st.hunk.patch)
	}
	return a, dir
}

func TestHunkModeSelectAndTitle(t *testing.T) {
	a, _ := hunkApp(t)
	if a.hunkMode() {
		t.Error("hunk mode must need the diff pane to be focused")
	}
	press(t, a, "tab")
	if !a.hunkMode() || a.st.hunk.sel != 0 {
		t.Fatalf("hunkMode=%v sel=%d", a.hunkMode(), a.st.hunk.sel)
	}
	mustContain(t, a, "hunk 1/3", "▌@@")
	press(t, a, "n")
	if a.st.hunk.sel != 1 {
		t.Fatalf("sel = %d", a.st.hunk.sel)
	}
	mustContain(t, a, "hunk 2/3", "▌@@ -17")
	if strings.Contains(screen(a), "▌@@ -1,") {
		t.Error("only the selected hunk may carry the gutter")
	}
	press(t, a, "n", "n", "n")
	if a.st.hunk.sel != 2 {
		t.Errorf("n must stop at the last hunk, sel = %d", a.st.hunk.sel)
	}
	press(t, a, "N", "N", "N", "N")
	if a.st.hunk.sel != 0 {
		t.Errorf("N must stop at the first hunk, sel = %d", a.st.hunk.sel)
	}
	// j/k still scroll and leave the selection alone
	press(t, a, "j", "j")
	if a.st.hunk.sel != 0 {
		t.Error("scrolling moved the selection")
	}
	press(t, a, "tab")
	if a.hunkMode() || strings.Contains(screen(a), "hunk 1/3") {
		t.Error("leaving the pane must leave hunk mode")
	}
}

func TestHunkStageKeepsSelection(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "tab", "n", "space")
	staged := gitIn(t, dir, "diff", "--cached")
	if !strings.Contains(staged, "+LINE 20") || strings.Contains(staged, "+LINE 2\n") || strings.Contains(staged, "+LINE 39") {
		t.Fatalf("staged:\n%s", staged)
	}
	un := gitIn(t, dir, "diff")
	if !strings.Contains(un, "+LINE 2\n") || !strings.Contains(un, "+LINE 39") || strings.Contains(un, "+LINE 20") {
		t.Fatalf("unstaged:\n%s", un)
	}
	if a.busy != "" || a.err != "" {
		t.Errorf("busy=%q err=%q", a.busy, a.err)
	}
	// the next hunk (old 3) takes the place of the staged one
	if !a.hunkMode() || a.st.hunk.sel != 1 || len(a.st.hunk.patch.Hunks) != 2 {
		t.Fatalf("mode=%v sel=%d hunks=%d", a.hunkMode(), a.st.hunk.sel, len(a.st.hunk.patch.Hunks))
	}
	mustContain(t, a, "hunk 2/2")
	press(t, a, "space") // stages "LINE 39"
	if a.st.hunk.sel != 0 || len(a.st.hunk.patch.Hunks) != 1 {
		t.Errorf("sel=%d hunks=%d", a.st.hunk.sel, len(a.st.hunk.patch.Hunks))
	}
	mustContain(t, a, "hunk 1/1")
	press(t, a, "space") // last unstaged hunk: the file leaves the section
	if got := gitIn(t, dir, "diff"); got != "" {
		t.Errorf("work tree diff left: %s", got)
	}
	if e, ok := a.st.selected(); !ok || e.sec != secStaged {
		t.Fatalf("selected = %+v", e)
	}
	// the selection moved to the staged row: hunk mode must end, so a repeated
	// key press can't act on it unseen
	if a.detailFocus || a.hunkMode() {
		t.Error("hunk mode must end when the selection changes file or section")
	}
	press(t, a, "space") // list focused: stages/unstages the whole file, not a hunk
}

func TestHunkNavigationStopsAtDisplayCap(t *testing.T) {
	a, dir := startApp(t)
	var sb, ch strings.Builder
	for i := 1; i <= 16000; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
		if i%20 == 0 {
			fmt.Fprintf(&ch, "LINE %d\n", i)
		} else {
			fmt.Fprintf(&ch, "line %d\n", i)
		}
	}
	writeFile(dir, "big.txt", sb.String())
	gitIn(t, dir, "add", "big.txt")
	gitIn(t, dir, "commit", "-q", "-m", "big")
	writeFile(dir, "big.txt", ch.String())
	press(t, a, "r", "2", "tab")
	if !a.hunkMode() {
		t.Fatalf("not in hunk mode: %s", a.err)
	}
	total := len(a.st.hunk.patch.Hunks)
	for i := 0; i < total+5; i++ {
		press(t, a, "n")
	}
	vis := visibleHunks(a.st.hunk.patch)
	if vis >= total || a.st.hunk.sel != vis-1 {
		t.Fatalf("sel=%d visible=%d total=%d", a.st.hunk.sel, vis, total)
	}
	press(t, a, "N")
	if a.st.hunk.sel != vis-2 {
		t.Errorf("N must still move after reaching the cap, sel = %d", a.st.hunk.sel)
	}
	press(t, a, "space")
	if a.err != "" || gitIn(t, dir, "diff", "--cached") == "" {
		t.Errorf("a visible hunk must stage: err=%q", a.err)
	}
}

func TestHunkUnstage(t *testing.T) {
	a, dir := hunkApp(t)
	gitIn(t, dir, "add", "f.txt")
	press(t, a, "r")
	if e, _ := a.st.selected(); e.sec != secStaged {
		t.Fatalf("section = %v", e.sec)
	}
	press(t, a, "tab", "N", "n", "n", "space")
	staged := gitIn(t, dir, "diff", "--cached")
	if strings.Contains(staged, "LINE 39") || !strings.Contains(staged, "+LINE 20") || !strings.Contains(staged, "+LINE 2\n") {
		t.Errorf("staged:\n%s", staged)
	}
	if !strings.Contains(gitIn(t, dir, "diff"), "+LINE 39") {
		t.Error("the unstaged hunk must stay in the work tree")
	}
	if got := readFile(t, dir, "f.txt"); !strings.Contains(got, "LINE 39") {
		t.Error("unstage must keep the work tree")
	}
}

func TestHunkDiscardNeedsConfirmAndDefaultsToCancel(t *testing.T) {
	a, dir := hunkApp(t)
	before := readFile(t, dir, "f.txt")
	press(t, a, "tab", "n", "x")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("x must open a confirm modal")
	}
	mustContain(t, a, "Discard hunk 2/3 of f.txt?")
	if readFile(t, dir, "f.txt") != before {
		t.Fatal("discarded before confirmation")
	}
	press(t, a, "enter") // default focus is Cancel
	if a.modal != nil || readFile(t, dir, "f.txt") != before {
		t.Fatal("enter on the default focus must cancel")
	}
	press(t, a, "x", "n")
	if readFile(t, dir, "f.txt") != before {
		t.Fatal("n must cancel")
	}
	press(t, a, "x", "y")
	got := readFile(t, dir, "f.txt")
	if strings.Contains(got, "LINE 20") || !strings.Contains(got, "line 20\n") || !strings.Contains(got, "LINE 2\n") || !strings.Contains(got, "LINE 39\n") {
		t.Errorf("wrong hunk discarded:\n%s", got)
	}
	if a.st.hunk.sel != 1 || len(a.st.hunk.patch.Hunks) != 2 {
		t.Errorf("sel=%d hunks=%d", a.st.hunk.sel, len(a.st.hunk.patch.Hunks))
	}
}

func TestHunkDiscardRefusedInStagedSection(t *testing.T) {
	a, dir := hunkApp(t)
	gitIn(t, dir, "add", "f.txt")
	press(t, a, "r", "tab", "x")
	if a.modal != nil || !strings.Contains(a.err, "unstaged") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}

func TestHunkMutationRefusedWhileBusy(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "tab")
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

func TestHunkRefusedForUntrackedAndNewFiles(t *testing.T) {
	a, dir := startApp(t)
	if err := writeFile(dir, "u.txt", "u\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "tab", "space")
	if a.hunkMode() || !strings.Contains(a.err, "untracked") {
		t.Errorf("err = %q", a.err)
	}
	press(t, a, "x")
	if a.modal != nil || !strings.Contains(a.err, "untracked") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
	if got := gitIn(t, dir, "status", "--porcelain"); got != "?? u.txt\n" {
		t.Errorf("status = %q", got)
	}
	// a staged new file is not a plain modification either
	press(t, a, "tab", "space") // stage the whole file from the list
	if e, _ := a.st.selected(); e.sec != secStaged {
		t.Fatalf("section = %v", e.sec)
	}
	press(t, a, "tab", "space")
	if !strings.Contains(a.err, "new file") {
		t.Errorf("err = %q", a.err)
	}
	if got := gitIn(t, dir, "status", "--porcelain"); got != "A  u.txt\n" {
		t.Errorf("status = %q", got)
	}
}

func TestHunkStaleDiffIsRefusedAndReloaded(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "tab")
	// the file changes behind branchy's back
	if err := writeFile(dir, "f.txt", numberedLines(40)); err != nil {
		t.Fatal(err)
	}
	press(t, a, "space")
	if !strings.Contains(a.err, "not applied") {
		t.Errorf("err = %q", a.err)
	}
	if got := gitIn(t, dir, "diff", "--cached"); got != "" {
		t.Errorf("index changed: %s", got)
	}
}

func TestHunkKeysDoNothingOutsideTheDiffPane(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "n") // list focused: n is not bound in Status
	if a.st.hunk.sel != 0 || a.modal != nil {
		t.Error("n must not act while the list is focused")
	}
	if gitIn(t, dir, "diff", "--cached") != "" {
		t.Error("nothing may be staged")
	}
}
