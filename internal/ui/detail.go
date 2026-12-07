package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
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

// syncDetail starts loading the right pane for the current selection. Unless
// force is set it does nothing when that content is already showing.
func (a *App) syncDetail(force bool) tea.Cmd {
	key, title, load := a.detailRequest()
	if load == nil {
		if a.dtCancel != nil {
			a.dtCancel()
			a.dtCancel = nil
		}
		a.st.hunk.patch = nil
		a.dt.clear()
		a.dt.title = ""
		return nil
	}
	a.dt.title = title
	if !force && key == a.dt.key {
		return nil
	}
	a.dt.loading(key)
	a.st.hunk.patch = nil
	a.dtGen++
	if a.dtCancel != nil {
		a.dtCancel()
	}
	ctx, dtCancel := context.WithCancel(a.ctx)
	a.dtCancel = dtCancel
	gen := a.dtGen
	return func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = detailMsg{key: key, gen: gen, err: fmt.Errorf("internal error: %v", r)}
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		res, err := load(c)
		if err != nil {
			return detailMsg{key: key, gen: gen, err: err}
		}
		text, lines := prepareDetail(res)
		return detailMsg{key: key, gen: gen, text: text, lines: lines, patch: res.patch}
	}
}

// dropDetail forgets the diff on screen after the repository may have changed:
// it is out of date until it reloads, and so is any load still in flight.
func (a *App) dropDetail() {
	a.st.hunk.patch = nil
	a.dtGen++
	if a.dtCancel != nil {
		a.dtCancel()
	}
}

// detailRequest describes what the right pane should show for the active
// view: a key identifying the request, a title, and a function that fetches it.
func (a *App) detailRequest() (key, title string, load detailLoader) {
	switch a.view {
	case viewStatus:
		return a.statusDetail()
	case viewLog:
		return a.logDetail()
	case viewStash:
		return a.stashDetail()
	case viewReflog:
		return a.reflogDetail()
	case viewWorktrees:
		return a.worktreeDetail()
	case viewCompare:
		return a.compareDetail()
	case viewRebase:
		return a.rebaseDetail()
	}
	return a.branchDetail()
}

// detailResult is what a loader fetched for the right pane.
type detailResult struct {
	text string
	// diff says the text is a unified diff that should be colored.
	diff bool
	// patch is set for a diff whose hunks can be acted on (Status view); the
	// loader parses it so Update never does.
	patch *git.Patch
}

// detailLoader fetches the content for the right pane.
type detailLoader func(ctx context.Context) (detailResult, error)

// onDetail shows a loaded right pane, unless the selection or load moved on.
func (a *App) onDetail(msg detailMsg) tea.Cmd {
	if msg.key != a.dt.key || msg.gen != a.dtGen {
		return nil // stale answer for an earlier selection or load
	}
	if msg.err != nil {
		a.dt.show(msg.key, "error: "+sanitize(errLine(msg.err)), nil)
		return nil
	}
	a.dt.show(msg.key, msg.text, msg.lines)
	a.onPatch(msg)
	return nil
}
