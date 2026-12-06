package ui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// Cherry-pick from the Branches view (ADR 0008). `K` scans, in a Cmd, for the
// selected branch's commits that HEAD lacks and opens a checklist. Accepting
// it opens a confirm, which runs one mutation that picks the ticked commits
// onto HEAD, oldest first. The mutation is guarded by the HEAD hash from the
// scan.

const (
	// maxConfirmCommits is how many commits the confirm lists before "and N more".
	maxConfirmCommits = 6
	// maxSubjectWidth cuts long subjects in the checklist and the confirm.
	maxSubjectWidth = 72
)

// pickRefusal says why a cherry-pick from b can't start in this state, or
// returns "" when it can.
func pickRefusal(b git.Branch, st git.Status, op git.Operation) string {
	if b.Current {
		return "can't cherry-pick a branch onto itself"
	}
	return integrateRefusal("cherry-pick", st, op)
}

// clip cuts s to at most n runes, adding an ellipsis.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// pickLabel is the one-line text of a commit. The subject comes from the
// repository, so it is sanitized here.
func pickLabel(c git.Commit) string {
	return sanitize(c.Short) + "  " + clip(sanitize(c.Subject), maxSubjectWidth)
}

// pickTitle is the checklist title.
func pickTitle(branch, head string, scan git.CherryScan) string {
	t := fmt.Sprintf("Cherry-pick from %s onto %s", branch, head)
	if scan.Total > len(scan.Commits) {
		t += fmt.Sprintf(" (newest %d of %d)", len(scan.Commits), scan.Total)
	}
	return t
}

// pickConfirmText is the confirm for picking picked (oldest first) from
// branch onto head. Names are sanitized here.
func pickConfirmText(branch, head string, picked []git.Commit) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Cherry-pick %s from %s onto %s?\n", plural(len(picked), "commit"), sanitize(branch), sanitize(head))
	for i, c := range picked {
		if i == maxConfirmCommits {
			fmt.Fprintf(&sb, "\n  ...and %d more", len(picked)-maxConfirmCommits)
			break
		}
		sb.WriteString("\n  " + pickLabel(c))
	}
	sb.WriteString("\n\nOn a conflict, C continues, S skips the commit and X undoes the whole pick.")
	return sb.String()
}

// startPick handles `K`: run the preflight on the loaded state, then start
// the Cmd that re-checks fresh state and scans for candidates (answered by
// pickMsg).
func (a *App) startPick(b git.Branch) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if a.repoLoaded {
		st := a.repo
		st.Detached = st.Detached || a.br.detached
		if r := pickRefusal(b, st, a.op); r != "" {
			a.err = r
			return nil
		}
	} else if b.Current {
		a.err = pickRefusal(b, git.Status{}, git.OpNone)
		return nil
	}
	a.busy, a.err, a.info = "scanning commits", "", ""
	g, ctx := a.git, a.ctx
	scan := func() (msg tea.Msg) {
		m := pickMsg{branch: b}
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
		if m.refusal = pickRefusal(b, st, op); m.refusal != "" {
			return m
		}
		m.head = st.Branch
		m.scan, m.err = g.CherryCandidates(c, b.Ref)
		return m
	}
	return tea.Batch(a.spin.Tick, scan)
}

// onPick opens the checklist, or says why there is nothing to pick.
func (a *App) onPick(m pickMsg) tea.Cmd {
	a.busy = ""
	switch {
	case m.err != nil:
		a.err = errLine(m.err)
		return a.refresh()
	case m.refusal != "":
		// The fresh state differs from what is on screen; show it.
		a.err = m.refusal
		return a.refresh()
	case len(m.scan.Commits) == 0:
		a.info = "nothing to pick from " + sanitize(m.branch.Name)
		return nil
	case a.modal != nil:
		a.info = "scan finished: press K again" // something else was opened meanwhile
		return nil
	}
	branch, head, scan := m.branch.Name, m.head, m.scan
	items := make([]components.ChecklistItem, len(scan.Commits))
	for i, c := range scan.Commits {
		items[i] = components.ChecklistItem{Label: pickLabel(c)}
	}
	cl := components.NewChecklist(pickTitle(sanitize(branch), headLabel(head), scan), items)
	a.modal = &modal{checklist: &cl, acceptSel: func(sel []int) tea.Cmd {
		picked := make([]git.Commit, 0, len(sel))
		hashes := make([]string, 0, len(sel))
		for _, i := range sel { // ascending, so oldest first
			if i >= 0 && i < len(scan.Commits) {
				picked = append(picked, scan.Commits[i])
				hashes = append(hashes, scan.Commits[i].Hash)
			}
		}
		if len(picked) == 0 {
			return nil
		}
		return a.confirm(pickConfirmText(branch, head, picked), false, func() tea.Cmd {
			g := a.git
			return a.mutate("cherry-pick "+plural(len(picked), "commit"), localTimeout, func(ctx context.Context) error {
				return g.CherryPick(ctx, scan.Head, hashes)
			})
		})
	}}
	return nil
}

// headLabel is the checked-out branch name for messages, "HEAD" if unknown.
func headLabel(name string) string {
	if name == "" {
		return "HEAD"
	}
	return sanitize(name)
}
