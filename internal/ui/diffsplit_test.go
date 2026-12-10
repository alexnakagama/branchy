package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestSplitRows(t *testing.T) {
	src := []string{
		" keep",
		"-one",
		"-two 世界世界世界世界世界世界世界世界世界世界世界世界",
		"-three",
		"+uno " + strings.Repeat("long ", 20),
		`\ No newline at end of file`,
		" tail",
		"+extra",
	}
	for _, width := range []int{70, 71, 120} {
		r := &diffRenderer{src: src, rowOf: make([]int, len(src)), width: width, digits: 3}
		var h fileHead
		r.hunkSplit(0, len(src), 9, 9, &h, make([][]span, len(src)), make([][]tokSpan, len(src)))
		if h.added != 2 || h.deleted != 3 {
			t.Errorf("width %d: +%d -%d, want +2 -3", width, h.added, h.deleted)
		}
		want := []int{0, 1, 2, 3, 1, 4, 5, 6}
		for i, row := range r.rowOf {
			if row != want[i] {
				t.Fatalf("width %d: rowOf = %v, want %v", width, r.rowOf, want)
			}
		}
		plain := stripped(r.rows)
		side := (width - 1) / 2
		for i, row := range plain {
			if i == 4 { // the "\ No newline" row spans the pane
				if !strings.HasPrefix(row, `\ No newline`) {
					t.Errorf("width %d: row %d = %q", width, i, row)
				}
				continue
			}
			if got := ansi.StringWidth(row); got != width {
				t.Errorf("width %d: row %d is %d cells: %q", width, i, got, row)
			}
			if got := ansi.Cut(row, side, side+1); got != "│" {
				t.Errorf("width %d: row %d has %q at the divider: %q", width, i, got, row)
			}
		}
		left := func(i int) string { return strings.TrimRight(ansi.Cut(plain[i], 0, side), " ") }
		right := func(i int) string { return strings.TrimRight(ansi.Cut(plain[i], side+1, width), " ") }
		fill := strings.Repeat("╱", side)
		for _, c := range []struct{ got, want string }{
			{left(0), "  9  keep"},
			{right(0), "  9  keep"},
			{left(1), " 10 -one"},
			{left(3), " 12 -three"},
			{right(3), fill},
			{left(5), " 13  tail"},
			{right(5), " 11  tail"},
			{left(6), fill},
			{right(6), " 12 +extra"},
		} {
			if c.got != c.want {
				t.Errorf("width %d: side = %q, want %q", width, c.got, c.want)
			}
		}
		if !strings.HasPrefix(right(1), " 10 +uno long") || !strings.HasSuffix(right(1), "…") {
			t.Errorf("width %d: paired add = %q", width, right(1))
		}
	}
}

func TestRenderSplit(t *testing.T) {
	const diff = `diff --git a/app.go b/app.go
--- a/app.go
+++ b/app.go
@@ -9,5 +9,3 @@ func main() {
 keep
-x := oldName(1)
-second
-third
+x := newName(1)
 tail`
	const width = 100
	rows, rowOf := renderDiff(diff, width, true)
	plain := stripped(rows)
	if len(rows) != 7 { // file bar, @@, context, 3 changed, context
		t.Fatalf("%d rows: %q", len(rows), plain)
	}
	for i, row := range plain {
		if got := ansi.StringWidth(row); got > width || (i >= 2 && got != width) {
			t.Errorf("row %d is %d cells: %q", i, got, row)
		}
	}
	if !strings.HasPrefix(plain[1], "@@ -9,5 +9,3 @@") {
		t.Errorf("hunk row = %q", plain[1])
	}
	if !strings.Contains(plain[3], "oldName") || !strings.Contains(plain[3], "newName") {
		t.Errorf("the add is not beside the first del: %q", plain[3])
	}
	for _, i := range []int{4, 5} {
		if !strings.Contains(plain[i], "╱") {
			t.Errorf("row %d has no filler: %q", i, plain[i])
		}
	}
	for _, i := range []int{2, 6} {
		if strings.Count(plain[i], "keep")+strings.Count(plain[i], "tail") != 2 {
			t.Errorf("context is not on both sides: %q", plain[i])
		}
	}
	for word, style := range map[string]lipgloss.Style{"oldName": styleDelWord, "newName": styleAddWord} {
		p := newPainter(style)
		if !strings.Contains(rows[3], p.open+word+p.close) {
			t.Errorf("%s is not marked: %q", word, rows[3])
		}
	}
	src := splitLines(diff)
	del, add := slices.Index(src, "-x := oldName(1)"), slices.Index(src, "+x := newName(1)")
	if rowOf[del] != 3 || rowOf[add] != 3 {
		t.Errorf("pair on rows %d and %d, want 3: %v", rowOf[del], rowOf[add], rowOf)
	}
}

func TestSplitAt(t *testing.T) {
	defer SetDiff("")
	for _, c := range []struct {
		env   string
		width int
		want  bool
	}{
		{"", 119, false},
		{"", 120, true},
		{"auto", 120, true},
		{"nonsense", 120, true},
		{"split", 69, false},
		{"split", 70, true},
		{" Split ", 70, true},
		{"unified", 200, false},
	} {
		SetDiff(c.env)
		if got := New(t.TempDir()).splitAt(c.width); got != c.want {
			t.Errorf("BRANCHY_DIFF=%q width %d: splitAt = %v, want %v", c.env, c.width, got, c.want)
		}
	}
}

func TestSplitStaleDropped(t *testing.T) {
	a, _ := hunkApp(t)
	a.diff = diffUnified
	width := a.dt.vp.Width()
	a.Update(renderedMsg{key: a.dt.key, gen: a.dtGen, width: width, split: true, rows: []string{"STALE"}})
	if strings.Contains(screen(a), "STALE") || a.dt.split {
		t.Error("a render in the other diff mode was shown")
	}

	// A render started before the mode changed is dropped, the next one lands.
	a.Update(tea.WindowSizeMsg{Width: 200, Height: 30})
	old := a.renderDetail()
	a.diff = diffSplit
	drain(t, a, old)
	if a.dt.split {
		t.Error("the unified render landed in split mode")
	}
	drain(t, a, a.renderDetail())
	if !a.dt.split {
		t.Error("the split render was not recorded")
	}
	mustContain(t, a, "│")
}

func TestToggleDiff(t *testing.T) {
	a, _ := hunkApp(t)
	press(t, a, "|") // 100 columns leave the diff pane under 70
	if a.dt.split || a.diff != diffAuto || a.err != "too narrow for split diff" {
		t.Fatalf("split=%v diff=%v err=%q", a.dt.split, a.diff, a.err)
	}

	_, cmd := a.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	drain(t, a, cmd)
	press(t, a, "|")
	if !a.dt.split || a.diff != diffSplit || a.err != "" || a.info != "split diff" {
		t.Fatalf("split=%v diff=%v err=%q info=%q", a.dt.split, a.diff, a.err, a.info)
	}
	press(t, a, "|")
	if a.dt.split || a.diff != diffUnified || a.info != "unified diff" {
		t.Fatalf("split=%v diff=%v info=%q", a.dt.split, a.diff, a.info)
	}

	// In a filter it is text.
	press(t, a, "/", "|")
	if a.diff != diffUnified || !a.list().filtering {
		t.Errorf("diff=%v filtering=%v", a.diff, a.list().filtering)
	}
}
