package ui

import (
	"bytes"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestIconSetsAreComplete(t *testing.T) {
	for name, set := range map[string]iconSet{"nerd": nerdIcons, "unicode": unicodeIcons} {
		v := reflect.ValueOf(set)
		for i := range v.NumField() {
			if v.Field(i).Kind() != reflect.String {
				continue
			}
			glyph := v.Field(i).String()
			if ansi.StringWidth(glyph) != 1 {
				t.Errorf("%s.%s = %q: want a glyph one cell wide", name, v.Type().Field(i).Name, glyph)
			}
		}
	}
}

func TestFileIcon(t *testing.T) {
	prev := icons
	t.Cleanup(func() { icons = prev })
	icons = nerdIcons
	for path, want := range map[string]string{
		"a/b/main.go": fileGlyphs[".go"], "README.MD": fileGlyphs[".md"],
		"sub/Makefile": fileGlyphs["makefile"], "Dockerfile": fileGlyphs["dockerfile"],
		"x.unknown": genericFileGlyph, "noext": genericFileGlyph,
	} {
		if got := fileIcon(path); got != want {
			t.Errorf("fileIcon(%q) = %q, want %q", path, got, want)
		}
	}
	for g := range fileGlyphs {
		if w := ansi.StringWidth(fileGlyphs[g]); w != 1 {
			t.Errorf("glyph for %q is %d cells wide", g, w)
		}
	}
	icons = unicodeIcons
	if got := fileIcon("main.go"); got != "" {
		t.Errorf("unicode set: fileIcon = %q, want empty", got)
	}
}

func TestStyledFileIcon(t *testing.T) {
	prev := icons
	t.Cleanup(func() { icons = prev })
	icons = nerdIcons
	for _, path := range []string{"main.go", "app.js", "x.unknown"} {
		got := styledFileIcon(path)
		if ansi.Strip(got) != fileIcon(path) || got == fileIcon(path) {
			t.Errorf("styledFileIcon(%q) = %q, want the colored glyph", path, got)
		}
	}
	icons = unicodeIcons
	if got := styledFileIcon("main.go"); got != "" {
		t.Errorf("unicode set: styledFileIcon = %q, want empty", got)
	}
}

func TestSetIcons(t *testing.T) {
	prev := icons
	t.Cleanup(func() { icons = prev })
	for name, want := range map[string]iconSet{
		"": nerdIcons, "nerd": nerdIcons, "bogus": nerdIcons,
		"unicode": unicodeIcons, " Unicode ": unicodeIcons,
	} {
		SetIcons(name)
		if icons != want {
			t.Errorf("SetIcons(%q) picked the wrong set", name)
		}
	}
}

func TestSetSyntax(t *testing.T) {
	prev := syntaxOn
	t.Cleanup(func() { syntaxOn = prev })
	for name, want := range map[string]bool{
		"": true, "on": true, "1": true, "bogus": true,
		"off": false, "0": false, "false": false, "no": false, " OFF ": false,
	} {
		SetSyntax(name)
		if syntaxOn != want {
			t.Errorf("SetSyntax(%q): on = %v, want %v", name, syntaxOn, want)
		}
	}
}

func TestSyntaxPaletteIsComplete(t *testing.T) {
	for c := tokNone + 1; c < tokCount; c++ {
		if syntaxFg[c] == nil {
			t.Errorf("token class %d has no color", c)
		}
	}
}

func TestPaneHasTitleOnBorderAndExactSize(t *testing.T) {
	for _, title := range []string{"", "Branches (2)", strings.Repeat("long title ", 9), "分支分支分支分支分支分支"} {
		lines := strings.Split(ansi.Strip(pane(title, "row", 30, 6, true)), "\n")
		if len(lines) != 6 {
			t.Fatalf("%q: %d lines", title, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w != 30 {
				t.Errorf("%q: width %d: %q", title, w, l)
			}
		}
		// One cell of padding between the border and the content.
		if !strings.HasPrefix(lines[1], "│ row") || !strings.HasSuffix(lines[1], " │") {
			t.Errorf("%q: content must be padded inside the border: %q", title, lines[1])
		}
	}
	if got := paneInner(30); got != 26 {
		t.Errorf("paneInner(30) = %d, want 26", got)
	}
	if got := paneInner(2); got != 1 {
		t.Errorf("paneInner(2) = %d, want 1", got)
	}
	if got := ansi.Strip(paneTop("Branches (2)", 24, styleEdge, false)); got != "╭─ Branches (2) ───────╮" {
		t.Errorf("top = %q", got)
	}
}

func TestFooter(t *testing.T) {
	a := New(t.TempDir())
	a.width, a.height = 100, 30
	line := func() string { return ansi.Strip(a.footer()) }
	check := func(want, not []string) {
		t.Helper()
		got := line()
		if ansi.StringWidth(got) > a.width {
			t.Errorf("wider than %d: %q", a.width, got)
		}
		for _, s := range want {
			if !strings.Contains(got, s) {
				t.Errorf("missing %q: %q", s, got)
			}
		}
		for _, s := range not {
			if strings.Contains(got, s) {
				t.Errorf("unexpected %q: %q", s, got)
			}
		}
	}
	a.err = "push failed: no upstream"
	check([]string{"push failed: no upstream", "enter switch", "? help  q quit"}, nil)
	if !strings.HasSuffix(line(), "q quit") || ansi.StringWidth(line()) != a.width {
		t.Errorf("hints must be right-aligned: %q", line())
	}
	a.err = strings.Repeat("long error ", 6)
	check([]string{"long error"}, []string{"enter switch", "q quit"})

	a.err, a.width = "", 60
	check([]string{"enter switch", "? help  q quit"}, []string{"…"})
	a.view = viewRebase
	check([]string{"p pick", "enter run  esc back  ? help"}, []string{"…"})
	a.rb.fixup = true
	check([]string{"enter fold into it  esc back"}, nil)

	a.view, a.err = viewStatus, "bad\x1b]0;title\x07"
	if got := a.footer(); strings.Contains(got, "\x1b]0") || strings.Contains(got, "\x07") {
		t.Errorf("unsanitized: %q", got)
	}
}

func TestComparisonAndRebaseFitSmallestTerminal(t *testing.T) {
	a, _ := startApp(t)
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	// Every header line the comparison can have.
	a.cv.begin("refs/heads/feature", "")
	a.cv.set(git.Comparison{Base: "HEAD", Target: "refs/heads/feature", MergeBase: strings.Repeat("a", 40),
		Behind: 3, TotalFiles: 9, Files: []git.ChangedFile{{Status: "M", Path: "some/long/directory/name/file.go"}}})
	for _, view := range []viewID{viewCompare, viewRebase} {
		a.view = view
		a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
		lines := strings.Split(screen(a), "\n")
		if len(lines) != minHeight {
			t.Errorf("view %d: %d lines, want %d:\n%s", view, len(lines), minHeight, screen(a))
		}
		if view == viewCompare {
			mustContain(t, a, "showing the first 1", "behind HEAD", "no default base", "file.go")
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > minWidth {
				t.Errorf("view %d: too wide: %q", view, l)
			}
		}
	}
}

func TestHelpScrolls(t *testing.T) {
	a, _ := startApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	const last = "prune entries whose directory is gone"
	press(t, a, "?")
	if strings.Contains(screen(a), last) {
		t.Fatal("the help should not fit in 20 rows")
	}
	press(t, a, "G")
	mustContain(t, a, last, "press any key")
	if n := len(strings.Split(screen(a), "\n")); n != 20 {
		t.Errorf("%d lines, want 20", n)
	}
	press(t, a, "g")
	mustContain(t, a, "Global")
	press(t, a, "j", "k")
	if !a.help {
		t.Fatal("scroll keys must not close the help")
	}
	press(t, a, "q")
	if a.help {
		t.Fatal("any other key closes the help")
	}
	press(t, a, "?") // reopens at the top
	mustContain(t, a, "Global")
}

func TestHelpColumns(t *testing.T) {
	if got := helpColumns(helpText, 80); got != helpText {
		t.Error("narrow: one column")
	}
	got := helpColumns(helpText, 400)
	if strings.Count(got, "\n") >= strings.Count(helpText, "\n")*3/4 {
		t.Errorf("wide: want two columns, got %d lines", strings.Count(got, "\n"))
	}
	for _, s := range helpSections(helpText) {
		heading, _, _ := strings.Cut(s, "\n")
		if strings.HasPrefix(heading, " ") || !strings.Contains(got, heading) {
			t.Errorf("section lost or split mid-way: %q", heading)
		}
	}
}

func TestEmptyState(t *testing.T) {
	for _, h := range []int{0, 1, 2, 10} {
		got := ansi.Strip(emptyState(icons.stash, "No stashes.", "s stashes your changes", 26, h))
		lines := strings.Split(got, "\n")
		if !strings.Contains(got, "No stashes.") || (h > 0 && len(lines) > h) {
			t.Errorf("h=%d: %q", h, got)
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > 26 {
				t.Errorf("h=%d: too wide: %q", h, l)
			}
		}
	}
}

func TestHeaderFitsSmallestTerminal(t *testing.T) {
	a, _ := startApp(t)
	a.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})
	got := ansi.Strip(a.header())
	if ansi.StringWidth(got) > minWidth || strings.Contains(got, "…") {
		t.Errorf("header = %q", got)
	}
	for _, want := range []string{"Branches", " 6 ", "main"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q: %q", want, got)
		}
	}
}

func TestHelpFitsAnyWidth(t *testing.T) {
	for _, size := range [][2]int{{minWidth, minHeight}, {100, 20}, {200, 60}} {
		a := New(t.TempDir())
		a.width, a.height = size[0], size[1]
		a.openHelp()
		_, _, bodyH := a.geometry()
		out := ansi.Strip(a.helpView())
		if w, h := lipgloss.Width(out), lipgloss.Height(out); w > size[0] || h > bodyH {
			t.Errorf("%v: overlay is %dx%d, body %d rows:\n%s", size, w, h, bodyH, out)
		}
	}
}

func TestWrapHelp(t *testing.T) {
	got := wrapHelp("  x          one two three four five", 30)
	if want := "  x          one two three\n             four five"; got != want {
		t.Errorf("got %q", got)
	}
	// Nothing is lost at the narrowest overlay, and no word is cut.
	words := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	if words(wrapHelp(helpText, minWidth-6)) != words(helpText) {
		t.Error("wrapping changed the words")
	}
}

func TestPaneFocusCueWithoutColor(t *testing.T) {
	restoreTheme(t)
	top := func(title string, w int, focused bool) string {
		line, _, _ := strings.Cut(ansi.Strip(pane(title, "row", w, 4, focused)), "\n")
		if got := ansi.StringWidth(line); got != w {
			t.Errorf("%q: width %d, want %d: %q", title, got, w, line)
		}
		return line
	}
	SetTheme("dark", true, false, false)
	if got := top("Branches", 24, true); strings.Contains(got, icons.focus) {
		t.Errorf("a colored pane needs no mark: %q", got)
	}
	SetTheme("dark", true, true, false)
	if got := top("Branches", 24, true); !strings.Contains(got, "─ "+icons.focus+" Branches ─") {
		t.Errorf("focused = %q", got)
	}
	if got := top("Branches", 24, false); strings.Contains(got, icons.focus) {
		t.Errorf("unfocused = %q", got)
	}
	if got := top("", 24, true); !strings.Contains(got, "─ "+icons.focus+" ─") {
		t.Errorf("untitled = %q", got)
	}
	top(strings.Repeat("分支", 20), 20, true)
}

func TestFooterNamesErrorsWithoutColor(t *testing.T) {
	restoreTheme(t)
	a := New(t.TempDir())
	a.width, a.height = 100, 30
	a.err = "push failed"
	for mono, want := range map[bool]bool{false: false, true: true} {
		SetTheme("dark", true, mono, false)
		if got := ansi.Strip(a.footer()); strings.HasPrefix(got, "error: ") != want {
			t.Errorf("monochrome %v: %q", mono, got)
		}
	}
}

// A focused pane's title is plain bold text, never a pill, in exactly the
// width of the edge; without colors the title keeps its ▸ mark instead.
func TestPaneTitleNoPill(t *testing.T) {
	restoreTheme(t)
	for _, title := range []string{"Branches", styleBorderTitle.Render("Branches") + styleDim.Render(" (2)"), strings.Repeat("long ", 20), "分支分支分支"} {
		for _, w := range []int{12, 24, 40} {
			top := paneTop(title, w, styleEdgeOn, true)
			if got := ansi.StringWidth(top); got != w {
				t.Errorf("%q w=%d: top is %d wide: %q", title, w, got, ansi.Strip(top))
			}
			if plain := ansi.Strip(top); strings.Contains(plain, icons.pillLeft) || strings.Contains(plain, icons.pillRight) {
				t.Errorf("%q w=%d: pill caps: %q", title, w, plain)
			}
		}
	}
	if got := ansi.Strip(paneTop("Branches (2)", 24, styleEdge, false)); strings.Contains(got, icons.pillLeft) {
		t.Errorf("unfocused title is a pill: %q", got)
	}
	if got := ansi.Strip(paneTop("", 24, styleEdgeOn, true)); got != "╭──────────────────────╮" {
		t.Errorf("empty title: %q", got)
	}
	SetTheme("dark", true, true, false)
	if got := ansi.Strip(pane("Branches", "x", 24, 4, true)); strings.Contains(got, icons.pillLeft) || !strings.Contains(got, icons.focus) {
		t.Errorf("monochrome pane: %q", got)
	}
}

func TestFooterGroupsAndDropOrder(t *testing.T) {
	view := []hint{{"enter", "switch"}, {"n", "new"}}
	shared := []hint{{"/", "filter"}, {"f", "fetch"}}
	pinned := []hint{{"q", "quit"}}
	full := ansi.Strip(fitHints(view, shared, pinned, 100))
	if full != "enter switch  n new │ / filter  f fetch │ q quit" {
		t.Errorf("full = %q", full)
	}
	// Shared hints go first, one by one, from the end.
	if got := ansi.Strip(fitHints(view, shared, pinned, 40)); got != "enter switch  n new │ / filter │ q quit" {
		t.Errorf("one shared dropped = %q", got)
	}
	if got := ansi.Strip(fitHints(view, shared, pinned, 31)); got != "enter switch  n new │ q quit" {
		t.Errorf("shared dropped = %q", got)
	}
	if got := ansi.Strip(fitHints(view, nil, pinned, 100)); got != "enter switch  n new │ q quit" {
		t.Errorf("empty group leaves a rule: %q", got)
	}
	if got := ansi.Strip(fitHints(view, shared, pinned, 21)); got != "enter switch │ q quit" {
		t.Errorf("view dropped = %q", got)
	}
}

func TestEmptyListTakesWholeWidth(t *testing.T) {
	a, _ := startApp(t)
	press(t, a, "4") // no stashes in the test repo
	if n := len(a.list().idx); n != 0 {
		t.Skipf("stash list is not empty (%d)", n)
	}
	leftW, rightW, _ := a.geometry()
	if leftW != a.width || rightW != 0 || a.detailFocus {
		t.Fatalf("geometry = %d, %d, focus %v", leftW, rightW, a.detailFocus)
	}
	got := ansi.Strip(a.render())
	if n := strings.Count(got, "No stashes"); n != 1 {
		t.Errorf("empty state shown %d times:\n%s", n, got)
	}
	for i, l := range strings.Split(got, "\n") {
		if ansi.StringWidth(l) > a.width {
			t.Errorf("line %d wider than the window", i)
		}
	}
	send(t, a, tea.MouseClickMsg{X: a.width - 3, Y: 5, Button: tea.MouseLeft}) // where the detail pane would be
	if a.detailFocus {
		t.Error("click focused a detail pane that is not drawn")
	}
}

func TestSectionRuleWithoutCount(t *testing.T) {
	got := ansi.Strip(sectionRule("Today", -1, 12))
	if got != "Today ──────" {
		t.Errorf("sectionRule = %q", got)
	}
}

func TestBranchesSplitFitsRows(t *testing.T) {
	a, _ := startApp(t)
	pref := a.br.prefWidth()
	if pref == 0 {
		t.Fatal("prefWidth is 0 with branches loaded")
	}
	for _, w := range []int{60, 100, 200} {
		a.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		leftW, rightW, _ := a.geometry()
		if want := min(max(pref, 28), w/2, w-20); leftW != want {
			t.Errorf("width %d: leftW = %d, want %d", w, leftW, want)
		}
		if leftW+rightW != w {
			t.Errorf("width %d: panes add up to %d", w, leftW+rightW)
		}
	}
	// Other views keep the 2/5 split.
	press(t, a, "3")
	if a.view != viewLog || len(a.list().idx) == 0 {
		t.Skip("no log to show")
	}
	a.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	if leftW, _, _ := a.geometry(); leftW != 80 {
		t.Errorf("other view leftW = %d, want 80", leftW)
	}
}

func TestDayBreaks(t *testing.T) {
	now := time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC)
	at := func(day, hour int) time.Time { return time.Date(2026, 3, day, hour, 0, 0, 0, time.UTC) }
	dates := []time.Time{
		at(10, 12), at(10, 1), // same day
		{},        // no date: no separator, and the day is kept
		at(10, 0), // still today
		at(9, 23),
		at(10, 5), // out of order: no separator
		at(9, 2),
		at(1, 2),
	}
	want := []string{"Today", "", "", "", "Yesterday", "", "", "Mar 1"}
	if got := dayBreaks(dates, now); !reflect.DeepEqual(got, want) {
		t.Errorf("dayBreaks = %q, want %q", got, want)
	}
	if got := dayBreaks(nil, now); len(got) != 0 {
		t.Errorf("dayBreaks(nil) = %q", got)
	}
}

// secondaryViews renders the four secondary lists, with every pill they have,
// and their detail cards, at width w. want is what each must keep on screen.
func secondaryViews(w int) map[string]struct {
	out         string
	rows        int
	want, pills []string
} {
	date := time.Now()
	hash := strings.Repeat("a", 40)

	var sh stashView
	sh.list.setHeight(20)
	stash := git.Stash{Hash: hash, Short: "aaaaaaa", Branch: "main", Message: strings.Repeat("long message ", 8), Date: date}
	sh.set([]git.Stash{stash})

	var rl reflogView
	rl.list.setHeight(20)
	rl.deleted = []deletedBranch{{Name: "old", Hash: hash, When: date}}
	rl.set([]git.ReflogEntry{{Hash: hash, Short: "bbbbbbb", Action: "reset", Message: strings.Repeat("long message ", 8), Date: date}})

	var wt worktreesView
	wt.list.setHeight(20)
	tree := git.Worktree{Path: "/src/linked", Head: hash, Branch: "feature", Main: true, Current: true, Locked: true, Prunable: true}
	wt.set([]git.Worktree{tree})

	var tg tagsView
	tg.list.setHeight(20)
	tag := git.Tag{Name: "v1.0", Ref: "refs/tags/v1.0", Short: "ccccccc", Subject: strings.Repeat("long subject ", 8), Annotated: true, IsCommit: true, Date: date}
	tg.set([]git.Tag{tag})

	card := func(head func(int) []string) string { return strings.Join(head(w), "\n") }
	type view = struct {
		out         string
		rows        int
		want, pills []string
	}
	stashCard, treeCard, tagCard := card(stashHead(stash)), card(worktreeSummary(tree)), card(tagHead(tag))
	return map[string]view{
		"stash":         {sh.render(w), 2, []string{"{0}", "long message"}, []string{"main"}},
		"reflog":        {rl.render(w), 3, []string{"old", "aaaaaaa", "bbbbbbb", "deleted:", "reset:"}, nil},
		"worktrees":     {wt.render(w), 1, []string{"linked", "feature"}, []string{"main"}},
		"tags":          {tg.render(w), 1, []string{"v1.0", "ccccccc", "long"}, []string{"annotated"}},
		"stash card":    {stashCard, strings.Count(stashCard, "\n") + 1, []string{"date"}, []string{"main"}},
		"worktree card": {treeCard, strings.Count(treeCard, "\n") + 1, []string{"linked"}, []string{"feature", "main", "current", "locked", "prunable"}},
		"tag card":      {tagCard, strings.Count(tagCard, "\n") + 1, []string{"ccccccc"}, []string{"v1.0"}},
	}
}

func TestSecondaryMonochrome(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, true, false)
	sgr := regexp.MustCompile("\x1b\\[([0-9;:]*)m")
	for name, v := range secondaryViews(100) {
		plain := ansi.Strip(v.out)
		for _, p := range v.pills {
			if !strings.Contains(plain, "["+p+"]") {
				t.Errorf("%s: missing [%s]:\n%s", name, p, plain)
			}
		}
		if strings.ContainsAny(plain, icons.pillLeft+icons.pillRight) {
			t.Errorf("%s: pill caps without color:\n%s", name, plain)
		}
		var out bytes.Buffer
		w := colorprofile.Writer{Forward: &out, Profile: colorprofile.Ascii}
		if _, err := w.WriteString(v.out); err != nil {
			t.Fatal(err)
		}
		for _, m := range sgr.FindAllStringSubmatch(out.String(), -1) {
			for _, p := range strings.Split(m[1], ";") {
				if n, err := strconv.Atoi(p); err == nil && (n >= 30 && n < 50 || n >= 90 && n < 108) {
					t.Fatalf("%s: color %q survives monochrome", name, m[0])
				}
			}
		}
	}
}

func TestSecondaryNarrow(t *testing.T) {
	for name, v := range secondaryViews(60) {
		lines := strings.Split(ansi.Strip(v.out), "\n")
		if len(lines) != v.rows {
			t.Errorf("%s: %d lines, want %d:\n%s", name, len(lines), v.rows, ansi.Strip(v.out))
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > 60 {
				t.Errorf("%s: too wide: %q", name, l)
			}
		}
		for _, s := range v.want {
			if !strings.Contains(ansi.Strip(v.out), s) {
				t.Errorf("%s: missing %q:\n%s", name, s, ansi.Strip(v.out))
			}
		}
	}
}
