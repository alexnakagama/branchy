package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Merge and rebase from the Branches view (ADR 0006). `m` merges the selected
// branch into HEAD, `b` rebases HEAD onto it. Both run a preflight on the
// loaded state, then re-check fresh state and compute a preview in a Cmd; the
// confirm shows that preview and the mutation refuses if it went stale.

const (
	kindMerge  = "merge"
	kindRebase = "rebase"
)

// opPhrase names an operation with its article, for messages.
func opPhrase(op git.Operation) string {
	if op == git.OpAm {
		return "an am session"
	}
	return "a " + string(op)
}

// integrateRefusal says why a merge or rebase can't start in this state, or
// returns "" when it can. The checks run in the order the user should fix them.
func integrateRefusal(kind string, st git.Status, op git.Operation) string {
	switch {
	case op == git.OpMerge:
		return opPhrase(op) + " is already in progress: C to continue, X to abort"
	case op == git.OpRebase || op == git.OpCherryPick || op == git.OpRevert:
		return opPhrase(op) + " is already in progress: C to continue, S to skip, X to abort"
	case op != git.OpNone:
		return opPhrase(op) + " is already in progress: finish it outside branchy, or X to abort"
	case st.Detached:
		return "HEAD is detached: switch to a branch first"
	case st.Initial:
		return kind + " needs at least one commit"
	case st.HasTrackedChanges():
		return "commit or stash your changes first (s in Status); untracked files are fine"
	}
	return ""
}

// plural formats "1 commit" / "3 commits".
func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// isAre agrees a verb with a count.
func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// previewText is the confirm body for merging target into head (kind merge)
// or rebasing head onto target (kind rebase), and how risky it is. Names are
// sanitized here. in.Incoming must be > 0.
func previewText(kind, head, target string, in git.Integration) (dialogBody, components.Kind) {
	head, target = sanitize(head), sanitize(target)
	incoming := plural(in.Incoming, "commit") + " incoming"
	body := func(text string, pills ...string) dialogBody {
		return dialogBody{dText(text), dPills(pills...)}
	}
	if kind == kindMerge {
		text := fmt.Sprintf("Merge %s into %s?\n", target, head)
		if in.Outgoing == 0 {
			// merge.ff=false in user config can still force a merge commit.
			return body(text+incoming+"; can fast-forward (no merge commit).", "fast-forward"), components.KindNormal
		}
		return body(text+fmt.Sprintf("%s; %s has %s of its own, so a merge commit is created.",
			incoming, head, plural(in.Outgoing, "commit")), "merge commit"), components.KindNormal
	}
	text := fmt.Sprintf("Rebase %s onto %s?\n", head, target)
	if in.Outgoing == 0 {
		return body(text+incoming+"; fast-forward, nothing is rewritten.", "fast-forward"), components.KindNormal
	}
	newOnes := fmt.Sprintf("%d new ones", in.Incoming)
	if in.Incoming == 1 {
		newOnes = "1 new one"
	}
	if in.Replayed > 0 {
		text += fmt.Sprintf("Replays %s of %s on top of %s.", plural(in.Replayed, "commit"), head, newOnes)
	} else {
		text += fmt.Sprintf("Moves %s to %s (%s), replaying none of its commits.", head, target, newOnes)
	}
	if dropped := in.Outgoing - in.Replayed; dropped > 0 {
		text += fmt.Sprintf("\n%s (merges, or changes %s already has) %s dropped.",
			plural(dropped, "commit"), target, isAre(dropped))
	}
	if in.Pushed > 0 {
		text += fmt.Sprintf("\n%s of %s %s already pushed: you will need a force push (F).",
			plural(in.Pushed, "commit"), head, isAre(in.Pushed))
		return body(text, "force push needed"), components.KindDanger
	}
	return dialogBody{dText(text)}, components.KindDanger
}

// startIntegrate runs the preflight for `m`/`b` on b, then starts the Cmd that
// re-checks fresh state and computes the preview (answered by integrateMsg).
func (a *App) startIntegrate(kind string, b git.Branch) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if b.Current {
		if kind == kindMerge {
			a.err = "can't merge a branch into itself"
		} else {
			a.err = "can't rebase a branch onto itself"
		}
		return nil
	}
	if a.repoLoaded {
		st := a.repo
		st.Detached = st.Detached || a.br.detached
		if r := integrateRefusal(kind, st, a.op); r != "" {
			a.err = r
			return nil
		}
	}
	a.busy, a.err, a.info = "checking "+kind, "", ""
	g, ctx := a.git, a.ctx
	check := func() (msg tea.Msg) {
		m := integrateMsg{kind: kind, branch: b}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		st, err := g.Status(c)
		if err != nil {
			m.err = err
			return m
		}
		op, err := g.InProgress(c)
		if err != nil {
			m.err = err
			return m
		}
		if m.refusal = integrateRefusal(kind, st, op); m.refusal != "" {
			return m
		}
		m.head = st.Branch
		m.in, m.err = g.Integration(c, b.Ref)
		return m
	}
	return tea.Batch(a.spin.Tick, check)
}

// onIntegrate shows the preview confirm, or why there is nothing to confirm.
func (a *App) onIntegrate(m integrateMsg) tea.Cmd {
	a.busy = ""
	rejected := a.br.rejected
	a.br.rejected = ""
	if rejected != "" {
		if why := rejectedRefusal(rejected, m); why != "" {
			a.err, a.info = why, ""
			return a.refresh()
		}
		if a.pal != nil { // opened while the preview was loading
			a.err, a.info = rebaseLater(m.branch.Name), ""
			return a.refresh()
		}
	}
	switch {
	case m.err != nil:
		a.err = errLine(m.err)
		return a.refresh()
	case m.refusal != "":
		// The fresh state differs from what is on screen; show it.
		a.err = m.refusal
		return a.refresh()
	case m.in.UpToDate():
		a.info = "already up to date with " + sanitize(m.branch.Name)
		return nil
	}
	b, in, kind := m.branch, m.in, m.kind
	body, risk := previewText(kind, m.head, b.Name, in)
	spec := confirmSpec{title: "Merge", yes: "Merge " + b.Name, kind: risk, body: body}
	if kind == kindRebase {
		spec.title, spec.yes = "Rebase", "Rebase onto "+b.Name
	}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutate(kind+" "+sanitize(b.Name), localTimeout, func(ctx context.Context) error {
			if kind == kindMerge {
				return a.git.Merge(ctx, b, in)
			}
			return a.git.Rebase(ctx, b, in)
		})
	})
}

// continueRefusal says why `C` can't continue the operation in progress, or
// returns "" when it can.
func continueRefusal(st git.Status, op git.Operation) string {
	switch {
	case op == git.OpNone:
		return "nothing to continue"
	case op != git.OpMerge && op != git.OpRebase && op != git.OpCherryPick && op != git.OpRevert:
		return fmt.Sprintf("finish the %s outside branchy, or X to abort", op)
	case st.HasConflict:
		n := conflictCount(st)
		if n == 1 {
			return "1 conflicted file left: resolve it and stage it with space in Status"
		}
		return fmt.Sprintf("%d conflicted files left: resolve them and stage with space in Status", n)
	case op == git.OpRebase:
		for _, f := range st.Files {
			if f.Unstaged() {
				return "stage or discard unstaged changes first"
			}
		}
	}
	return ""
}

// skipRefusal says why `S` can't skip, or returns "" when it can.
func skipRefusal(op git.Operation) string {
	if op != git.OpRebase && op != git.OpCherryPick && op != git.OpRevert {
		return "skip only applies to a rebase, cherry-pick or revert in progress"
	}
	return ""
}

// opTimeout is how long continuing or skipping op may take.
func opTimeout(op git.Operation) time.Duration {
	if op == git.OpRebase {
		return rebaseTimeout
	}
	return localTimeout
}

// continueOp handles `C`: finish the merge, rebase, cherry-pick or revert in progress. It needs no
// confirm: it only commits what the user resolved and staged.
func (a *App) continueOp() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	op := a.op
	if op == git.OpNone {
		a.info = "nothing to continue"
		return nil
	}
	if r := continueRefusal(a.repo, op); r != "" {
		a.err = r
		return nil
	}
	return a.mutate("continue "+string(op), opTimeout(op), func(ctx context.Context) error { return a.git.Continue(ctx, op) })
}

// skipOp handles `S`: drop the commit the rebase, cherry-pick or revert stopped on,
// after a confirm.
func (a *App) skipOp() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	op := a.op
	if r := skipRefusal(op); r != "" {
		a.err = r
		return nil
	}
	text := "Skip the commit being replayed?\nIts changes, including any conflict resolution, are dropped from the rebased branch."
	switch op {
	case git.OpCherryPick:
		text = "Skip the commit being picked?\nIts changes, including any conflict resolution, are dropped; the commits picked before it stay."
	case git.OpRevert:
		text = "Skip the commit being reverted?\nIts revert, including any conflict resolution, is dropped; the reverts made before it stay."
	}
	spec := confirmSpec{title: "Skip commit", yes: "Skip commit", kind: components.KindDanger, body: dialogBody{dText(text)}}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutate("skip", opTimeout(op), func(ctx context.Context) error { return a.git.Skip(ctx, op) })
	})
}

// conflictCount is the number of unmerged files.
func conflictCount(st git.Status) int {
	n := 0
	for _, f := range st.Files {
		if f.Conflict {
			n++
		}
	}
	return n
}

// bannerFor is the warning shown under the header for this state, if any.
func bannerFor(st git.Status, op git.Operation) string {
	name := strings.ToUpper(string(op))
	// What is left to do comes first: a narrow terminal cuts the end.
	left := fmt.Sprintf("%d conflicted, O/T/e/space in Status", conflictCount(st))
	switch op {
	case git.OpMerge:
		if st.HasConflict {
			return " MERGE IN PROGRESS: " + left + ", X to abort "
		}
		return " MERGE READY: no conflicts left, C to continue, X to abort "
	case git.OpRebase:
		if st.HasConflict {
			return " REBASE IN PROGRESS: " + left + ", S skip, X abort "
		}
		return " REBASE READY: no conflicts left, C to continue, S to skip, X to abort "
	case git.OpCherryPick:
		if st.HasConflict {
			return " CHERRY-PICK IN PROGRESS: " + left + ", S skip, X undo all picks "
		}
		return " CHERRY-PICK READY: no conflicts left, C to continue, S to skip, X to undo all picks "
	case git.OpRevert:
		if st.HasConflict {
			return " REVERT IN PROGRESS: " + left + ", S skip, X abort "
		}
		return " REVERT READY: no conflicts left, C to continue, S to skip, X to abort "
	case git.OpNone:
		if st.HasConflict {
			return " CONFLICTS: " + left + " "
		}
		return ""
	}
	return fmt.Sprintf(" %s IN PROGRESS: finish it outside branchy, or X to abort ", name)
}
