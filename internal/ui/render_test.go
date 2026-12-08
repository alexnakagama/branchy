package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestIconSetsAreComplete(t *testing.T) {
	for name, set := range map[string]iconSet{"nerd": nerdIcons, "unicode": unicodeIcons} {
		v := reflect.ValueOf(set)
		for i := range v.NumField() {
			glyph := v.Field(i).String()
			if ansi.StringWidth(glyph) != 1 {
				t.Errorf("%s.%s = %q: want a glyph one cell wide", name, v.Type().Field(i).Name, glyph)
			}
		}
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
		if !strings.HasPrefix(lines[1], "│row") {
			t.Errorf("%q: content must start under the border: %q", title, lines[1])
		}
	}
	if got := ansi.Strip(paneTop("Branches (2)", 24, styleEdge)); got != "╭─ Branches (2) ───────╮" {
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
