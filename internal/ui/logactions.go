package ui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Actions on the commit selected in Log (ADR 0033): `V` reverts it, `K`
// cherry-picks it onto HEAD, `R` resets the current branch to it and `o` checks
// it out detached. The refusals use the loaded state; internal/git checks them
// again. The HEAD that is on screen is captured when the dialog opens, so the
// action is refused if it moved.

const (
	kindRevert = "revert"
	kindPick   = "cherry-pick"
)

// logActRefusal says why the commit with this many parents can't be reverted or
// cherry-picked (kind) in this state, or returns "" when it can.
func logActRefusal(kind string, parents int, st git.Status, op git.Operation) string {
	if r := integrateRefusal(kind, st, op); r != "" {
		return r
	}
	if parents > 1 {
		return "can't " + kind + " a merge commit"
	}
	return ""
}

// commitLabel names a commit in a dialog, sanitized.
func commitLabel(c git.Commit) string {
	return sanitize(c.Short) + " (" + clip(sanitize(c.Subject), 60) + ")"
}

// logAct reverts or cherry-picks (kind) the selected commit after a confirm.
func (a *App) logAct(kind string) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	row, ok := a.lg.selectedRow()
	if !ok {
		return nil
	}
	if !a.repoLoaded {
		a.err = "state is still loading"
		return nil
	}
	st := a.repo
	st.Detached = st.Detached || a.br.detached
	if r := logActRefusal(kind, row.Parents, st, a.op); r != "" {
		a.err = r
		return nil
	}
	head, ok := a.lg.head()
	if !ok {
		a.err = "HEAD is not in the loaded history: press a"
		return nil
	}
	c := row.Commit
	text := fmt.Sprintf("Revert %s on %s?\nA new commit that undoes its changes is added.", commitLabel(c), headLabel(st.Branch))
	if kind == kindPick {
		text = fmt.Sprintf("Cherry-pick %s onto %s?\nIts changes are added as a new commit.", commitLabel(c), headLabel(st.Branch))
	}
	spec := confirmSpec{title: "Revert", yes: "Revert " + c.Short, body: dialogBody{dText(text)}}
	if kind == kindPick {
		spec.title, spec.yes = "Cherry-pick", "Cherry-pick "+c.Short
	}
	return a.confirmDialog(spec, func() tea.Cmd {
		g := a.git
		return a.mutate(kind+" "+sanitize(c.Short), localTimeout, func(ctx context.Context) error {
			if kind == kindRevert {
				return g.Revert(ctx, head, c.Hash)
			}
			return g.CherryPick(ctx, head, []string{c.Hash})
		})
	})
}

// resetModes are the rows of the reset dialog, in order.
var resetModes = []struct {
	mode git.ResetMode
	hint string
}{
	{git.ResetSoft, "move the branch only; the changes stay staged"},
	{git.ResetMixed, "move the branch and unstage; files are not touched"},
	{git.ResetKeep, "update the files too, keeping uncommitted changes"},
	{git.ResetHard, "update the files too, discarding uncommitted changes"},
}

// resetText is the confirm body of a reset of branch to the commit label, both
// already sanitized. dirty says there are uncommitted changes to tracked files.
// The card says what the mode does to the index and the files.
func resetText(mode git.ResetMode, branch, label string, dirty bool) dialogBody {
	index, files := kv("index", "reset to the commit"), kv("files", "unchanged")
	var effect string
	switch mode {
	case git.ResetSoft:
		index = kv("index", "unchanged")
		effect = "The index and the files stay as they are."
	case git.ResetMixed:
		effect = "The files stay as they are; nothing stays staged."
	case git.ResetKeep:
		files = kv("files", "updated, uncommitted changes kept")
		effect = "Uncommitted changes are kept; git refuses if the reset would overwrite them."
	case git.ResetHard:
		files = kv("files", "updated to match the commit")
		effect = "The files are made to match the commit."
		if dirty {
			files = kvRow{key: "files", val: []piece{{"updated, uncommitted changes discarded", styleRed}}}
			effect = "This DISCARDS uncommitted changes, staged ones included. They can't be recovered."
		}
	}
	return dialogBody{
		dText(fmt.Sprintf("Reset %s to %s (%s)?", branch, label, mode)),
		dCard(kv("mode", string(mode)), index, files),
		dText(effect + "\nIf commits leave the branch, the old tip stays in Reflog."),
	}
}

// logReset asks for a mode, then confirms and resets the current branch to the
// selected commit.
func (a *App) logReset() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	c, ok := a.lg.selected()
	if !ok {
		return nil
	}
	switch {
	case !a.repoLoaded:
		a.err = "state is still loading"
	case a.op != git.OpNone:
		a.err = fmt.Sprintf("a %s is in progress: finish or abort it first", a.op)
	case a.repo.Detached || a.br.detached:
		a.err = "HEAD is detached: switch to a branch first"
	case a.repo.Initial:
		a.err = "needs at least one commit"
	default:
		head, ok := a.lg.head()
		if !ok {
			a.err = "HEAD is not in the loaded history: press a"
			return nil
		}
		branch, dirty := a.repo.Branch, a.repo.HasTrackedChanges()
		items := make([]components.ChoiceItem, len(resetModes))
		for i, m := range resetModes {
			items[i] = components.ChoiceItem{Label: string(m.mode), Hint: m.hint}
		}
		title := fmt.Sprintf("Reset %s to %s", sanitize(branch), sanitize(c.Short))
		return a.openChoice(title, items, func(i int) tea.Cmd {
			mode := resetModes[i].mode
			spec := confirmSpec{
				title: "Reset branch", yes: fmt.Sprintf("Reset %s (%s)", branch, mode),
				kind: components.KindWarn, body: resetText(mode, sanitize(branch), commitLabel(c), dirty),
				focusCancel: true, // every mode moves the branch
			}
			if mode == git.ResetHard {
				spec.kind = components.KindDanger
			}
			return a.confirmDialog(spec, func() tea.Cmd {
				g := a.git
				return a.mutate("reset "+sanitize(branch), localTimeout, func(ctx context.Context) error {
					return g.Reset(ctx, mode, branch, head, c.Hash)
				})
			})
		})
	}
	return nil
}

// logCheckout checks out the selected commit with a detached HEAD, after a
// confirm.
func (a *App) logCheckout() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	c, ok := a.lg.selected()
	if !ok {
		return nil
	}
	if a.op != git.OpNone {
		a.err = fmt.Sprintf("a %s is in progress: finish or abort it first", a.op)
		return nil
	}
	text := fmt.Sprintf("Check out %s?\nHEAD will be detached: it is on no branch, and new commits are easy to lose unless you create one for them (n).", commitLabel(c))
	spec := confirmSpec{title: "Check out commit", yes: "Check out " + c.Short, body: dialogBody{dText(text)}}
	return a.confirmDialog(spec, func() tea.Cmd {
		g := a.git
		return a.mutate("checkout "+sanitize(c.Short), localTimeout, func(ctx context.Context) error {
			return g.CheckoutDetached(ctx, c.Hash)
		})
	})
}
