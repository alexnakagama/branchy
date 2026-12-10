package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

func keyPress(k string) tea.KeyPressMsg {
	r := []rune(k)
	return tea.KeyPressMsg{Code: r[0], Text: k}
}

// line returns the left-pane part of the screen line containing sub, or "".
func line(a *App, sub string) string {
	for _, l := range strings.Split(screen(a), "\n") {
		left, _, _ := strings.Cut(l, "││")
		left, _, _ = strings.Cut(left, "╮╭") // pane titles share the top edge
		if strings.Contains(left, sub) {
			return left
		}
	}
	return ""
}

func TestMergedTag(t *testing.T) {
	a, dir := startApp(t)
	// "feature" sits on main's commit: merged. "wip" has a commit of its own.
	gitIn(t, dir, "switch", "-q", "-c", "wip")
	if err := writeFile(dir, "w.txt", "w\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "w.txt")
	gitIn(t, dir, "commit", "-q", "-m", "wip work")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r")

	if l := line(a, "feature"); !strings.Contains(l, "merged") {
		t.Errorf("feature should be tagged merged: %q\n%s", l, screen(a))
	}
	if l := line(a, "wip"); l == "" || strings.Contains(l, "merged") {
		t.Errorf("wip must not be tagged: %q", l)
	}
	if l := line(a, "* main"); strings.Contains(l, "merged") {
		t.Errorf("the checked-out base must not be tagged: %q", l)
	}
	// The detail of a merged branch names the base.
	// (feature is the first row, so it is selected)
	mustMatch(t, a, `merged into\s+main`)
	press(t, a, "j", "j") // wip
	mustMatch(t, a, `base\s+main`)
}

// commitFile writes a file in dir and commits it on the current branch.
func commitFile(t *testing.T, dir, name, content, msg string) {
	t.Helper()
	if err := writeFile(dir, name, content); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", name)
	gitIn(t, dir, "commit", "-q", "-m", msg)
}

// branchNames lists the local branches, one per element.
func branchNames(t *testing.T, dir string) []string {
	t.Helper()
	return strings.Fields(gitIn(t, dir, "for-each-ref", "--format=%(refname:short)", "refs/heads/"))
}

// cleanupApp builds a repo against a remote main with:
//   - feature: merged (same commit as main)
//   - sq:      squash-merged into main
//   - gonebr:  upstream deleted on the remote, one commit of its own
//   - wip:     unmerged and still on the remote
//
// and leaves "wip" checked out.
func cleanupApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startApp(t)
	bare := t.TempDir()
	gitIn(t, bare, "init", "-q", "--bare", "--initial-branch=main")
	gitIn(t, dir, "remote", "add", "origin", bare)

	gitIn(t, dir, "switch", "-q", "-c", "sq")
	commitFile(t, dir, "sq.txt", "sq\n", "sq work")
	gitIn(t, dir, "switch", "-q", "main")
	gitIn(t, dir, "merge", "-q", "--squash", "sq")
	gitIn(t, dir, "commit", "-q", "-m", "squash sq")
	gitIn(t, dir, "push", "-q", "-u", "origin", "main")
	gitIn(t, dir, "remote", "set-head", "origin", "main")

	gitIn(t, dir, "switch", "-q", "-c", "gonebr")
	commitFile(t, dir, "g.txt", "g\n", "gone work")
	gitIn(t, dir, "push", "-q", "-u", "origin", "gonebr")
	gitIn(t, dir, "switch", "-q", "-c", "wip", "main")
	commitFile(t, dir, "w.txt", "w\n", "wip work")
	gitIn(t, dir, "push", "-q", "-u", "origin", "wip")
	gitIn(t, bare, "branch", "-D", "gonebr")
	gitIn(t, dir, "fetch", "-q", "--prune")

	press(t, a, "r")
	return a, dir
}

func TestCleanupListsCandidates(t *testing.T) {
	a, _ := cleanupApp(t)
	press(t, a, "c")
	mustContain(t, a, "Clean up branches (2 of 3 ticked)",
		"[x] feature", "[x] sq", "[ ] ! gonebr", "squash- or rebase-merged into origin/main", "NOT merged")
	if strings.Contains(screen(a), "wip  (") {
		t.Errorf("an unmerged branch must not be listed:\n%s", screen(a))
	}
	if strings.Contains(screen(a), "main  (") {
		t.Errorf("the base's local twin must not be listed:\n%s", screen(a))
	}
}

func TestCleanupMergedTagSkipsBaseTwin(t *testing.T) {
	a, _ := cleanupApp(t)
	if l := line(a, "  main"); l == "" || strings.Contains(l, "merged") {
		t.Errorf("local main mirrors the base and must not be tagged: %q\n%s", l, screen(a))
	}
	// A squash-merged branch is not reachable from the base: only the cleanup
	// scan (c) finds it, so it carries no tag.
	if l := line(a, "sq"); strings.Contains(l, "merged") {
		t.Errorf("sq has no tag: %q", l)
	}
	if l := line(a, "feature"); !strings.Contains(l, "merged") {
		t.Errorf("feature should be tagged: %q", l)
	}
}

func TestCleanupConfirmDefaultsToCancelThenDeletes(t *testing.T) {
	a, dir := cleanupApp(t)
	press(t, a, "c", "enter")
	mustContain(t, a, "Delete 2 branches?", "feature", "sq")
	press(t, a, "enter") // the confirm's default is Cancel
	if got := len(branchNames(t, dir)); got != 5 {
		t.Fatalf("cancel must delete nothing: %v", branchNames(t, dir))
	}
	if a.modal != nil {
		t.Error("the modal should be closed")
	}

	press(t, a, "c", "enter", "y")
	got := strings.Join(branchNames(t, dir), " ")
	if got != "gonebr main wip" {
		t.Errorf("left %q", got)
	}
	mustContain(t, a, "delete 2 branches: done")
	if strings.Contains(line(a, "feature"), "feature") {
		t.Errorf("the list should be refreshed:\n%s", screen(a))
	}
}

func TestCleanupGoneUnmergedIsOptInAndWarned(t *testing.T) {
	a, dir := cleanupApp(t)
	press(t, a, "c", "j", "space", "enter") // tick gonebr (second row)
	mustContain(t, a, "Delete 3 branches?", "1 of them is not merged")
	press(t, a, "y")
	if got := strings.Join(branchNames(t, dir), " "); got != "main wip" {
		t.Errorf("left %q", got)
	}
}

func TestCleanupCancelAndEmptySelection(t *testing.T) {
	a, dir := cleanupApp(t)
	press(t, a, "c", "esc")
	if a.modal != nil || len(branchNames(t, dir)) != 5 {
		t.Error("esc must close the checklist and delete nothing")
	}
	press(t, a, "c", "a", "enter") // the pre-ticked rows are all ticked, so a clears them: enter is refused
	mustContain(t, a, "tick at least one")
	if a.modal == nil || a.modal.checklist == nil {
		t.Error("the checklist should stay open")
	}
	press(t, a, "esc")
	if len(branchNames(t, dir)) != 5 {
		t.Error("nothing may be deleted")
	}
}

func TestCleanupWithoutDefaultBranch(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "-c", "work")
	gitIn(t, dir, "branch", "-m", "main", "dev") // no main, master or remote
	gitIn(t, dir, "branch", "-m", "work", "dev2")
	press(t, a, "r", "c")
	mustContain(t, a, "can't tell the default branch")
	if a.modal != nil {
		t.Error("no checklist without a base")
	}
	if strings.Contains(screen(a), "merged") {
		t.Errorf("no merged tag without a base:\n%s", screen(a))
	}
}

func TestCleanupNothingToClean(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "branch", "-D", "feature")
	press(t, a, "r", "c")
	mustContain(t, a, "nothing to clean up")
	if a.modal != nil {
		t.Error("no modal when there is nothing to clean")
	}
}

func TestCleanupRefusedWhileBusy(t *testing.T) {
	a, dir := cleanupApp(t)
	press(t, a, "c", "enter")
	_, cmd := a.Update(keyPress("y")) // starts the mutation, not yet run
	if a.busy == "" {
		t.Fatal("the delete should be running")
	}
	press(t, a, "c")
	if !strings.Contains(a.err, "busy") {
		t.Errorf("a second operation must be refused: %q", a.err)
	}
	drain(t, a, cmd)
	if got := strings.Join(branchNames(t, dir), " "); got != "gonebr main wip" {
		t.Errorf("left %q", got)
	}
}

func TestCleanupKeepsBranchThatMovedAfterScan(t *testing.T) {
	a, dir := cleanupApp(t)
	press(t, a, "c")
	// feature gets new work while the checklist is open.
	gitIn(t, dir, "switch", "-q", "feature")
	commitFile(t, dir, "late.txt", "late\n", "late work")
	gitIn(t, dir, "switch", "-q", "wip")
	press(t, a, "enter", "y")
	if got := strings.Join(branchNames(t, dir), " "); got != "feature gonebr main wip" {
		t.Errorf("left %q", got)
	}
	if !strings.Contains(a.err, "feature kept") {
		t.Errorf("the error should name the kept branch: %q", a.err)
	}
}

func TestCleanupConfirmText(t *testing.T) {
	c := func(name string, r git.Reason) git.Candidate { return git.Candidate{Name: name, Reason: r} }
	tests := []struct {
		name   string
		picked []git.Candidate
		want   []string
		not    []string
	}{
		{"one", []git.Candidate{c("a", git.ReasonMerged)}, []string{"Delete 1 branch?", "  a"}, []string{"not merged", "more"}},
		{"gone is warned about", []git.Candidate{c("a", git.ReasonMerged), c("b", git.ReasonGone), c("d", git.ReasonGone)},
			[]string{"Delete 3 branches?", "2 of them are not merged"}, nil},
		{"control characters are neutralised", []git.Candidate{c("x\x1b[2Jy", git.ReasonMerged)}, []string{"x?[2Jy"}, []string{"\x1b"}},
	}
	for _, tt := range tests {
		got := ansi.Strip(cleanupConfirmText(tt.picked).render(80, 30))
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: missing %q in %q", tt.name, w, got)
			}
		}
		for _, w := range tt.not {
			if strings.Contains(got, w) {
				t.Errorf("%s: unexpected %q in %q", tt.name, w, got)
			}
		}
	}

	var many []git.Candidate
	for i := 0; i < 12; i++ {
		many = append(many, c(string(rune('a'+i)), git.ReasonMerged))
	}
	got := ansi.Strip(cleanupConfirmText(many).render(80, 10))
	if !strings.Contains(got, "Delete 12 branches?") || !strings.Contains(got, "… 5 more") || strings.Contains(got, "  h\n") {
		t.Errorf("a long list is cut to the height: %q", got)
	}
}

func TestChecklistItems(t *testing.T) {
	items := checklistItems([]git.Candidate{
		{Name: "m", Reason: git.ReasonMerged},
		{Name: "s", Reason: git.ReasonSquashed},
		{Name: "g\x07", Reason: git.ReasonGone},
		{Name: "e", Reason: git.ReasonEmpty},
	}, "origin/main")
	if items[3].Checked || items[3].Danger {
		t.Errorf("an empty branch is unticked but not risky: %+v", items[3])
	}
	if !items[0].Checked || !items[1].Checked || items[2].Checked {
		t.Errorf("merged and squashed are pre-ticked, gone is not: %+v", items)
	}
	if items[0].Danger || items[1].Danger || !items[2].Danger {
		t.Errorf("only gone is risky: %+v", items)
	}
	if strings.ContainsRune(items[2].Label, 7) {
		t.Errorf("labels are sanitized: %q", items[2].Label)
	}
}
