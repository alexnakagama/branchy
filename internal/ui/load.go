package ui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// logLimit is how many commits the Log view lists.
const logLimit = 500

// loadLog reads the Log view's rows. It has a generation of its own: `a`
// reloads only these, and must not drop the rest of a refresh still running.
// `--graph` can walk the whole history, so a superseded load is stopped.
func (a *App) loadLog() tea.Cmd {
	a.lg.seq++
	if a.lg.cancel != nil {
		a.lg.cancel()
	}
	ctx, stop := context.WithCancel(a.ctx)
	a.lg.cancel = stop
	seq, all, g := a.lg.seq, a.lg.all, a.git
	return func() tea.Msg {
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		m := logMsg{seq: seq, all: all}
		m.rows, m.err = g.ListGraph(c, all, logLimit)
		return m
	}
}

// refresh re-reads branches, status, log, stashes, reflog and worktrees. Results carry a.seq, so a slow
// older refresh can't overwrite a newer one.
func (a *App) refresh() tea.Cmd {
	a.seq++
	seq, g, ctx := a.seq, a.git, a.ctx
	prev := a.st.up // read here, not in the Cmd
	var compare tea.Cmd
	if a.view == viewCompare {
		compare = a.loadCompare(false)
	}
	return tea.Batch(
		compare,
		func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := branchesMsg{seq: seq}
			m.branches, m.err = g.ListBranches(c)
			if m.err == nil {
				m.head, m.detached, m.err = g.CurrentBranch(c)
			}
			if m.err == nil {
				m.remotes, m.err = g.Remotes(c)
			}
			if m.err == nil {
				// The tag is a hint: when it can't be worked out the list still shows.
				if base, err := g.DefaultBase(c); err == nil {
					if merged, err := g.MergedInto(c, base); err == nil {
						m.base, m.merged = base, merged
					}
				}
			}
			return m
		},
		func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := statusMsg{seq: seq}
			if m.status, m.err = g.Status(c); m.err == nil {
				m.op, m.err = g.InProgress(c)
			}
			// A counted upstream that HEAD isn't ahead of has nothing to list.
			st := m.status
			if m.err == nil && !(st.Upstream != "" && st.UpstreamCounted && st.Ahead == 0) {
				// The section is extra: when it can't be read, Status still shows.
				if up, err := g.Unpushed(c, prev); err == nil {
					m.unpushed = up
				}
			}
			return m
		},
		a.loadLog(),
		func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := stashMsg{seq: seq}
			m.stashes, m.err = g.ListStashes(c)
			return m
		},
		func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := reflogMsg{seq: seq}
			m.entries, m.err = g.ListReflog(c)
			return m
		},
		func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := worktreesMsg{seq: seq}
			m.worktrees, m.err = g.ListWorktrees(c)
			return m
		},
	)
}

func (a *App) onBranches(m branchesMsg) tea.Cmd {
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	a.br.set(m)
	a.cv.defBase = m.base
	// The rebase view's pane is reloaded too: a mutation drops it.
	if a.view == viewBranches || a.view == viewRebase {
		return a.syncDetail(true)
	}
	return nil
}

func (a *App) onStatus(m statusMsg) tea.Cmd {
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		a.sh.pendingOffer = nil
		a.err = errLine(m.err)
		return nil
	}
	a.repo, a.repoLoaded, a.op = m.status, true, m.op
	before := a.st.list.selectedID()
	a.st.set(m.status, m.unpushed)
	// A committed row has no patch, so onPatch can't drop the focus when the
	// selection moves onto one (hunks.go).
	if e, ok := a.st.selected(); ok && a.view == viewStatus && e.sec == secCommitted && a.st.list.selectedID() != before {
		a.detailFocus = false
	}
	var ask tea.Cmd
	if o := a.sh.pendingOffer; o != nil {
		a.sh.pendingOffer = nil
		if a.modal == nil && a.busy == "" && a.dirty() {
			ask = a.offerStashAndSwitch(o)
		}
	}
	if ask != nil {
		return ask
	}
	if a.view == viewStatus {
		return a.syncDetail(true)
	}
	return nil
}

func (a *App) onLog(m logMsg) tea.Cmd {
	if m.seq != a.lg.seq {
		return nil
	}
	if m.err != nil {
		// Back to the scope on screen: a scope that fails (a timeout on a big
		// repository) would otherwise be retried by every refresh.
		a.lg.all = a.lg.shownAll
		a.err = errLine(m.err)
		return nil
	}
	a.lg.set(m.rows)
	a.lg.shownAll = m.all
	if a.view == viewLog {
		return a.syncDetail(true)
	}
	return nil
}

func (a *App) onStash(m stashMsg) tea.Cmd {
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	a.sh.set(m.stashes)
	if a.view == viewStash {
		return a.syncDetail(true)
	}
	return nil
}

func (a *App) onReflog(m reflogMsg) tea.Cmd {
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	a.rl.set(m.entries)
	if a.view == viewReflog {
		return a.syncDetail(true)
	}
	return nil
}
