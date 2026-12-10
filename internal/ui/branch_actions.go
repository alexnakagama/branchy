package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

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
		if a.refuseElsewhere(b) {
			return nil
		}
		return a.switchMutate("switch to "+sanitize(b.Name), sanitize(b.Name), func(ctx context.Context) error { return a.git.Switch(ctx, b.Name) })
	}
	if l, ok := a.br.localTwin(b); ok {
		if l.Current {
			a.info = "already on " + sanitize(l.Name)
			return nil
		}
		if a.refuseElsewhere(l) {
			return nil
		}
		name := l.Name
		return a.switchMutate("switch to "+sanitize(name), sanitize(name), func(ctx context.Context) error { return a.git.Switch(ctx, name) })
	}
	return a.switchMutate("track "+sanitize(b.Name), sanitize(b.Name), func(ctx context.Context) error { return a.git.SwitchTrack(ctx, b) })
}

// localTwin returns the local branch named like the remote branch b.
func (v *branchesView) localTwin(b git.Branch) (git.Branch, bool) {
	for _, l := range v.branches {
		if !l.IsRemote() && l.Name == b.Short {
			return l, true
		}
	}
	return git.Branch{}, false
}

// refuseElsewhere refuses (and says why) an action git can't do on a branch
// that another worktree has checked out. It uses the loaded state; git checks
// again when it runs.
func (a *App) refuseElsewhere(b git.Branch) bool {
	if !b.Elsewhere() {
		return false
	}
	a.err = sanitize(b.Name + " is checked out in " + b.Worktree)
	return true
}

// switchMutate runs a branch switch and remembers it, so a failure on a dirty
// tree can offer to stash and retry (see opDoneMsg).
func (a *App) switchMutate(label, target string, fn func(context.Context) error) tea.Cmd {
	cmd := a.mutate(label, localTimeout, fn)
	if cmd != nil {
		a.sh.offer = &stashOffer{target: target, retry: fn}
	}
	return cmd
}

func (a *App) deleteBranch(b git.Branch, force bool) tea.Cmd {
	switch {
	case b.IsRemote() && force:
		a.err = "force delete is local only; d deletes a remote branch"
		return nil
	case b.IsRemote():
		return a.deleteRemoteBranch(b)
	case b.Current:
		a.err = "can't delete the checked-out branch"
		return nil
	case a.refuseElsewhere(b):
		return nil
	}
	text := fmt.Sprintf("Delete branch %s?", sanitize(b.Name))
	if force {
		text = fmt.Sprintf("Force delete branch %s?\nCommits only reachable from it will be lost.", sanitize(b.Name))
	}
	spec := confirmSpec{title: "Delete branch", yes: "Delete " + b.Name, kind: components.KindDanger,
		body: dialogBody{dText(text), dCard(kv("branch", b.Name), kv("commit", b.Hash))}}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutateDeleting("delete "+sanitize(b.Name), localTimeout, func(ctx context.Context) ([]git.Candidate, error) {
			hash, err := a.git.DeleteBranch(ctx, b.Name, force)
			if err != nil {
				return nil, err
			}
			return []git.Candidate{{Name: b.Name, Hash: hash}}, nil
		})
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
