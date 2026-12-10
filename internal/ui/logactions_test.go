package ui

import (
	"strings"
	"testing"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestLogActRefusal(t *testing.T) {
	clean := git.Status{Branch: "main"}
	cases := []struct {
		name    string
		kind    string
		parents int
		st      git.Status
		op      git.Operation
		want    string // substring; "" means allowed
	}{
		{"revert", kindRevert, 1, clean, git.OpNone, ""},
		{"root commit", kindPick, 0, clean, git.OpNone, ""},
		{"revert a merge", kindRevert, 2, clean, git.OpNone, "can't revert a merge commit"},
		{"pick a merge", kindPick, 3, clean, git.OpNone, "can't cherry-pick a merge commit"},
		{"revert in progress", kindRevert, 1, clean, git.OpRevert, "C to continue, S to skip, X to abort"},
		{"detached", kindPick, 1, git.Status{Detached: true}, git.OpNone, "HEAD is detached"},
		{"unborn", kindRevert, 1, git.Status{Branch: "main", Initial: true}, git.OpNone, "revert needs at least one commit"},
		{"dirty", kindPick, 1, git.Status{Branch: "main", Files: []git.FileChange{modified}}, git.OpNone, "commit or stash"},
		{"untracked", kindRevert, 1, git.Status{Branch: "main", Files: []git.FileChange{untracked}}, git.OpNone, ""},
	}
	for _, c := range cases {
		got := logActRefusal(c.kind, c.parents, c.st, c.op)
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// resetApp has two commits on main and shows Log with the older one selected.
func resetApp(t *testing.T) (a *App, dir, first string) {
	t.Helper()
	a, dir = startApp(t)
	first = headHash(t, dir)
	commitFile(t, dir, "b.txt", "b\n", "second")
	press(t, a, "r", "3", "j")
	if c, ok := a.lg.selected(); !ok || c.Hash != first {
		t.Fatalf("setup: selected %+v", c)
	}
	return a, dir, first
}

func TestLogResetDefaultsToCancel(t *testing.T) {
	a, dir, _ := resetApp(t)
	head := headHash(t, dir)
	for i, m := range resetModes {
		press(t, a, "R")
		if a.modal == nil || a.modal.choice == nil {
			t.Fatalf("R must open the mode choice: err=%q", a.err)
		}
		for range i {
			press(t, a, "j")
		}
		press(t, a, "enter")
		if a.modal == nil || a.modal.confirm == nil || a.modal.confirm.Destructive != (m.mode == git.ResetHard) {
			t.Fatalf("%s: want a confirm, destructive only for hard", m.mode)
		}
		mustContain(t, a, "Reset main to")
		press(t, a, "enter")
		if headHash(t, dir) != head || a.modal != nil {
			t.Fatalf("%s: the default answer must not reset", m.mode)
		}
	}
}

func TestLogResetSoft(t *testing.T) {
	a, dir, first := resetApp(t)
	press(t, a, "R", "enter", "y")
	if a.err != "" || headHash(t, dir) != first {
		t.Fatalf("err=%q", a.err)
	}
	if !exists(dir, "b.txt") {
		t.Error("a soft reset must keep the files")
	}
}

func TestLogResetText(t *testing.T) {
	for _, m := range resetModes {
		for _, dirty := range []bool{false, true} {
			text := plainBody(resetText(m.mode, "main", "abc", dirty))
			if !strings.HasSuffix(text, "the old tip stays in Reflog.") {
				t.Errorf("%s: %q", m.mode, text)
			}
			if got := strings.Contains(text, "DISCARDS uncommitted changes"); got != (dirty && m.mode == git.ResetHard) {
				t.Errorf("%s dirty=%v: %q", m.mode, dirty, text)
			}
		}
	}
}

func TestLogResetRefusals(t *testing.T) {
	a, dir, _ := resetApp(t)
	a.busy = "fetch"
	press(t, a, "R")
	if a.modal != nil || !strings.Contains(a.err, "busy") {
		t.Errorf("busy: modal=%v err=%q", a.modal, a.err)
	}
	a.busy, a.op = "", git.OpRevert
	press(t, a, "R")
	if a.modal != nil || !strings.Contains(a.err, "revert is in progress") {
		t.Errorf("op: modal=%v err=%q", a.modal, a.err)
	}
	gitIn(t, dir, "switch", "-q", "--detach")
	press(t, a, "r", "R")
	if a.modal != nil || !strings.Contains(a.err, "detached") {
		t.Errorf("detached: modal=%v err=%q", a.modal, a.err)
	}
}

func TestLogCheckoutDetached(t *testing.T) {
	a, dir, first := resetApp(t)
	press(t, a, "o")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatalf("o must confirm: err=%q", a.err)
	}
	mustContain(t, a, "HEAD will be detached")
	press(t, a, "y")
	if a.err != "" || headHash(t, dir) != first || !a.repo.Detached {
		t.Fatalf("err=%q detached=%v", a.err, a.repo.Detached)
	}
}

func TestLogCheckoutRefusedDuringOperation(t *testing.T) {
	a, _, _ := resetApp(t)
	a.op = git.OpMerge
	press(t, a, "o")
	if a.modal != nil || !strings.Contains(a.err, "merge is in progress") {
		t.Errorf("modal=%v err=%q", a.modal, a.err)
	}
}
