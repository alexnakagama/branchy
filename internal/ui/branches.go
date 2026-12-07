package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// branchesView is the home view state.
type branchesView struct {
	list     listModel
	branches []git.Branch
	head     string
	detached bool
	// base and merged drive the `merged` tag (see isMerged); twin is the
	// local branch that mirrors a remote base ("main" for origin/main).
	base   string
	merged map[string]bool
	twin   string
	// remotes are the configured remote names, for the `u` prompt.
	remotes []string
	// askRemote is set while a `P` push runs, which may need a remote chosen.
	askRemote bool
}

func (v *branchesView) set(m branchesMsg) {
	v.branches, v.head, v.detached = m.branches, m.head, m.detached
	v.base, v.merged, v.twin = m.base, m.merged, ""
	v.remotes = m.remotes
	for _, b := range m.branches {
		if b.IsRemote() && b.Ref == m.base {
			v.twin = b.Short
		}
	}
	ids := make([]string, len(m.branches))
	labels := make([]string, len(m.branches))
	for i, b := range m.branches {
		ids[i], labels[i] = b.Ref, b.Name
	}
	v.list.set(ids, labels)
}

func (v *branchesView) selected() (git.Branch, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.branches) {
		return v.branches[i], true
	}
	return git.Branch{}, false
}

// isMerged reports whether b gets the `merged` tag: a local branch, other
// than the checked-out one, the base and the base's twin, that is already
// merged into the base (ADR 0007 rule 3).
func (v *branchesView) isMerged(b git.Branch) bool {
	if b.IsRemote() || b.Current || !v.merged[b.Ref] || b.Ref == v.base {
		return false
	}
	return v.twin == "" || b.Name != v.twin
}

// baseName is the display name of a base ref ("origin/main").
func baseName(base string) string {
	if base == "" {
		return ""
	}
	if rest, ok := strings.CutPrefix(base, "refs/heads/"); ok {
		return rest
	}
	return strings.TrimPrefix(base, "refs/remotes/")
}

func (v *branchesView) render(w int) string {
	if len(v.branches) == 0 {
		return styleDim.Render("No branches yet. Commit something first.")
	}
	if len(v.list.idx) == 0 {
		return styleDim.Render("No match.")
	}
	return v.list.render(w, func(i int) (string, string) {
		b := v.branches[i]
		mark := "  "
		if b.Current {
			mark = "* "
		}
		name := sanitize(b.Name)
		track := plainTrack(b)
		merged := v.isMerged(b)
		if merged {
			track += " merged"
		}
		if b.Elsewhere() {
			track += " wt"
		}
		plain := mark + name + track
		var styled string
		switch {
		case b.Current:
			styled = styleGreen.Render(mark+name) + trackText(b.Ahead, b.Behind)
		case b.IsRemote():
			styled = styleDim.Render(mark + name)
		default:
			styled = mark + name + trackText(b.Ahead, b.Behind)
		}
		if b.Gone {
			styled += styleRed.Render(" gone")
		}
		if merged {
			styled += styleDim.Render(" merged")
		}
		if b.Elsewhere() {
			styled += styleDim.Render(" wt")
		}
		return plain, styled
	})
}

func plainTrack(b git.Branch) string {
	var s string
	if b.Ahead > 0 {
		s += fmt.Sprintf(" ↑%d", b.Ahead)
	}
	if b.Behind > 0 {
		s += fmt.Sprintf(" ↓%d", b.Behind)
	}
	if b.Gone {
		s += " gone"
	}
	return s
}

// branchDetail shows the selected branch's summary and its commits: those in
// HEAD..branch, or the recent history when there are none.
func (a *App) branchDetail() (string, string, detailLoader) {
	b, ok := a.br.selected()
	if !ok {
		return "", "", nil
	}
	g := a.git
	head := a.br.head
	base, merged := baseName(a.br.base), a.br.isMerged(b)
	key := fmt.Sprintf("branch:%s@%s/%s/%s/%t", b.Ref, b.Hash, head, base, merged)
	if b.Elsewhere() {
		key += "/" + b.Worktree
	}
	load := func(ctx context.Context) (detailResult, error) {
		var sb strings.Builder
		fmt.Fprintf(&sb, "%s  %s\n", b.Name, b.Hash)
		if b.Upstream != "" {
			fmt.Fprintf(&sb, "upstream: %s%s\n", b.Upstream, plainTrack(b))
		}
		if !b.Date.IsZero() {
			fmt.Fprintf(&sb, "%s: %s\n", relTime(b.Date), b.Subject)
		}
		if base != "" {
			if merged {
				fmt.Fprintf(&sb, "merged into %s\n", base)
			} else {
				fmt.Fprintf(&sb, "base: %s\n", base)
			}
		}
		if b.Elsewhere() {
			// The path is one line of the pane, whatever it contains.
			fmt.Fprintf(&sb, "Worktree: %s\n", sanitize(b.Worktree))
		}
		sb.WriteString("\n")

		var commits []git.Commit
		heading := "Recent commits"
		if !b.Current {
			var err error
			commits, err = g.ListCommits(ctx, "HEAD.."+b.Ref, 100)
			if err != nil && !errors.Is(err, context.Canceled) {
				// HEAD may be unborn; fall through to the plain log.
				commits = nil
			}
			if len(commits) > 0 {
				heading = "Commits not in HEAD"
			}
		}
		if len(commits) == 0 {
			var err error
			if commits, err = g.ListCommits(ctx, b.Ref, 50); err != nil {
				return detailResult{}, err
			}
		}
		sb.WriteString(heading + "\n")
		for _, c := range commits {
			fmt.Fprintf(&sb, "%s  %-12s %s  %s\n", c.Short, relTime(c.Date), c.Author, c.Subject)
		}
		return detailResult{text: sb.String()}, nil
	}
	return key, sanitize(b.Name), load
}

func (a *App) branchesKey(msg tea.KeyPressMsg) tea.Cmd {
	b, ok := a.br.selected()
	switch {
	case key.Matches(msg, kNew):
		return a.openPrompt("New branch from HEAD", "", validateName, func(name string) tea.Cmd {
			return a.mutate("create "+sanitize(name), localTimeout, func(ctx context.Context) error { return a.git.CreateBranch(ctx, name) })
		})
	case key.Matches(msg, kCleanup):
		return a.startCleanup()
	case !ok:
		return a.navigate(msg)
	case key.Matches(msg, kEnter):
		return a.switchTo(b)
	case key.Matches(msg, kRename):
		if b.IsRemote() {
			a.err = "only local branches can be renamed"
			return nil
		}
		old := b.Name
		return a.openPrompt("Rename "+sanitize(old)+" to", old, validateName, func(name string) tea.Cmd {
			return a.mutate("rename", localTimeout, func(ctx context.Context) error { return a.git.RenameBranch(ctx, old, name) })
		})
	case key.Matches(msg, kUpstream):
		return a.editUpstream(b)
	case key.Matches(msg, kDelete), key.Matches(msg, kForceDel):
		return a.deleteBranch(b, key.Matches(msg, kForceDel))
	case key.Matches(msg, kMerge):
		return a.startIntegrate(kindMerge, b)
	case key.Matches(msg, kRebase):
		return a.startIntegrate(kindRebase, b)
	case key.Matches(msg, kInteractive):
		return a.startRebase(b)
	case key.Matches(msg, kPick):
		return a.startPick(b)
	case key.Matches(msg, kCompare):
		return a.startCompare(b)
	case key.Matches(msg, kWorktree):
		return a.startWorktree(b)
	}
	return a.navigate(msg)
}
