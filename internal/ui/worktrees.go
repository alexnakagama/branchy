package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

type worktreesView struct {
	list      listModel
	worktrees []git.Worktree
	cols      []col // measured by set
}

func (v *worktreesView) set(worktrees []git.Worktree) {
	v.worktrees = worktrees
	ids := make([]string, len(worktrees))
	labels := make([]string, len(worktrees))
	for i, w := range worktrees {
		ids[i], labels[i] = w.Path, w.Path+" "+w.Branch
	}
	v.list.set(ids, labels)
	n := len(worktrees)
	v.cols = []col{
		{width: 1},
		{width: widest(n, func(i int) string { return worktreeDir(worktrees[i]) }), min: 12},
		{width: widest(n, func(i int) string { return worktreeHead(worktrees[i]) + worktreeTags(worktrees[i]) }), min: 14, flex: true},
	}
}

// worktreeDir is the directory name of a worktree: with what it holds it fits
// a narrow pane, and the full path is in the detail pane.
func worktreeDir(w git.Worktree) string { return sanitize(filepath.Base(w.Path)) }

func (v *worktreesView) selected() (git.Worktree, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.worktrees) {
		return v.worktrees[i], true
	}
	return git.Worktree{}, false
}

// worktreeHead says what a worktree has checked out.
func worktreeHead(w git.Worktree) string {
	switch {
	case w.Bare:
		return "bare"
	case w.Branch != "":
		return sanitize(w.Branch)
	}
	return "detached " + shortHash(w.Head)
}

// worktreeTags are the marker pills of a row, each led by a space.
func worktreeTags(w git.Worktree) string {
	var s string
	for _, t := range []struct {
		on                bool
		name              string
		plain, body, edge lipgloss.Style
	}{
		{w.Main, "main", styleRefHead, styleChipHead, styleChipEdgeHead},
		{w.Current, "current", styleRefLocal, styleChipLocal, styleChipEdgeLocal},
		{w.Locked, "locked", styleYellow, styleChipBehind, styleChipEdgeBehind},
		{w.Prunable, "prunable", styleBadgeGone, styleChipGone, styleChipEdgeGone},
	} {
		if t.on {
			s += " " + pill(t.name, t.plain, t.body, t.edge)
		}
	}
	return s
}

func (v *worktreesView) render(w int) string {
	if len(v.worktrees) == 0 {
		return emptyState(icons.worktree, "No worktrees.", "w on a branch adds one", w, v.list.height)
	}
	if len(v.list.idx) == 0 {
		return noMatch(w, v.list.height)
	}
	widths := columns(w, v.cols)
	return v.list.render(w, func(i int) string {
		t := v.worktrees[i]
		icon, name, head := styleDim.Render(icons.worktree), worktreeDir(t), styleGreen.Render(worktreeHead(t))
		if t.Branch == "" && !t.Bare {
			head = styleDim.Render(worktreeHead(t))
		}
		if t.Prunable {
			name, head = styleDim.Render(name), styleDim.Render(worktreeHead(t))
		}
		return joinCells(widths, v.cols, icon, name, head+worktreeTags(t))
	})
}

func (a *App) onWorktrees(m worktreesMsg) tea.Cmd {
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		// A partial list only warns: it must not hide why an operation failed.
		if m.worktrees == nil {
			a.err = errLine(m.err)
			return nil
		}
		if a.err == "" {
			a.err = errLine(m.err)
		}
	}
	a.wt.set(m.worktrees)
	if a.view == viewWorktrees {
		return a.syncDetail(true)
	}
	return nil
}

func (a *App) worktreeDetail() (string, string, detailLoader) {
	w, ok := a.wt.selected()
	if !ok {
		return "", "", nil
	}
	g := a.git
	key := fmt.Sprintf("worktree:%s@%s/%s%s", w.Path, w.Head, w.Branch, worktreeTags(w))
	return key, sanitize(filepath.Base(w.Path)), func(ctx context.Context) (detailResult, error) {
		res := detailResult{head: worktreeSummary(w)}
		// An unborn branch has an all-zero HEAD and no commits to show.
		if strings.Trim(w.Head, "0") == "" {
			return res, nil
		}
		commits, err := g.ListCommits(ctx, w.Head, 50)
		if err != nil {
			return detailResult{}, err
		}
		card := res.head
		res.head = func(width int) []string {
			return append(card(width), branchCommits("Recent commits", commits, time.Now(), width)...)
		}
		return res, nil
	}
}

// worktreeSummary draws the card of a worktree: where it is, what it has
// checked out (a branch as a pill) and its markers.
func worktreeSummary(w git.Worktree) func(width int) []string {
	return func(width int) []string {
		rows := []kvRow{
			{key: "path", val: []piece{{text: w.Path}}, path: true},
			{key: "head", val: []piece{{worktreeHead(w), styleDim}}},
		}
		tags := strings.TrimSpace(worktreeTags(w))
		if tags != "" {
			rows = append(rows, kvRow{key: "state"})
		}
		out := kvBlock(rows, width)
		keyW := maxKeyWidth(rows)
		if w.Branch != "" && !w.Bare {
			name := branchPill(w.Branch)
			if w.Current {
				name = pill(sanitize(w.Branch), styleRefHead, styleChipHead, styleChipEdgeHead)
			}
			out[1] = kvLine("head", keyW, name, width)
		}
		if tags != "" {
			out[2] = kvLine("state", keyW, tags, width)
		}
		return append(out, "")
	}
}

func (a *App) worktreesKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, kPrune):
		return a.pruneWorktrees()
	case key.Matches(msg, kDelete):
		if w, ok := a.wt.selected(); ok {
			return a.removeWorktree(w)
		}
		return nil
	}
	return a.navigate(msg)
}

// clipPath is a path for a confirm: sanitized and, when long, cut at the front
// so the end that tells worktrees apart and the buttons stay on screen.
func clipPath(p string) string {
	const limit = 90
	r := []rune(sanitize(p))
	if len(r) > limit {
		return "…" + string(r[len(r)-limit:])
	}
	return string(r)
}

// removeWorktree confirms, then removes a worktree. The refusals use the
// loaded state; internal/git checks them again, along with the files in it.
func (a *App) removeWorktree(w git.Worktree) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	switch {
	case w.Main:
		a.err = "the main worktree can't be removed"
	case w.Current:
		a.err = "branchy is running in this worktree"
	case w.Locked:
		a.err = "the worktree is locked; unlock it with git first"
	case w.Prunable:
		a.err = "the directory is gone; press c to prune"
	default:
		path, name := w.Path, sanitize(filepath.Base(w.Path))
		text := fmt.Sprintf("Remove worktree %s?\nThe directory is deleted, including ignored files (.env, build output).", clipPath(path))
		if w.Detached {
			text += "\nIts HEAD is detached: commits on no branch are lost."
		} else {
			text += fmt.Sprintf("\nThe branch %s is kept.", sanitize(w.Branch))
		}
		return a.confirm(text, true, func() tea.Cmd {
			return a.mutate("remove worktree "+name, localTimeout, func(ctx context.Context) error {
				return a.git.RemoveWorktree(ctx, w)
			})
		})
	}
	return nil
}

func (a *App) pruneWorktrees() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	var paths, gone []string
	for _, w := range a.wt.worktrees {
		if w.Prunable {
			paths = append(paths, w.Path)
			gone = append(gone, clipPath(w.Path))
		}
	}
	if len(gone) == 0 {
		a.info = "nothing to prune"
		return nil
	}
	const shown = 3 // the confirm has to fit the smallest terminal
	if n := len(gone); n > shown {
		gone = append(gone[:shown], fmt.Sprintf("and %d more", n-shown))
	}
	text := "Forget the worktrees whose directory is gone?\n" + strings.Join(gone, "\n") +
		"\nCommits only a detached HEAD there reached are lost."
	return a.confirm(text, true, func() tea.Cmd {
		return a.mutate("prune worktrees", localTimeout, func(ctx context.Context) error {
			return a.git.PruneWorktrees(ctx, paths)
		})
	})
}

// worktreeDefaultPath suggests a sibling of the repository named after it and
// the branch.
func worktreeDefaultPath(root, branch string) string {
	return sanitize("../" + filepath.Base(root) + "-" + strings.ReplaceAll(branch, "/", "-"))
}

// startWorktree asks where to put a new worktree for b. Like switching, a
// remote branch uses its local twin, or creates one that tracks it. Nothing
// existing changes, so there is no confirm.
func (a *App) startWorktree(b git.Branch) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if b.IsRemote() {
		if l, ok := a.br.localTwin(b); ok {
			b = l
		}
	}
	if b.Current {
		a.err = sanitize(b.Name) + " is checked out here"
		return nil
	}
	if a.refuseElsewhere(b) {
		return nil
	}
	root, branch := a.root, b.Name
	if b.IsRemote() {
		branch = b.Short
	}
	validate := func(path string) error {
		if _, err := git.ResolveWorktreePath(root, path); err != nil {
			// The error is shown in the modal and may quote the path.
			return errors.New(sanitize(err.Error()))
		}
		return nil
	}
	title := "New worktree for " + sanitize(branch) + " at"
	return a.openPrompt(title, worktreeDefaultPath(root, branch), validate, func(path string) tea.Cmd {
		return a.mutate("add worktree for "+sanitize(branch), localTimeout, func(ctx context.Context) error {
			return a.git.AddWorktree(ctx, path, b)
		})
	})
}
