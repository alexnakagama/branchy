package ui

import (
	"context"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

type logView struct {
	list    listModel
	commits []git.Commit
	patch   bool // show the full patch instead of only the stat
}

func (v *logView) set(commits []git.Commit) {
	v.commits = commits
	ids := make([]string, len(commits))
	labels := make([]string, len(commits))
	for i, c := range commits {
		ids[i], labels[i] = c.Hash, c.Short+" "+c.Subject+" "+c.Author
	}
	v.list.set(ids, labels)
}

func (v *logView) selected() (git.Commit, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.commits) {
		return v.commits[i], true
	}
	return git.Commit{}, false
}

func (v *logView) render(w int) string {
	if len(v.commits) == 0 {
		return styleDim.Render("No commits on HEAD.")
	}
	if len(v.list.idx) == 0 {
		return styleDim.Render("No match.")
	}
	return v.list.render(w, func(i int) (string, string) {
		c := v.commits[i]
		subj := sanitize(c.Subject)
		return c.Short + " " + subj, styleYellow.Render(c.Short) + " " + subj
	})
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
