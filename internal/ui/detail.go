package ui

import (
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
}

func newDetail() detail { return detail{vp: viewport.New()} }

func (d *detail) resize(w, h int) {
	d.vp.SetWidth(max(w, 1))
	d.vp.SetHeight(max(h, 1))
}

func (d *detail) clear() {
	d.key, d.shown = "", ""
	d.vp.SetContent("")
}

func (d *detail) loading(key string) {
	d.key = key
	if d.shown != key {
		d.vp.SetContent(styleDim.Render("loading…"))
	}
}

// prepareDetail makes loaded text safe and bounded for display. It is
// CPU-heavy on big diffs, so it runs inside the loader Cmd, never in Update.
func prepareDetail(text string, diff bool) string {
	text = sanitizeBlock(capLines(text, maxDetailLines))
	if diff {
		text = colorizeDiff(text)
	}
	return text
}

// show hands already-prepared text to the viewport.
func (d *detail) show(key, text string) {
	d.vp.SetContent(text)
	if d.shown != key {
		d.vp.GotoTop()
	}
	d.shown = key
}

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
