package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

type section int

const (
	secConflict section = iota
	secStaged
	secUnstaged
	secUntracked
	// secCommitted lists what local commits change that isn't pushed. It is
	// read-only: its rows are not work-tree files.
	secCommitted
)

// pushable reports whether `P` can work: it refuses a detached HEAD and an
// upstream that is gone (git reports no counts for it).
func pushable(st git.Status) bool {
	return !st.Detached && (st.Upstream == "" || st.UpstreamCounted)
}

// committedRefusal answers a work-tree key pressed on a committed row.
func committedRefusal(st git.Status) string {
	if pushable(st) {
		return "already committed; P pushes it"
	}
	return "already committed; this section is read-only"
}

// entry is one row of the status list. A file with both staged and unstaged
// changes appears twice, once per section.
type entry struct {
	// heading is set for a heading row, with n the files under it. Such a row
	// has no file, and the list never selects it.
	heading string
	n       int
	sec     section
	file    git.FileChange // every section but secCommitted
	// change is set only for secCommitted. file stays zero there, so a
	// work-tree action can never be aimed at a committed row.
	change git.ChangedFile
}

// name is the path of the entry's file, whichever section it is in.
func (e entry) name() string {
	if e.heading != "" {
		return ""
	}
	if e.sec == secCommitted {
		return e.change.Path
	}
	return e.file.Path
}

type statusView struct {
	list    listModel
	entries []entry
	cols    []col // measured by set
	initial bool
	up      git.Unpushed // what the secCommitted rows are listed from
	lc      git.LineCounts
	head    git.Status // the branch and upstream, for the summary card
	hunk    hunkState  // hunk mode of the diff pane (hunks.go)
	draft   string     // unfinished commit message (commit.go)
}

func (v *statusView) set(st git.Status, up git.Unpushed, lc git.LineCounts) {
	prev, hadPrev := v.selected()
	v.initial, v.up, v.lc, v.head = st.Initial, up, lc, st
	v.entries = v.entries[:0]
	var files []entry
	for _, sec := range []section{secConflict, secStaged, secUnstaged, secUntracked} {
		files = files[:0]
		for _, f := range st.Files {
			if sectionOf(f, sec) {
				files = append(files, entry{sec: sec, file: f})
			}
		}
		v.addSection(sectionTitle(sec), files)
	}
	worktree := len(v.entries)
	files = files[:0]
	for _, f := range up.Files {
		files = append(files, entry{sec: secCommitted, change: f})
	}
	v.addSection(sectionTitle(secCommitted), files)
	ids := make([]string, len(v.entries))
	labels := make([]string, len(v.entries))
	for i, e := range v.entries {
		if e.heading != "" {
			ids[i] = headingMark + e.heading
			continue
		}
		ids[i] = string(rune('0'+e.sec)) + e.name()
		labels[i] = e.name()
		if e.change.OldPath != "" {
			labels[i] = e.change.OldPath + " " + labels[i]
		}
	}
	v.list.skip = func(i int) bool { return strings.HasPrefix(v.list.ids[i], headingMark) }
	v.list.set(ids, labels)
	// When a work-tree row goes (staged, discarded), the cursor must not slide
	// down onto an unrelated committed file while work-tree rows remain.
	if e, ok := v.selected(); ok && hadPrev && prev.sec != secCommitted && e.sec == secCommitted {
		v.list.selectLast(worktree)
	}
	n := len(v.entries)
	cell := func(i int, f func(entry) string) string {
		if v.entries[i].heading != "" {
			return ""
		}
		return f(v.entries[i])
	}
	v.cols = []col{
		{width: widest(n, func(i int) string { return sanitize(cell(i, entry.code)) })},
		{width: widest(n, func(i int) string { return cell(i, func(e entry) string { return fileIcon(e.name()) }) })},
		{width: widest(n, func(i int) string { return cell(i, entry.path) }), min: 12, flex: true},
		{width: widest(n, func(i int) string { return cell(i, v.counts) }), right: true, drop: 1},
	}
}

// addSection appends a heading and then the rows under it, if there are any.
func (v *statusView) addSection(title string, rows []entry) {
	if len(rows) == 0 {
		return
	}
	v.entries = append(v.entries, entry{heading: title, n: len(rows)})
	v.entries = append(v.entries, rows...)
}

func sectionTitle(sec section) string {
	switch sec {
	case secConflict:
		return "Conflicts"
	case secStaged:
		return "Staged"
	case secUnstaged:
		return "Changes"
	case secCommitted:
		return "Not pushed"
	}
	return "Untracked"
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
	if i := v.list.selected(); i >= 0 && i < len(v.entries) && v.entries[i].heading == "" {
		return v.entries[i], true
	}
	return entry{}, false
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
	case secCommitted:
		return e.change.Status
	}
	return "?"
}

// branchLine is the current branch, what it is ahead and behind, and its
// upstream. The Status card and the commit editor open with it.
func branchLine(h git.Status) string {
	name := "(detached HEAD)"
	if !h.Detached && h.Branch != "" {
		name = h.Branch
	}
	line := styleBold.Render(sanitize(name))
	if h.UpstreamCounted {
		if p := trackPills(h.Ahead, h.Behind); p != "" {
			line += " " + p
		}
	}
	if h.Upstream != "" {
		line += styleDim.Render(" → " + sanitize(h.Upstream))
	}
	return line
}

// header is the summary card drawn above the list: at most three lines, none
// when there is nothing to list. The cursor and the filter never see it.
func (v *statusView) header() []string {
	if len(v.entries) == 0 {
		return nil
	}
	var conflicted, staged, changed, untracked, added, deleted int
	for _, e := range v.entries {
		switch {
		case e.heading != "":
		case e.sec == secConflict:
			conflicted++
		case e.sec == secStaged:
			staged++
			c := v.lc.Staged[e.file.Path]
			added, deleted = added+c.Added, deleted+c.Deleted
		case e.sec == secUnstaged:
			changed++
		case e.sec == secUntracked:
			untracked++
		}
	}
	lines := []string{branchLine(v.head)}
	if staged > 0 {
		lines = append(lines, styleDim.Render("ready to commit: "+plural(staged, "file")+" ")+
			styleGreen.Render(fmt.Sprintf("+%d", added))+" "+styleRed.Render(fmt.Sprintf("−%d", deleted)))
	}
	var parts []string
	if conflicted > 0 {
		parts = append(parts, fmt.Sprintf("%d conflicted", conflicted))
	}
	if changed > 0 {
		parts = append(parts, fmt.Sprintf("%d changed", changed))
	}
	if untracked > 0 {
		parts = append(parts, fmt.Sprintf("%d untracked", untracked))
	}
	if len(parts) > 0 {
		lines = append(lines, styleDim.Render(strings.Join(parts, " · ")))
	}
	return lines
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
		if e.heading != "" {
			return sectionRule(e.heading, e.n, w)
		}
		code := e.codeStyle().Render(sanitize(e.code()))
		if e.sec == secCommitted {
			code = statusStyled(sanitize(e.code()))
		}
		return joinCells(widths, v.cols, code, styledFileIcon(e.name()), fitPath(e.path(), widths[2]), v.counts(e))
	})
}

// codeStyle colors the status letter: conflicts stand out, the rest are plain
// (the section heading says what they are).
func (e entry) codeStyle() lipgloss.Style {
	switch e.sec {
	case secConflict:
		return styleErr
	case secStaged:
		return styleGreen
	case secUnstaged:
		return styleYellow
	}
	return styleDim
}

// path is the entry's file as the list shows it.
func (e entry) path() string {
	if e.sec == secCommitted {
		return fileLabel(e.change)
	}
	if e.file.OrigPath != "" {
		return sanitize(e.file.OrigPath) + " → " + sanitize(e.file.Path)
	}
	return sanitize(e.file.Path)
}

// counts is the added and deleted lines of the entry, else "". Untracked and
// conflicted rows have none.
func (v *statusView) counts(e entry) string {
	switch e.sec {
	case secCommitted:
		return fileCounts(e.change)
	case secStaged:
		if c, ok := v.lc.Staged[e.file.Path]; ok {
			return fileCounts(c)
		}
	case secUnstaged:
		if c, ok := v.lc.Unstaged[e.file.Path]; ok {
			return fileCounts(c)
		}
	}
	return ""
}

// committedDetail shows what the unpushed commits do to one file, between the
// hashes pinned when the list was read.
func (a *App) committedDetail(f git.ChangedFile) (string, string, detailLoader) {
	g, up := a.git, a.st.up
	key := "committed:" + up.MergeBase + ":" + up.TipHash + ":" + f.OldPath + "\x00" + f.Path
	title := "not pushed · " + refName(up.Base) + "..HEAD"
	if !up.ViaUpstream {
		title = "not pushed · (no upstream) vs " + refName(up.Base)
	}
	if up.TotalFiles > len(up.Files) {
		title += fmt.Sprintf(" · first %d of %d files", len(up.Files), up.TotalFiles)
	}
	return key, title, func(ctx context.Context) (detailResult, error) {
		out, err := g.CompareDiff(ctx, up.Comparison, f)
		return detailResult{text: out, diff: true}, err
	}
}

func (a *App) statusDetail() (string, string, detailLoader) {
	e, ok := a.st.selected()
	if !ok {
		return "", "", nil
	}
	if e.sec == secCommitted {
		return a.committedDetail(e.change)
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
	case key.Matches(msg, kFileLog):
		return a.startFileLog(e.name(), viewStatus)
	// Before any case that reads e.file, which a committed row doesn't have.
	case e.sec == secCommitted:
		if key.Matches(msg, kSpace, kDiscard, kOurs, kTheirs, kEdit) {
			a.err, a.info = committedRefusal(a.repo), ""
			return nil
		}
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
			spec := confirmSpec{title: "Mark resolved", yes: "Mark resolved", body: dialogBody{
				dText("Mark " + sanitize(f.Path) + " as resolved?\nIt is staged exactly as it is now, including any conflict markers left in it."),
			}}
			return a.confirmDialog(spec, func() tea.Cmd {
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
	var conflicted []dialogFile
	for _, f := range a.repo.Files {
		if f.Conflict {
			conflicted = append(conflicted, dialogFile{Path: f.Path, Conflict: true})
		}
	}
	spec := confirmSpec{title: "Stage all", yes: "Stage all", kind: components.KindDanger, body: dialogBody{
		dText(fmt.Sprintf("Stage all, including %s?\nEach is marked resolved exactly as it is now, including any conflict markers left in it.",
			plural(n, "conflicted file"))),
		dFiles("", conflicted),
	}}
	return a.confirmDialog(spec, run)
}

func (a *App) discard(f git.FileChange) tea.Cmd {
	if f.Conflict {
		a.err = "resolve the conflict first (O, T or e) before discarding"
		return nil
	}
	spec := confirmSpec{title: "Discard changes", yes: "Discard changes", kind: components.KindDanger}
	text := "Discard all changes to " + sanitize(f.Path) + "?\nThis cannot be undone."
	if f.Untracked() {
		spec.title, spec.yes = "Delete file", "Delete file"
		text = "Delete untracked file " + sanitize(f.Path) + "?\nThis cannot be undone."
	}
	spec.body = dialogBody{dText(text)}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutate("discard", localTimeout, func(ctx context.Context) error { return a.git.Discard(ctx, f) })
	})
}
