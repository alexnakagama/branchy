package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestFixupRefusal(t *testing.T) {
	staged := git.FileChange{Path: "s", X: 'M', Y: '.'}
	unstaged := git.FileChange{Path: "u", X: '.', Y: 'M'}
	both := git.FileChange{Path: "b", X: 'M', Y: 'M'}
	untracked := git.FileChange{Path: "n", X: '?', Y: '?'}
	conflict := git.FileChange{Path: "c", X: 'U', Y: 'U', Conflict: true}
	files := func(f ...git.FileChange) git.Status { return git.Status{Branch: "f", Files: f} }

	tests := []struct {
		name string
		st   git.Status
		op   git.Operation
		want string
	}{
		{"ready", files(staged, untracked), git.OpNone, ""},
		{"nothing at all", files(), git.OpNone, "nothing staged"},
		{"only unstaged", files(unstaged, untracked), git.OpNone, "nothing staged"},
		{"unstaged too", files(staged, unstaged), git.OpNone, "unstaged changes"},
		{"partly staged file", files(both), git.OpNone, "unstaged changes"},
		{"conflict", git.Status{HasConflict: true, Files: []git.FileChange{staged, conflict}}, git.OpNone, "conflicts"},
		{"rebase in progress", files(staged), git.OpRebase, "already in progress"},
		{"merge in progress", files(staged), git.OpMerge, "already in progress"},
		{"detached", git.Status{Detached: true, Files: []git.FileChange{staged}}, git.OpNone, "detached"},
		{"unborn", git.Status{Initial: true, Files: []git.FileChange{staged}}, git.OpNone, "at least one commit"},
	}
	for _, tc := range tests {
		got := fixupRefusal(tc.st, tc.op)
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFixupConfirmText(t *testing.T) {
	hash := func(c string) string { return strings.Repeat(c, 40) }
	scan := git.RebaseScan{
		Branch: "feat\x1b[31m", Head: hash("c"),
		Commits: []git.Commit{
			{Hash: hash("a"), Subject: "one"},
			{Hash: hash("b"), Subject: "two\x1b[2J"},
			{Hash: hash("c"), Subject: "three"},
		},
		Pushed: map[string]bool{hash("a"): true, hash("b"): true},
		Staged: []string{"x\x1b[2J", "2", "3", "4", "5", "6", "7"},
	}
	got := plainBody(fixupConfirmText(scan, hash("b")))
	for _, want := range []string{"into bbbbbbb two", "Staged: x", "5 and 2 more.", "Rewrites 2 commits", "1 commit of feat", "is already pushed", "select ccccccc and press R", "from your files"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.ContainsRune(got, 0x1b) {
		t.Errorf("escape sequence not sanitized: %q", got)
	}
	if got := plainBody(fixupConfirmText(scan, hash("c"))); strings.Contains(got, "pushed") {
		t.Errorf("unpushed target mentions a push:\n%s", got)
	}
}

// startFixupFlow is startRebaseFlow in Status with change staged on name.
func startFixupFlow(t *testing.T, name, change string) (*App, string) {
	t.Helper()
	a, dir := startRebaseFlow(t)
	if err := writeFile(dir, name, change); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "--", name)
	press(t, a, "2", "r")
	return a, dir
}

// confirmYes accepts the open confirm, which defaults to Cancel.
func confirmYes(t *testing.T, a *App) {
	t.Helper()
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatalf("no confirm: err=%q info=%q", a.err, a.info)
	}
	press(t, a, "y")
}

func TestFixupFlow(t *testing.T) {
	a, dir := startFixupFlow(t, "two.txt", "fixed\n")
	mustContain(t, a, "M fixup")
	press(t, a, "M")
	if a.view != viewRebase || !a.rb.fixup {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
	mustContain(t, a, "Fix staged changes into…", "feature since main", "enter fold into it")
	if strings.Contains(screen(a), "pick ") {
		t.Errorf("plan actions shown:\n%s", screen(a))
	}

	// The plan keys and the global actions on the same letters do nothing.
	plan, seq := planOf(a), a.seq
	for _, k := range []string{"p", "s", "f", "d", "r", "J", "K", "P", "F", "C", "S", "X", "/"} {
		_, cmd := a.Update(tea.KeyPressMsg{Code: rune(k[0]), Text: k})
		if cmd != nil || a.busy != "" || a.seq != seq || a.modal != nil || a.rb.list.filtering || a.view != viewRebase {
			t.Fatalf("%s: busy=%q view=%v", k, a.busy, a.view)
		}
	}
	if !slices.Equal(planOf(a), plan) {
		t.Fatalf("plan edited: %q", planOf(a))
	}

	press(t, a, "esc")
	if a.view != viewStatus || a.rb.fixup || a.info != "" {
		t.Fatalf("after esc: view=%v info=%q", a.view, a.info)
	}

	press(t, a, "M", "j", "enter")
	mustContain(t, a, "two?", "Rewrites 2 commits", "Staged: two.txt.")
	head := headHash(t, dir)
	press(t, a, "enter") // the default is Cancel
	if a.modal != nil || headHash(t, dir) != head || a.view != viewRebase {
		t.Fatalf("enter on the confirm ran it: view=%v", a.view)
	}

	press(t, a, "enter")
	confirmYes(t, a)
	if a.err != "" || a.view != viewStatus || a.info != "fixup: done" {
		t.Fatalf("view=%v err=%q info=%q", a.view, a.err, a.info)
	}
	if got := ownLog(t, dir); !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Fatalf("log = %q", got)
	}
	if got := gitIn(t, dir, "show", "HEAD~1:two.txt"); got != "fixed\n" {
		t.Errorf("two.txt in the target = %q", got)
	}
	if got := gitIn(t, dir, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q", got)
	}
}

func TestFixupRefusedInStatus(t *testing.T) {
	a, dir := startRebaseFlow(t)
	press(t, a, "2", "M")
	if a.view != viewStatus || a.busy != "" || !strings.Contains(a.err, "nothing staged") {
		t.Fatalf("view=%v busy=%q err=%q", a.view, a.busy, a.err)
	}

	if err := writeFile(dir, "one.txt", "x\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "--", "one.txt")
	if err := writeFile(dir, "two.txt", "y\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "M")
	if a.view != viewStatus || !strings.Contains(a.err, "unstaged changes") {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
}

// The scan Cmd re-checks the repository: the screen may be out of date.
func TestFixupRefusedOnFreshState(t *testing.T) {
	a, dir := startFixupFlow(t, "two.txt", "fixed\n")
	if err := writeFile(dir, "one.txt", "changed outside\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "M")
	if a.view != viewStatus || a.busy != "" || !strings.Contains(a.err, "unstaged changes") {
		t.Fatalf("view=%v busy=%q err=%q", a.view, a.busy, a.err)
	}
}

func TestFixupStaleScanReturnsToStatus(t *testing.T) {
	a, dir := startFixupFlow(t, "two.txt", "fixed\n")
	press(t, a, "M")
	gitIn(t, dir, "commit", "-q", "-m", "committed outside")
	head := headHash(t, dir)
	press(t, a, "enter")
	confirmYes(t, a)
	if a.view != viewStatus || a.rb.running || !strings.Contains(a.err, "changed since") {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
	if headHash(t, dir) != head {
		t.Error("HEAD moved")
	}
}

func TestFixupShowsPushed(t *testing.T) {
	a, dir := startFixupFlow(t, "two.txt", "fixed\n")
	bare := t.TempDir()
	gitIn(t, bare, "init", "-q", "--bare")
	gitIn(t, dir, "remote", "add", "origin", bare)
	gitIn(t, dir, "push", "-q", "-u", "origin", "feature")
	press(t, a, "r", "M", "enter")
	mustContain(t, a, "Rewrites 3 commits", "already pushed")
}

func TestFixupConflictThenContinue(t *testing.T) {
	a, dir := startFixupFlow(t, "two.txt", "fixed\n")
	// Folding into "one", which has no two.txt yet, conflicts.
	press(t, a, "M", "enter")
	confirmYes(t, a)
	if a.view != viewStatus || a.op != git.OpRebase {
		t.Fatalf("view=%v op=%q err=%q", a.view, a.op, a.err)
	}
	// The fixup conflicts, then "two" does; equal resolutions would empty it.
	for _, resolved := range []string{"fixed\n", "2\n"} {
		if err := writeFile(dir, "two.txt", resolved); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "add", "--", "two.txt")
		press(t, a, "r", "C")
	}
	if a.op != git.OpNone {
		t.Fatalf("op=%q err=%q", a.op, a.err)
	}
	if got := ownLog(t, dir); !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Errorf("log = %q", got)
	}
}

func TestFixupRefusedWhileBusy(t *testing.T) {
	a, dir := startFixupFlow(t, "two.txt", "fixed\n")
	a.busy = "fetch"
	press(t, a, "M")
	if a.view != viewStatus || !strings.Contains(a.err, "busy") {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}

	a.busy = ""
	press(t, a, "M", "enter")
	// Run the fixup without delivering its result: it stays in progress.
	_, cmd := a.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil || a.busy != "fixup" || !a.rb.running {
		t.Fatalf("busy=%q running=%v", a.busy, a.rb.running)
	}
	head := headHash(t, dir)
	press(t, a, "esc", "enter", "f", "2")
	if a.view != viewRebase || a.modal != nil || a.busy != "fixup" || headHash(t, dir) != head {
		t.Fatalf("view=%v busy=%q", a.view, a.busy)
	}
}

// Something staged elsewhere while the picker is open must not be folded in.
func TestFixupRefusedWhenIndexChanges(t *testing.T) {
	a, dir := startFixupFlow(t, "two.txt", "fixed\n")
	press(t, a, "M", "enter")
	if err := writeFile(dir, "secrets", "s\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "--", "secrets")
	head := headHash(t, dir)
	confirmYes(t, a)
	if a.view != viewStatus || !strings.Contains(a.err, "staged changes changed") || headHash(t, dir) != head {
		t.Fatalf("view=%v err=%q", a.view, a.err)
	}
}
