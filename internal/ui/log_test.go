package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// logApp starts on the Log view of a repo with a merge on main, a tag, and a
// commit that only the branch "elsewhere" has.
func logApp(t *testing.T) (*App, string) {
	t.Helper()
	a, dir := startApp(t)
	commit := func(name, msg string) {
		t.Helper()
		if err := writeFile(dir, name, msg); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "add", name)
		gitIn(t, dir, "commit", "-q", "-m", msg)
	}
	gitIn(t, dir, "switch", "-q", "feature")
	commit("b.txt", "on feature")
	gitIn(t, dir, "switch", "-q", "main")
	commit("c.txt", "on main")
	gitIn(t, dir, "merge", "-q", "--no-ff", "-m", "merged", "feature")
	gitIn(t, dir, "tag", "v1")
	gitIn(t, dir, "switch", "-q", "-c", "elsewhere")
	commit("d.txt", "only elsewhere")
	gitIn(t, dir, "switch", "-q", "main")
	press(t, a, "r", "3", "g") // g: the selection stayed on the old tip
	return a, dir
}

func selectedSubject(t *testing.T, a *App) string {
	t.Helper()
	c, ok := a.lg.selected()
	if !ok {
		t.Fatalf("no commit selected:\n%s", screen(a))
	}
	return c.Subject
}

func TestLogGraphRows(t *testing.T) {
	a, _ := logApp(t)
	a.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	mustContain(t, a, "├─╮", "├─╯", "◉", icons.current+" main", icons.tag+" v1", icons.branch+" feature", "Today", "Log · HEAD (4)")

	// j and k go from commit to commit, over the rows that only join them.
	seen := []string{selectedSubject(t, a)}
	for range 3 {
		press(t, a, "j")
		seen = append(seen, selectedSubject(t, a))
	}
	if seen[0] != "merged" || seen[3] != "first" {
		t.Errorf("j visited %q", seen)
	}
	for i := 2; i >= 0; i-- {
		press(t, a, "k")
		if got := selectedSubject(t, a); got != seen[i] {
			t.Errorf("k: on %q, want %q", got, seen[i])
		}
	}
	press(t, a, "G")
	if got := selectedSubject(t, a); got != "first" {
		t.Errorf("G: on %q", got)
	}

	// A filter hides the joining rows and the day separators.
	press(t, a, "/", "o", "n", "enter")
	if s := screen(a); strings.Contains(s, "├─") || strings.Contains(s, "Today") {
		t.Errorf("filtered log still has joining rows or separators:\n%s", s)
	}
}

func TestLogAllToggle(t *testing.T) {
	a, _ := logApp(t)
	has := func() bool { return strings.Contains(screen(a), "only el") }
	press(t, a, "j")
	before := selectedSubject(t, a)
	if has() {
		t.Fatalf("HEAD scope shows another branch:\n%s", screen(a))
	}
	press(t, a, "a")
	mustContain(t, a, "Log · all (5)")
	if !has() || selectedSubject(t, a) != before {
		t.Errorf("all scope: selected %q, want %q:\n%s", selectedSubject(t, a), before, screen(a))
	}
	press(t, a, "r")
	if !has() {
		t.Error("a refresh must keep the scope")
	}
	press(t, a, "a")
	mustContain(t, a, "Log · HEAD (4)")
	if has() {
		t.Errorf("back to HEAD:\n%s", screen(a))
	}
}

func TestLogStaleLoadDropped(t *testing.T) {
	a, _ := logApp(t)
	slow := a.loadLog()().(logMsg) // answered, but delivered after `a`
	press(t, a, "a")
	a.Update(slow)
	mustContain(t, a, "Log · all (5)")
}

func TestLogFilterMatchesRefs(t *testing.T) {
	a, _ := logApp(t)
	press(t, a, "/", "v", "1", "enter")
	if got := selectedSubject(t, a); got != "merged" || a.lg.list.count() == 0 || len(a.lg.list.idx) != 1 {
		t.Errorf("filter by tag: on %q, %d rows", got, len(a.lg.list.idx))
	}
}

func TestLogFailedLoadKeepsScope(t *testing.T) {
	a, _ := logApp(t)
	a.lg.all = true
	a.loadLog()
	a.Update(logMsg{seq: a.lg.seq, all: true, err: context.DeadlineExceeded})
	if a.lg.all || a.err == "" {
		t.Errorf("all = %v, err = %q", a.lg.all, a.err)
	}
	mustContain(t, a, "Log · HEAD (4)")
}

func TestLogSupersededLoadIsStopped(t *testing.T) {
	a, _ := logApp(t)
	old := a.loadLog()
	a.loadLog()
	m, ok := old().(logMsg)
	if !ok || !errors.Is(m.err, context.Canceled) {
		t.Errorf("superseded load: %+v", m)
	}
}

func TestLogNarrowPaneShowsSubject(t *testing.T) {
	a := New(t.TempDir())
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: 30})
	a.view = viewLog
	a.lg.set([]git.GraphRow{{
		Graph: strings.Repeat("| ", 20) + "*", IsCommit: true, Refs: []git.Ref{{Name: "a-long-branch-name", Kind: git.RefLocal}},
		Commit: git.Commit{Hash: strings.Repeat("a", 40), Short: "aaaaaaa", Subject: "subject"},
	}})
	// The padded pane leaves 24 cells: the subject is cut to "su…" but shows.
	mustContain(t, a, "aaaaaaa", "su")
}

func TestLogCopyHash(t *testing.T) {
	a, dir := logApp(t)
	_, cmd := a.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil {
		t.Fatal("y must set the clipboard")
	}
	if got, want := fmt.Sprint(cmd()), revOf(t, dir, "HEAD"); got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
	if !strings.HasPrefix(a.info, "copied ") {
		t.Errorf("info = %q", a.info)
	}
	mustContain(t, a, "copied ")
}

func TestLogNewBranchAtCommit(t *testing.T) {
	a, dir := logApp(t)
	press(t, a, "G", "n")
	if a.modal == nil || a.modal.prompt == nil {
		t.Fatal("n must open the name prompt")
	}
	typeText(t, a, "rescue")
	press(t, a, "enter")
	if got, want := revOf(t, dir, "refs/heads/rescue"), revOf(t, dir, "HEAD~2"); got != want {
		t.Errorf("rescue at %s, want %s", got, want)
	}
	if cur := strings.TrimSpace(gitIn(t, dir, "branch", "--show-current")); cur != "main" {
		t.Errorf("n must not switch branches, on %q", cur)
	}
}

func TestLogRowsAreSafeAndBounded(t *testing.T) {
	a := New(t.TempDir())
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	refs := make([]git.Ref, 20)
	for i := range refs {
		refs[i] = git.Ref{Name: fmt.Sprintf("t%d\u202e", i), Kind: git.RefTag}
	}
	a.view = viewLog
	a.lg.set([]git.GraphRow{{
		Graph: strings.Repeat("| ", 100) + "*", IsCommit: true, Refs: refs,
		Commit: git.Commit{Hash: strings.Repeat("a", 40), Short: "aaaaaaa", Subject: "evil\x1b]52;c;eA==\x07subject", Author: "A"},
	}})
	out := a.lg.render(60)
	for _, bad := range []string{"\x1b]", "\x07", "\u202e"} {
		if strings.Contains(out, bad) {
			t.Errorf("row carries %q: %q", bad, out)
		}
	}
	if w := displayWidth(out); w > 60 {
		t.Errorf("row is %d cells wide, want at most 60", w)
	}
	mustContain(t, a, "…", "aaaaaaa", "evil")
	if n := strings.Count(refChips(refs), icons.pillLeft); n != maxChips {
		t.Errorf("%d chips, want %d", n, maxChips)
	}
}

func TestLogSeparators(t *testing.T) {
	a := New(t.TempDir())
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	a.view = viewLog
	now := time.Now()
	commit := func(h string, ago time.Duration, parents int) git.GraphRow {
		return git.GraphRow{Graph: "*", IsCommit: true, Parents: parents,
			Commit: git.Commit{Hash: h, Short: h[:1], Subject: "s " + h, Author: "Ada Lovelace", Date: now.Add(-ago)}}
	}
	a.lg.set([]git.GraphRow{
		commit("a", 0, 2),
		commit("b", time.Minute, 1),
		commit("c", 72*time.Hour, 1),
		commit("d", 71*time.Hour, 1), // out of order: no second separator
	})
	var days []string
	for _, r := range a.lg.rows {
		if r.day != "" {
			days = append(days, r.day)
		}
	}
	if len(days) < 1 || len(days) > 2 || days[0] != "Today" {
		t.Fatalf("separators = %q", days)
	}
	if got := a.lg.rows[1].glyphs; got != "○" {
		t.Errorf("merge dot = %q", got)
	}
	// The cursor never lands on a separator, however it moves.
	for _, k := range []string{"g", "j", "j", "j", "k", "k", "G", "k"} {
		press(t, a, k)
		if _, ok := a.lg.selected(); !ok {
			t.Fatalf("no commit selected after %q", k)
		}
	}
	for _, line := range strings.Split(a.lg.render(60), "\n") {
		if w := displayWidth(line); w > 60 {
			t.Errorf("row is %d cells wide: %q", w, line)
		}
	}
	// A filter hides them.
	a.lg.list.setFilter("s a")
	if out := a.lg.render(60); strings.Contains(out, "Today") {
		t.Errorf("filtered log has a separator:\n%s", out)
	}
}

func TestLogMonochromeKeepsBrackets(t *testing.T) {
	was := monochrome
	monochrome = true
	applyPalette(darkPalette)
	defer func() { monochrome = was; applyPalette(darkPalette) }()
	got := ansi.Strip(refChips([]git.Ref{{Name: "main", Kind: git.RefHead}}))
	if got != "["+icons.current+" main]" {
		t.Errorf("chip = %q", got)
	}
	if g := graphCell("├─╮", 3); g != "├─╮" {
		t.Errorf("graph = %q", g)
	}
}

func TestRefChipsFitClosesPill(t *testing.T) {
	refs := []git.Ref{{Name: "main", Kind: git.RefHead}, {Name: "origin/a-very-long-branch-name", Kind: git.RefRemote}}
	for w := 0; w < 60; w++ {
		got := refChipsFit(refs, w)
		if displayWidth(got) > w {
			t.Fatalf("w=%d: chips are %d wide: %q", w, displayWidth(got), ansi.Strip(got))
		}
		if p := ansi.Strip(got); strings.Count(p, icons.pillLeft) != strings.Count(p, icons.pillRight) {
			t.Errorf("w=%d: unbalanced pill in %q", w, p)
		}
	}
	if got := ansi.Strip(refChipsFit(refs, 30)); !strings.Contains(got, "…"+icons.pillRight) {
		t.Errorf("cut chip = %q", got)
	}
}

func TestLogSelectedRowKeepsColors(t *testing.T) {
	a := New(t.TempDir())
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	a.view = viewLog
	a.lg.set([]git.GraphRow{{Graph: "*", IsCommit: true, Refs: []git.Ref{{Name: "main", Kind: git.RefHead}},
		Commit: git.Commit{Hash: strings.Repeat("a", 40), Short: "aaaaaaa", Subject: "s", Author: "A", Date: time.Now()}}})
	a.lg.list.height = 5
	line := strings.Split(a.lg.render(60), "\n")[1] // row 0 is the separator
	if !strings.Contains(line, "\x1b[") || line == lipgloss.NewStyle().Render(ansi.Strip(line)) {
		t.Fatalf("no colors on the selected row: %q", line)
	}
	if ansi.Strip(line) == "" || displayWidth(line) != 60 {
		t.Errorf("selected row is %d cells: %q", displayWidth(line), ansi.Strip(line))
	}
}
