package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A resize draws the cached load again: no git call, no "loading…".
func TestResizeRedrawsWithoutLoading(t *testing.T) {
	a, _ := hunkApp(t)
	press(t, a, "tab", "n")
	gen, offset := a.dtGen, a.dt.vp.YOffset()
	// Any git call from here on would fail.
	a.git.Dir = t.TempDir() + "/gone"

	_, cmd := a.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	if strings.Contains(screen(a), "loading…") || a.dtGen != gen {
		t.Fatal("a resize must not reload")
	}
	mustContain(t, a, "-line 20") // the old rows stay until the new ones come
	drain(t, a, cmd)
	// 160 columns leave room for both line-number columns.
	mustContain(t, a, " 20     -line 20", "     20 +LINE 20", "hunk 2/3", "▌@@ -17")
	if !a.patchReady() || a.st.hunk.sel != 1 || a.dt.vp.YOffset() != offset {
		t.Errorf("ready=%v sel=%d offset=%d want %d", a.patchReady(), a.st.hunk.sel, a.dt.vp.YOffset(), offset)
	}
	_, cmd = a.Update(tea.WindowSizeMsg{Width: 70, Height: 30})
	drain(t, a, cmd)
	mustContain(t, a, "▌-line 20")
	if a.err != "" {
		t.Errorf("err = %q", a.err)
	}
}

func TestStaleRenderIsDropped(t *testing.T) {
	a, _ := hunkApp(t)
	width := a.dt.vp.Width()
	for name, m := range map[string]renderedMsg{
		"key":   {key: "other", gen: a.dtGen, width: width, rows: []string{"STALE"}},
		"gen":   {key: a.dt.key, gen: a.dtGen - 1, width: width, rows: []string{"STALE"}},
		"width": {key: a.dt.key, gen: a.dtGen, width: width + 1, rows: []string{"STALE"}},
	} {
		a.Update(m)
		if strings.Contains(screen(a), "STALE") {
			t.Errorf("stale %s shown", name)
		}
	}
	// After a mutation the cached diff must not come back, nor its patch.
	a.dropDetail()
	if a.renderDetail() != nil {
		t.Error("a dropped load was drawn again")
	}
	_, cmd := a.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	drain(t, a, cmd)
	if a.patchReady() {
		t.Error("a dropped patch came back")
	}
}

// The mark must sit on exactly the rows of the selected hunk, although the
// file header above it is collapsed, and staging must act on that hunk.
func TestHunkMarkMatchesRenderedHunk(t *testing.T) {
	a, dir := hunkApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 60})
	press(t, a, "tab", "n")
	h := a.st.hunk.patch.Hunks[1]
	if a.dt.rowOf[h.Start] == h.Start {
		t.Fatal("expected collapsed header lines above the hunk")
	}
	var marked []string
	for _, l := range strings.Split(ansi.Strip(a.dt.vp.View()), "\n") {
		if strings.HasPrefix(l, "▌") {
			marked = append(marked, strings.TrimRight(strings.TrimPrefix(l, "▌"), " "))
		}
	}
	if len(marked) != len(h.Lines) {
		t.Fatalf("%d rows marked, the hunk has %d lines:\n%s", len(marked), len(h.Lines), strings.Join(marked, "\n"))
	}
	for i, l := range h.Lines {
		if !strings.HasSuffix(marked[i], strings.TrimRight(l, " ")) {
			t.Errorf("marked row %d = %q, hunk line %q", i, marked[i], l)
		}
	}
	press(t, a, "space")
	staged := gitIn(t, dir, "diff", "--cached")
	if !strings.Contains(staged, "+LINE 20") || strings.Contains(staged, "+LINE 2\n") || strings.Contains(staged, "+LINE 39") {
		t.Fatalf("staged:\n%s", staged)
	}
}

// A failed redraw replaces the diff with an error: its hunks must be gone.
func TestFailedRedrawDropsHunks(t *testing.T) {
	a, dir := hunkApp(t)
	press(t, a, "tab")
	a.Update(renderedMsg{key: a.dt.key, gen: a.dtGen, width: a.dt.vp.Width(), err: errors.New("boom")})
	mustContain(t, a, "error: boom")
	if a.patchReady() {
		t.Fatal("the patch is still live")
	}
	press(t, a, "space")
	if got := gitIn(t, dir, "diff", "--cached"); got != "" {
		t.Errorf("a hidden hunk was staged:\n%s", got)
	}
}

func TestRowsOf(t *testing.T) {
	d := detail{rowOf: []int{0, 1, 2, 3, 1, 2, 4}}
	for _, c := range []struct {
		r           hunkRange
		first, last int
	}{
		{hunkRange{1, 6}, 1, 3},  // ends below its highest row
		{hunkRange{3, 5}, 1, 3},  // starts below its lowest row
		{hunkRange{5, 20}, 2, 4}, // past the end
		{hunkRange{7, 9}, -1, -1},
		{noHunk, -1, -1},
	} {
		if first, last := d.rowsOf(c.r); first != c.first || last != c.last {
			t.Errorf("rowsOf(%v) = %d, %d, want %d, %d", c.r, first, last, c.first, c.last)
		}
	}
}
