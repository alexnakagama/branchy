package ui

import (
	"strings"
	"testing"

	"github.com/alexnakagama/branchy/internal/git"
)

// committedApp is tracked with one unpushed commit, on the Status view.
func committedApp(t *testing.T) (a *App, dir string) {
	t.Helper()
	a, dir, _ = tracked(t)
	commitIn(t, dir, "new.txt", "one\ntwo\n", "second")
	press(t, a, "2", "r")
	return a, dir
}

func TestUnpushedSectionListsAndShowsDiff(t *testing.T) {
	a, _ := committedApp(t)
	if e, ok := a.st.selected(); !ok || e.sec != secCommitted || e.change.Path != "new.txt" {
		t.Fatalf("selected %+v", e)
	}
	mustContain(t, a, "Not pushed · 1", "new.txt", "+2 −0", "not pushed · origin/main..HEAD", "+two", "P push")
	if s := screen(a); strings.Contains(s, "Working tree clean") || strings.Count(s, "P push") != 1 {
		t.Errorf("unexpected screen:\n%s", s)
	}
}

func TestUnpushedRowsAreReadOnly(t *testing.T) {
	a, dir := committedApp(t)
	state := func() string {
		return gitIn(t, dir, "rev-parse", "HEAD") + gitIn(t, dir, "status", "--porcelain") + readFile(t, dir, "new.txt")
	}
	before := state()
	for _, k := range []string{"space", "x", "O", "T", "e"} {
		a.err = ""
		press(t, a, k)
		if a.err != committedRefusal(a.repo) || a.modal != nil || a.busy != "" {
			t.Errorf("%s: err=%q modal=%v busy=%q", k, a.err, a.modal, a.busy)
		}
	}
	// The diff pane has no hunk actions either.
	press(t, a, "tab")
	for _, k := range []string{"space", "x", "n"} {
		a.err = ""
		press(t, a, k)
		if a.err != committedRefusal(a.repo) || a.modal != nil || a.hunkMode() {
			t.Errorf("pane %s: err=%q modal=%v", k, a.err, a.modal)
		}
	}
	if got := state(); got != before {
		t.Errorf("repository changed:\n%s\nwant:\n%s", got, before)
	}
}

func TestUnpushedSectionGoesAfterPush(t *testing.T) {
	a, _ := committedApp(t)
	press(t, a, "P")
	if len(a.st.entries) != 0 || a.err != "" {
		t.Fatalf("entries=%+v err=%q", a.st.entries, a.err)
	}
	mustContain(t, a, "Working tree clean")
}

func TestUnpushedSitsBelowWorkTreeSections(t *testing.T) {
	a, dir := committedApp(t)
	// The same path is both committed and modified: two rows, two diffs.
	if err := writeFile(dir, "new.txt", "one\ntwo\nthree\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r")
	// Two headings and two rows.
	if n := len(a.st.entries); n != 4 || a.st.entries[1].sec != secUnstaged || a.st.entries[3].sec != secCommitted {
		t.Fatalf("entries %+v", a.st.entries)
	}
	// The cursor stays on the committed row, whose diff is not the work tree's.
	if e, _ := a.st.selected(); e.sec != secCommitted || strings.Contains(screen(a), "+three") {
		t.Errorf("selected %+v:\n%s", e, screen(a))
	}
	press(t, a, "k")
	mustContain(t, a, "+three")
}

func TestUnpushedWithoutUpstreamComparesWithBase(t *testing.T) {
	a, dir := startApp(t)
	gitIn(t, dir, "switch", "-q", "feature")
	commitIn(t, dir, "f.txt", "feat\n", "on feature")
	press(t, a, "2", "r")
	mustContain(t, a, "Not pushed · 1", "f.txt", "not pushed · (no upstream) vs main", "+feat")
}

func TestUnpushedHostilePathIsSanitized(t *testing.T) {
	var v statusView
	v.list.setHeight(5)
	v.set(git.Status{}, git.Unpushed{Comparison: git.Comparison{
		Files: []git.ChangedFile{{Status: "R", OldPath: "a\x1b[2J", Path: "b\u202e\n", Binary: true}},
	}}, git.LineCounts{})
	out := v.render(60)
	// A heading and the row: no newline may come from the path.
	if strings.Contains(out, "\x1b[2J") || strings.ContainsAny(out, "\u202e") || strings.Count(out, "\n") != 1 || !strings.Contains(out, "bin") {
		t.Errorf("row = %q", out)
	}
}

func TestUnpushedStagingLastHunkStaysInWorkTree(t *testing.T) {
	a, dir := committedApp(t)
	commitIn(t, dir, "f.txt", "one\n", "third")
	if err := writeFile(dir, "f.txt", "one\nstaged\n"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "add", "--", "f.txt")
	if err := writeFile(dir, "f.txt", "one\nstaged\nmore\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r")
	// Rows: staged, changed, then the committed ones. Take the changed one.
	press(t, a, "g", "j", "tab")
	if e, _ := a.st.selected(); e.sec != secUnstaged || !a.hunkMode() {
		t.Fatalf("selected %+v, hunk mode %v", e, a.hunkMode())
	}
	press(t, a, "space")
	if e, _ := a.st.selected(); e.sec != secStaged || a.detailFocus {
		t.Errorf("selected %+v, focus %v, err %q", e, a.detailFocus, a.err)
	}
}

func TestUnpushedFocusDropsWhenOnlyCommittedRowsRemain(t *testing.T) {
	a, dir := committedApp(t)
	if err := writeFile(dir, "a.txt", "a\nb\n"); err != nil {
		t.Fatal(err)
	}
	press(t, a, "r", "g", "tab", "space")
	gitIn(t, dir, "commit", "-q", "-m", "third")
	press(t, a, "r")
	if e, _ := a.st.selected(); e.sec != secCommitted || a.detailFocus {
		t.Errorf("selected %+v, focus %v", e, a.detailFocus)
	}
}

func TestUnpushedGoneUpstreamDoesNotOfferPush(t *testing.T) {
	a, dir := committedApp(t)
	// Off main, so the fallback base still leaves commits to list.
	gitIn(t, dir, "switch", "-q", "-c", "topic")
	commitIn(t, dir, "t.txt", "t\n", "on topic")
	gitIn(t, dir, "config", "branch.topic.remote", "origin")
	gitIn(t, dir, "config", "branch.topic.merge", "refs/heads/deleted")
	press(t, a, "r", "space")
	if want := "already committed; this section is read-only"; a.err != want {
		t.Errorf("err = %q, want %q", a.err, want)
	}
	for _, h := range a.statusHints() {
		if h.key == "P" {
			t.Error("P is offered for a gone upstream")
		}
	}
}

func TestUnpushedFilterFindsOldName(t *testing.T) {
	var v statusView
	v.list.setHeight(5)
	v.set(git.Status{}, git.Unpushed{Comparison: git.Comparison{
		Files: []git.ChangedFile{{Status: "R", OldPath: "before.go", Path: "after.go"}},
	}}, git.LineCounts{})
	v.list.setFilter("before")
	if _, ok := v.selected(); !ok {
		t.Error("the old name does not match")
	}
}
