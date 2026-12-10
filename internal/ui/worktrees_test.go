package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// startWorktreeApp builds a loaded app on a repo whose "feature" branch is
// checked out in a linked worktree, and returns that worktree's path.
func startWorktreeApp(t *testing.T) (a *App, dir, wt string) {
	t.Helper()
	a, dir = startApp(t)
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt = filepath.Join(tmp, "linked")
	gitIn(t, dir, "worktree", "add", "-q", "--", wt, "feature")
	press(t, a, "r")
	return a, dir, wt
}

func TestWorktreeBranchTagAndDetail(t *testing.T) {
	a, _, wt := startWorktreeApp(t)
	selectBranch(t, a, "feature")
	mustContain(t, a, "merged", "wt") // the padded list cuts the name to "featu…"
	mustMatch(t, a, `worktree\s+\S`)
	if !strings.Contains(screenOf(a.br.render(60)), "wt") {
		t.Error("tag missing")
	}
	key, _, _ := a.branchDetail()
	if !strings.Contains(key, wt) {
		t.Errorf("detail key must change with the worktree: %q", key)
	}
}

func TestWorktreeBranchRefusals(t *testing.T) {
	a, dir, wt := startWorktreeApp(t)
	for _, k := range []string{"enter", "d", "D", "w"} {
		selectBranch(t, a, "feature")
		a.err = ""
		msg := keyPress(k)
		if k == "enter" {
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		}
		_, cmd := a.Update(msg)
		if cmd != nil || a.modal != nil || a.busy != "" {
			t.Errorf("%s must be refused without a git call", k)
		}
		if !strings.Contains(a.err, "checked out in "+wt) {
			t.Errorf("%s: err = %q", k, a.err)
		}
	}
	// a remote branch whose local twin is elsewhere is refused too
	gitIn(t, dir, "update-ref", "refs/remotes/origin/feature", "HEAD")
	press(t, a, "r")
	selectBranch(t, a, "origin/feature")
	a.err = ""
	press(t, a, "enter")
	if !strings.Contains(a.err, "checked out in") {
		t.Errorf("remote twin: err = %q", a.err)
	}
}

// ADR 0011 rule 1: git moves the other worktree's HEAD along with a rename.
func TestWorktreeRenameStaysAllowed(t *testing.T) {
	a, _, wt := startWorktreeApp(t)
	selectBranch(t, a, "feature")
	press(t, a, "R")
	typeText(t, a, "2")
	press(t, a, "enter")
	if a.err != "" {
		t.Fatal(a.err)
	}
	if got := strings.TrimSpace(gitIn(t, wt, "branch", "--show-current")); got != "feature2" {
		t.Errorf("other worktree is on %q", got)
	}
}

func TestWorktreeViewEmptyState(t *testing.T) {
	a := New(t.TempDir())
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(t, a, "6")
	if a.view != viewWorktrees {
		t.Fatal("key 6 must open the worktrees view")
	}
	mustContain(t, a, "No worktrees.", "6 Worktrees")
}

func TestWorktreeViewList(t *testing.T) {
	a, _, wt := startWorktreeApp(t)
	press(t, a, "6")
	mustContain(t, a, "Worktrees (2)", "main "+chip("main")+" "+chip("current"), "linked  feature")
	press(t, a, "j")
	mustContain(t, a, "head  "+chip("feature"), "Recent commits · 1", "● ", "first")
	gitIn(t, wt, "switch", "-q", "--detach")
	press(t, a, "r")
	mustContain(t, a, "linked  detached ")
}

func TestWorktreeRemoveRefusedOnMainAndCurrent(t *testing.T) {
	a, _, wt := startWorktreeApp(t)
	press(t, a, "6", "g", "d")
	if a.modal != nil || !strings.Contains(a.err, "main worktree") {
		t.Errorf("main: modal=%v err=%q", a.modal, a.err)
	}

	// branchy started inside the linked worktree
	b := New(wt)
	b.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	drain(t, b, b.Init())
	press(t, b, "6", "g", "j", "d")
	if b.modal != nil || !strings.Contains(b.err, "running in this worktree") {
		t.Errorf("current: modal=%v err=%q", b.modal, b.err)
	}
}

func TestWorktreeRemove(t *testing.T) {
	a, dir, wt := startWorktreeApp(t)
	press(t, a, "6", "g", "j", "d")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("d must open a destructive confirm")
	}
	mustContain(t, a, "Remove worktree", "ignored files", "The branch feature is kept.")
	press(t, a, "enter") // the default is Cancel
	if _, err := os.Stat(wt); err != nil || a.modal != nil {
		t.Fatalf("the default answer must not remove: %v", err)
	}

	// dirty: confirmed, then refused
	if err := writeFile(wt, "new.txt", "x\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "d", "y")
	if !strings.Contains(a.err, "untracked") || readFile(t, wt, "new.txt") != "x\n" {
		t.Fatalf("dirty: err = %q", a.err)
	}
	if err := os.Remove(filepath.Join(wt, "new.txt")); err != nil {
		t.Fatal(err)
	}

	press(t, a, "d", "y")
	if a.err != "" {
		t.Fatal(a.err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("directory left: %v", err)
	}
	mustContain(t, a, "Worktrees (1)")
	if len(branchNames(t, dir)) != 2 {
		t.Errorf("branches = %v", branchNames(t, dir))
	}
}

func TestWorktreePrune(t *testing.T) {
	a, _, wt := startWorktreeApp(t)
	press(t, a, "6", "c")
	if a.modal != nil || a.info != "nothing to prune" {
		t.Errorf("modal=%v info=%q", a.modal, a.info)
	}
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r")
	mustContain(t, a, "prunable")
	press(t, a, "g", "j", "d")
	if a.modal != nil || !strings.Contains(a.err, "press c to prune") {
		t.Errorf("d on a missing dir: modal=%v err=%q", a.modal, a.err)
	}
	press(t, a, "c")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("c must open a destructive confirm")
	}
	press(t, a, "enter")
	mustContain(t, a, "Worktrees (2)")
	press(t, a, "c", "y")
	mustContain(t, a, "Worktrees (1)")
}

func TestWorktreeCreate(t *testing.T) {
	a, dir := startApp(t)
	selectBranch(t, a, "feature")
	press(t, a, "w")
	want := "../" + filepath.Base(dir) + "-feature"
	if a.modal == nil || a.modal.prompt == nil || a.modal.prompt.Value() != want {
		t.Fatalf("prompt = %+v, want default %q", a.modal, want)
	}
	press(t, a, "enter")
	if a.err != "" {
		t.Fatal(a.err)
	}
	path := filepath.Join(dir, want)
	t.Cleanup(func() { os.RemoveAll(path) })
	if got := strings.TrimSpace(gitIn(t, path, "branch", "--show-current")); got != "feature" {
		t.Fatalf("worktree is on %q", got)
	}
	mustContain(t, a, "merged", "wt") // the padded list cuts the name to "featu…"
	press(t, a, "6")
	mustContain(t, a, "Worktrees (2)", filepath.Base(path)[:10])
}

func TestWorktreeCreateRefusals(t *testing.T) {
	a, dir := startApp(t)
	selectBranch(t, a, "main")
	press(t, a, "w")
	if a.modal != nil || !strings.Contains(a.err, "checked out here") {
		t.Errorf("current: modal=%v err=%q", a.modal, a.err)
	}
	// an existing path keeps the prompt open
	if err := os.Mkdir(filepath.Join(dir, "taken"), 0o755); err != nil {
		t.Fatal(err)
	}
	selectBranch(t, a, "feature")
	press(t, a, "w")
	a.modal = nil
	press(t, a, "w")
	for range a.modal.prompt.Value() {
		_, cmd := a.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		drain(t, a, cmd)
	}
	press(t, a, "enter")
	if a.modal == nil {
		t.Fatal("an empty path must keep the prompt open")
	}
	typeText(t, a, "taken")
	press(t, a, "enter")
	if a.modal == nil {
		t.Fatal("an existing path must keep the prompt open")
	}
	mustContain(t, a, "path already exists")
}

func TestWorktreeDefaultPath(t *testing.T) {
	if got := worktreeDefaultPath("/src/branchy", "feat/a/b"); got != "../branchy-feat-a-b" {
		t.Errorf("got %q", got)
	}
	if got := worktreeDefaultPath("/src/r", "x‮y"); strings.ContainsRune(got, '‮') {
		t.Errorf("bidi override in %q", got)
	}
}

func TestClipPath(t *testing.T) {
	if got := clipPath("/a/b"); got != "/a/b" {
		t.Errorf("short path changed: %q", got)
	}
	got := clipPath("/" + strings.Repeat("d", 200) + "/leaf\x1b")
	if len([]rune(got)) != 91 || !strings.HasPrefix(got, "…") || !strings.HasSuffix(got, "/leaf?") {
		t.Errorf("got %q", got)
	}
}

func TestWorktreeWarningKeepsOperationError(t *testing.T) {
	a := New(t.TempDir())
	a.err = "operation failed"
	a.onWorktrees(worktreesMsg{seq: a.seq, worktrees: []git.Worktree{{Path: "/r"}}, err: errors.New("skipped")})
	if a.err != "operation failed" || len(a.wt.worktrees) != 1 {
		t.Errorf("err = %q, list = %+v", a.err, a.wt.worktrees)
	}
	a.err = ""
	a.onWorktrees(worktreesMsg{seq: a.seq, worktrees: []git.Worktree{{Path: "/r"}}, err: errors.New("skipped")})
	if a.err != "skipped" {
		t.Errorf("warning not shown: %q", a.err)
	}
}

func TestHeaderCollapsesOnNarrowTerminal(t *testing.T) {
	a, _ := startApp(t)
	mustContain(t, a, "6 Worktrees", "2 Status")
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	head := screenOf(a.header())
	if !strings.Contains(head, "1 Branches") || strings.Contains(head, "Status") || !strings.Contains(head, "main") {
		t.Errorf("header = %q", head)
	}
}
