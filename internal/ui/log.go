package ui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

type logView struct {
	list    listModel
	commits []git.Commit
	cols    []col     // measured by set
	loaded  time.Time // ages are relative to it
	patch   bool      // show the full patch instead of only the stat
}

func (v *logView) set(commits []git.Commit) {
	v.commits = commits
	ids := make([]string, len(commits))
	labels := make([]string, len(commits))
	for i, c := range commits {
		ids[i], labels[i] = c.Hash, c.Short+" "+c.Subject+" "+c.Author
	}
	v.list.set(ids, labels)
	v.loaded = time.Now()
	n := len(commits)
	v.cols = []col{
		{width: widest(n, func(i int) string { return sanitize(commits[i].Short) })},
		{width: widest(n, func(i int) string { return sanitize(commits[i].Subject) }), min: 16, flex: true},
		{width: widest(n, func(i int) string { return initials(commits[i].Author) }), right: true, drop: 1},
		{width: widest(n, func(i int) string { return relSince(commits[i].Date, v.loaded) }), right: true, drop: 2},
	}
}

func (v *logView) selected() (git.Commit, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.commits) {
		return v.commits[i], true
	}
	return git.Commit{}, false
}

func (v *logView) render(w int) string {
	if len(v.commits) == 0 {
		return emptyState(icons.commit, "No commits on HEAD.", "Commit something first.", w, v.list.height)
	}
	if len(v.list.idx) == 0 {
		return noMatch(w, v.list.height)
	}
	widths := columns(w, v.cols)
	return v.list.render(w, func(i int) string {
		c := v.commits[i]
		return joinCells(widths, v.cols, styleDim.Render(sanitize(c.Short)), sanitize(c.Subject),
			styleCyan.Render(initials(c.Author)), styleDim.Render(relSince(c.Date, v.loaded)))
	})
}

// initials abbreviates an author to the first letter of the first and last
// name.
func initials(author string) string {
	words := strings.Fields(sanitize(author))
	if len(words) == 0 {
		return ""
	}
	out := []rune(words[0])[:1]
	if len(words) > 1 {
		out = append(out, []rune(words[len(words)-1])[0])
	}
	return strings.ToUpper(string(out))
}

func (a *App) logDetail() (string, string, detailLoader) {
	c, ok := a.lg.selected()
	if !ok {
		return "", "", nil
	}
	g, patch := a.git, a.lg.patch
	key := "log:" + c.Hash
	if patch {
		key += ":patch"
	}
	return key, sanitize(c.Short), func(ctx context.Context) (detailResult, error) {
		out, err := g.Show(ctx, c.Hash, patch)
		return detailResult{text: out, diff: true}, err
	}
}

func (a *App) logKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, kEnter) {
		a.lg.patch = !a.lg.patch
		return a.syncDetail(true)
	}
	return a.navigate(msg)
}
