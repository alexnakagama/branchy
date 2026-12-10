package ui

import (
	"os/exec"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// startIsolated is startApp with the user's global and system git config
// ignored (merge.ff, hooks, rerere would change what these flows do).
func startIsolated(t *testing.T) (*App, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return startApp(t)
}

func headHash(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
}

func revOf(t *testing.T, dir, rev string) string {
	t.Helper()
	return strings.TrimSpace(gitIn(t, dir, "rev-parse", "--verify", rev))
}

// commitIn writes a file and commits it on the current branch.
func commitIn(t *testing.T, dir, name, content, msg string) {
	t.Helper()
	if err := writeFile(dir, name, content); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "--", name)
	gitIn(t, dir, "commit", "-q", "-m", msg)
}

// selectBranch moves the Branches selection to name.
func selectBranch(t *testing.T, a *App, name string) {
	t.Helper()
	press(t, a, "g")
	for range len(a.br.branches) {
		if b, ok := a.br.selected(); ok && b.Name == name {
			return
		}
		press(t, a, "j")
	}
	t.Fatalf("branch %q not in the list", name)
}

func TestMergeUpToDateOpensNoModal(t *testing.T) {
	a, _ := startIsolated(t)
	selectBranch(t, a, "feature")
	press(t, a, "m")
	if a.modal != nil || a.busy != "" {
		t.Fatalf("modal=%v busy=%q", a.modal, a.busy)
	}
	if a.info != "already up to date with feature" {
		t.Errorf("info = %q", a.info)
	}
}

func TestMergeRefusedOnTrackedChanges(t *testing.T) {
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f.txt", "f\n", "f1")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "feature")

	// Not yet on screen: the Cmd's re-check on fresh state refuses.
	if err := writeFile(dir, "a.txt", "dirty\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "m")
	if a.modal != nil || a.busy != "" || !strings.Contains(a.err, "commit or stash your changes first") {
		t.Fatalf("fresh re-check: modal=%v busy=%q err=%q", a.modal, a.busy, a.err)
	}

	// On screen: the preflight refuses at once, without a Cmd.
	_, cmd := a.Update(tea.KeyPressMsg{Code: 'b', Text: "b"})
	if cmd != nil || a.modal != nil || !strings.Contains(a.err, "commit or stash") {
		t.Fatalf("loaded preflight: cmd=%v modal=%v err=%q", cmd != nil, a.modal, a.err)
	}

	// Untracked files are fine.
	gitIn(t, dir, "checkout", "--", "a.txt")
	if err := writeFile(dir, "new.txt", "n\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "m")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatalf("untracked file must not refuse the merge: err=%q", a.err)
	}
}

func TestMergeFastForwardPreview(t *testing.T) {
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f1.txt", "1\n", "f1")
	commitIn(t, dir, "f2.txt", "2\n", "f2")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "feature")

	press(t, a, "m")
	if a.modal == nil || a.modal.confirm == nil || a.modal.confirm.Destructive {
		t.Fatal("m must open a non-destructive confirm")
	}
	mustContain(t, a, "Merge feature into main?", "2 commits incoming; can fast-forward")
	if headHash(t, dir) == revOf(t, dir, "feature") {
		t.Fatal("merged before confirmation")
	}
	press(t, a, "y")
	if headHash(t, dir) != revOf(t, dir, "feature") {
		t.Error("y must fast-forward main to feature")
	}
	if a.info != "merge feature: done" || a.busy != "" {
		t.Errorf("info=%q busy=%q", a.info, a.busy)
	}
}

func TestMergeRefusedWhenPreviewIsStale(t *testing.T) {
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f1.txt", "1\n", "f1")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "feature")
	press(t, a, "m")
	if a.modal == nil {
		t.Fatal("no confirm")
	}
	commitIn(t, dir, "m.txt", "m\n", "moved while the confirm was open")
	head := headHash(t, dir)
	press(t, a, "y")
	if headHash(t, dir) != head || !strings.Contains(a.err, "changed since the preview") {
		t.Errorf("stale preview must refuse: err=%q", a.err)
	}
}

func TestRebasePushedCommitWarnsForcePush(t *testing.T) {
	a, dir := startIsolated(t)
	bare := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--bare", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	gitIn(t, dir, "remote", "add", "origin", bare)
	commitIn(t, dir, "m.txt", "m\n", "pushed work")
	gitIn(t, dir, "push", "-q", "--set-upstream", "origin", "main")
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f.txt", "f\n", "f1")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")
	selectBranch(t, a, "feature")
	head := headHash(t, dir)

	press(t, a, "b")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("rebasing pushed work must open a destructive confirm")
	}
	mustContain(t, a, "Rebase main onto feature?", "Replays 1 commit of main", "force push")
	press(t, a, "enter") // default focus is Cancel
	if a.modal != nil || headHash(t, dir) != head {
		t.Error("enter on the default focus must cancel")
	}
	press(t, a, "b", "n")
	if headHash(t, dir) != head {
		t.Error("n must leave HEAD unchanged")
	}
}

// conflictApp returns an app on a repo where main and feature both changed
// a.txt; main has mainCommits commits of its own, each changing a.txt.
func conflictApp(t *testing.T, mainCommits int) (*App, string) {
	t.Helper()
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "a.txt", "feature\n", "feature change")
	gitIn(t, dir, "switch", "-q", "main")
	for i := range mainCommits {
		commitIn(t, dir, "a.txt", strings.Repeat("main\n", i+1), "main change")
	}
	press(t, a, "r")
	selectBranch(t, a, "feature")
	return a, dir
}

// resolveAndStage writes a.txt and stages it through the Status view.
func resolveAndStage(t *testing.T, a *App, dir, content string) {
	t.Helper()
	if err := writeFile(dir, "a.txt", content); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "2", "g", "space")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("staging a conflicted file must ask first")
	}
	press(t, a, "y")
}

func TestMergeConflictThenContinue(t *testing.T) {
	a, dir := conflictApp(t, 1)
	press(t, a, "m", "y")
	if a.err == "" {
		t.Fatal("a conflicting merge must report an error")
	}
	mustContain(t, a, "MERGE IN PROGRESS", "1 conflicted, O/T/e/space")

	press(t, a, "C")
	if !strings.Contains(a.err, "1 conflicted file left") || a.busy != "" {
		t.Fatalf("C with conflicts left: err=%q busy=%q", a.err, a.busy)
	}
	resolveAndStage(t, a, dir, "resolved\n")
	mustContain(t, a, "MERGE READY")

	press(t, a, "C")
	if a.err != "" || a.info != "continue merge: done" {
		t.Fatalf("err=%q info=%q", a.err, a.info)
	}
	if n := len(strings.Fields(gitIn(t, dir, "rev-list", "--parents", "-n", "1", "HEAD"))) - 1; n != 2 {
		t.Errorf("HEAD has %d parents, want a merge commit", n)
	}
	if a.op != "" || a.bannerText() != "" {
		t.Errorf("op=%q banner=%q after continue", a.op, a.bannerText())
	}
}

func TestRebaseConflictContinueThenSkip(t *testing.T) {
	a, dir := conflictApp(t, 2)
	press(t, a, "b", "y")
	if a.err == "" || a.op != "rebase" {
		t.Fatalf("conflicting rebase: err=%q op=%q", a.err, a.op)
	}
	mustContain(t, a, "REBASE IN PROGRESS", "S skip")

	// Continue stops again on the second commit: an error, no "done".
	resolveAndStage(t, a, dir, "resolved\n")
	mustContain(t, a, "REBASE READY")
	press(t, a, "C")
	if a.err == "" || a.info != "" || a.op != "rebase" {
		t.Fatalf("second conflict: err=%q info=%q op=%q", a.err, a.info, a.op)
	}

	// Skip asks first and defaults to Cancel.
	press(t, a, "S")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("S must open a destructive confirm")
	}
	press(t, a, "enter")
	if a.op != "rebase" {
		t.Fatal("enter on the default focus must not skip")
	}
	press(t, a, "S", "y")
	if a.op != "" || a.err != "" {
		t.Fatalf("after skip: op=%q err=%q", a.op, a.err)
	}
	if revOf(t, dir, "HEAD~1") != revOf(t, dir, "feature") || readFile(t, dir, "a.txt") != "resolved\n" {
		t.Error("the rebase must keep the resolved commit and drop the skipped one")
	}
}

func TestContinueSkipRefusals(t *testing.T) {
	a, _ := startIsolated(t)
	press(t, a, "C")
	if a.info != "nothing to continue" {
		t.Errorf("info = %q", a.info)
	}
	press(t, a, "S")
	if a.modal != nil || !strings.Contains(a.err, "only applies to a rebase") {
		t.Errorf("S without a rebase: modal=%v err=%q", a.modal, a.err)
	}

	a.op = "merge"
	a.busy = "fetch"
	press(t, a, "C")
	if !strings.Contains(a.err, "busy") {
		t.Errorf("C while busy: err=%q", a.err)
	}
	press(t, a, "m")
	if !strings.Contains(a.err, "busy") || a.modal != nil {
		t.Errorf("m while busy: err=%q", a.err)
	}
}

func TestHelpShowsContinueAndSkip(t *testing.T) {
	a, _ := startIsolated(t)
	press(t, a, "?")
	mustContain(t, a, "continue a merge, rebase, cherry-pick or revert", "skip the commit a rebase, cherry-pick or revert")
}
