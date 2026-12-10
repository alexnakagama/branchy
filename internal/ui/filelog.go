package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// File history (ADR 0035). `L` on a file opens a read-only view of the commits
// of HEAD that touched it, renames followed, with what each did to the file.
// `B` switches the view to a blame of the file (blame.go).

// fileLogLimit is how many commits the history lists.
const fileLogLimit = 500

// fileLogRow is a row of the list: a day separator (day set), or the commit at
// index commit.
type fileLogRow struct {
	day    string
	commit int
}

type fileLogView struct {
	list    listModel
	path    string
	commits []git.FileCommit
	rows    []fileLogRow
	cols    []col     // measured by set
	at      time.Time // ages are relative to it
	back    viewID    // where esc returns to
	// seq is the generation of the latest load; older answers are dropped.
	seq int
	// loaded: commits are those of path. loading: a load is in flight. failed:
	// the last load failed.
	loaded, loading, failed bool
	// pending is a commit to select once the first load lands.
	pending string
	blame   blameState
}

// begin starts the history of path afresh. The generations live on, so that
// answers meant for the previous file stay stale.
func (v *fileLogView) begin(path string, back viewID) {
	h := v.list.height
	*v = fileLogView{
		list: listModel{height: h}, path: path, back: back, seq: v.seq,
		blame: blameState{list: listModel{height: h}, seq: v.blame.seq},
	}
}

func (v *fileLogView) set(commits []git.FileCommit) {
	v.commits, v.loaded, v.at = commits, true, time.Now()
	dates := make([]time.Time, len(commits))
	for i, c := range commits {
		dates[i] = c.Date
	}
	v.rows = v.rows[:0]
	var ids, labels []string
	for i, day := range dayBreaks(dates, v.at) {
		if day != "" {
			ids = append(ids, dayMark+strconv.Itoa(len(v.rows)))
			labels = append(labels, "")
			v.rows = append(v.rows, fileLogRow{day: day})
		}
		c := commits[i]
		ids = append(ids, c.Hash)
		labels = append(labels, sanitize(c.Short+" "+c.Subject+" "+c.Author+" "+c.OldPath))
		v.rows = append(v.rows, fileLogRow{commit: i})
	}
	v.list.keepColors = true
	v.list.skip = func(i int) bool { return strings.HasPrefix(v.list.ids[i], dayMark) }
	v.list.set(ids, labels)
	n := len(commits)
	v.cols = []col{
		{width: widest(n, func(i int) string { return sanitize(commits[i].Short) })},
		{width: widest(n, func(i int) string { return fileLogSubject(commits[i]) }), min: 16, flex: true},
		{width: widest(n, func(i int) string { return shortName(commits[i].Author) }), right: true, drop: 2},
		{width: widest(n, func(i int) string { return commitAge(commits[i].Commit, v.at) }), right: true, drop: 1},
	}
}

func (v *fileLogView) clear() {
	v.commits, v.rows, v.loaded = nil, nil, false
	v.list.set(nil, nil)
}

func (v *fileLogView) selected() (git.FileCommit, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.rows) && v.rows[i].day == "" {
		return v.commits[v.rows[i].commit], true
	}
	return git.FileCommit{}, false
}

// renameNote says what a commit renamed or copied the file from, else "".
func renameNote(c git.FileCommit) string {
	if c.OldPath == "" {
		return ""
	}
	verb := "renamed from "
	if c.Status == "C" {
		verb = "copied from "
	}
	return verb + sanitize(c.OldPath)
}

// fileLogSubject is a commit's subject and rename note at their full width.
func fileLogSubject(c git.FileCommit) string {
	if note := renameNote(c); note != "" {
		return sanitize(c.Subject) + " " + note
	}
	return sanitize(c.Subject)
}

// title names the left pane.
func (v *fileLogView) title() string {
	if v.blame.on {
		return v.blame.title()
	}
	return "history " + sanitize(v.path)
}

func (v *fileLogView) render(w int) string {
	switch {
	case v.loading && !v.loaded:
		return emptyState(icons.history, "loading…", "", w, v.list.height)
	case v.failed:
		return emptyState(icons.history, "History failed", "Fix the error shown below and press r.", w, v.list.height)
	case len(v.commits) == 0:
		return emptyState(icons.history, "No commits touch "+sanitize(v.path)+".", "", w, v.list.height)
	case len(v.list.idx) == 0:
		return noMatch(w, v.list.height)
	}
	widths := columns(w, v.cols)
	// What shows of the subject column: the row is cut at the pane's edge.
	shown := min(widths[1], w-widths[0]-colGap)
	return v.list.render(w, func(i int) string {
		r := v.rows[i]
		if r.day != "" {
			return sectionRule(r.day, -1, w)
		}
		c := v.commits[r.commit]
		subject := sanitize(c.Subject)
		if note := renameNote(c); note != "" {
			// The note takes what the subject leaves, and at least half.
			room := max(shown-ansi.StringWidth(note)-1, shown/2)
			subject = fit(subject, room) + " " + styleDim.Render(note)
		}
		return joinCells(widths, v.cols, styleDim.Render(sanitize(c.Short)), subject,
			styleDim.Render(shortName(c.Author)), styleDim.Render(commitAge(c.Commit, v.at)))
	})
}

// fileLogDetail shows what the selected commit did to the file.
func (a *App) fileLogDetail() (string, string, detailLoader) {
	c, ok := a.fl.selected()
	if !ok || a.fl.blame.on {
		return "", "", nil
	}
	g := a.git
	key := "filelog:" + c.Hash + "\x00" + c.Path
	return key, sanitize(c.Short + " " + c.Path), func(ctx context.Context) (detailResult, error) {
		out, err := g.FileDiffAt(ctx, c)
		if err == nil && out == "" {
			out = "(no textual changes)"
		}
		return detailResult{text: out, diff: true}, err
	}
}

// startFileLog opens the history of path; esc will return to back.
func (a *App) startFileLog(path string, back viewID) tea.Cmd {
	a.err, a.info = "", ""
	a.fl.begin(path, back)
	a.view, a.detailFocus = viewFileLog, false
	load := a.loadFileLog()
	return tea.Batch(a.syncDetail(true), load)
}

// pickCommitFile reads the files of a commit in a Cmd (answered by
// commitFilesMsg), to ask which one's history to open.
func (a *App) pickCommitFile(hash string) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	a.err, a.info = "", ""
	a.lg.filesSeq++
	seq, g, ctx := a.lg.filesSeq, a.git, a.ctx
	return func() (msg tea.Msg) {
		m := commitFilesMsg{seq: seq, hash: hash}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		m.files, m.err = g.CommitFiles(c, hash)
		return m
	}
}

// onCommitFiles opens the history of the commit's only file, or asks which.
// An answer that arrives after the user moved on is dropped.
func (a *App) onCommitFiles(m commitFilesMsg) tea.Cmd {
	if c, ok := a.lg.selected(); a.view != viewLog || m.seq != a.lg.filesSeq ||
		!ok || c.Hash != m.hash || a.modal != nil || a.pal != nil || a.help {
		return nil
	}
	open := func(i int) tea.Cmd {
		cmd := a.startFileLog(m.files[i].Path, viewLog)
		a.fl.pending = m.hash
		return cmd
	}
	switch {
	case m.err != nil:
		a.err = errLine(m.err)
		return nil
	case len(m.files) == 0:
		a.info = "commit changes no files"
		return nil
	case len(m.files) == 1:
		return open(0)
	}
	items := make([]components.ChoiceItem, len(m.files))
	for i, f := range m.files {
		items[i] = components.ChoiceItem{Label: sanitize(f.Path), Hint: sanitize(f.Status)}
		if f.OldPath != "" {
			items[i].Hint += " from " + sanitize(f.OldPath)
		}
	}
	return a.openChoice("File history of "+shortHash(m.hash), items, open)
}

// loadFileLog reads the history in a Cmd (answered by fileLogMsg). What is on
// screen stays until the new list arrives.
func (a *App) loadFileLog() tea.Cmd {
	v := &a.fl
	v.seq++
	v.loading = true
	a.auto.inflight++
	seq, path, g, ctx := v.seq, v.path, a.git, a.ctx
	return func() (msg tea.Msg) {
		m := fileLogMsg{seq: seq, path: path}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		m.commits, m.err = g.FileLog(c, path, fileLogLimit)
		return m
	}
}

// onFileLog takes a finished history, unless the view was left or shows
// another file.
func (a *App) onFileLog(m fileLogMsg) tea.Cmd {
	v := &a.fl
	if a.view != viewFileLog || m.seq != v.seq || m.path != v.path {
		return nil
	}
	v.loading = false
	v.failed = m.err != nil
	if m.err != nil {
		a.err = errLine(m.err)
		v.clear()
		return a.syncDetail(true)
	}
	v.set(m.commits)
	if v.pending != "" {
		v.list.selectID(v.pending)
		v.pending = ""
	}
	return a.syncDetail(true)
}

// leaveFileLog invalidates any load still running when the view is left.
func (a *App) leaveFileLog() {
	a.fl.seq++
	a.fl.loading = false
	a.fl.blame.seq++
	a.fl.blame.on = false
	if a.info == loadingBlame {
		a.info = ""
	}
}

func (a *App) fileLogKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case a.fl.blame.on:
		return a.blameKey(msg)
	case key.Matches(msg, kBlame):
		return a.startBlame()
	case key.Matches(msg, kEsc) && a.fl.list.filter == "":
		return a.leaveToBack()
	}
	return a.navigate(msg)
}

// leaveToBack returns to the view the history was opened from.
func (a *App) leaveToBack() tea.Cmd {
	cmd := a.setView(a.fl.back)
	// A refresh only reloads the comparison while it is on screen.
	if a.view == viewCompare {
		return tea.Batch(cmd, a.loadCompare(false))
	}
	return cmd
}
