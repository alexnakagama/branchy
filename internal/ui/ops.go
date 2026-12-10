package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

// mutate runs a mutating git operation off the UI goroutine. Only one runs at
// a time; a second request is refused rather than queued.
func (a *App) mutate(name string, timeout time.Duration, fn func(context.Context) error) tea.Cmd {
	return a.runOp(name, timeout, func(ctx context.Context) opDoneMsg { return opDoneMsg{err: fn(ctx)} })
}

// mutateInfo is mutate for an operation that says what it did: the text is
// shown instead of "name: done" when it succeeds.
func (a *App) mutateInfo(name string, timeout time.Duration, fn func(context.Context) (string, error)) tea.Cmd {
	return a.runOp(name, timeout, func(ctx context.Context) opDoneMsg {
		info, err := fn(ctx)
		return opDoneMsg{info: info, err: err}
	})
}

// mutateDeleting is mutate for an operation that deletes branches: fn returns
// the ones it deleted, which are recorded for the Reflog view.
func (a *App) mutateDeleting(name string, timeout time.Duration, fn func(context.Context) ([]git.Candidate, error)) tea.Cmd {
	return a.runOp(name, timeout, func(ctx context.Context) opDoneMsg {
		deleted, err := fn(ctx)
		return opDoneMsg{deleted: deleted, err: err}
	})
}

// runOp is the shared part of the mutate functions.
func (a *App) runOp(name string, timeout time.Duration, fn func(context.Context) opDoneMsg) tea.Cmd {
	if a.busy != "" {
		a.err = "busy: " + a.busy + " is still running"
		return nil
	}
	a.busy, a.err, a.info = name, "", ""
	ctx := a.ctx
	run := func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = opDoneMsg{name: name, err: fmt.Errorf("internal error: %v", r)}
			}
		}()
		c, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		done := fn(c)
		done.name = name
		return done
	}
	return tea.Batch(a.spin.Tick, run)
}

// guardBusy reports (and shows) whether an operation is already running.
func (a *App) guardBusy() bool {
	if a.busy != "" {
		a.err = "busy: " + a.busy + " is still running"
		return true
	}
	return false
}

func (a *App) abortOp() tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	op := a.op
	if op == git.OpNone {
		a.info = "nothing to abort"
		return nil
	}
	spec := confirmSpec{title: "Abort " + string(op), yes: "Abort " + string(op), kind: components.KindDanger,
		body: dialogBody{dText(fmt.Sprintf("Abort the %s in progress? Work done so far in it is discarded.", op))}}
	return a.confirmDialog(spec, func() tea.Cmd {
		return a.mutate("abort "+string(op), localTimeout, func(ctx context.Context) error { return a.git.Abort(ctx, op) })
	})
}

// errLine condenses an error into one safe, printable line.
func errLine(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out: " + sanitize(err.Error())
	}
	var parts []string
	// git's progress output ("Rebasing (1/1)\r") rewrites a line with \r.
	for _, l := range strings.FieldsFunc(err.Error(), func(r rune) bool { return r == '\n' || r == '\r' }) {
		if l = strings.TrimSpace(l); l != "" {
			parts = append(parts, l)
		}
		if len(parts) == 3 {
			break
		}
	}
	return sanitize(strings.Join(parts, " "))
}

// onOpDone ends a mutating operation. One that talked to a remote may have
// changed the pull requests too.
func (a *App) onOpDone(msg opDoneMsg) tea.Cmd {
	cmd := a.finishOp(msg)
	if usesRemote(msg.name) {
		return tea.Batch(cmd, a.loadPRs())
	}
	return cmd
}

// usesRemote reports whether the operation called name fetched, pulled or pushed.
func usesRemote(name string) bool {
	verb, _, _ := strings.Cut(name, " ")
	return verb == "fetch" || verb == "pull" || verb == "push" || name == "force push"
}

// finishOp clears the operation's state and refreshes: the repository may have
// changed even on failure (conflicts).
func (a *App) finishOp(msg opDoneMsg) tea.Cmd {
	a.busy = ""
	a.dropDetail()
	a.st.hunk.actionDone(msg.err)
	left := a.finishRebase(msg.err)
	a.recordDeleted(msg.deleted)
	offer := a.sh.offer
	a.sh.offer = nil
	a.sh.pendingOffer = nil
	ask := a.br.askRemote
	a.br.askRemote = false
	onto, rejectedBranch := a.br.rebaseOnto, a.br.rejected
	a.br.rebaseOnto, a.br.rejected = "", ""
	if msg.name == opCommit && msg.err == nil {
		a.st.draft = ""
	}
	var amb *git.AmbiguousRemoteError
	if ask && errors.As(msg.err, &amb) && a.modal == nil {
		if a.pal != nil {
			a.err = "nothing pushed: there are several remotes, press P to choose one"
			return tea.Batch(left, a.refresh())
		}
		a.help = false
		return tea.Batch(a.refresh(), a.pickRemote(amb))
	}
	var rejected *git.PushRejectedError
	if ask && errors.As(msg.err, &rejected) && rejected.Upstream != "" && a.modal == nil {
		return tea.Batch(left, a.fetchRejected(rejected.Branch, rejected.Upstream))
	}
	if onto != "" && msg.err == nil {
		return tea.Batch(left, a.refresh(), a.offerRebase(rejectedBranch, onto))
	}
	if onto != "" {
		a.err = rejectedPrefix + errLine(msg.err)
		return tea.Batch(left, a.refresh())
	}
	if msg.err != nil {
		a.err = errLine(msg.err)
		if offer != nil && !errors.Is(msg.err, context.Canceled) && !errors.Is(msg.err, context.DeadlineExceeded) {
			a.sh.pendingOffer = offer // decided on the status loaded after the failure
		}
	} else if msg.info != "" {
		a.info = sanitize(msg.info)
	} else {
		a.info = msg.name + ": done"
	}
	return tea.Batch(left, a.refresh())
}
