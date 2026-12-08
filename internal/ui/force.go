package ui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

// Force push (`F`): preview in a Cmd, then a destructive confirm that lists
// what the remote loses. The push carries out exactly that preview.

// maxForceRows caps the commits listed on each side of the confirm.
const maxForceRows = 5

func (a *App) startForcePush() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	a.busy, a.err, a.info = "checking force push", "", ""
	g, ctx := a.git, a.ctx
	return tea.Batch(a.spin.Tick, func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = forcePreviewMsg{err: fmt.Errorf("internal error: %v", r)}
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		plan, err := g.ForcePreview(c)
		return forcePreviewMsg{plan: plan, err: err}
	})
}

func (a *App) onForcePreview(m forcePreviewMsg) tea.Cmd {
	a.busy = ""
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	plan := m.plan
	if plan.UpToDate() {
		a.info = "already up to date with " + sanitize(strings.TrimPrefix(plan.Tracking, "refs/remotes/"))
		return nil
	}
	a.help = false
	return a.confirm(forceText(plan, a.width, a.height), true, func() tea.Cmd {
		return a.mutateInfo("force push", remoteTimeout, func(ctx context.Context) (string, error) {
			return a.git.ForcePush(ctx, plan)
		})
	})
}

// forceText is the confirm for a force push, cut to fit the screen. The branch
// and the target are wrapped, never cut short, since they say what is about to
// be destroyed; commit lines are cut to the dialog's width and the lists to its
// height. What is overwritten comes first and keeps its rows longest.
func forceText(p git.ForcePlan, width, height int) string {
	w := min(max(width-8, 24), 64)
	rows := max(1, min((height-14)/2, maxForceRows))
	target := sanitize(strings.TrimPrefix(p.Tracking, "refs/remotes/"))
	lines := append(wrapName("Force push "+sanitize(p.Branch), w), wrapName("to "+target+"?", w)...)
	title := len(lines)
	// Wrapped names on a short screen leave no room for "…and N more"; the
	// heading above each list already gives the total.
	cramped := title > 2 && height < 18
	list := func(commits []git.Commit, total, n int) {
		n = min(n, len(commits))
		for _, c := range commits[:n] {
			lines = append(lines, fmt.Sprintf("  %s %s: %s", c.Short, sanitize(c.Author), sanitize(c.Subject)))
		}
		if total > n && n > 0 && !cramped {
			lines = append(lines, fmt.Sprintf("  …and %d more", total-n))
		}
	}
	if p.OverwrittenTotal == 0 {
		lines = append(lines, "Nothing on the remote is overwritten.")
	} else {
		lines = append(lines, fmt.Sprintf("OVERWRITES %s on the remote:", plural(p.OverwrittenTotal, "commit")))
		list(p.Overwritten, p.OverwrittenTotal, rows)
	}
	lines = append(lines, fmt.Sprintf("Sends %s:", plural(p.OutgoingTotal, "commit")))
	// A short screen keeps only the count of what is sent.
	if height >= 18 || p.OverwrittenTotal == 0 {
		list(p.Outgoing, p.OutgoingTotal, rows)
	}
	for i := title; i < len(lines); i++ {
		lines[i] = fit(lines[i], w)
	}
	return strings.Join(lines, "\n")
}

// wrapName breaks s into lines of w cells. A name too long for two lines loses
// its middle, keeping both ends, which are what tells branches apart.
func wrapName(s string, w int) []string {
	if n := ansi.StringWidth(s); n > 2*w {
		s = ansi.Truncate(s, w, "…") + ansi.TruncateLeft(s, n-w+1, "")
	}
	return strings.Split(ansi.Hardwrap(s, w, true), "\n")
}
