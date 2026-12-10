package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// plainBody is the text of a dialog body with room for all of it.
func plainBody(b dialogBody) string { return ansi.Strip(b.render(200, 100)) }

func dialogCommits(n int) []git.Commit {
	cs := make([]git.Commit, n)
	for i := range cs {
		cs[i] = git.Commit{Short: fmt.Sprintf("abc%04d", i), Subject: fmt.Sprintf("subject %d", i)}
	}
	return cs
}

func TestDialogFrame(t *testing.T) {
	for _, k := range []components.Kind{components.KindNormal, components.KindWarn, components.KindDanger} {
		out := ansi.Strip(dialogFrame("Delete\x1b[2J branch", k, "body", "y confirm", 40))
		lines := strings.Split(out, "\n")
		if !strings.HasPrefix(lines[0], "╭─ Delete?[2J branch ─") {
			t.Errorf("kind %d: top = %q", k, lines[0])
		}
		for _, l := range lines {
			if displayWidth(l) != 46 {
				t.Errorf("kind %d: line is %d wide: %q", k, displayWidth(l), l)
			}
		}
		if !strings.Contains(out, "body") || !strings.Contains(out, "y confirm") {
			t.Errorf("kind %d:\n%s", k, out)
		}
	}
	if theme.Frame == nil {
		t.Error("theme has no Frame")
	}
}

func TestDialogBodyBlocks(t *testing.T) {
	body := dialogBody{
		dText("Delete the branch\x1b?"),
		dCard(kv("branch", "feat/x"), kv("remote", "origin")),
		dPills("fast-forward", "force push needed"),
		dCommits("Sends 1 commit:", dialogCommits(1)),
		dFiles("Files:", []dialogFile{{Path: "a/b.go", Add: 3, Del: 1}, {Path: "img.png", Binary: true}, {Path: "c.txt", Conflict: true}}),
	}
	out := ansi.Strip(body.render(60, 40))
	for _, want := range []string{
		"Delete the branch??", "branch  feat/x", "remote  origin", "fast-forward", "force push needed",
		"Sends 1 commit:", "● abc0000 subject 0", "a/b.go  +3 −1", "img.png  binary", "c.txt  conflicted",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(body.render(20, 40), "\n") {
		if displayWidth(l) > 20 {
			t.Errorf("line is %d wide: %q", displayWidth(l), ansi.Strip(l))
		}
	}
}

func TestDialogBodyCutsLists(t *testing.T) {
	body := dialogBody{
		dText("Force push main?"),
		dCommits("Overwrites:", dialogCommits(20)),
		dCommits("Sends:", dialogCommits(20)),
	}
	for h := 3; h < 50; h++ {
		out := ansi.Strip(body.render(60, h))
		if n := strings.Count(out, "\n") + 1; n > h {
			t.Fatalf("h=%d: %d rows:\n%s", h, n, out)
		}
		for _, want := range []string{"Force push main?", "Overwrites:", "Sends:"} {
			if !strings.Contains(out, want) {
				t.Fatalf("h=%d: missing %q:\n%s", h, want, out)
			}
		}
	}
	// 14 rows: the text, two blanks, two headings and 9 list rows, the odd one
	// going to the first list.
	out := ansi.Strip(body.render(60, 14))
	for _, want := range []string{"… 16 more", "… 17 more"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "… 16 more") > strings.Index(out, "… 17 more") {
		t.Errorf("first list should keep more rows:\n%s", out)
	}
	// Text is never cut.
	if out := ansi.Strip(dialogBody{dText("one\ntwo\nthree")}.render(60, 1)); out != "one\ntwo\nthree" {
		t.Errorf("text = %q", out)
	}
}

func TestDialogRows(t *testing.T) {
	c := git.Commit{Short: "abc1234", Subject: "a very long subject line\x07"}
	if got := ansi.Strip(commitLine(c, 80)); got != "● abc1234 a very long subject line?" {
		t.Errorf("commitLine = %q", got)
	}
	if got := commitLine(c, 12); displayWidth(got) > 12 {
		t.Errorf("commitLine is %d wide", displayWidth(got))
	}
	if got := ansi.Strip(numstat(3, 12)); got != "+3 −12" {
		t.Errorf("numstat = %q", got)
	}
}

func TestDialogConfirm(t *testing.T) {
	for _, tc := range []struct {
		name     string
		spec     confirmSpec
		accepted bool // by enter, which activates the focused button
	}{
		{"normal", confirmSpec{}, true},
		{"focus cancel", confirmSpec{focusCancel: true}, false},
		{"danger", confirmSpec{kind: components.KindDanger}, false},
	} {
		a := New(t.TempDir())
		a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		s := tc.spec
		s.title, s.yes = "Delete branch", "Delete feat/x"
		s.body = dialogBody{dText("Delete feat/x?"), dCommits("Lost:", dialogCommits(50))}
		accepted := false
		a.confirmDialog(s, func() tea.Cmd { accepted = true; return nil })
		mustContain(t, a, "Delete branch", "Delete feat/x?", "● abc0000 subject 0", "more", "Delete feat/x  y", "Cancel  n", "y confirm")
		press(t, a, "enter")
		if accepted != tc.accepted || a.modal != nil {
			t.Errorf("%s: accepted = %v, modal open = %v", tc.name, accepted, a.modal != nil)
		}
	}
}

// A confirm on the smallest terminal keeps its buttons: cards give way.
func TestDialogSmallScreen(t *testing.T) {
	a := New(t.TempDir())
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	label := "abc1234 " + strings.Repeat("subject ", 7)
	a.confirmDialog(confirmSpec{title: "Reset branch", yes: "Reset", kind: components.KindDanger,
		body: resetText(git.ResetHard, "feature/JIRA-1234-login", label, true)}, func() tea.Cmd { return nil })
	mustContain(t, a, "DISCARDS", "Cancel  n")
}

func TestDialogLongPromptTitle(t *testing.T) {
	a := New(t.TempDir())
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	a.openPrompt("Push feature/JIRA-1234-add-login-flow to which remote? (origin, upstream, fork)", "",
		func(string) error { return nil }, func(string) tea.Cmd { return nil })
	mustContain(t, a, "upstream, fork)")
}

func TestDialogListKeepsBothEnds(t *testing.T) {
	out := ansi.Strip(dialogBody{dList("", []string{"users/someone/feature/payment-retry-logic-v1"})}.render(30, 5))
	if !strings.Contains(out, "users/") || !strings.HasSuffix(out, "logic-v1") || displayWidth(out) > 30 {
		t.Errorf("name = %q", out)
	}
}

func TestDialogBodyLaterList(t *testing.T) {
	sent := dCommits("Sends:", dialogCommits(6))
	sent.later = true
	// The text, two blanks, two headings and 8 list rows: all 6 of the first
	// list, 2 of the later one.
	out := ansi.Strip(dialogBody{dText("Force push?"), dCommits("Overwrites:", dialogCommits(6)), sent}.render(60, 13))
	if !strings.Contains(out, "subject 5") || !strings.Contains(out, "… 5 more") {
		t.Errorf("the first list should be whole:\n%s", out)
	}
}
