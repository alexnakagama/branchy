package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// detailResult is what a loader fetched for the right pane.
type detailResult struct {
	text string
	// diff says the text is a unified diff that should be colored.
	diff bool
	// patch is set for a diff whose hunks can be acted on (Status view); the
	// loader parses it so Update never does.
	patch *git.Patch
}

// detailLoader fetches the content for the right pane.
type detailLoader func(ctx context.Context) (detailResult, error)

// branchesView is the home view state.
type branchesView struct {
	list     listModel
	branches []git.Branch
	head     string
	detached bool
}

func (v *branchesView) set(m branchesMsg) {
	v.branches, v.head, v.detached = m.branches, m.head, m.detached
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
	key := "branch:" + b.Ref + "@" + b.Hash + "/" + head
	load := func(ctx context.Context) (detailResult, error) {
		var sb strings.Builder
		fmt.Fprintf(&sb, "%s  %s\n", b.Name, b.Hash)
		if b.Upstream != "" {
			fmt.Fprintf(&sb, "upstream: %s%s\n", b.Upstream, plainTrack(b))
		}
		if !b.Date.IsZero() {
			fmt.Fprintf(&sb, "%s: %s\n", relTime(b.Date), b.Subject)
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
	case key.Matches(msg, kDelete), key.Matches(msg, kForceDel):
		return a.deleteBranch(b, key.Matches(msg, kForceDel))
	case key.Matches(msg, kMerge):
		if b.Current {
			a.err = "can't merge a branch into itself"
			return nil
		}
		return a.confirm(fmt.Sprintf("Merge %s into %s?", sanitize(b.Name), a.headName()), false, func() tea.Cmd {
			return a.mutate("merge", localTimeout, func(ctx context.Context) error { return a.git.Merge(ctx, b) })
		})
	case key.Matches(msg, kRebase):
		if b.Current {
			a.err = "can't rebase a branch onto itself"
			return nil
		}
		return a.confirm(fmt.Sprintf("Rebase %s onto %s?\nThis rewrites the commits of %s.", a.headName(), sanitize(b.Name), a.headName()), true, func() tea.Cmd {
			return a.mutate("rebase", localTimeout, func(ctx context.Context) error { return a.git.Rebase(ctx, b) })
		})
	}
	return a.navigate(msg)
}

func (a *App) headName() string {
	if a.br.detached || a.br.head == "" {
		return "HEAD"
	}
	return sanitize(a.br.head)
}

// switchTo checks out a branch; a remote branch with a local twin switches to
// the twin, otherwise it creates a tracking branch.
func (a *App) switchTo(b git.Branch) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if b.Current {
		a.info = "already on " + sanitize(b.Name)
		return nil
	}
	if !b.IsRemote() {
		return a.switchMutate("switch to "+sanitize(b.Name), sanitize(b.Name), func(ctx context.Context) error { return a.git.Switch(ctx, b.Name) })
	}
	for _, l := range a.br.branches {
		if !l.IsRemote() && l.Name == b.Short {
			name := l.Name
			return a.switchMutate("switch to "+sanitize(name), sanitize(name), func(ctx context.Context) error { return a.git.Switch(ctx, name) })
		}
	}
	return a.switchMutate("track "+sanitize(b.Name), sanitize(b.Name), func(ctx context.Context) error { return a.git.SwitchTrack(ctx, b) })
}

// switchMutate runs a branch switch and remembers it, so a failure on a dirty
// tree can offer to stash and retry (see opDoneMsg).
func (a *App) switchMutate(label, target string, fn func(context.Context) error) tea.Cmd {
	cmd := a.mutate(label, localTimeout, fn)
	if cmd != nil {
		a.offer = &stashOffer{target: target, retry: fn}
	}
	return cmd
}

func (a *App) deleteBranch(b git.Branch, force bool) tea.Cmd {
	switch {
	case b.IsRemote():
		a.err = "only local branches can be deleted"
		return nil
	case b.Current:
		a.err = "can't delete the checked-out branch"
		return nil
	}
	text := fmt.Sprintf("Delete branch %s?", sanitize(b.Name))
	if force {
		text = fmt.Sprintf("Force delete branch %s?\nCommits only reachable from it will be lost.", sanitize(b.Name))
	}
	return a.confirm(text, true, func() tea.Cmd {
		return a.mutate("delete "+sanitize(b.Name), localTimeout, func(ctx context.Context) error { return a.git.DeleteBranch(ctx, b.Name, force) })
	})
}

// validateName is the cheap, synchronous check run by the prompt; git itself
// validates again before anything is executed.
func validateName(s string) error {
	switch {
	case s == "":
		return errors.New("name is empty")
	case strings.HasPrefix(s, "-"):
		return errors.New("name must not start with '-'")
	case strings.ContainsAny(s, " \t\n"):
		return errors.New("name must not contain spaces")
	}
	return nil
}

// relTime formats a time as a short relative phrase.
func relTime(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < 0:
		return "in the future"
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	case d < 2*365*24*time.Hour:
		return fmt.Sprintf("%d months ago", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%d years ago", int(d.Hours()/24/365))
}
