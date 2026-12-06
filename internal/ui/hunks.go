package ui

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// Hunk mode: the Status view's diff pane (reached with tab) selects one hunk of
// the shown file and stages, unstages or discards it. See ADR 0005.

// hunkFileID identifies the file and section a hunk selection belongs to. It
// leaves out the status letters, so staging one hunk of a file keeps the
// selection even though the letters change.
func hunkFileID(e entry) string { return string(rune('0'+e.sec)) + e.file.Path }

// onPatch adopts the patch that arrived with the diff of the selected entry.
func (a *App) onPatch(m detailMsg) {
	e, ok := a.st.selected()
	if m.patch == nil || !ok || a.view != viewStatus {
		return
	}
	a.patch, a.patchKey = m.patch, m.key
	if id := hunkFileID(e); id != a.hunkFile {
		// The selection moved to another file or section (the last hunk was
		// staged, say). Don't let a repeated key press act on it unseen.
		a.hunkFile, a.hunkSel = id, 0
		a.detailFocus = false
	}
	// After a mutation the next hunk takes the selected one's place.
	a.hunkSel = max(min(a.hunkSel, len(m.patch.Hunks)-1), 0)
	a.paintHunks() // the viewport must hold the new content before scrolling
	if a.hunkMode() {
		a.scrollToHunk()
	}
}

// enterDetail focuses the diff pane and ties the hunk selection to the file
// shown now.
func (a *App) enterDetail() {
	a.detailFocus = true
	if e, ok := a.st.selected(); ok && a.view == viewStatus {
		if id := hunkFileID(e); id != a.hunkFile {
			a.hunkFile, a.hunkSel = id, 0
		}
	}
	a.scrollToHunk()
}

// patchReady reports whether a.patch is the plain diff of what the right pane
// is showing.
func (a *App) patchReady() bool {
	return a.patch != nil && a.patch.Plain && a.patchKey == a.dt.key && a.hunkSel < len(a.patch.Hunks)
}

// hunkMode reports whether a hunk is selected and marked in the diff pane.
func (a *App) hunkMode() bool {
	return a.view == viewStatus && a.detailFocus && a.patchReady()
}

// paintHunks draws the gutter beside the selected hunk.
func (a *App) paintHunks() {
	sel := noHunk
	if a.hunkMode() {
		h := a.patch.Hunks[a.hunkSel]
		sel = hunkRange{h.Start, h.Start + len(h.Lines)}
	}
	a.dt.paint(sel)
}

func (a *App) scrollToHunk() {
	if a.patchReady() {
		a.dt.scrollTo(a.patch.Hunks[a.hunkSel].Start)
	}
}

// hunkTitle is appended to the right pane's title in hunk mode.
func (a *App) hunkTitle() string {
	if !a.hunkMode() {
		return ""
	}
	return styleDim.Render(fmt.Sprintf(" · hunk %d/%d", a.hunkSel+1, len(a.patch.Hunks)))
}

// hunkTarget returns the entry and patch a hunk action would use, or the
// reason it is refused (ADR 0005 rule 4).
func (a *App) hunkTarget() (e entry, p *git.Patch, refusal string) {
	e, ok := a.st.selected()
	switch {
	case !ok:
		return e, nil, "no file selected"
	case e.sec == secConflict:
		return e, nil, "hunks of a conflicted file can't be staged; resolve the conflict outside branchy"
	case e.sec == secUntracked:
		return e, nil, "untracked files are staged whole: press tab, then space on the file"
	case !a.patchReady() && a.patch != nil && a.patchKey == a.dt.key && !a.patch.Plain:
		return e, nil, "hunk actions are not available for this change (" + sanitize(a.patch.Reason) + "); use the whole-file keys"
	case !a.patchReady():
		return e, nil, "the diff is still loading, try again"
	}
	return e, a.patch, ""
}

// visibleHunks counts the leading hunks that lie fully inside the display cap.
func visibleHunks(p *git.Patch) int {
	n := 0
	for _, h := range p.Hunks {
		if h.Start+len(h.Lines) > maxDetailLines {
			break
		}
		n++
	}
	return n
}

// hunkKey handles the keys of hunk mode; ok is false for any other key, which
// then scrolls the pane as usual.
func (a *App) hunkKey(msg tea.KeyPressMsg) (cmd tea.Cmd, ok bool) {
	var move int
	switch {
	case key.Matches(msg, kNextHunk):
		move = 1
	case key.Matches(msg, kPrevHunk):
		move = -1
	case key.Matches(msg, kSpace), key.Matches(msg, kDiscard):
	default:
		return nil, false
	}
	e, p, refusal := a.hunkTarget()
	if refusal != "" {
		a.err = refusal
		return nil, true
	}
	i, n := a.hunkSel, len(p.Hunks)
	if move != 0 {
		a.err = ""
		a.hunkSel = max(min(i+move, visibleHunks(p)-1), 0)
		a.scrollToHunk()
		return nil, true
	}
	if i >= visibleHunks(p) {
		a.err = "this hunk is past the display limit; use the whole-file keys"
		return nil, true
	}

	f, g := e.file, a.git
	label := fmt.Sprintf("hunk %d/%d", i+1, n)
	if key.Matches(msg, kDiscard) {
		if e.sec != secUnstaged {
			a.err = "only unstaged hunks can be discarded; unstage it first"
			return nil, true
		}
		return a.confirm("Discard "+label+" of "+sanitize(f.Path)+"?\nThis cannot be undone.", true, func() tea.Cmd {
			return a.mutate("discard "+label, localTimeout, func(ctx context.Context) error { return g.DiscardHunk(ctx, p, i) })
		}), true
	}
	if e.sec == secStaged {
		return a.mutate("unstage "+label, localTimeout, func(ctx context.Context) error { return g.UnstageHunk(ctx, p, i) }), true
	}
	return a.mutate("stage "+label, localTimeout, func(ctx context.Context) error { return g.StageHunk(ctx, p, i) }), true
}
