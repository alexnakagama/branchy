package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// statusFixture is one staged, one changed and one untracked file.
func statusFixture() (git.Status, git.LineCounts) {
	st := git.Status{Files: []git.FileChange{
		{Path: "a.go", X: 'M', Y: '.'},
		{Path: "b.go", X: '.', Y: 'M'},
		{Path: "c.txt", X: '?', Y: '?'},
	}}
	lc := git.LineCounts{
		Staged:   map[string]git.ChangedFile{"a.go": {Path: "a.go", Added: 3, Deleted: 1}},
		Unstaged: map[string]git.ChangedFile{"b.go": {Path: "b.go", Added: 5, Deleted: 2}},
	}
	return st, lc
}

func newStatusView() *statusView {
	var v statusView
	v.list.setHeight(20)
	st, lc := statusFixture()
	v.set(st, git.Unpushed{}, lc)
	return &v
}

func TestStatusHeadingsShowCounts(t *testing.T) {
	out := newStatusView().render(60)
	for _, want := range []string{"Staged · 1", "Changes · 1", "Untracked · 1"} {
		if !strings.Contains(ansi.Strip(out), want) {
			t.Errorf("render lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Conflicts") || strings.Contains(out, "Not pushed") {
		t.Errorf("empty sections got a heading:\n%s", out)
	}
}

func TestStatusCursorSkipsHeadings(t *testing.T) {
	v := newStatusView()
	if e, ok := v.selected(); !ok || e.name() != "a.go" {
		t.Fatalf("first selection = %+v, %v", e, ok)
	}
	v.list.cursor++ // onto the "Changes" heading
	v.list.settle(1)
	if e, ok := v.selected(); !ok || e.name() != "b.go" {
		t.Errorf("after the heading: %+v, %v", e, ok)
	}
}

func TestStatusFilterHidesHeadings(t *testing.T) {
	v := newStatusView()
	v.list.setFilter("b.go")
	out := ansi.Strip(v.render(60))
	if strings.Contains(out, "Staged") || strings.Contains(out, "Changes") || !strings.Contains(out, "b.go") {
		t.Errorf("filtered render:\n%s", out)
	}
}

func TestStatusCountsOnTrackedRowsOnly(t *testing.T) {
	lines := strings.Split(ansi.Strip(newStatusView().render(60)), "\n")
	find := func(name string) string {
		for _, l := range lines {
			if strings.Contains(l, name) {
				return l
			}
		}
		t.Fatalf("no row for %s in %v", name, lines)
		return ""
	}
	if l := find("a.go"); !strings.Contains(l, "+3") || !strings.Contains(l, "−1") {
		t.Errorf("staged row = %q", l)
	}
	if l := find("b.go"); !strings.Contains(l, "+5") || !strings.Contains(l, "−2") {
		t.Errorf("unstaged row = %q", l)
	}
	if l := find("c.txt"); strings.Contains(l, "+") || strings.Contains(l, "−") {
		t.Errorf("untracked row = %q", l)
	}
}

func TestStatusCardShowsStagedTotals(t *testing.T) {
	v := newStatusView()
	v.head = git.Status{Branch: "main", Upstream: "origin/main", UpstreamCounted: true, Ahead: 2}
	card := ansi.Strip(strings.Join(v.header(), "\n"))
	for _, want := range []string{"main", "origin/main", "ready to commit: 1 file +3 −1", "1 changed · 1 untracked"} {
		if !strings.Contains(card, want) {
			t.Errorf("card lacks %q:\n%s", want, card)
		}
	}
	if got := len(v.header()); got != 3 {
		t.Errorf("card has %d lines, want 3", got)
	}
	var empty statusView
	if empty.header() != nil {
		t.Error("an empty list has a card")
	}
}

func TestStatusClickSelectsRowBelowCard(t *testing.T) {
	a, dir := startApp(t)
	for _, f := range []string{"one.txt", "two.txt"} {
		if err := writeFile(dir, f, "x\n"); err != nil {
			t.Fatal(err)
		}
	}
	press(t, a, "r", "2")
	if len(a.st.header()) == 0 {
		t.Fatal("no card")
	}
	clickText(t, a, "two.txt")
	if e, ok := a.st.selected(); !ok || e.name() != "two.txt" {
		t.Errorf("selected %+v, %v", e, ok)
	}
}
