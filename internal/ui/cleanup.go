package ui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Branch cleanup (ADR 0007). `c` in the Branches view scans, in a Cmd, for
// local branches already merged into the default branch (also squash- and
// rebase-merged ones) and branches whose upstream is gone, and opens a
// checklist. Accepting it opens a destructive confirm, which runs one
// mutation that deletes the ticked branches.

// maxConfirmNames is how many branch names the confirm lists before "and N more".
const maxConfirmNames = 8

// branchCount formats "1 branch" / "3 branches".
func branchCount(n int) string {
	if n == 1 {
		return "1 branch"
	}
	return fmt.Sprintf("%d branches", n)
}

// reasonText describes why a candidate is listed. base is already sanitized.
func reasonText(r git.Reason, base string) string {
	switch r {
	case git.ReasonMerged:
		return "merged into " + base
	case git.ReasonEmpty:
		return "same commit as " + base + ", no work of its own"
	case git.ReasonSquashed:
		return "squash- or rebase-merged into " + base
	default:
		return "upstream gone, NOT merged: commits would be lost"
	}
}

// checklistItems builds the rows: merged and squash-merged branches are
// pre-ticked; empty ones (nothing of their own yet) are unticked; gone ones
// that are not merged are unticked and marked risky.
func checklistItems(cands []git.Candidate, base string) []components.ChecklistItem {
	items := make([]components.ChecklistItem, len(cands))
	for i, c := range cands {
		items[i] = components.ChecklistItem{
			Label:   sanitize(c.Name) + "  (" + reasonText(c.Reason, base) + ")",
			Checked: c.Reason == git.ReasonMerged || c.Reason == git.ReasonSquashed,
			Danger:  c.Reason == git.ReasonGone,
		}
	}
	return items
}

// cleanupConfirmText is the confirm for deleting picked. Names are sanitized
// here.
func cleanupConfirmText(picked []git.Candidate) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Delete %s?\n", branchCount(len(picked)))
	unmerged := 0
	for i, c := range picked {
		if c.Reason == git.ReasonGone {
			unmerged++
		}
		if i < maxConfirmNames {
			sb.WriteString("\n  " + sanitize(c.Name))
		}
	}
	if more := len(picked) - maxConfirmNames; more > 0 {
		fmt.Fprintf(&sb, "\n  ...and %d more", more)
	}
	if unmerged > 0 {
		fmt.Fprintf(&sb, "\n\n%d of them %s not merged: commits only on them will be lost.", unmerged, isAre(unmerged))
	}
	return sb.String()
}

// startCleanup handles `c`: scan fresh state for candidates (answered by
// cleanupMsg).
func (a *App) startCleanup() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	a.busy, a.err, a.info = "scanning branches", "", ""
	g, ctx := a.git, a.ctx
	scan := func() (msg tea.Msg) {
		m := cleanupMsg{}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		c, cancel := context.WithTimeout(ctx, localTimeout)
		defer cancel()
		if m.base, m.err = g.DefaultBase(c); m.err != nil {
			return m
		}
		if m.base == "" {
			m.err = git.ErrNoBase
			return m
		}
		var branches []git.Branch
		if branches, m.err = g.ListBranches(c); m.err != nil {
			return m
		}
		m.cands, m.err = g.CleanupCandidates(c, m.base, branches)
		return m
	}
	return tea.Batch(a.spin.Tick, scan)
}

// onCleanup opens the checklist, or says there is nothing to clean up.
func (a *App) onCleanup(m cleanupMsg) tea.Cmd {
	a.busy = ""
	switch {
	case m.err != nil:
		a.err = errLine(m.err)
		return nil
	case len(m.cands) == 0:
		a.info = "nothing to clean up"
		if b := baseName(m.base); b != "" {
			a.info += " (compared with " + sanitize(b) + ")"
		}
		return nil
	case a.modal != nil:
		a.info = "scan finished: press c again" // something else was opened meanwhile
		return nil
	}
	base, cands := sanitize(baseName(m.base)), m.cands
	cl := components.NewChecklist("Clean up branches", checklistItems(cands, base))
	a.modal = &modal{checklist: &cl, acceptSel: func(sel []int) tea.Cmd {
		picked := make([]git.Candidate, 0, len(sel))
		for _, i := range sel {
			if i >= 0 && i < len(cands) {
				picked = append(picked, cands[i])
			}
		}
		if len(picked) == 0 {
			return nil
		}
		return a.confirm(cleanupConfirmText(picked), true, func() tea.Cmd {
			g := a.git
			return a.mutateDeleting("delete "+branchCount(len(picked)), localTimeout, func(ctx context.Context) ([]git.Candidate, error) {
				return g.DeleteBranches(ctx, picked)
			})
		})
	}}
	return nil
}
