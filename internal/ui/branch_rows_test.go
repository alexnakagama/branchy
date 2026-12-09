package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

func sampleBranches() []git.Branch {
	now := time.Now()
	return []git.Branch{
		{Ref: "refs/remotes/origin/main", Name: "origin/main", Remote: "origin", Short: "main", Date: now, Subject: "remote tip"},
		{Ref: "refs/heads/main", Name: "main", Short: "main", Current: true, Ahead: 2, Behind: 1, Date: now, Subject: "local tip"},
		{Ref: "refs/heads/a-very-long-branch-name-that-will-not-fit", Name: "a-very-long-branch-name-that-will-not-fit",
			Gone: true, Date: now, Subject: "evil \x1b]0;pwn\x07 subject"},
	}
}

func sampleView(height int) *branchesView {
	v := &branchesView{}
	v.set(branchesMsg{branches: sampleBranches()})
	v.list.setHeight(height)
	return v
}

func TestBranchGroups(t *testing.T) {
	v := sampleView(20)
	got := ansi.Strip(v.render(80))
	order := []string{"Local", "main", "a-very-long", "Remote", "origin/main"}
	at := 0
	for _, want := range order {
		i := strings.Index(got[at:], want)
		if i < 0 {
			t.Fatalf("%q out of order or missing:\n%s", want, got)
		}
		at += i + len(want)
	}
	if v.list.count() != 3 {
		t.Errorf("count = %d", v.list.count())
	}
	seen := map[string]bool{}
	for _, key := range []string{"j", "j", "j", "j", "k", "k", "k", "k", "G", "g"} {
		v.list.handleKey(keyMsg(key))
		b, ok := v.selected()
		if !ok {
			t.Fatalf("%q landed on a heading", key)
		}
		seen[b.Name] = true
	}
	if len(seen) != 3 {
		t.Errorf("not every branch reachable: %v", seen)
	}
}

func TestBranchRowColumns(t *testing.T) {
	v := sampleView(20)
	for _, tc := range []struct {
		width     int
		want, not []string
	}{
		{100, []string{"↑2", "↓1", "just now", "local tip", "gone"}, nil},
		{26, []string{"gone", "…"}, []string{"↑2", "↓1", "just now", "local tip"}},
	} {
		out := v.render(tc.width)
		if strings.Contains(out, "\x1b]0") || strings.Contains(out, "\x07") {
			t.Errorf("width %d: unsanitized subject", tc.width)
		}
		got := ansi.Strip(out)
		for _, l := range strings.Split(got, "\n") {
			if ansi.StringWidth(l) > tc.width {
				t.Errorf("width %d: row too wide: %q", tc.width, l)
			}
		}
		for _, s := range tc.want {
			if !strings.Contains(got, s) {
				t.Errorf("width %d: missing %q:\n%s", tc.width, s, got)
			}
		}
		for _, s := range tc.not {
			if strings.Contains(got, s) {
				t.Errorf("width %d: unexpected %q:\n%s", tc.width, s, got)
			}
		}
	}
}

func TestBranchHeadingsInApp(t *testing.T) {
	a, _ := startApp(t)
	for _, k := range []string{"k", "k", "j", "j", "j", "g", "G"} {
		press(t, a, k)
		if _, ok := a.br.selected(); !ok {
			t.Fatalf("%q landed on a heading", k)
		}
	}
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	mustContain(t, a, "Local", "feature", "main")
}

func TestBranchHeadingsCountAndRule(t *testing.T) {
	rows := groupRows(sampleBranches())
	if rows[0].heading != "Local" || rows[0].count != 2 {
		t.Fatalf("local heading = %+v", rows[0])
	}
	got := ansi.Strip(sectionRule("Local", 3, 20))
	if got != "Local · 3 ──────────" || ansi.StringWidth(got) != 20 {
		t.Errorf("sectionRule = %q", got)
	}
	if w := ansi.StringWidth(sectionRule("Remote", 12, 5)); w > 5 {
		t.Errorf("narrow sectionRule width = %d", w)
	}
}

func TestAgeStyle(t *testing.T) {
	now := time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		at   time.Time
		want lipgloss.Style
	}{
		"hour":  {now.Add(-time.Hour), styleAgeNew},
		"week":  {now.Add(-7 * 24 * time.Hour), styleAgeMid},
		"month": {now.Add(-30 * 24 * time.Hour), styleAgeMid},
		"old":   {now.Add(-31 * 24 * time.Hour), styleAgeOld},
		"zero":  {time.Time{}, styleAgeMid},
	} {
		if got := ageStyle(tc.at, now).Render("x"); got != tc.want.Render("x") {
			t.Errorf("%s: %q, want %q", name, got, tc.want.Render("x"))
		}
	}
}

func TestBranchRowPillsMonochrome(t *testing.T) {
	restoreTheme(t)
	monochrome = true
	v := sampleView(20)
	got := ansi.Strip(v.render(100))
	for _, s := range []string{"[gone]", "[↑2]", "[↓1]"} {
		if !strings.Contains(got, s) {
			t.Errorf("missing %q:\n%s", s, got)
		}
	}
}
