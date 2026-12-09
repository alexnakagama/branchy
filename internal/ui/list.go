package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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
	// skip marks rows that are headings: they are drawn but never selected,
	// and a filter hides them. nil when every row is an item.
	skip func(i int) bool
	// keepColors draws the selected row with its own colors over the selection
	// background, instead of in the selection's single color.
	keepColors bool
	// blurred is set while the detail pane has focus: the selection is drawn
	// fainter.
	blurred bool
}

func (l *listModel) skipped(i int) bool { return l.skip != nil && l.skip(i) }

// count is the number of items, headings aside.
func (l *listModel) count() int {
	if l.skip == nil {
		return len(l.ids)
	}
	n := 0
	for i := range l.ids {
		if !l.skipped(i) {
			n++
		}
	}
	return n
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
		if f == "" || !l.skipped(i) && strings.Contains(strings.ToLower(lab), f) {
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

// selectLast moves the cursor to the last shown item whose original index is
// below n. It stays put when the filter shows none.
func (l *listModel) selectLast(n int) {
	for pos := len(l.idx) - 1; pos >= 0; pos-- {
		if i := l.idx[pos]; i < n && !l.skipped(i) {
			l.cursor = pos
			l.clamp()
			return
		}
	}
}

// selected returns the original index of the selected item, or -1.
func (l *listModel) selected() int {
	if l.cursor < 0 || l.cursor >= len(l.idx) || l.skipped(l.idx[l.cursor]) {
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

// selectID moves the cursor to the row with this id and reports whether there
// is one. A filter that hides the row is cleared, so the jump always shows it.
func (l *listModel) selectID(id string) bool {
	for range 2 {
		for pos, i := range l.idx {
			if l.ids[i] == id && !l.skipped(i) {
				l.cursor = pos
				l.clamp()
				return true
			}
		}
		if l.filter == "" {
			return false
		}
		l.setFilter("")
	}
	return false
}

func (l *listModel) setHeight(h int) {
	l.height = max(h, 1)
	l.clamp()
}

// settle moves a cursor that is on a heading to the nearest item, looking in
// direction dir first.
func (l *listModel) settle(dir int) {
	l.cursor = max(min(l.cursor, len(l.idx)-1), 0)
	for _, d := range [2]int{dir, -dir} {
		for p := l.cursor; p >= 0 && p < len(l.idx); p += d {
			if !l.skipped(l.idx[p]) {
				l.cursor = p
				return
			}
		}
	}
}

func (l *listModel) clamp() {
	// Upwards first: when the last local branch goes, the selection must not
	// slide onto a remote one, where `d` deletes on the server.
	l.settle(-1)
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.height > 0 && l.cursor >= l.offset+l.height {
		l.offset = l.cursor - l.height + 1
	}
	l.offset = max(min(l.offset, max(len(l.idx)-l.height, 0)), 0)
	// Keep the heading of the selected item in sight when it is at the top.
	if l.height > 1 && l.offset > 0 && l.offset == l.cursor && l.skipped(l.idx[l.offset-1]) {
		l.offset--
	}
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
	dir := 1 // where to go from a heading
	switch {
	case key.Matches(msg, kUp):
		l.cursor, dir = l.cursor-1, -1
	case key.Matches(msg, kDown):
		l.cursor++
	case key.Matches(msg, kTop):
		l.cursor = 0
	case key.Matches(msg, kBottom):
		l.cursor, dir = len(l.idx)-1, -1
	case key.Matches(msg, kPgUp):
		l.cursor, dir = l.cursor-page, -1
	case key.Matches(msg, kPgDown):
		l.cursor += page
	default:
		return false
	}
	l.settle(dir)
	l.clamp()
	return true
}

// clickRow selects the item drawn on row (0 is the first visible one). It
// reports whether the selection moved; empty rows and headings are ignored.
// It does not scroll (the next layout may, to bring a heading into view).
func (l *listModel) clickRow(row int) bool {
	pos := l.offset + row
	if row < 0 || row >= l.height || pos >= len(l.idx) || pos == l.cursor || l.skipped(l.idx[pos]) {
		return false
	}
	l.cursor = pos
	return true
}

// step moves the cursor n positions, up when n is negative. It reports whether
// the selection moved.
func (l *listModel) step(n int) bool {
	prev, dir := l.cursor, 1
	if n < 0 {
		dir = -1
	}
	l.cursor += n
	l.settle(dir)
	l.clamp()
	return l.cursor != prev
}

// render draws up to height rows. row returns the styled text of an item; the
// selected row drops the styles so they don't fight with the highlight.
func (l *listModel) render(width int, row func(i int) string) string {
	var b strings.Builder
	end := min(l.offset+l.height, len(l.idx))
	for pos := l.offset; pos < end; pos++ {
		line := row(l.idx[pos])
		if pos == l.cursor && !l.skipped(l.idx[pos]) {
			st := styleSelected
			if l.blurred {
				st = styleSelectedBlur
			}
			if l.keepColors && !monochrome {
				b.WriteString(onSelection(padTo(fit(line, width), width), l.blurred))
			} else {
				b.WriteString(st.Render(padTo(fit(ansi.Strip(line), width), width)))
			}
		} else {
			b.WriteString(fit(line, width))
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

// onSelection puts the selection background behind line, keeping its colors:
// every reset inside it switches the background back on.
func onSelection(line string, blurred bool) string {
	bg := colSelBg
	if blurred {
		bg = colSelBgBlur
	}
	const mark = "\x00"
	st := lipgloss.NewStyle().Background(bg).Bold(!blurred)
	on, _, _ := strings.Cut(st.Render(mark), mark)
	line = strings.ReplaceAll(line, "\x1b[m", "\x1b[m"+on)
	line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m"+on)
	return on + line + "\x1b[m"
}
