package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// Branch compare (ADR 0010). `v` on a branch opens a read-only view of the
// files it changes against a base, with merge-base semantics. Everything shown
// comes from one git.Comparison, whose hashes are pinned: the per-file diffs
// are taken between those hashes, never from the refs again.

// headRef is the literal revision the view may compare with besides branch refs.
const headRef = "HEAD"

type compareView struct {
	list listModel
	cmp  git.Comparison
	cols []col // measured by set
	// loaded: cmp is current for base and target. loading: a load is in
	// flight. failed: the last load failed.
	loaded, loading, failed bool
	// seq is the generation of the latest load; older answers are dropped.
	seq int
	// target is the compared branch ref; base is what it is compared with:
	// defBase, or "HEAD". note explains a fallback to HEAD.
	target, base, defBase, note string
}

// begin starts a fresh comparison of target against the default base, or
// against HEAD when there is none or target is the base itself.
func (v *compareView) begin(target, defBase string) {
	*v = compareView{list: listModel{height: v.list.height}, seq: v.seq, target: target, base: defBase, defBase: defBase}
	switch {
	case defBase == "":
		v.base, v.note = headRef, "no default base: comparing with HEAD"
	case target == defBase:
		v.base, v.note = headRef, "this is the base: comparing with HEAD"
	}
}

// canToggle reports whether `t` has a choice to make.
func (v *compareView) canToggle() bool { return v.defBase != "" && v.target != v.defBase }

func (v *compareView) toggle() {
	if v.base == headRef {
		v.base = v.defBase
	} else {
		v.base = headRef
	}
	v.note = ""
}

func (v *compareView) set(c git.Comparison) {
	v.cmp, v.loaded = c, true
	ids := make([]string, len(c.Files))
	labels := make([]string, len(c.Files))
	for i, f := range c.Files {
		ids[i], labels[i] = f.Path, sanitize(f.OldPath+" "+f.Path)
	}
	v.list.set(ids, labels)
	n := len(c.Files)
	v.cols = []col{
		{width: 1},
		{width: widest(n, func(i int) string { return fileLabel(c.Files[i]) }), min: 12, flex: true},
		{width: widest(n, func(i int) string { return fileCounts(c.Files[i]) }), right: true, drop: 1},
	}
}

func (v *compareView) clear() {
	v.cmp, v.loaded = git.Comparison{}, false
	v.list.set(nil, nil)
}

func (v *compareView) selected() (git.ChangedFile, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.cmp.Files) {
		return v.cmp.Files[i], true
	}
	return git.ChangedFile{}, false
}

// refName is the display name of a base or target ref.
func refName(ref string) string {
	if ref == headRef {
		return headRef
	}
	return sanitize(baseName(ref))
}

// header is the summary shown above the file list, one string per line.
func (v *compareView) header() []string {
	if !v.loaded {
		return nil
	}
	c := v.cmp
	lines := []string{
		styleBold.Render(refName(c.Target)) + styleDim.Render(" vs ") + refName(c.Base),
		styleDim.Render("merge-base "+shortHash(c.MergeBase)) + trackText(c.Ahead, c.Behind) +
			styleDim.Render("  "+plural(c.TotalFiles, "file")+" ") + styleGreen.Render(fmt.Sprintf("+%d", c.Added)) + " " + styleRed.Render(fmt.Sprintf("−%d", c.Deleted)),
	}
	if c.TotalFiles > len(c.Files) {
		lines = append(lines, styleYellow.Render(fmt.Sprintf("showing the first %d files", len(c.Files))))
	}
	if c.Behind > 0 {
		lines = append(lines, styleYellow.Render(fmt.Sprintf("behind %s by %s (not shown)", refName(c.Base), plural(c.Behind, "commit"))))
	}
	if v.note != "" {
		lines = append(lines, styleDim.Render(v.note))
	}
	return lines
}

func fileLabel(f git.ChangedFile) string {
	if f.OldPath != "" {
		return sanitize(f.OldPath) + " → " + sanitize(f.Path)
	}
	return sanitize(f.Path)
}

// fileCounts renders the added and deleted lines of a file.
func fileCounts(f git.ChangedFile) string {
	if f.Binary {
		return styleDim.Render("bin")
	}
	return styleGreen.Render(fmt.Sprintf("+%d", f.Added)) + " " + styleRed.Render(fmt.Sprintf("−%d", f.Deleted))
}

func statusStyled(s string) string {
	switch s {
	case "A":
		return styleGreen.Render(s)
	case "D":
		return styleRed.Render(s)
	case "R", "C":
		return styleCyan.Render(s)
	}
	return styleYellow.Render(s)
}

func (v *compareView) render(w int) string {
	switch {
	case v.loading && !v.loaded:
		return emptyState(icons.compare, "loading…", "", w, v.list.height)
	case v.failed:
		return emptyState(icons.compare, "Comparison failed", "Fix the error shown below and press r.", w, v.list.height)
	case !v.loaded:
		return emptyState(icons.compare, "Nothing to compare.", "", w, v.list.height)
	}
	lines := make([]string, 0, 8)
	for _, h := range v.header() {
		lines = append(lines, fit(h, w))
	}
	switch {
	case len(v.cmp.Files) == 0:
		lines = append(lines, emptyState(icons.clean, "No changes.", "", w, v.list.height))
	case len(v.list.idx) == 0:
		lines = append(lines, noMatch(w, v.list.height))
	default:
		lines = append(lines, v.files(w))
	}
	return strings.Join(lines, "\n")
}

// files draws the list in columns of status, path and line counts.
func (v *compareView) files(w int) string {
	widths := columns(w, v.cols)
	return v.list.render(w, func(i int) string {
		f := v.cmp.Files[i]
		return joinCells(widths, v.cols, statusStyled(sanitize(f.Status)), fitPath(fileLabel(f), widths[1]), fileCounts(f))
	})
}

// compareDetail shows the diff of the selected file between the pinned hashes.
func (a *App) compareDetail() (string, string, detailLoader) {
	f, ok := a.cv.selected()
	if !ok || !a.cv.loaded {
		return "", "", nil
	}
	g, c := a.git, a.cv.cmp
	key := "compare:" + c.MergeBase + ":" + c.TipHash + ":" + f.OldPath + "\x00" + f.Path
	return key, sanitize(f.Path), func(ctx context.Context) (detailResult, error) {
		out, err := g.CompareDiff(ctx, c, f)
		return detailResult{text: out, diff: true}, err
	}
}

// startCompare opens the compare view for b.
func (a *App) startCompare(b git.Branch) tea.Cmd {
	a.err, a.info = "", ""
	a.cv.begin(b.Ref, a.br.base)
	a.view, a.detailFocus = viewCompare, false
	load := a.loadCompare(true)
	return tea.Batch(a.syncDetail(true), load)
}

// loadCompare computes the comparison in a Cmd (answered by compareMsg). With
// reset the old result is dropped; without it (a refresh) it stays on screen
// until the new one arrives.
func (a *App) loadCompare(reset bool) tea.Cmd {
	v := &a.cv
	v.seq++
	if reset {
		v.clear()
		v.failed = false
	}
	v.loading = true
	a.auto.inflight++
	seq, base, target, g, ctx := v.seq, v.base, v.target, a.git, a.ctx
	return func() (msg tea.Msg) {
		m := compareMsg{seq: seq, base: base, target: target}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		m.cmp, m.err = g.Compare(c, base, target)
		return m
	}
}

// onCompare takes a finished comparison. An answer for a base or target the
// view no longer shows, or for a view that was closed, is dropped.
func (a *App) onCompare(m compareMsg) tea.Cmd {
	v := &a.cv
	if a.view != viewCompare || m.seq != v.seq || m.base != v.base || m.target != v.target {
		return nil
	}
	v.loading = false
	if m.err != nil {
		a.err = errLine(m.err)
		v.clear()
		v.failed = true
		return a.syncDetail(true)
	}
	v.failed = false
	v.set(m.cmp)
	return a.syncDetail(true)
}

// leaveCompare invalidates any load still running when the view is left.
func (a *App) leaveCompare() {
	a.cv.seq++
	a.cv.loading = false
}

func (a *App) compareKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, kFileLog):
		if f, ok := a.cv.selected(); ok {
			return a.startFileLog(f.Path, viewCompare)
		}
		return nil
	case key.Matches(msg, kToggleBase):
		if !a.cv.canToggle() {
			a.info = "no other base to compare with"
			return nil
		}
		a.err, a.info = "", ""
		a.cv.toggle()
		load := a.loadCompare(true)
		return tea.Batch(a.syncDetail(true), load)
	case key.Matches(msg, kEsc) && a.cv.list.filter == "":
		return a.setView(viewBranches)
	}
	return a.navigate(msg)
}
