package ui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// Filling the right pane: the load and render Cmds and their messages.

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
		return detailMsg{key: key, gen: gen, res: prepareDetail(res)}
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
	case viewTags:
		return a.tagDetail()
	case viewCompare:
		return a.compareDetail()
	case viewRebase:
		return a.rebaseDetail()
	case viewFileLog:
		return a.fileLogDetail()
	}
	return a.branchDetail()
}

// detailResult is what a loader fetched for the right pane.
type detailResult struct {
	text string
	// diff says the text is a unified diff, drawn by renderDiff.
	diff bool
	// patch is set for a diff whose hunks can be acted on (Status view); the
	// loader parses it so Update never does.
	patch *git.Patch
	// head draws a structured header above the text for a pane width. It runs
	// in the render Cmd and must sanitize whatever it prints.
	head func(width int) []string
}

// marked reports whether the pane draws the hunk gutter beside this content.
func (r detailResult) marked() bool { return r.patch != nil && r.patch.Plain }

// detailLoader fetches the content for the right pane.
type detailLoader func(ctx context.Context) (detailResult, error)

// onDetail keeps a loaded result and starts drawing it, unless the selection
// or load moved on.
func (a *App) onDetail(msg detailMsg) tea.Cmd {
	if msg.key != a.dt.key || msg.gen != a.dtGen {
		return nil // stale answer for an earlier selection or load
	}
	if msg.err != nil {
		a.showDetailError(msg.key, msg.err)
		return nil
	}
	a.dt.cache = &detailCache{key: msg.key, gen: msg.gen, res: msg.res}
	return a.renderDetail()
}

// The patch goes with the rows it was drawn from: no hunk action may run on a
// diff that is not on screen.
func (a *App) showDetailError(key string, err error) {
	a.dt.cache, a.st.hunk.patch, a.dt.text = nil, nil, ""
	a.dt.show(key, []string{"error: " + sanitize(errLine(err))}, nil, false, false)
}

// renderDetail draws the cached load at the pane's current width. The rows on
// screen stay until the new ones arrive. A load that was dropped since
// (dropDetail) is not drawn again.
func (a *App) renderDetail() tea.Cmd {
	c := a.dt.cache
	if c == nil || c.gen != a.dtGen || c.key != a.dt.key {
		return nil
	}
	key, gen, res, width := c.key, c.gen, c.res, a.dt.vp.Width()
	split := a.splitAt(width)
	return func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = renderedMsg{key: key, gen: gen, width: width, split: split, err: fmt.Errorf("internal error: %v", r)}
			}
		}()
		rows, rowOf := drawDetail(res, width, split)
		return renderedMsg{key: key, gen: gen, width: width, split: split, rows: rows, rowOf: rowOf}
	}
}

// resizeDebounce is how long the width must hold still before the right pane
// is drawn again: dragging a window border sends many sizes, and a big diff
// takes a few frames to draw.
const resizeDebounce = 50 * time.Millisecond

// redrawLater draws the right pane again once resizing settles. It only
// redraws; nothing is read from the repository.
func (a *App) redrawLater() tea.Cmd {
	a.resizeSeq++
	if a.dt.cache == nil {
		return nil // a load in flight is drawn at the width it finds
	}
	seq := a.resizeSeq
	return tea.Tick(resizeDebounce, func(time.Time) tea.Msg { return resizeSettledMsg{seq} })
}

func (a *App) onResizeSettled(msg resizeSettledMsg) tea.Cmd {
	if msg.seq != a.resizeSeq {
		return nil
	}
	return a.renderDetail()
}

// onRendered shows a drawn right pane, unless the load, the width or the diff
// mode moved on.
// The patch of a hunk diff is adopted here, with the rows it indexes.
func (a *App) onRendered(msg renderedMsg) tea.Cmd {
	c := a.dt.cache
	if c == nil || msg.key != a.dt.key || msg.gen != a.dtGen || msg.gen != c.gen || msg.width != a.dt.vp.Width() || msg.split != a.splitAt(msg.width) {
		return nil
	}
	if msg.err != nil {
		a.showDetailError(msg.key, msg.err)
		return nil
	}
	same := a.dt.shown == msg.key && a.dt.text == c.res.text
	a.dt.show(msg.key, msg.rows, msg.rowOf, c.res.marked(), msg.split)
	a.dt.text = c.res.text
	if msg.split {
		a.st.hunk.lines = false // a toggle or a resize ends line mode
	}
	if !c.drawn {
		c.drawn = true
		a.onPatch(msg.key, c.res.patch, !same)
	}
	return nil
}
