package ui

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// startConflict stops a merge or rebase of "feature" on a conflict in a.txt and
// opens the Status view. main holds "main", feature holds "feature".
func startConflict(t *testing.T, op string) (*App, string) {
	t.Helper()
	a, dir := startIsolated(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "a.txt", "feature\n", "feature")
	gitIn(t, dir, "switch", "-q", "main")
	commitIn(t, dir, "a.txt", "main\n", "main")
	if out, err := exec.Command("git", "-C", dir, op, "feature").CombinedOutput(); err == nil {
		t.Fatalf("%s: expected a conflict: %s", op, out)
	}
	press(t, a, "r", "2")
	if e, ok := a.st.selected(); !ok || e.sec != secConflict {
		t.Fatalf("no conflict selected: %+v", a.st.entries)
	}
	return a, dir
}

func unmerged(t *testing.T, dir string) bool {
	t.Helper()
	return gitIn(t, dir, "ls-files", "-u") != ""
}

func TestResolveOursOnMerge(t *testing.T) {
	a, dir := startConflict(t, "merge")
	mustContain(t, a, "1 conflicted, O/T/e/space", "O ours  T theirs  e edit")
	before := readFile(t, dir, "a.txt")

	press(t, a, "O")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("no confirm")
	}
	mustContain(t, a, "the version on HEAD", "a.txt")
	press(t, a, "enter") // the default is Cancel
	if a.modal != nil || !unmerged(t, dir) || readFile(t, dir, "a.txt") != before {
		t.Fatal("Enter on the default answer must change nothing")
	}

	press(t, a, "O", "y")
	if a.err != "" || unmerged(t, dir) || readFile(t, dir, "a.txt") != "main\n" {
		t.Fatalf("err=%q content=%q", a.err, readFile(t, dir, "a.txt"))
	}
	mustContain(t, a, "no conflicts left, C to continue")
	press(t, a, "C")
	if a.err != "" || a.op != git.OpNone {
		t.Fatalf("continue: err=%q op=%q", a.err, a.op)
	}
}

func TestResolveTheirsOnRebase(t *testing.T) {
	a, dir := startConflict(t, "rebase")
	press(t, a, "T")
	mustContain(t, a, "your commit being replayed")
	press(t, a, "y")
	if a.err != "" || unmerged(t, dir) || readFile(t, dir, "a.txt") != "main\n" {
		t.Fatalf("err=%q content=%q", a.err, readFile(t, dir, "a.txt"))
	}
	mustContain(t, a, "REBASE READY", "no conflicts left, C to continue")
}

func TestResolveRefusedWhenStateChanged(t *testing.T) {
	t.Run("operation changed", func(t *testing.T) {
		a, dir := startConflict(t, "merge")
		press(t, a, "O")
		gitIn(t, dir, "merge", "--abort")
		press(t, a, "y")
		if !strings.Contains(a.err, "operation in progress changed") {
			t.Fatalf("err = %q", a.err)
		}
	})
	t.Run("file resolved elsewhere", func(t *testing.T) {
		a, dir := startConflict(t, "merge")
		press(t, a, "T")
		if err := writeFile(dir, "a.txt", "by hand\n"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "add", "--", "a.txt")
		press(t, a, "y")
		if !strings.Contains(a.err, "no longer conflicted") || readFile(t, dir, "a.txt") != "by hand\n" {
			t.Fatalf("err=%q content=%q", a.err, readFile(t, dir, "a.txt"))
		}
	})
}

func TestResolveKeysIgnoredOutsideConflicts(t *testing.T) {
	a, dir := startIsolated(t)
	if err := writeFile(dir, "a.txt", "edited\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "--", "a.txt")
	press(t, a, "r", "2")
	for _, k := range []string{"O", "T", "e"} {
		press(t, a, k)
		if a.modal != nil || a.busy != "" || a.err != "" {
			t.Fatalf("%s on a staged file: modal=%v busy=%q err=%q", k, a.modal, a.busy, a.err)
		}
	}
	if readFile(t, dir, "a.txt") != "edited\n" {
		t.Fatal("file changed")
	}
}

func TestResolveStageAllAsksWithConflicts(t *testing.T) {
	a, dir := startConflict(t, "merge")
	press(t, a, "a")
	if a.modal == nil {
		t.Fatal("no confirm")
	}
	mustContain(t, a, "including 1 conflicted file")
	press(t, a, "enter") // the default is Cancel
	if !unmerged(t, dir) {
		t.Fatal("Enter on the default answer must change nothing")
	}
	press(t, a, "a", "y")
	if a.err != "" || unmerged(t, dir) {
		t.Fatalf("err = %q", a.err)
	}
}

func TestResolveEmptiedCherryPickPointsAtSkip(t *testing.T) {
	a, dir := startConflict(t, "cherry-pick")
	press(t, a, "O", "y", "C")
	if !strings.Contains(a.err, "skip it (S)") {
		t.Fatalf("err = %q", a.err)
	}
	press(t, a, "S", "y")
	if a.err != "" || a.op != git.OpNone || readFile(t, dir, "a.txt") != "main\n" {
		t.Fatalf("err=%q op=%q", a.err, a.op)
	}
}

func TestResolveAfterStashPop(t *testing.T) {
	a, dir := startIsolated(t)
	if err := writeFile(dir, "a.txt", "stashed\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "stash", "push", "-q")
	commitIn(t, dir, "a.txt", "committed\n", "c")
	if out, err := exec.Command("git", "-C", dir, "stash", "pop").CombinedOutput(); err == nil {
		t.Fatalf("expected a conflict: %s", out)
	}
	press(t, a, "r", "2", "T")
	mustContain(t, a, "the stash")
	press(t, a, "y")
	if a.err != "" || unmerged(t, dir) || readFile(t, dir, "a.txt") != "stashed\n" {
		t.Fatalf("err=%q content=%q", a.err, readFile(t, dir, "a.txt"))
	}
}

// editorReady presses `e` and returns the message that carries the editor,
// which the test runs itself instead of tea.ExecProcess.
func editorReady(t *testing.T, a *App) editorReadyMsg {
	t.Helper()
	_, cmd := a.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch m := runWithTimeout(c).(type) {
		case tea.BatchMsg:
			queue = append(queue, m...)
		case editorReadyMsg:
			return m
		}
	}
	t.Fatalf("no editor message: err=%q", a.err)
	return editorReadyMsg{}
}

func TestResolveWithEditor(t *testing.T) {
	script := filepath.Join(t.TempDir(), "editor.sh")
	if err := writeFile(filepath.Dir(script), "editor.sh", "echo edited > \"$1\"\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_EDITOR", "sh '"+script+"'")
	a, dir := startConflict(t, "merge")

	m := editorReady(t, a)
	if m.err != nil || a.busy == "" {
		t.Fatalf("err=%v busy=%q", m.err, a.busy)
	}
	if _, cmd := a.Update(m); cmd == nil {
		t.Fatal("the editor was not handed to the terminal")
	}
	if err := m.cmd.Run(); err != nil {
		t.Fatal(err)
	}
	_, cmd := a.Update(editorDoneMsg{})
	drain(t, a, cmd)
	if a.busy != "" || a.err != "" || readFile(t, dir, "a.txt") != "edited\n" {
		t.Fatalf("busy=%q err=%q content=%q", a.busy, a.err, readFile(t, dir, "a.txt"))
	}
	if !unmerged(t, dir) {
		t.Fatal("closing the editor must not mark the file resolved")
	}
	mustContain(t, a, "space marks the file resolved", "1 conflicted")
}

func TestResolveEditorErrors(t *testing.T) {
	a, dir := startConflict(t, "merge")
	_, cmd := a.Update(editorDoneMsg{err: exec.ErrNotFound})
	drain(t, a, cmd)
	if a.busy != "" || !strings.HasPrefix(a.err, "editor: ") {
		t.Fatalf("busy=%q err=%q", a.busy, a.err)
	}

	// A file removed since the last refresh: nothing to open.
	gitIn(t, dir, "config", "core.editor", "true")
	if err := writeFile(dir, "a.txt", "x"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "rm", "-q", "--force", "--", "a.txt")
	m := editorReady(t, a)
	_, cmd = a.Update(m)
	drain(t, a, cmd)
	if a.busy != "" || !strings.Contains(a.err, "not in the work tree") {
		t.Fatalf("busy=%q err=%q", a.busy, a.err)
	}

	a.cancel()
	_, cmd = a.Update(editorDoneMsg{})
	if cmd == nil {
		t.Fatal("no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("an interrupted app must quit")
	}
}
