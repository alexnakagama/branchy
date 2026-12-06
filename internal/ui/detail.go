package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// detail is the right-hand pane: a scrollable text viewport that is reloaded
// whenever the selection on the left changes.
type detail struct {
	vp    viewport.Model
	key   string // key of the request this pane is waiting for or showing
	title string
	shown string // key of the content currently in the viewport

	// lines is the prepared diff, pre-split, when the pane shows a diff with
	// hunks. Each line is drawn behind a one-cell gutter that marks the
	// selected hunk. nil for every other content.
	lines []string
	// painted is the hunk range last drawn, so an unchanged selection costs
	// nothing.
	painted hunkRange
}

// hunkRange is a half-open range of line indexes; start < 0 means none.
type hunkRange struct{ start, end int }

var noHunk = hunkRange{-1, -1}

func newDetail() detail { return detail{vp: viewport.New(), painted: noHunk} }

func (d *detail) resize(w, h int) {
	d.vp.SetWidth(max(w, 1))
	d.vp.SetHeight(max(h, 1))
}

func (d *detail) clear() {
	d.key, d.shown = "", ""
	d.lines = nil
	d.vp.SetContent("")
}

func (d *detail) loading(key string) {
	d.key = key
	if d.shown != key {
		d.lines = nil
		d.vp.SetContent(styleDim.Render("loading…"))
	}
}

// prepareDetail makes loaded text safe and bounded for display. It is
// CPU-heavy on big diffs, so it runs inside the loader Cmd, never in Update.
// Line indexes are preserved (only "\r" and control characters inside a line
// change), so a hunk's Start still points at its `@@` line.
func prepareDetail(res detailResult) (text string, lines []string) {
	text = sanitizeBlock(capLines(res.text, maxDetailLines))
	if res.diff {
		text = colorizeDiff(text)
	}
	if res.patch != nil && res.patch.Plain {
		return "", splitLines(text)
	}
	return text, nil
}

// show hands already-prepared content to the viewport: text, or the lines of a
// diff with hunks (drawn by paint).
func (d *detail) show(key, text string, lines []string) {
	d.lines, d.painted = lines, hunkRange{-2, -2}
	if lines == nil {
		d.vp.SetContent(text)
	}
	if d.shown != key {
		d.vp.GotoTop()
	}
	d.shown = key
}

// paint draws the hunk diff with the gutter on the lines of sel. It does
// nothing when the pane holds no hunk diff or sel is already drawn.
func (d *detail) paint(sel hunkRange) {
	if d.lines == nil || sel == d.painted {
		return
	}
	d.painted = sel
	var sb strings.Builder
	gutter := styleAccent.Render("▌")
	for i, l := range d.lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		if i >= sel.start && i < sel.end {
			sb.WriteString(gutter)
		} else {
			sb.WriteByte(' ')
		}
		sb.WriteString(l)
	}
	d.vp.SetContent(sb.String())
}

// scrollTo puts line i at the top of the viewport.
func (d *detail) scrollTo(i int) { d.vp.SetYOffset(max(i, 0)) }

// handleKey scrolls the viewport; it reports whether the key was used.
func (d *detail) handleKey(msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, kUp):
		d.vp.ScrollUp(1)
	case key.Matches(msg, kDown):
		d.vp.ScrollDown(1)
	case key.Matches(msg, kTop):
		d.vp.GotoTop()
	case key.Matches(msg, kBottom):
		d.vp.GotoBottom()
	case key.Matches(msg, kPgUp):
		d.vp.HalfPageUp()
	case key.Matches(msg, kPgDown):
		d.vp.HalfPageDown()
	default:
		return false
	}
	return true
}
