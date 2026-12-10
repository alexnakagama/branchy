package ui

import (
	"strings"
	"testing"

	"github.com/alexnakagama/branchy/internal/git"
)

// selectCommit moves the Log cursor to the commit with this subject.
func selectCommit(t *testing.T, a *App, subject string) {
	t.Helper()
	press(t, a, "g")
	for range a.lg.rows {
		if c, ok := a.lg.selected(); ok && c.Subject == subject {
			return
		}
		press(t, a, "j")
	}
	t.Fatalf("no commit %q in Log", subject)
}

// logActApp has "one" and "two" on top of the first commit of main, each
// rewriting a.txt, and shows Log.
func logActApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startIsolated(t)
	commitIn(t, dir, "a.txt", "one\n", "one")
	commitIn(t, dir, "a.txt", "two\n", "two")
	press(t, a, "r", "3")
	return a, dir
}

func lastSubject(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(gitIn(t, dir, "log", "-1", "--format=%s"))
}

func TestLogActRevertClean(t *testing.T) {
	a, dir := logActApp(t)
	before := headHash(t, dir)
	selectCommit(t, a, "two")
	press(t, a, "V")
	if a.modal == nil || a.modal.confirm == nil || a.modal.confirm.Destructive {
		t.Fatalf("V must open a non-destructive confirm: err=%q", a.err)
	}
	mustContain(t, a, "Revert", "(two) on main?")
	if headHash(t, dir) != before {
		t.Fatal("nothing may change before the confirm")
	}
	press(t, a, "y")
	if a.err != "" || lastSubject(t, dir) != `Revert "two"` || readFile(t, dir, "a.txt") != "one\n" {
		t.Fatalf("err=%q subject=%q", a.err, lastSubject(t, dir))
	}
}

// conflictingRevert reverts "one", which "two" has since rewritten.
func conflictingRevert(t *testing.T) (a *App, dir, before string) {
	t.Helper()
	a, dir = logActApp(t)
	before = headHash(t, dir)
	selectCommit(t, a, "one")
	press(t, a, "V", "y")
	if a.op != git.OpRevert || a.err == "" {
		t.Fatalf("conflicting revert: op=%q err=%q", a.op, a.err)
	}
	mustContain(t, a, "REVERT IN PROGRESS")
	return a, dir, before
}

func TestLogActRevertConflictThenContinue(t *testing.T) {
	a, dir, _ := conflictingRevert(t)
	press(t, a, "C")
	if !strings.Contains(a.err, "1 conflicted file left") {
		t.Fatalf("C with conflicts left: err=%q", a.err)
	}
	resolveAndStage(t, a, dir, "resolved\n")
	press(t, a, "C")
	if a.err != "" || a.op != git.OpNone {
		t.Fatalf("err=%q op=%q", a.err, a.op)
	}
	if lastSubject(t, dir) != `Revert "one"` || readFile(t, dir, "a.txt") != "resolved\n" {
		t.Errorf("subject=%q", lastSubject(t, dir))
	}
}

func TestLogActRevertConflictThenSkip(t *testing.T) {
	a, dir, before := conflictingRevert(t)
	press(t, a, "S")
	mustContain(t, a, "Skip the commit being reverted?")
	press(t, a, "y")
	if a.err != "" || a.op != git.OpNone || headHash(t, dir) != before {
		t.Fatalf("after skip: op=%q err=%q", a.op, a.err)
	}
}

func TestLogActRevertConflictThenAbort(t *testing.T) {
	a, dir, before := conflictingRevert(t)
	press(t, a, "X", "y")
	if a.op != git.OpNone || headHash(t, dir) != before || readFile(t, dir, "a.txt") != "two\n" {
		t.Fatalf("after abort: op=%q err=%q", a.op, a.err)
	}
}

func TestLogActMergeRefused(t *testing.T) {
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f.txt", "f\n", "on feature")
	gitIn(t, dir, "switch", "-q", "main")
	gitIn(t, dir, "merge", "-q", "--no-ff", "-m", "merged", "feature")
	press(t, a, "r", "3")
	selectCommit(t, a, "merged")
	for key, want := range map[string]string{"V": "can't revert a merge commit", "K": "can't cherry-pick a merge commit"} {
		press(t, a, key)
		if a.modal != nil || a.err != want {
			t.Errorf("%s: modal=%v err=%q", key, a.modal, a.err)
		}
	}
}

func TestLogActCherryPickLandsOnHead(t *testing.T) {
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f.txt", "f\n", "on feature")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r", "3", "a") // all branches, to see the commit
	selectCommit(t, a, "on feature")
	press(t, a, "K")
	mustContain(t, a, "(on feature) onto main?")
	press(t, a, "y")
	if a.err != "" || lastSubject(t, dir) != "on feature" || !exists(dir, "f.txt") {
		t.Fatalf("err=%q subject=%q", a.err, lastSubject(t, dir))
	}
	if got := strings.TrimSpace(gitIn(t, dir, "branch", "--show-current")); got != "main" {
		t.Errorf("branch = %q", got)
	}
}

func TestLogActResetModes(t *testing.T) {
	cases := []struct {
		mode           git.ResetMode
		file, worktree string // a.txt after the reset
		status         string // `status --porcelain` of a.txt
	}{
		{git.ResetSoft, "a.txt", "two\n", "M  a.txt\n"},
		{git.ResetMixed, "a.txt", "two\n", " M a.txt\n"},
		{git.ResetKeep, "a.txt", "one\n", ""},
		{git.ResetHard, "a.txt", "one\n", ""},
	}
	for i, c := range cases {
		t.Run(string(c.mode), func(t *testing.T) {
			a, dir := logActApp(t)
			selectCommit(t, a, "one")
			press(t, a, "R")
			for range i {
				press(t, a, "j")
			}
			press(t, a, "enter", "y")
			if a.err != "" || lastSubject(t, dir) != "one" {
				t.Fatalf("err=%q subject=%q", a.err, lastSubject(t, dir))
			}
			if got := readFile(t, dir, c.file); got != c.worktree {
				t.Errorf("a.txt = %q, want %q", got, c.worktree)
			}
			if got := gitIn(t, dir, "status", "--porcelain", "--", c.file); got != c.status {
				t.Errorf("status = %q, want %q", got, c.status)
			}
		})
	}
}

func TestLogActHardResetWarnsAboutChanges(t *testing.T) {
	a, dir := logActApp(t)
	if err := writeFile(dir, "a.txt", "mine\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r")
	selectCommit(t, a, "one")
	press(t, a, "R", "G", "enter")
	mustContain(t, a, "DISCARDS uncommitted changes")
	press(t, a, "enter") // the default is Cancel
	if lastSubject(t, dir) != "two" || readFile(t, dir, "a.txt") != "mine\n" {
		t.Fatal("the default answer must not reset")
	}
	press(t, a, "R", "G", "enter", "y")
	if lastSubject(t, dir) != "one" || readFile(t, dir, "a.txt") != "one\n" {
		t.Errorf("err=%q", a.err)
	}
}

func TestLogActStaleHeadRefused(t *testing.T) {
	cases := map[string][]string{
		"revert": {"V"},
		"reset":  {"R", "enter"},
	}
	for name, keys := range cases {
		t.Run(name, func(t *testing.T) {
			a, dir := logActApp(t)
			selectCommit(t, a, "one")
			press(t, a, keys...)
			if a.modal == nil || a.modal.confirm == nil {
				t.Fatalf("want the confirm: err=%q", a.err)
			}
			commitIn(t, dir, "m.txt", "m\n", "moved")
			moved := headHash(t, dir)
			press(t, a, "y")
			if !strings.Contains(a.err, "changed since the preview") || headHash(t, dir) != moved {
				t.Errorf("err = %q", a.err)
			}
		})
	}
}

func TestLogActCheckoutDetached(t *testing.T) {
	a, dir := logActApp(t)
	selectCommit(t, a, "one")
	press(t, a, "o", "y")
	if a.err != "" || !a.repo.Detached || lastSubject(t, dir) != "one" {
		t.Fatalf("err=%q detached=%v", a.err, a.repo.Detached)
	}
	// Revert needs a branch.
	press(t, a, "V")
	if a.modal != nil || !strings.Contains(a.err, "detached") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}
