package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func newList(n int) *listModel {
	l := &listModel{}
	ids := make([]string, n)
	labels := make([]string, n)
	for i := range ids {
		ids[i] = string(rune('a' + i))
		labels[i] = "item " + ids[i]
	}
	l.set(ids, labels)
	l.setHeight(3)
	return l
}

func TestListNavigationAndScroll(t *testing.T) {
	l := newList(10)
	for range 4 {
		l.handleKey(keyMsg("j"))
	}
	if l.cursor != 4 || l.offset != 2 {
		t.Errorf("cursor=%d offset=%d", l.cursor, l.offset)
	}
	l.handleKey(keyMsg("G"))
	if l.cursor != 9 || l.offset != 7 {
		t.Errorf("G: cursor=%d offset=%d", l.cursor, l.offset)
	}
	l.handleKey(keyMsg("j")) // past the end
	if l.cursor != 9 {
		t.Errorf("overshoot: %d", l.cursor)
	}
	l.handleKey(keyMsg("g"))
	if l.cursor != 0 || l.offset != 0 {
		t.Errorf("g: cursor=%d offset=%d", l.cursor, l.offset)
	}
	l.handleKey(keyMsg("k"))
	if l.cursor != 0 {
		t.Errorf("undershoot: %d", l.cursor)
	}
}

func TestListEmptyAndShrinking(t *testing.T) {
	l := newList(0)
	l.handleKey(keyMsg("j"))
	l.handleKey(keyMsg("G"))
	if l.selected() != -1 {
		t.Error("empty list has no selection")
	}
	l = newList(10)
	l.handleKey(keyMsg("G"))
	l.set([]string{"a", "b"}, []string{"a", "b"}) // list shrinks under the cursor
	if l.selected() < 0 || l.cursor > 1 {
		t.Errorf("cursor not clamped: %d", l.cursor)
	}
}

func TestListKeepsSelectionAcrossRefresh(t *testing.T) {
	l := newList(5)
	l.handleKey(keyMsg("j"))
	l.handleKey(keyMsg("j")) // on "c"
	l.set([]string{"x", "a", "b", "c", "d"}, []string{"x", "a", "b", "c", "d"})
	if l.selectedID() != "c" {
		t.Errorf("selection moved to %q", l.selectedID())
	}
}

func TestListFilter(t *testing.T) {
	l := newList(5)
	l.handleKey(keyMsg("/"))
	if !l.filtering {
		t.Fatal("/ starts filtering")
	}
	l.handleKey(keyMsg("c"))
	if len(l.idx) != 1 || l.selectedID() != "c" {
		t.Errorf("idx=%v", l.idx)
	}
	l.handleKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if len(l.idx) != 5 {
		t.Errorf("backspace should widen filter: %v", l.idx)
	}
	l.handleKey(keyMsg("z"))
	if len(l.idx) != 0 || l.selected() != -1 {
		t.Error("no match leaves no selection")
	}
}

func TestRelTime(t *testing.T) {
	now := time.Now()
	for d, want := range map[time.Duration]string{
		10 * time.Second: "just now", 5 * time.Minute: "5 min ago", 3 * time.Hour: "3 h ago",
		72 * time.Hour: "3 days ago", 90 * 24 * time.Hour: "3 months ago", 800 * 24 * time.Hour: "2 years ago",
	} {
		if got := relTime(now.Add(-d)); got != want {
			t.Errorf("relTime(-%v) = %q, want %q", d, got, want)
		}
	}
	if relTime(now.Add(time.Hour)) != "in the future" {
		t.Error("future")
	}
}

// groupedList is "#local a b #remote c d": ids starting with # are headings.
func groupedList(height int) *listModel {
	l := &listModel{}
	l.skip = func(i int) bool { return strings.HasPrefix(l.ids[i], "#") }
	ids := []string{"#local", "a", "b", "#remote", "c", "d"}
	l.set(ids, ids)
	l.setHeight(height)
	return l
}

func TestListSkipsHeadings(t *testing.T) {
	l := groupedList(10)
	if l.selectedID() != "a" || l.count() != 4 {
		t.Fatalf("start on the first item: %q, count %d", l.selectedID(), l.count())
	}
	for _, step := range []struct{ key, want string }{
		{"j", "b"}, {"j", "c"}, {"k", "b"}, // across a heading both ways
		{"k", "a"}, {"k", "a"}, // nothing above the first item
		{"G", "d"}, {"j", "d"}, {"g", "a"},
	} {
		l.handleKey(keyMsg(step.key))
		if got := l.selectedID(); got != step.want {
			t.Fatalf("after %q: %q, want %q", step.key, got, step.want)
		}
	}
	for range 3 {
		l.handleKey(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
		if strings.HasPrefix(l.selectedID(), "#") || l.selected() < 0 {
			t.Fatalf("paging landed on a heading: %q", l.selectedID())
		}
	}
}

func TestListScrollKeepsHeadingInSight(t *testing.T) {
	l := groupedList(2)
	l.handleKey(keyMsg("G"))
	l.handleKey(keyMsg("k")) // "c", first of its group
	if l.selectedID() != "c" || l.offset != 3 {
		t.Errorf("c: offset %d", l.offset)
	}
	l.handleKey(keyMsg("g"))
	if l.offset != 0 {
		t.Errorf("g must show the first heading: offset %d", l.offset)
	}
}

func TestListFilterHidesHeadings(t *testing.T) {
	l := groupedList(10)
	l.handleKey(keyMsg("/"))
	l.handleKey(keyMsg("c")) // matches "c" and no heading ("#local" has a c)
	if len(l.idx) != 1 || l.selectedID() != "c" {
		t.Fatalf("idx = %v, selected %q", l.idx, l.selectedID())
	}
	l.handleKey(keyMsg("z"))
	if len(l.idx) != 0 || l.selected() != -1 {
		t.Errorf("no match: idx = %v", l.idx)
	}
}

func TestListSelectionSurvivesRegrouping(t *testing.T) {
	l := groupedList(10)
	l.handleKey(keyMsg("G")) // "d"
	ids := []string{"#local", "x", "a", "#remote", "d"}
	l.set(ids, ids)
	if l.selectedID() != "d" {
		t.Errorf("selected %q", l.selectedID())
	}
	ids = []string{"#local", "x", "#remote", "y"}
	l.set(ids, ids) // "d" is gone
	if l.selected() < 0 || strings.HasPrefix(l.selectedID(), "#") {
		t.Errorf("selected %q", l.selectedID())
	}
}

func TestListSettlesUpwardsAfterRefresh(t *testing.T) {
	l := groupedList(10)
	l.handleKey(keyMsg("j")) // "b", the last of its group
	ids := []string{"#local", "a", "#remote", "c", "d"}
	l.set(ids, ids) // "b" was deleted
	if l.selectedID() != "a" {
		t.Errorf("selected %q, want the item above", l.selectedID())
	}
}

func TestListClickRow(t *testing.T) {
	l := newList(10)
	l.step(5) // offset 3, cursor 5
	if !l.clickRow(0) || l.cursor != 3 || l.offset != 3 {
		t.Errorf("click top: cursor=%d offset=%d", l.cursor, l.offset)
	}
	for _, row := range []int{0, -1, 3, 100} { // same row, above, below
		if l.clickRow(row) || l.cursor != 3 {
			t.Errorf("clickRow(%d): cursor=%d", row, l.cursor)
		}
	}
	short := newList(2)
	if short.clickRow(2) || short.cursor != 0 {
		t.Errorf("past the last item: cursor=%d", short.cursor)
	}
	if newList(0).clickRow(0) {
		t.Error("empty list took a click")
	}
	g := groupedList(10)
	for i := range g.idx {
		if g.skipped(g.idx[i]) && g.clickRow(i) {
			t.Errorf("heading on row %d selected", i)
		}
	}
}

func TestListStep(t *testing.T) {
	l := newList(3)
	if l.step(-1) {
		t.Error("moved above the top")
	}
	if !l.step(1) || l.cursor != 1 {
		t.Errorf("down: %d", l.cursor)
	}
	if !l.step(10) || l.cursor != 2 || l.step(1) {
		t.Errorf("bottom: %d", l.cursor)
	}
	if newList(0).step(1) {
		t.Error("empty list moved")
	}
	g := groupedList(10)
	for range len(g.idx) {
		g.step(1)
		if g.selected() < 0 {
			t.Fatalf("stopped on a heading at %d", g.cursor)
		}
	}
	for range len(g.idx) {
		g.step(-1)
		if g.selected() < 0 {
			t.Fatalf("stopped on a heading at %d", g.cursor)
		}
	}
}

func TestListSelectedRowBlurStyle(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, false, false)
	l := newList(3)
	row := func(i int) string { return "item " + string(rune('a'+i)) }
	focused := l.render(12, row)
	l.blurred = true
	blurred := l.render(12, row)
	if focused == blurred {
		t.Error("blurred selection looks the same as the focused one")
	}
	first, _, _ := strings.Cut(blurred, "\n")
	if got := ansi.StringWidth(first); got != 12 {
		t.Errorf("selected row width %d, want 12", got)
	}
}
