package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// listModel is a scrolling, filterable, single-selection list. Items are
// identified by a stable id so the selection survives a refresh.
type listModel struct {
	ids, labels []string
	idx         []int // indices into ids/labels that pass the filter
	cursor      int   // position within idx
	offset      int
	height      int
	filter      string
	filtering   bool
}

func (l *listModel) set(ids, labels []string) {
	prev := l.selectedID()
	l.ids, l.labels = ids, labels
	l.refilter()
	if prev != "" {
		for pos, i := range l.idx {
			if l.ids[i] == prev {
				l.cursor = pos
				break
			}
		}
	}
	l.clamp()
}

func (l *listModel) refilter() {
	l.idx = l.idx[:0]
	f := strings.ToLower(l.filter)
	for i, lab := range l.labels {
		if f == "" || strings.Contains(strings.ToLower(lab), f) {
			l.idx = append(l.idx, i)
		}
	}
}

func (l *listModel) setFilter(f string) {
	prev := l.selectedID()
	l.filter = f
	l.refilter()
	l.cursor = 0
	for pos, i := range l.idx {
		if l.ids[i] == prev {
			l.cursor = pos
		}
	}
	l.clamp()
}

// selected returns the original index of the selected item, or -1.
func (l *listModel) selected() int {
	if l.cursor < 0 || l.cursor >= len(l.idx) {
		return -1
	}
	return l.idx[l.cursor]
}

func (l *listModel) selectedID() string {
	if i := l.selected(); i >= 0 {
		return l.ids[i]
	}
	return ""
}

func (l *listModel) setHeight(h int) {
	l.height = max(h, 1)
	l.clamp()
}

func (l *listModel) clamp() {
	l.cursor = max(min(l.cursor, len(l.idx)-1), 0)
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.height > 0 && l.cursor >= l.offset+l.height {
		l.offset = l.cursor - l.height + 1
	}
	l.offset = max(min(l.offset, max(len(l.idx)-l.height, 0)), 0)
}

// handleKey applies navigation and filter-editing keys. It reports whether
// the key was consumed.
func (l *listModel) handleKey(msg tea.KeyPressMsg) bool {
	if l.filtering {
		switch {
		case key.Matches(msg, kEsc):
			l.filtering = false
			l.setFilter("")
		case key.Matches(msg, kEnter):
			l.filtering = false
		case msg.String() == "backspace":
			if r := []rune(l.filter); len(r) > 0 {
				l.setFilter(string(r[:len(r)-1]))
			}
		case msg.String() == "up" || msg.String() == "down":
			// letters are filter text while filtering; only arrows move
			l.move(msg)
		default:
			if msg.Text != "" {
				l.setFilter(l.filter + sanitize(msg.Text))
			}
		}
		return true
	}
	switch {
	case key.Matches(msg, kFilter):
		l.filtering = true
		return true
	case key.Matches(msg, kEsc) && l.filter != "":
		l.setFilter("")
		return true
	}
	return l.move(msg)
}

func (l *listModel) move(msg tea.KeyPressMsg) bool {
	page := max(l.height/2, 1)
	switch {
	case key.Matches(msg, kUp):
		l.cursor--
	case key.Matches(msg, kDown):
		l.cursor++
	case key.Matches(msg, kTop):
		l.cursor = 0
	case key.Matches(msg, kBottom):
		l.cursor = len(l.idx) - 1
	case key.Matches(msg, kPgUp):
		l.cursor -= page
	case key.Matches(msg, kPgDown):
		l.cursor += page
	default:
		return false
	}
	l.clamp()
	return true
}

// render draws up to height rows. row returns the plain and the styled text of
// an item; the selected row uses the plain text so styles don't fight.
func (l *listModel) render(width int, row func(i int) (plain, styled string)) string {
	var b strings.Builder
	end := min(l.offset+l.height, len(l.idx))
	for pos := l.offset; pos < end; pos++ {
		plain, styled := row(l.idx[pos])
		if pos == l.cursor {
			b.WriteString(styleSelected.Render(padTo(fit(plain, width), width)))
		} else {
			b.WriteString(fit(styled, width))
		}
		if pos < end-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// padTo right-pads s with spaces to w cells.
func padTo(s string, w int) string {
	if n := w - displayWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
