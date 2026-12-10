package ui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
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
	spec := confirmSpec{title: "Force push", yes: "Force push", kind: components.KindDanger, body: forceText(plan)}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutateInfo("force push", remoteTimeout, func(ctx context.Context) (string, error) {
			return a.git.ForcePush(ctx, plan)
		})
	})
}

// forceText is the body of the force push confirm. The branch and the target
// are wrapped, never cut short, since they say what is about to be destroyed;
// commit lines are cut to the dialog's width and the lists to its height. What
// is overwritten comes first and keeps its rows longest.
func forceText(p git.ForcePlan) dialogBody {
	branch := sanitize(p.Branch)
	target := sanitize(strings.TrimPrefix(p.Tracking, "refs/remotes/"))
	body := dialogBody{{fixed: func(w int) []string {
		return append(wrapName("Force push "+branch, w), wrapName("to "+target+"?", w)...)
	}}}
	list := func(heading string, commits []git.Commit, total int) dialogBlock {
		shown := make([]git.Commit, min(len(commits), maxForceRows))
		for i := range shown {
			shown[i] = commits[i]
			// Whose work it is matters before it is destroyed.
			shown[i].Subject = commits[i].Author + ": " + commits[i].Subject
		}
		b := dCommits(heading, shown)
		b.total, b.counted = total, true
		return b
	}
	if p.OverwrittenTotal == 0 {
		body = append(body, dText("Nothing on the remote is overwritten."))
	} else {
		heading := fmt.Sprintf("OVERWRITES %s on the remote:", plural(p.OverwrittenTotal, "commit"))
		body = append(body, list(heading, p.Overwritten, p.OverwrittenTotal))
	}
	sent := list(fmt.Sprintf("Sends %s:", plural(p.OutgoingTotal, "commit")), p.Outgoing, p.OutgoingTotal)
	sent.later = p.OverwrittenTotal > 0
	return append(body, sent)
}

// wrapName breaks s into lines of w cells. A name too long for two lines loses
// its middle, keeping both ends, which are what tells branches apart.
func wrapName(s string, w int) []string {
	if n := ansi.StringWidth(s); n > 2*w {
		s = ansi.Truncate(s, w, "…") + ansi.TruncateLeft(s, n-w+1, "")
	}
	return strings.Split(ansi.Hardwrap(s, w, true), "\n")
}
