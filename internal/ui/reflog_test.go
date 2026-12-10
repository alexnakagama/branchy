package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// reflogApp is a repo with a second commit on main, the Reflog view open and
// the cursor on the newest entry. "first" is the commit before it.
func reflogApp(t *testing.T) (a *App, dir, first string) {
	t.Helper()
	a, dir = startApp(t)
	first = headHash(t, dir)
	commitFile(t, dir, "b.txt", "b\n", "second")
	press(t, a, "r", "5", "g") // g: the selection follows the old row, not the new top
	return a, dir, first
}

func TestReflogEmptyState(t *testing.T) {
	var v reflogView
	if got := screenOf(v.render(40)); !strings.Contains(got, "No reflog entries.") {
		t.Errorf("render = %q", got)
	}
}

func TestReflogViewShowsEntries(t *testing.T) {
	a, dir, _ := reflogApp(t)
	if a.view != viewReflog {
		t.Fatal("key 5 must open the reflog view")
	}
	mustContain(t, a, "5 Reflog", "Reflog (2)", "Today ─", chip("commit")+" second", chip("commit (initial)")+" first")
	gitIn(t, dir, "switch", "-q", "feature")
	press(t, a, "r")
	mustContain(t, a, "Reflog (3)", chip("checkout")+" moving from")
	// the detail pane shows the selected commit
	press(t, a, "j", "j")
	mustContain(t, a, "first")
	press(t, a, "enter") // patch
	mustContain(t, a, "a.txt")
}

func TestReflogNoControlCharacters(t *testing.T) {
	a, dir := startApp(t)
	commitFile(t, dir, "b.txt", "b\n", "evil \x1b[2J\x1b]0;pwned\x07 end")
	press(t, a, "r", "5")
	out := a.View().Content
	if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b]0;") || strings.Contains(out, "\x07") {
		t.Errorf("control sequence reached the screen: %q", out)
	}
}

func TestDeletedRecordedByD(t *testing.T) {
	a, dir := startApp(t)
	tip := headHash(t, dir) // feature sits on main's commit
	press(t, a, "d", "y")
	if len(a.rl.deleted) != 1 || a.rl.deleted[0].Name != "feature" || a.rl.deleted[0].Hash != tip {
		t.Fatalf("deleted = %+v, want feature at %s", a.rl.deleted, tip)
	}
	press(t, a, "5")
	mustContain(t, a, "Reflog (2)", chip("deleted")+" feature "+tip[:7])
	if a.rl.rows[0].day == "" || a.rl.rows[1].deleted == nil {
		t.Error("deleted branches come before the reflog entries")
	}
}

func TestDeletedNotRecordedWhenDeleteFails(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitFile(t, dir, "f.txt", "f\n", "unmerged")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r", "d", "y") // -d refuses an unmerged branch
	if len(a.rl.deleted) != 0 || a.err == "" {
		t.Errorf("deleted = %+v, err = %q", a.rl.deleted, a.err)
	}
}

func TestDeletedRecordedByCleanup(t *testing.T) {
	a, dir := cleanupApp(t)
	feature := revOf(t, dir, "refs/heads/feature")
	press(t, a, "c", "enter", "y")
	if len(branchNames(t, dir)) != 3 {
		t.Fatalf("branches = %v", branchNames(t, dir))
	}
	got := map[string]string{}
	for _, d := range a.rl.deleted {
		got[d.Name] = d.Hash
	}
	if len(got) != 2 || got["feature"] != feature || len(got["sq"]) != 40 {
		t.Errorf("deleted = %+v", a.rl.deleted)
	}
}

func TestDeletedCapAndOrder(t *testing.T) {
	a := New(t.TempDir())
	for i := 0; i < maxDeleted+10; i++ {
		a.recordDeleted([]git.Candidate{{Name: fmt.Sprintf("b%d", i), Hash: strings.Repeat("a", 40)}})
	}
	if len(a.rl.deleted) != maxDeleted || a.rl.deleted[0].Name != fmt.Sprintf("b%d", maxDeleted+9) {
		t.Errorf("len = %d, newest = %s", len(a.rl.deleted), a.rl.deleted[0].Name)
	}
	a.recordDeleted(nil)
	if len(a.rl.deleted) != maxDeleted {
		t.Error("recording nothing changed the list")
	}
}

func TestReflogNewBranchAtEntry(t *testing.T) {
	a, dir, first := reflogApp(t)
	press(t, a, "j", "n") // the "first" entry
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("n must open the name prompt")
	}
	typeText(t, a, "rescue")
	press(t, a, "enter")
	if got := revOf(t, dir, "refs/heads/rescue"); got != first {
		t.Errorf("rescue at %s, want %s", got, first)
	}
	if cur := strings.TrimSpace(gitIn(t, dir, "branch", "--show-current")); cur != "main" {
		t.Errorf("n must not switch branches, on %q", cur)
	}
	// an existing name is refused by git and shown
	press(t, a, "n")
	typeText(t, a, "rescue")
	press(t, a, "enter")
	if a.err == "" {
		t.Error("recreating an existing name must fail")
	}
}

func TestReflogRecreateDeletedBranch(t *testing.T) {
	a, dir := startApp(t)
	tip := headHash(t, dir)
	press(t, a, "d", "y", "5", "g") // g: the selection follows the old row, not the new top
	press(t, a, "n")
	if a.modal == nil || a.modal.prompt == nil || a.modal.prompt.Value() != "feature" {
		t.Fatalf("the prompt must be prefilled with the old name: %+v", a.modal)
	}
	press(t, a, "enter")
	if got := revOf(t, dir, "refs/heads/feature"); got != tip {
		t.Errorf("feature at %s, want %s", got, tip)
	}
}

func TestReflogResetDefaultsToCancel(t *testing.T) {
	a, dir, _ := reflogApp(t)
	head := headHash(t, dir)
	press(t, a, "j", "R")
	if a.modal == nil || a.modal.confirm == nil || !a.modal.confirm.Destructive {
		t.Fatal("R must open a destructive confirm")
	}
	mustContain(t, a, "Reset main to", "commit (initial): first")
	press(t, a, "enter") // the default is Cancel
	if headHash(t, dir) != head || a.modal != nil {
		t.Error("the default answer must not reset")
	}
}

func TestReflogResetKeepsUncommittedWork(t *testing.T) {
	a, dir, first := reflogApp(t)
	if err := writeFile(dir, "c.txt", "mine\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "j", "R", "y")
	if headHash(t, dir) != first {
		t.Fatalf("HEAD = %s, want %s (err %q)", headHash(t, dir), first, a.err)
	}
	if readFile(t, dir, "c.txt") != "mine\n" {
		t.Error("uncommitted work lost")
	}
	// the commit is still reachable through the reflog
	mustContain(t, a, chip("reset")+" moving to")
}

func TestReflogResetRefusedByGitWhenItWouldOverwrite(t *testing.T) {
	a, dir, _ := reflogApp(t)
	second := headHash(t, dir)
	if err := writeFile(dir, "b.txt", "dirty\n"); err != nil { // b.txt is added by "second"
		t.Fatal(err)
	}
	press(t, a, "j", "R", "y")
	if headHash(t, dir) != second || readFile(t, dir, "b.txt") != "dirty\n" {
		t.Error("git must refuse and change nothing")
	}
	if a.err == "" {
		t.Error("git's refusal must be shown")
	}
}

func TestReflogResetRefusals(t *testing.T) {
	t.Run("on the current commit", func(t *testing.T) {
		a, _, _ := reflogApp(t)
		press(t, a, "R")
		if a.modal != nil || !strings.Contains(a.info, "already there") {
			t.Errorf("modal=%v info=%q", a.modal, a.info)
		}
	})
	t.Run("busy", func(t *testing.T) {
		a, _, _ := reflogApp(t)
		a.busy = "fetch"
		press(t, a, "j", "R")
		if a.modal != nil || !strings.Contains(a.err, "busy") {
			t.Errorf("modal=%v err=%q", a.modal, a.err)
		}
	})
	t.Run("detached", func(t *testing.T) {
		a, dir, _ := reflogApp(t)
		gitIn(t, dir, "switch", "-q", "--detach")
		press(t, a, "r", "j", "R")
		if a.modal != nil || !strings.Contains(a.err, "detached") {
			t.Errorf("modal=%v err=%q", a.modal, a.err)
		}
	})
	t.Run("operation in progress", func(t *testing.T) {
		a, dir, first := reflogApp(t)
		gitIn(t, dir, "switch", "-q", "-c", "other", first)
		commitFile(t, dir, "b.txt", "other\n", "conflicting")
		gitIn(t, dir, "switch", "-q", "main")
		if err := runGit(dir, "merge", "--no-edit", "other"); err == nil {
			t.Fatal("setup: merge must conflict")
		}
		press(t, a, "r", "j", "R")
		if a.modal != nil || !strings.Contains(a.err, "merge is in progress") {
			t.Errorf("modal=%v err=%q", a.modal, a.err)
		}
	})
	t.Run("deleted row", func(t *testing.T) {
		a, _ := startApp(t)
		press(t, a, "d", "y", "5", "g", "R")
		if a.modal != nil || a.err == "" {
			t.Errorf("modal=%v err=%q", a.modal, a.err)
		}
	})
}

func TestReflogResetStaleHeadRefused(t *testing.T) {
	a, dir, _ := reflogApp(t)
	press(t, a, "j", "R")
	if a.modal == nil || a.modal.confirm == nil {
		t.Fatal("want the confirm")
	}
	commitFile(t, dir, "m.txt", "m\n", "moved after the confirm")
	moved := headHash(t, dir)
	press(t, a, "y")
	if !strings.Contains(a.err, "changed since the preview; refresh") {
		t.Errorf("err = %q", a.err)
	}
	if headHash(t, dir) != moved {
		t.Error("a stale reset must change nothing")
	}
}

// runGit runs git in dir and returns its error, for commands expected to fail.
func runGit(dir string, args ...string) error {
	return exec.Command("git", append([]string{"-C", dir}, args...)...).Run()
}

// screenOf strips styling from rendered text.
func screenOf(s string) string { return ansi.Strip(s) }

// chip is a colored pill as it reads with the styling stripped.
func chip(label string) string { return icons.pillLeft + label + icons.pillRight }

func TestReflogDaySeparators(t *testing.T) {
	var v reflogView
	v.list.setHeight(10)
	entry := func(hash string, age time.Duration) git.ReflogEntry {
		return git.ReflogEntry{Hash: hash, Short: hash, Action: "commit", Message: "m " + hash, Date: time.Now().Add(-age)}
	}
	v.set([]git.ReflogEntry{entry("aaa", 0), entry("bbb", 10*24*time.Hour)})
	if len(v.rows) != 4 || v.rows[0].day != "Today" || v.rows[2].day == "" || v.list.count() != 2 {
		t.Fatalf("rows = %+v, count %d", v.rows, v.list.count())
	}
	for _, want := range []string{"aaa", "bbb"} {
		if r, ok := v.selected(); !ok || r.hash() != want {
			t.Errorf("selected = %+v, want %s", r, want)
		}
		v.list.step(1)
	}
	// A refresh keeps the selection, and a filter hides the separators.
	v.set(v.entries)
	if r, ok := v.selected(); !ok || r.hash() != "bbb" {
		t.Errorf("after refresh: %+v", r)
	}
	v.list.setFilter("bbb")
	if got := screenOf(v.render(60)); strings.Contains(got, "Today") || !strings.Contains(got, "bbb") {
		t.Errorf("filtered = %q", got)
	}
}

func TestReflogActionPill(t *testing.T) {
	restoreTheme(t)
	monochrome = true
	for action, want := range map[string]string{
		"commit (amend)": "[commit (amend)]", "checkout": "[checkout]", "merge feature": "[merge feature]",
		"pull --rebase (start)": "[pull --rebase (start)]", "cherry-pick": "[cherry-pick]",
		"rebase (finish)": "[rebase (finish)]", "reset": "[reset]", "branch": "branch:", "": "",
	} {
		if got := screenOf(actionPill(action)); got != want {
			t.Errorf("actionPill(%q) = %q, want %q", action, got, want)
		}
	}
}

// Entries newer than a deleted branch, which is pinned above them, still get
// their own heading.
func TestReflogDayAfterDeleted(t *testing.T) {
	var v reflogView
	v.list.setHeight(10)
	now := time.Now()
	entry := git.ReflogEntry{Hash: "aaa", Short: "aaa", Date: now}
	v.deleted = []deletedBranch{{Name: "old", Hash: "bbb", When: now.AddDate(0, 0, -1)}}
	v.set([]git.ReflogEntry{entry})
	if len(v.rows) != 4 || v.rows[0].day != "Yesterday" || v.rows[2].day != "Today" {
		t.Errorf("older deletion: rows = %+v", v.rows)
	}
	v.deleted[0].When = now
	v.set([]git.ReflogEntry{entry})
	if len(v.rows) != 3 || v.rows[0].day != "Today" {
		t.Errorf("same day: rows = %+v", v.rows)
	}
}
