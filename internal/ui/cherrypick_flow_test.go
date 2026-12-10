package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// pickApp returns an app on main with feature holding two commits (f1, f2)
// that main lacks, with feature selected.
func pickApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f1.txt", "1\n", "f1")
	commitIn(t, dir, "f2.txt", "2\n", "f2")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "feature")
	return a, dir
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func TestPickOneOfTwoLandsOnHead(t *testing.T) {
	a, dir := pickApp(t)
	before := headHash(t, dir)
	press(t, a, "K")
	if a.modal == nil || a.modal.checklist == nil || a.busy != "" {
		t.Fatalf("K must open the checklist: modal=%v busy=%q err=%q", a.modal, a.busy, a.err)
	}
	mustContain(t, a, "Cherry-pick from feature onto main", "f1", "f2")
	if len(a.modal.checklist.Selected()) != 0 {
		t.Error("rows must start unticked")
	}
	press(t, a, "enter")
	if a.modal == nil || a.modal.checklist == nil {
		t.Fatal("accepting nothing must keep the checklist open")
	}
	press(t, a, "space", "enter") // tick f1 (the oldest, first row)
	if a.modal == nil || a.modal.confirm == nil || a.modal.confirm.Destructive {
		t.Fatal("accepting must open a non-destructive confirm")
	}
	mustContain(t, a, "Cherry-pick 1 commit from feature onto main?", "f1", "On a conflict")
	if headHash(t, dir) != before {
		t.Fatal("nothing may be picked before the confirm")
	}
	press(t, a, "y")
	if a.err != "" || a.info != "cherry-pick 1 commit: done" {
		t.Fatalf("err=%q info=%q", a.err, a.info)
	}
	if !exists(dir, "f1.txt") || exists(dir, "f2.txt") {
		t.Error("only f1 must land on HEAD")
	}
	if got := strings.TrimSpace(gitIn(t, dir, "log", "-1", "--format=%s")); got != "f1" {
		t.Errorf("HEAD subject = %q", got)
	}
	// f1 is hidden now; only f2 is left.
	press(t, a, "K")
	if a.modal == nil || a.modal.checklist == nil || len(a.modal.checklist.Items) != 1 ||
		!strings.Contains(a.modal.checklist.Items[0].Label, "f2") {
		t.Errorf("an applied commit must not be listed again: %+v", a.modal)
	}
}

func TestPickAllKeepsOrder(t *testing.T) {
	a, dir := pickApp(t)
	press(t, a, "K", "a", "enter", "y")
	if a.err != "" {
		t.Fatalf("err=%q", a.err)
	}
	if got := gitIn(t, dir, "log", "-2", "--format=%s"); got != "f2\nf1\n" {
		t.Errorf("log = %q", got)
	}
}

func TestPickNothingToPickAndRefusals(t *testing.T) {
	a, _ := startIsolated(t)
	selectBranch(t, a, "feature")
	press(t, a, "K")
	if a.modal != nil || a.busy != "" || a.info != "nothing to pick from feature" {
		t.Errorf("modal=%v busy=%q info=%q", a.modal, a.busy, a.info)
	}
	selectBranch(t, a, "main")
	press(t, a, "K")
	if a.modal != nil || a.err != "can't cherry-pick a branch onto itself" {
		t.Errorf("current branch: modal=%v err=%q", a.modal, a.err)
	}
}

func TestPickRefusedOnFreshTrackedChanges(t *testing.T) {
	a, dir := pickApp(t)
	// Not on screen yet: the Cmd's re-check on fresh state refuses.
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "K")
	if a.modal != nil || a.busy != "" || !strings.Contains(a.err, "commit or stash your changes first") {
		t.Fatalf("modal=%v busy=%q err=%q", a.modal, a.busy, a.err)
	}
}

func TestPickRefusedWhileBusy(t *testing.T) {
	a, _ := pickApp(t)
	a.busy = "fetch"
	press(t, a, "K")
	if a.modal != nil || !strings.Contains(a.err, "busy") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}

func TestPickStaleHeadRefused(t *testing.T) {
	a, dir := pickApp(t)
	press(t, a, "K", "a", "enter")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("want the confirm")
	}
	// HEAD moves after the scan.
	commitIn(t, dir, "m.txt", "m\n", "moved")
	moved := headHash(t, dir)
	press(t, a, "y")
	if !strings.Contains(a.err, "changed since") {
		t.Errorf("err = %q", a.err)
	}
	if headHash(t, dir) != moved || exists(dir, "f1.txt") {
		t.Error("a stale pick must change nothing")
	}
}

func TestPickConflictThenContinue(t *testing.T) {
	a, dir := conflictApp(t, 1)
	press(t, a, "K", "a", "enter", "y")
	if a.err == "" || a.op != git.OpCherryPick {
		t.Fatalf("conflicting pick: err=%q op=%q", a.err, a.op)
	}
	mustContain(t, a, "CHERRY-PICK IN PROGRESS", "S skip", "undo all picks")

	press(t, a, "C")
	if !strings.Contains(a.err, "1 conflicted file left") {
		t.Fatalf("C with conflicts left: err=%q", a.err)
	}
	// Another mutation is refused while the cherry-pick is in progress.
	press(t, a, "K")
	if a.modal != nil || !strings.Contains(a.err, "already in progress") || !strings.Contains(a.err, "S to skip") {
		t.Errorf("K during a pick: modal=%v err=%q", a.modal, a.err)
	}
	resolveAndStage(t, a, dir, "resolved\n")
	mustContain(t, a, "CHERRY-PICK READY")
	press(t, a, "C")
	if a.err != "" || a.info != "continue cherry-pick: done" || a.op != "" {
		t.Fatalf("err=%q info=%q op=%q", a.err, a.info, a.op)
	}
	if got := strings.TrimSpace(gitIn(t, dir, "log", "-1", "--format=%s")); got != "feature change" {
		t.Errorf("HEAD subject = %q", got)
	}
	if readFile(t, dir, "a.txt") != "resolved\n" {
		t.Error("the resolved content must be committed")
	}
}

func TestPickConflictThenSkipAndAbort(t *testing.T) {
	a, dir := conflictApp(t, 1)
	before := headHash(t, dir)
	press(t, a, "K", "a", "enter", "y")
	if a.op != git.OpCherryPick {
		t.Fatalf("op=%q err=%q", a.op, a.err)
	}
	press(t, a, "S")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("S must open a destructive confirm")
	}
	mustContain(t, a, "Skip the commit being picked?")
	press(t, a, "enter")
	if a.op != git.OpCherryPick {
		t.Fatal("enter on the default focus must not skip")
	}
	press(t, a, "S", "y")
	if a.op != "" || a.err != "" || headHash(t, dir) != before {
		t.Fatalf("after skip: op=%q err=%q", a.op, a.err)
	}

	// Pick again, then abort.
	press(t, a, "K", "a", "enter", "y")
	if a.op != git.OpCherryPick {
		t.Fatalf("op=%q err=%q", a.op, a.err)
	}
	press(t, a, "X", "y")
	if a.op != "" || headHash(t, dir) != before {
		t.Errorf("abort: op=%q", a.op)
	}
}

func TestPickSanitizesSubjects(t *testing.T) {
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f.txt", "1\n", "evil \x1b[2J subject\u202e"+strings.Repeat("x", 200))
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "feature")
	press(t, a, "K")
	if a.modal == nil || a.modal.checklist == nil {
		t.Fatalf("err=%q", a.err)
	}
	for _, it := range a.modal.checklist.Items {
		if strings.ContainsAny(it.Label, "\x1b\u202e") || len([]rune(it.Label)) > maxSubjectWidth+20 {
			t.Errorf("unsafe or long label: %q", it.Label)
		}
	}
	press(t, a, "a", "enter")
	if v := a.modalView(30); strings.Contains(v, "\x1b[2J") || strings.ContainsRune(v, '\u202e') {
		t.Errorf("unsanitized confirm text")
	}
}

func TestHelpShowsCherryPick(t *testing.T) {
	a, _ := startIsolated(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 60}) // the help scrolls
	press(t, a, "?")
	mustContain(t, a, "cherry-pick: pick commits")
}
