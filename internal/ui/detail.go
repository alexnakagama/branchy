package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// detail is the right-hand pane: a scrollable text viewport that is reloaded
// whenever the selection on the left changes.
//
// Loading and drawing are separate steps. A load fetches and sanitizes the
// content once; a render Cmd draws it for the pane's width, and runs again
// without touching git when the width changes.
type detail struct {
	vp    viewport.Model
	key   string // key of the request this pane is waiting for or showing
	title string
	shown string // key of the content currently in the viewport
	text  string // loaded text of that content, to tell a reload from a change
	split bool   // that content was drawn side by side

	// cache is the latest load, nil while there is none to draw.
	cache *detailCache

	// rows is what the viewport shows, kept only for a diff with hunks: each
	// row is then drawn behind a one-cell gutter that marks the selected hunk.
	// rowOf maps a line of the diff to its row.
	rows  []string
	rowOf []int
	// painted is the ranges last drawn, so an unchanged selection costs
	// nothing.
	painted marks
}

// detailCache is a loaded result, kept so it can be drawn at another width.
type detailCache struct {
	key string
	gen int
	res detailResult
	// drawn is set once the load has been put on screen.
	drawn bool
}

// hunkRange is a half-open range of line indexes; start < 0 means none.
type hunkRange struct{ start, end int }

var noHunk = hunkRange{-1, -1}

// marks are the two gutter ranges: the selected hunk and, in line mode, the
// selected lines inside it.
type marks struct{ hunk, lines hunkRange }

func newDetail() detail { return detail{vp: viewport.New(), painted: marks{noHunk, noHunk}} }

func (d *detail) resize(w, h int) {
	d.vp.SetWidth(max(w, 1))
	d.vp.SetHeight(max(h, 1))
}

func (d *detail) clear() {
	d.key, d.shown, d.text = "", "", ""
	d.cache, d.rows, d.rowOf = nil, nil, nil
	d.vp.SetContent("")
}

func (d *detail) loading(key string) {
	d.key, d.cache = key, nil
	if d.shown != key {
		d.rows, d.rowOf = nil, nil
		d.vp.SetContent(styleDim.Render("loading…"))
	}
}

// prepareDetail makes loaded text safe and bounded for display. It runs once
// per load, inside the loader Cmd. Line indexes are preserved (only "\r" and
// control characters inside a line change), so a hunk's Start still points at
// its `@@` line.
func prepareDetail(res detailResult) detailResult {
	res.text = sanitizeBlock(capLines(res.text, maxDetailLines))
	return res
}

// drawDetail turns a prepared result into rows for a pane width cells wide.
// split draws a diff side by side. It is CPU-heavy on big diffs, so it runs
// inside a Cmd, never in Update.
func drawDetail(res detailResult, width int, split bool) (rows []string, rowOf []int) {
	var head []string
	if res.head != nil {
		head = res.head(width)
	}
	if res.marked() && width > 0 {
		width = max(width-1, 1) // the hunk mark
	}
	if res.diff {
		rows, rowOf = renderDiff(res.text, width, split)
	} else {
		rows = splitLines(res.text)
		rowOf = make([]int, len(rows))
		for i := range rowOf {
			rowOf[i] = i
		}
	}
	if len(head) > 0 {
		for i := range rowOf {
			rowOf[i] += len(head)
		}
		rows = append(head, rows...)
	}
	return rows, rowOf
}

// show puts drawn rows in the viewport. With marked they are kept for paint,
// which draws them behind the hunk gutter; Update always paints afterwards.
// split says the rows are a side-by-side diff.
func (d *detail) show(key string, rows []string, rowOf []int, marked, split bool) {
	d.split = split
	d.rows, d.rowOf, d.painted = nil, nil, marks{hunkRange{-2, -2}, noHunk}
	if marked {
		d.rows, d.rowOf = rows, rowOf
	} else {
		d.vp.SetContent(joinLines(rows))
	}
	if d.shown != key {
		d.vp.GotoTop()
	}
	d.shown = key
}

// row is the row showing line i of the diff, clamped to what is there.
func (d *detail) row(i int) int {
	if i < 0 || len(d.rowOf) == 0 {
		return 0
	}
	return d.rowOf[min(i, len(d.rowOf)-1)]
}

// paint draws the hunk diff with the hunk mark on the rows of sel and the line
// mark on those of lines, both ranges of diff lines. It does nothing when the
// pane holds no hunk diff or both are drawn.
func (d *detail) paint(sel, lines hunkRange) {
	want := marks{sel, lines}
	if d.rows == nil || want == d.painted {
		return
	}
	d.painted = want
	first, last := d.rowsOf(sel)
	lineFirst, lineLast := d.rowsOf(lines)
	var sb strings.Builder
	mark, lineMark := styleAccent.Render("▌"), styleLineMark.Render(icons.lineMark)
	for i, l := range d.rows {
		if i > 0 {
			sb.WriteByte('\n')
		}
		switch {
		case i >= lineFirst && i <= lineLast:
			sb.WriteString(lineMark)
		case i >= first && i <= last:
			sb.WriteString(mark)
		default:
			sb.WriteByte(' ')
		}
		sb.WriteString(l)
	}
	d.vp.SetContent(sb.String())
}

// rowsOf is the first and last row of a range of diff lines, or -1, -1. Rows
// need not rise with the lines (a split diff puts a `+` beside an earlier `-`),
// so every line of the range counts.
func (d *detail) rowsOf(r hunkRange) (first, last int) {
	if r.start < 0 || r.end <= r.start || r.start >= len(d.rowOf) {
		return -1, -1
	}
	first, last = d.rowOf[r.start], d.rowOf[r.start]
	for _, row := range d.rowOf[r.start:min(r.end, len(d.rowOf))] {
		first, last = min(first, row), max(last, row)
	}
	return first, last
}

// scrollTo puts line i of the diff at the top of the viewport.
func (d *detail) scrollTo(i int) { d.vp.SetYOffset(d.row(i)) }

// reveal scrolls as little as it takes to show line i of the diff.
func (d *detail) reveal(i int) {
	switch row := d.row(i); {
	case row < d.vp.YOffset():
		d.vp.SetYOffset(row)
	case row >= d.vp.YOffset()+d.vp.Height():
		d.vp.SetYOffset(row - d.vp.Height() + 1)
	}
}

// handleKey scrolls the pane; it reports whether the key was used.
func (d *detail) handleKey(msg tea.KeyPressMsg) bool { return scrollViewport(&d.vp, msg) }

// scrollViewport applies the navigation keys to a viewport.
func scrollViewport(vp *viewport.Model, msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, kUp):
		vp.ScrollUp(1)
	case key.Matches(msg, kDown):
		vp.ScrollDown(1)
	case key.Matches(msg, kTop):
		vp.GotoTop()
	case key.Matches(msg, kBottom):
		vp.GotoBottom()
	case key.Matches(msg, kPgUp):
		vp.HalfPageUp()
	case key.Matches(msg, kPgDown):
		vp.HalfPageDown()
	default:
		return false
	}
	return true
}
