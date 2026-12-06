package ui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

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
