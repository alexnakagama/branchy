package ui

import (
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

type section int

const (
	secConflict section = iota
	secStaged
	secUnstaged
	secUntracked
)

// entry is one row of the status list. A file with both staged and unstaged
// changes appears twice, once per section.
type entry struct {
	file git.FileChange
	sec  section
}

type statusView struct {
	list    listModel
	entries []entry
	cols    []col // measured by set
	initial bool
	hunk    hunkState // hunk mode of the diff pane (hunks.go)
}

func (v *statusView) set(st git.Status) {
	v.initial = st.Initial
	v.entries = v.entries[:0]
	for _, sec := range []section{secConflict, secStaged, secUnstaged, secUntracked} {
		for _, f := range st.Files {
			if sectionOf(f, sec) {
				v.entries = append(v.entries, entry{f, sec})
			}
		}
	}
	ids := make([]string, len(v.entries))
	labels := make([]string, len(v.entries))
	for i, e := range v.entries {
		ids[i] = string(rune('0'+e.sec)) + e.file.Path
		labels[i] = e.file.Path
	}
	v.list.set(ids, labels)
	n := len(v.entries)
	v.cols = []col{
		{width: widest(n, func(i int) string { name, _ := v.entries[i].tag(); return name })},
		{width: widest(n, func(i int) string { return sanitize(v.entries[i].code()) })},
		{width: widest(n, func(i int) string { return v.entries[i].path() }), min: 12, flex: true},
	}
}

func sectionOf(f git.FileChange, sec section) bool {
	switch sec {
	case secConflict:
		return f.Conflict
	case secStaged:
		return f.Staged()
	case secUnstaged:
		return f.Unstaged()
	}
	return f.Untracked()
}

func (v *statusView) selected() (entry, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.entries) {
		return v.entries[i], true
	}
	return entry{}, false
}

// tag names the entry's section.
func (e entry) tag() (name string, style lipgloss.Style) {
	switch e.sec {
	case secConflict:
		return "conflict", styleErr
	case secStaged:
		return "staged", styleGreen
	case secUnstaged:
		return "changed", styleYellow
	}
	return "new", styleDim
}

// code is the status letter shown for the entry in its section.
func (e entry) code() string {
	switch e.sec {
	case secStaged:
		return string(e.file.X)
	case secUnstaged:
		return string(e.file.Y)
	case secConflict:
		return string([]byte{e.file.X, e.file.Y})
	}
	return "?"
}

func (v *statusView) render(w int) string {
	if len(v.entries) == 0 {
		return emptyState(icons.clean, "Working tree clean", "Nothing to commit.", w, v.list.height)
	}
	if len(v.list.idx) == 0 {
		return noMatch(w, v.list.height)
	}
	widths := columns(w, v.cols)
	return v.list.render(w, func(i int) string {
		e := v.entries[i]
		tag, style := e.tag()
		return joinCells(widths, v.cols, style.Render(tag), style.Render(sanitize(e.code())), fitPath(e.path(), widths[2]))
	})
}

// path is the entry's file as the list shows it.
func (e entry) path() string {
	if e.file.OrigPath != "" {
		return sanitize(e.file.OrigPath) + " → " + sanitize(e.file.Path)
	}
	return sanitize(e.file.Path)
}

func (a *App) statusDetail() (string, string, detailLoader) {
	e, ok := a.st.selected()
	if !ok {
		return "", "", nil
	}
	g := a.git
	key := "status:" + string(rune('0'+e.sec)) + e.file.Path + string([]byte{e.file.X, e.file.Y})
	return key, sanitize(e.file.Path), func(ctx context.Context) (detailResult, error) {
		out, err := g.FileDiff(ctx, e.file, e.sec == secStaged)
		if err != nil {
			return detailResult{}, err
		}
		if out == "" {
			return detailResult{text: "(no textual changes)", diff: true}, nil
		}
		res := detailResult{text: out, diff: true}
		if e.sec == secStaged || e.sec == secUnstaged {
			res.patch = git.ParsePatch(out)
		}
		return res, nil
	}
}

func (a *App) statusKey(msg tea.KeyPressMsg) tea.Cmd {
	e, ok := a.st.selected()
	switch {
	case key.Matches(msg, kStageAll):
		return a.stageAll()
	case key.Matches(msg, kStash):
		return a.startStash()
	case key.Matches(msg, kCommit):
		return a.startCommit()
	case key.Matches(msg, kAmend):
		return a.startAmend()
	case key.Matches(msg, kMeld):
		return a.startFixup()
	case !ok:
		return a.navigate(msg)
	case e.sec == secConflict && key.Matches(msg, kOurs):
		return a.takeSide(e.file, git.SideOurs)
	case e.sec == secConflict && key.Matches(msg, kTheirs):
		return a.takeSide(e.file, git.SideTheirs)
	case e.sec == secConflict && key.Matches(msg, kEdit):
		return a.editConflict(e.file)
	case key.Matches(msg, kSpace):
		f := e.file
		if e.sec == secConflict {
			return a.confirm("Mark "+sanitize(f.Path)+" as resolved?\nIt is staged exactly as it is now, including any conflict markers left in it.", false, func() tea.Cmd {
				return a.mutate("stage", localTimeout, func(ctx context.Context) error { return a.git.Stage(ctx, f) })
			})
		}
		if e.sec == secStaged {
			return a.mutate("unstage", localTimeout, func(ctx context.Context) error { return a.git.Unstage(ctx, f) })
		}
		return a.mutate("stage", localTimeout, func(ctx context.Context) error { return a.git.Stage(ctx, f) })
	case key.Matches(msg, kDiscard):
		return a.discard(e.file)
	}
	return a.navigate(msg)
}

// stageAll stages everything. With conflicts left that also marks them all
// resolved, markers included, and gives up O/T on them, so it asks first.
func (a *App) stageAll() tea.Cmd {
	run := func() tea.Cmd { return a.mutate("stage all", localTimeout, a.git.StageAll) }
	n := conflictCount(a.repo)
	if n == 0 {
		return run()
	}
	return a.confirm(fmt.Sprintf("Stage all, including %s?\nEach is marked resolved exactly as it is now, including any conflict markers left in it.",
		plural(n, "conflicted file")), true, run)
}

func (a *App) discard(f git.FileChange) tea.Cmd {
	if f.Conflict {
		a.err = "resolve the conflict first (O, T or e) before discarding"
		return nil
	}
	text := "Discard all changes to " + sanitize(f.Path) + "?\nThis cannot be undone."
	if f.Untracked() {
		text = "Delete untracked file " + sanitize(f.Path) + "?\nThis cannot be undone."
	}
	return a.confirm(text, true, func() tea.Cmd {
		return a.mutate("discard", localTimeout, func(ctx context.Context) error { return a.git.Discard(ctx, f) })
	})
}

func (a *App) startCommit() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	staged := false
	for _, f := range a.repo.Files {
		staged = staged || f.Staged()
	}
	if !staged && a.op == git.OpNone {
		a.err = "nothing staged to commit"
		return nil
	}
	return a.openEditor("Commit message", "", false)
}

// startAmend loads the last message, then opens the editor with it.
func (a *App) startAmend() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if a.repo.Initial {
		a.err = "nothing to amend yet"
		return nil
	}
	a.busy, a.err, a.info = "reading last commit", "", ""
	g, ctx := a.git, a.ctx
	return tea.Batch(a.spin.Tick, func() tea.Msg {
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		msg, err := g.LastMessage(c)
		if err == nil && msg == "" {
			err = errors.New("no commit to amend")
		}
		return amendMsg{message: msg, err: err}
	})
}

// onAmend opens the editor on the message of the commit being amended.
func (a *App) onAmend(msg amendMsg) tea.Cmd {
	a.busy = ""
	if msg.err != nil {
		a.err = errLine(msg.err)
		return nil
	}
	return a.openEditor("Amend commit", msg.message, true)
}
