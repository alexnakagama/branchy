package ui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

type stashView struct {
	list    listModel
	stashes []git.Stash
	// offer is the branch switch that is running, kept so a failure on a
	// dirty tree can offer "stash and switch".
	offer *stashOffer
	// pendingOffer is a failed switch waiting for the fresh status that
	// decides whether to offer "stash and switch".
	pendingOffer *stashOffer
}

func (v *stashView) set(stashes []git.Stash) {
	v.stashes = stashes
	ids := make([]string, len(stashes))
	labels := make([]string, len(stashes))
	for i, s := range stashes {
		// Identical state stashed twice in one second gives the same hash; keep
		// list ids unique so selection and filtering stay sane.
		ids[i], labels[i] = fmt.Sprintf("%s#%d", s.Hash, i), s.Branch+" "+s.Message
	}
	v.list.set(ids, labels)
}

func (v *stashView) selected() (git.Stash, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.stashes) {
		return v.stashes[i], true
	}
	return git.Stash{}, false
}

func (v *stashView) render(w int) string {
	if len(v.stashes) == 0 {
		return styleDim.Render("No stashes.")
	}
	if len(v.list.idx) == 0 {
		return styleDim.Render("No match.")
	}
	return v.list.render(w, func(i int) (string, string) {
		s := v.stashes[i]
		// The number is the position at load time, for orientation only; every
		// action addresses the stash by hash.
		num := fmt.Sprintf("{%d} ", i)
		msg := sanitize(s.Message)
		if s.Branch == "" {
			return num + msg, styleDim.Render(num) + msg
		}
		br := sanitize(s.Branch)
		return num + br + ": " + msg, styleDim.Render(num) + styleGreen.Render(br) + ": " + msg
	})
}

// stashLabel names a stash in prompts and confirmations.
func stashLabel(s git.Stash) string {
	msg := sanitize(s.Message)
	if r := []rune(msg); len(r) > 60 {
		msg = string(r[:60]) + "…"
	}
	return fmt.Sprintf("%s (%s)", sanitize(s.Short), msg)
}

func (a *App) stashDetail() (string, string, detailLoader) {
	s, ok := a.sh.selected()
	if !ok {
		return "", "", nil
	}
	g := a.git
	key := "stash:" + s.Hash
	return key, "stash " + sanitize(s.Short), func(ctx context.Context) (detailResult, error) {
		out, err := g.StashShow(ctx, s.Hash)
		if err != nil {
			return detailResult{}, err
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "  %s\n", sanitize(s.Message))
		if s.Branch != "" {
			fmt.Fprintf(&sb, "  on %s, %s\n", sanitize(s.Branch), relTime(s.Date))
		}
		sb.WriteString("\n")
		if out == "" {
			out = "  (no changes)"
		}
		sb.WriteString(out)
		return detailResult{text: sb.String(), diff: true}, nil
	}
}

func (a *App) stashKey(msg tea.KeyPressMsg) tea.Cmd {
	s, ok := a.sh.selected()
	switch {
	case key.Matches(msg, kStash):
		return a.startStash()
	case !ok:
		return a.navigate(msg)
	case key.Matches(msg, kEnter):
		return a.mutate("apply "+sanitize(s.Short), localTimeout, func(ctx context.Context) error { return a.git.StashApply(ctx, s.Hash) })
	case key.Matches(msg, kPop):
		return a.mutate("pop "+sanitize(s.Short), localTimeout, func(ctx context.Context) error { return a.git.StashPop(ctx, s.Hash) })
	case key.Matches(msg, kDelete):
		return a.confirm("Drop stash "+stashLabel(s)+"?\nIts changes are lost; this cannot be undone from branchy.", true, func() tea.Cmd {
			return a.mutate("drop "+sanitize(s.Short), localTimeout, func(ctx context.Context) error { return a.git.StashDrop(ctx, s.Hash) })
		})
	}
	return a.navigate(msg)
}

// startStash asks for an optional message, then stashes everything.
func (a *App) startStash() tea.Cmd {
	return a.openPrompt("Stash all changes (optional message)", "", func(s string) error { return git.ValidateStashMessage(s) }, func(msg string) tea.Cmd {
		return a.mutate("stash", localTimeout, func(ctx context.Context) error { return a.git.StashPush(ctx, msg) })
	})
}

// stashOffer remembers a branch switch that is running, so that if it fails
// on a dirty tree the user can be offered to stash and retry.
type stashOffer struct {
	target string
	retry  func(context.Context) error
}

// dirty reports whether the last loaded status has local changes that a
// stash could set aside. It never looks at git's error text.
func (a *App) dirty() bool {
	return a.repoLoaded && len(a.repo.Files) > 0 && !a.repo.HasConflict && a.op == git.OpNone && !a.repo.Initial
}

// offerStashAndSwitch asks whether to stash and retry the failed switch.
func (a *App) offerStashAndSwitch(o *stashOffer) tea.Cmd {
	return a.confirm("Switching to "+o.target+" failed.\nStash changes (including untracked files) and switch?\nThe stash is kept; it is never popped automatically.", false, func() tea.Cmd {
		msg := "branchy: before switching to " + o.target
		if r := []rune(msg); len(r) > git.MaxStashMessage {
			msg = string(r[:git.MaxStashMessage])
		}
		if git.ValidateStashMessage(msg) != nil {
			msg = "branchy: before switching branch"
		}
		return a.mutate("stash and switch", localTimeout, func(ctx context.Context) error {
			if err := a.git.StashPush(ctx, msg); err != nil {
				return err
			}
			if err := o.retry(ctx); err != nil {
				return fmt.Errorf("changes are stashed (in the Stash view) but switching failed: %w", err)
			}
			return nil
		})
	})
}
