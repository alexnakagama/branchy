package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// Hunk mode: the Status view's diff pane (reached with tab) selects one hunk of
// the shown file and stages, unstages or discards it. See ADR 0005.

// hunkState is the hunk selection of the Status diff pane.
type hunkState struct {
	// patch is the parsed diff of the status entry shown in the right pane. It
	// is nil while that diff is loading or after a mutation, so a hunk action
	// can only ever use the diff that is on screen. key is the detail key it
	// was loaded for.
	patch *git.Patch
	key   string
	// sel is the selected hunk of the file identified by file; it is reset
	// when another file or section is selected and clamped otherwise.
	sel  int
	file string
	// body is the selected hunk without its `@@` line, whose numbers shift. A
	// reload finds the hunk by it: an outside edit must not leave the selection
	// on another hunk. "" selects by position.
	body string
	// acted is set while a hunk action runs. After one that worked, the next
	// hunk takes the selected one's place.
	acted bool
}

func hunkBody(h git.Hunk) string { return strings.Join(h.Lines[min(1, len(h.Lines)):], "\n") }

// find returns the hunk with the remembered body, the closest to sel if there
// are several, or -1.
func (s *hunkState) find(hunks []git.Hunk) int {
	best := -1
	for i, h := range hunks {
		if hunkBody(h) == s.body && (best < 0 || abs(i-s.sel) < abs(best-s.sel)) {
			best = i
		}
	}
	return best
}

func abs(n int) int { return max(n, -n) }

// actionDone ends a hunk action.
func (s *hunkState) actionDone(err error) {
	if s.acted && err == nil {
		s.body = ""
	}
	s.acted = false
}

// hunkFileID identifies the file and section a hunk selection belongs to. It
// leaves out the status letters, so staging one hunk of a file keeps the
// selection even though the letters change.
func hunkFileID(e entry) string { return string(rune('0'+e.sec)) + e.name() }

// onPatch adopts the patch that arrived with the diff of the selected entry.
// scroll brings the selected hunk into view; it is false for a reload of the
// same diff, which must not move what the user is reading.
func (a *App) onPatch(key string, patch *git.Patch, scroll bool) {
	e, ok := a.st.selected()
	if patch == nil || !ok || a.view != viewStatus {
		return
	}
	a.st.hunk.patch, a.st.hunk.key = patch, key
	if id := hunkFileID(e); id != a.st.hunk.file {
		// The selection moved to another file or section (the last hunk was
		// staged, say). Don't let a repeated key press act on it unseen.
		a.st.hunk.file, a.st.hunk.sel, a.st.hunk.body = id, 0, ""
		a.detailFocus = false
	}
	if a.st.hunk.body != "" {
		if i := a.st.hunk.find(patch.Hunks); i >= 0 {
			scroll = scroll || i != a.st.hunk.sel
			a.st.hunk.sel = i
		} else {
			// The selected hunk changed or went: leave hunk mode rather than
			// aim the next key at another one.
			a.detailFocus = false
		}
	}
	// After a hunk action the next hunk takes the selected one's place.
	a.st.hunk.sel = max(min(a.st.hunk.sel, len(patch.Hunks)-1), 0)
	a.st.hunk.remember()
	a.paintHunks() // the viewport must hold the new content before scrolling
	if scroll && a.hunkMode() {
		a.scrollToHunk()
	}
}

// remember records the content of the selected hunk.
func (s *hunkState) remember() {
	s.body = ""
	if s.patch != nil && s.sel >= 0 && s.sel < len(s.patch.Hunks) {
		s.body = hunkBody(s.patch.Hunks[s.sel])
	}
}

// enterDetail focuses the diff pane and ties the hunk selection to the file
// shown now.
func (a *App) enterDetail() {
	a.detailFocus = true
	if e, ok := a.st.selected(); ok && a.view == viewStatus {
		if id := hunkFileID(e); id != a.st.hunk.file {
			a.st.hunk.file, a.st.hunk.sel, a.st.hunk.body = id, 0, ""
		}
	}
	a.scrollToHunk()
}

// patchReady reports whether a.st.hunk.patch is the plain diff of what the right pane
// is showing.
func (a *App) patchReady() bool {
	return a.st.hunk.patch != nil && a.st.hunk.patch.Plain && a.st.hunk.key == a.dt.key && a.st.hunk.sel < len(a.st.hunk.patch.Hunks)
}

// hunkMode reports whether a hunk is selected and marked in the diff pane.
func (a *App) hunkMode() bool {
	return a.view == viewStatus && a.detailFocus && a.patchReady()
}

// paintHunks draws the gutter beside the selected hunk.
func (a *App) paintHunks() {
	sel := noHunk
	if a.hunkMode() {
		h := a.st.hunk.patch.Hunks[a.st.hunk.sel]
		sel = hunkRange{h.Start, h.Start + len(h.Lines)}
	}
	a.dt.paint(sel)
}

func (a *App) scrollToHunk() {
	if a.patchReady() {
		a.dt.scrollTo(a.st.hunk.patch.Hunks[a.st.hunk.sel].Start)
	}
}

// hunkTitle is appended to the right pane's title in hunk mode.
func (a *App) hunkTitle() string {
	if !a.hunkMode() {
		return ""
	}
	return styleDim.Render(fmt.Sprintf(" · hunk %d/%d", a.st.hunk.sel+1, len(a.st.hunk.patch.Hunks)))
}

// hunkTarget returns the entry and patch a hunk action would use, or the
// reason it is refused (ADR 0005 rule 4).
func (a *App) hunkTarget() (e entry, p *git.Patch, refusal string) {
	e, ok := a.st.selected()
	switch {
	case !ok:
		return e, nil, "no file selected"
	case e.sec == secCommitted:
		return e, nil, committedRefusal(a.repo)
	case e.sec == secConflict:
		return e, nil, "hunks of a conflicted file can't be staged; resolve the conflict outside branchy"
	case e.sec == secUntracked:
		return e, nil, "untracked files are staged whole: press tab, then space on the file"
	case !a.patchReady() && a.st.hunk.patch != nil && a.st.hunk.key == a.dt.key && !a.st.hunk.patch.Plain:
		return e, nil, "hunk actions are not available for this change (" + sanitize(a.st.hunk.patch.Reason) + "); use the whole-file keys"
	case !a.patchReady():
		return e, nil, "the diff is still loading, try again"
	}
	return e, a.st.hunk.patch, ""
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
	i, n := a.st.hunk.sel, len(p.Hunks)
	if move != 0 {
		a.err = ""
		a.st.hunk.sel = max(min(i+move, visibleHunks(p)-1), 0)
		a.st.hunk.remember()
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
			a.st.hunk.acted = true
			return a.mutate("discard "+label, localTimeout, func(ctx context.Context) error { return g.DiscardHunk(ctx, p, i) })
		}), true
	}
	a.st.hunk.acted = a.busy == ""
	if e.sec == secStaged {
		return a.mutate("unstage "+label, localTimeout, func(ctx context.Context) error { return g.UnstageHunk(ctx, p, i) }), true
	}
	return a.mutate("stage "+label, localTimeout, func(ctx context.Context) error { return g.StageHunk(ctx, p, i) }), true
}
