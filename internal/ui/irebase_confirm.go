package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// rebaseConfirmText describes running steps on scan. steps must be valid.
func rebaseConfirmText(scan git.RebaseScan, steps []git.RebaseStep) dialogBody {
	first := max(scan.FirstChanged(steps), 0)
	rewritten, pushed := scan.Commits[first:], 0
	for _, c := range rewritten {
		if scan.Pushed[c.Hash] {
			pushed++
		}
	}
	var dropped, melded, reworded int
	for _, s := range steps {
		switch {
		case s.Action == git.ActionDrop:
			dropped++
		case s.Action == git.ActionSquash || s.Action == git.ActionFixup:
			melded++
		case s.Message != "":
			reworded++
		}
	}
	head := sanitize(scan.Branch)
	text := fmt.Sprintf("Rewrite %s of %s?", plural(len(rewritten), "commit"), head)
	var what []string
	for _, w := range []struct {
		n    int
		verb string
	}{{dropped, "dropped"}, {melded, "squashed"}, {reworded, "reworded"}} {
		if w.n > 0 {
			what = append(what, fmt.Sprintf("%d %s", w.n, w.verb))
		}
	}
	if len(what) > 0 {
		text += "\n" + strings.Join(what, ", ") + "."
	}
	if pushed > 0 {
		text += fmt.Sprintf("\n%s of %s %s already pushed: you will need a force push (F).",
			plural(pushed, "commit"), head, isAre(pushed))
	}
	body := dialogBody{dText(text)}
	if pushed > 0 {
		body = append(body, dPills("force push needed"))
	}
	return append(body, dText(fmt.Sprintf("Undo: in Reflog (5), select %s and press R.", shortHash(scan.Head))))
}

// confirmRebase handles `enter`: refuse an unusable plan, keeping it on
// screen, else confirm and run it. The state of the repository is checked by
// the run itself, which changes nothing when it refuses.
func (a *App) confirmRebase() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	scan, steps := a.rb.scan, slices.Clone(a.rb.steps)
	if err := scan.Validate(steps); err != nil {
		if errors.Is(err, git.ErrNothingToChange) {
			a.info = err.Error()
		} else {
			a.err = errLine(err)
		}
		return nil
	}
	n := len(scan.Commits) - max(scan.FirstChanged(steps), 0)
	spec := confirmSpec{title: "Interactive rebase", yes: "Rewrite " + plural(n, "commit"), kind: components.KindDanger,
		body: rebaseConfirmText(scan, steps)}
	return a.confirmDialog(spec, func() tea.Cmd {
		g := a.git
		run := a.mutate("rebase", rebaseTimeout, func(ctx context.Context) error {
			return g.InteractiveRebase(ctx, scan, steps)
		})
		// The view and the plan stay until the result says git started.
		a.rb.running = run != nil
		return run
	})
}

// finishRebase leaves the view once a run rewrote the branch or stopped
// half-way. A run that changed nothing keeps the plan and typed messages. A
// fixup has neither, and a failed one may have committed, so it always goes
// back to Status.
func (a *App) finishRebase(err error) tea.Cmd {
	if !a.rb.running {
		return nil
	}
	a.rb.running = false
	back := viewBranches
	var stopped *git.RebaseStoppedError
	switch {
	case a.rb.fixup:
		back = viewStatus
	case err != nil && !errors.As(err, &stopped):
		return nil
	}
	a.rb.steps, a.rb.scan.Commits = nil, nil // used, so leaving discards nothing
	return a.setView(back)
}
