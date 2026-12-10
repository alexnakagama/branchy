package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// startRebaseFlow is on "feature" with commits one, two, three over main.
func startRebaseFlow(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "one.txt", "1\n", "one")
	commitIn(t, dir, "two.txt", "2\n", "two")
	commitIn(t, dir, "three.txt", "3\n", "three")
	press(t, a, "r")
	selectBranch(t, a, "feature")
	return a, dir
}

func ownLog(t *testing.T, dir string) []string {
	t.Helper()
	return strings.Split(strings.TrimSpace(gitIn(t, dir, "log", "--reverse", "--format=%s", "main..HEAD")), "\n")
}

func planOf(a *App) []string {
	var out []string
	for _, s := range a.rb.steps {
		out = append(out, string(s.Action)+" "+s.Commit.Subject)
	}
	return out
}

func TestRebaseNeedsCurrentBranch(t *testing.T) {
	a, _ := startRebaseFlow(t)
	selectBranch(t, a, "main")
	press(t, a, "i")
	if a.view != viewBranches || !strings.Contains(a.err, "check it out first") {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
}

func TestRebaseRefusedOnDirtyTree(t *testing.T) {
	a, dir := startRebaseFlow(t)
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "i")
	if a.view != viewBranches || a.busy != "" || !strings.Contains(a.err, "commit or stash") {
		t.Fatalf("view=%v busy=%q err=%q", a.view, a.busy, a.err)
	}
}

func TestRebaseViewEditsPlan(t *testing.T) {
	a, dir := startRebaseFlow(t)
	head := headHash(t, dir)
	press(t, a, "i")
	if a.view != viewRebase {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
	mustContain(t, a, "feature since main, oldest first", "pick    ", "one", "three", "J/K move")

	press(t, a, "J")
	if got := planOf(a); !slices.Equal(got, []string{"pick two", "pick one", "pick three"}) {
		t.Fatalf("after J: %q", got)
	}
	press(t, a, "s") // the cursor followed "one"
	if got := planOf(a); got[1] != "squash one" {
		t.Fatalf("after s: %q", got)
	}
	mustContain(t, a, "  squash ")

	// f, p, r and / edit or do nothing: no fetch, pull, refresh or filter.
	seq := a.seq
	for _, k := range []string{"f", "p", "/"} {
		_, cmd := a.Update(tea.KeyPressMsg{Code: rune(k[0]), Text: k})
		if cmd != nil || a.busy != "" || a.seq != seq || a.rb.list.filtering {
			t.Fatalf("%s: cmd=%v busy=%q", k, cmd != nil, a.busy)
		}
	}
	press(t, a, "r")
	if a.seq != seq || a.modal == nil || a.modal.editor == nil || a.modal.editor.Value() != "one" {
		t.Fatalf("r: seq=%d/%d modal=%v", a.seq, seq, a.modal)
	}
	mustContain(t, a, "enter: keep message")
	press(t, a, "!", "enter")
	if s := a.rb.steps[1]; s.Message != "one!" || s.Action != git.ActionPick {
		t.Fatalf("step = %+v", s)
	}
	mustContain(t, a, "*", "one!")

	// Submitting a message unchanged is not a reword.
	press(t, a, "g", "r", "enter")
	if a.rb.steps[0].Message != "" {
		t.Fatalf("unchanged message became a reword: %q", a.rb.steps[0].Message)
	}

	// With the diff focused, edit keys do nothing.
	press(t, a, "tab", "d", "J")
	if a.rb.steps[0].Action != git.ActionPick || a.rb.steps[0].Commit.Subject != "two" {
		t.Fatalf("edited from the other pane: %q", planOf(a))
	}
	press(t, a, "esc")
	if a.view != viewRebase || a.detailFocus {
		t.Fatal("esc must first leave the diff pane")
	}
	press(t, a, "esc")
	if a.view != viewBranches || a.info != "rebase plan discarded" || headHash(t, dir) != head {
		t.Fatalf("view=%v info=%q", a.view, a.info)
	}
}

func TestRebaseEnterRefusals(t *testing.T) {
	a, _ := startRebaseFlow(t)
	press(t, a, "i", "enter")
	if a.modal != nil || a.info != "nothing to change" {
		t.Fatalf("unchanged: modal=%v info=%q", a.modal, a.info)
	}
	press(t, a, "s", "enter")
	if a.modal != nil || a.view != viewRebase || !strings.Contains(a.err, "nothing before it") {
		t.Fatalf("leading squash: modal=%v err=%q", a.modal, a.err)
	}
}

func TestRebaseSquashConfirmAndRun(t *testing.T) {
	a, dir := startRebaseFlow(t)
	head := headHash(t, dir)
	press(t, a, "i", "j", "s", "enter")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatalf("want a destructive confirm, err=%q", a.err)
	}
	mustContain(t, a, "Rewrite 3 commits of feature?", "1 squashed.", "select "+head[:7])

	press(t, a, "enter") // default is Cancel
	if a.modal != nil || a.view != viewRebase || headHash(t, dir) != head {
		t.Fatal("enter on a destructive confirm must cancel")
	}

	// A second mutation is refused while one runs, and the plan is kept.
	press(t, a, "enter")
	a.busy = "fetch"
	press(t, a, "y")
	if a.view != viewRebase || headHash(t, dir) != head || !strings.Contains(a.err, "busy") {
		t.Fatalf("busy: view=%v err=%q", a.view, a.err)
	}
	a.busy = ""

	press(t, a, "enter", "y")
	if a.view != viewBranches || a.busy != "" || a.info != "rebase: done" {
		t.Fatalf("view=%v busy=%q info=%q err=%q", a.view, a.busy, a.info, a.err)
	}
	if got := ownLog(t, dir); !slices.Equal(got, []string{"one", "three"}) {
		t.Fatalf("log = %q", got)
	}
	if b, ok := a.br.selected(); !ok || b.Hash == "" || !strings.HasPrefix(headHash(t, dir), b.Hash) {
		t.Errorf("Branches not refreshed: %+v", b)
	}
}

func TestRebaseRefusedRunKeepsPlan(t *testing.T) {
	a, dir := startRebaseFlow(t)
	press(t, a, "i", "r", "!", "enter")
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "enter", "y")
	if a.view != viewRebase || a.rb.running || a.busy != "" || a.rb.steps[0].Message != "one!" ||
		!strings.Contains(a.err, "commit or stash") {
		t.Fatalf("view=%v busy=%q err=%q plan=%q", a.view, a.busy, a.err, planOf(a))
	}
	gitIn(t, dir, "checkout", "--", "a.txt")
	press(t, a, "enter", "y")
	if got := ownLog(t, dir); a.view != viewBranches || got[0] != "one!" {
		t.Fatalf("view=%v err=%q log=%q", a.view, a.err, got)
	}
}

func TestRebaseViewBlocksPushAndLeavingWhileRunning(t *testing.T) {
	a, _ := startRebaseFlow(t)
	press(t, a, "i")
	for _, k := range []string{"P", "F"} {
		press(t, a, k)
		if a.modal != nil || a.busy != "" || !strings.Contains(a.info, "before pushing") {
			t.Fatalf("%s: modal=%v busy=%q info=%q", k, a.modal, a.busy, a.info)
		}
	}
	press(t, a, "d", "enter")
	_, run := a.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	press(t, a, "esc", "1", "2", "p")
	if a.view != viewRebase || a.rb.steps[0].Action != git.ActionDrop {
		t.Fatalf("view=%v plan=%q", a.view, planOf(a))
	}
	drain(t, a, run)
	if a.view != viewBranches || a.info != "rebase: done" {
		t.Fatalf("view=%v info=%q err=%q", a.view, a.info, a.err)
	}
}

func TestRebaseConfirmCountsPushed(t *testing.T) {
	c := func(h string) git.Commit { return git.Commit{Hash: strings.Repeat(h, 40)} }
	scan := git.RebaseScan{Branch: "f\x1b[31m", Head: c("c").Hash, Commits: []git.Commit{c("a"), c("b"), c("c")},
		Pushed: map[string]bool{c("a").Hash: true, c("b").Hash: true}}
	steps := []git.RebaseStep{
		{Action: git.ActionPick, Commit: c("a")},
		{Action: git.ActionPick, Commit: c("b"), Message: "x"},
		{Action: git.ActionDrop, Commit: c("c")},
	}
	text := plainBody(rebaseConfirmText(scan, steps))
	for _, want := range []string{"Rewrite 2 commits of f?[31m?", "1 dropped, 1 reworded.",
		"1 commit of f?[31m is already pushed: you will need a force push (F)."} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q:\n%s", want, text)
		}
	}
}

func TestRebaseConflictThenContinue(t *testing.T) {
	a, dir := startRebaseFlow(t)
	commitIn(t, dir, "c.txt", "1\n", "four")
	commitIn(t, dir, "c.txt", "2\n", "five")
	press(t, a, "r")
	selectBranch(t, a, "feature")
	press(t, a, "i", "G", "K", "enter", "y") // five before four
	if a.view != viewBranches || a.op != git.OpRebase || a.busy != "" {
		t.Fatalf("view=%v op=%q err=%q", a.view, a.op, a.err)
	}
	mustContain(t, a, "REBASE IN PROGRESS", "1 conflicted")

	for _, content := range []string{"2\n", "1\n"} {
		if err := writeFile(dir, "c.txt", content); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "add", "--", "c.txt")
		press(t, a, "r", "C")
	}
	if a.op != git.OpNone {
		t.Fatalf("op=%q err=%q", a.op, a.err)
	}
	if got := ownLog(t, dir); !slices.Equal(got, []string{"one", "two", "three", "five", "four"}) {
		t.Errorf("log = %q", got)
	}
}
