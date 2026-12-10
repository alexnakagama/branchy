package ui

import (
	"context"
	"errors"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/forge"
	"github.com/alexnakagama/branchy/internal/git"
)

// logLimit is how many commits the Log view lists.
const logLimit = 500

// searchTimeout bounds a history search: `-S` and `-G` diff every commit.
const searchTimeout = 2 * time.Minute

// loadLog reads the Log view's rows. It has a generation of its own: `a`
// reloads only these, and must not drop the rest of a refresh still running.
// `--graph` and a search can walk the whole history, so a superseded load is
// stopped.
func (a *App) loadLog() tea.Cmd {
	a.lg.seq++
	if a.lg.cancel != nil {
		a.lg.cancel()
	}
	ctx, stop := context.WithCancel(a.ctx)
	a.lg.cancel = stop
	seq, all, query, g := a.lg.seq, a.lg.all, a.lg.query, a.git
	a.lg.searching = query != ""
	a.auto.inflight++
	return func() tea.Msg {
		m := logMsg{seq: seq, all: all, query: query}
		if query == "" {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m.rows, m.err = g.ListGraph(c, all, logLimit)
			return m
		}
		c, cancel := context.WithTimeout(ctx, searchTimeout)
		defer cancel()
		q, err := parseLogQuery(query)
		if err != nil {
			m.err = err
			return m
		}
		// The matches may not include HEAD, which the Log actions need. Read
		// first, so they are refused if it moves while the search runs. It
		// stays "" on an unborn HEAD.
		m.head, _ = g.HeadCommit(c)
		m.rows, m.err = g.SearchLog(c, q, all, logLimit)
		return m
	}
}

// baseline stamps the files git writes, once, however many loads ask. The
// result is zero when auto-refresh is off.
func (a *App) baseline() func() ([]string, git.Stamp) {
	g, ctx, root, watch := a.git, a.ctx, a.root, a.auto.watch
	return sync.OnceValues(func() ([]string, git.Stamp) {
		if !autoRefresh {
			return nil, ""
		}
		if watch == nil {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			// On failure only the listed files are watched until a later
			// refresh manages to resolve these.
			watch, _ = g.WatchPaths(c)
		}
		return watch, git.Fingerprint(watch, root, nil)
	})
}

// loadStatus reads the work-tree status. On its own it leaves the stamp of the
// git files alone, as the other views are not re-read with it.
func (a *App) loadStatus() tea.Cmd {
	seq, g, ctx, root, files := a.seq, a.git, a.ctx, a.root, a.auto.files
	prev := a.st.up // read here, not in the Cmd
	a.auto.inflight++
	return func() tea.Msg {
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		m := statusMsg{seq: seq}
		if m.status, m.err = g.Status(c); m.err == nil {
			m.op, m.err = g.InProgress(c)
		}
		if m.err == nil && len(m.status.Files) > 0 {
			// Extra, like the unpushed section: Status shows without counts.
			if lc, err := g.LineCounts(c); err == nil {
				m.counts = lc
			}
		}
		if autoRefresh {
			// Stamped even after a failure, or every poll would retry it.
			m.files = files
			if m.err == nil {
				m.files = statusPaths(m.status)
			}
			m.fileStamp = git.Fingerprint(nil, root, m.files)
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
	}
}

// prLister lists the pull requests by branch name; forge.Client is the real one.
type prLister interface {
	ListPRs(context.Context) (map[string]forge.PR, error)
}

// forgeDefault is set once, before the program starts.
var forgeDefault = true

// SetForge turns pull request status on or off.
func SetForge(on bool) { forgeDefault = on }

// loadPRs reads the pull requests. It isn't part of refresh: the forge is slow
// and rate-limited, so auto-refresh must not ask it.
func (a *App) loadPRs() tea.Cmd {
	if a.forge == nil || a.br.forgeOff {
		return nil
	}
	a.br.prSeq++
	seq, f, ctx := a.br.prSeq, a.forge, a.ctx
	return func() tea.Msg {
		m := prsMsg{seq: seq}
		m.prs, m.err = f.ListPRs(ctx) // it has its own timeout
		return m
	}
}

// onPRs stores the pull requests. They are extra, so a failure shows no error:
// the last good ones stay, unless the forge can't be used at all.
func (a *App) onPRs(m prsMsg) tea.Cmd {
	if m.seq != a.br.prSeq {
		return nil
	}
	switch {
	case errors.Is(m.err, forge.ErrUnavailable):
		a.br.forgeOff, a.br.prs = true, nil
	case m.err == nil:
		a.br.prs = m.prs
	default:
		return nil
	}
	a.br.measure() // the pills widen the name column
	if a.view == viewBranches {
		return a.syncDetail(false)
	}
	return nil
}

// refresh re-reads branches, status, log, stashes, reflog and worktrees. Results carry a.seq, so a slow
// older refresh can't overwrite a newer one.
func (a *App) refresh() tea.Cmd {
	a.seq++
	seq, g, ctx := a.seq, a.git, a.ctx
	a.auto.inflight += 4 // the Cmds below; the load… functions count their own
	var compare tea.Cmd
	if a.view == viewCompare {
		compare = a.loadCompare(false)
	}
	var history tea.Cmd
	if a.view == viewFileLog {
		history = a.loadFileLog()
	}
	baseline := a.baseline()
	// after makes a load wait for the stamp, so that no read can be older than
	// the baseline a later poll compares with.
	after := func(load tea.Cmd) tea.Cmd {
		if load == nil {
			return nil
		}
		return func() tea.Msg {
			baseline()
			return load()
		}
	}
	status := a.loadStatus()
	return tea.Batch(
		after(compare),
		after(history),
		after(func() tea.Msg {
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
		}),
		after(func() tea.Msg {
			m := status().(statusMsg)
			m.full = true
			m.watch, m.stamp = baseline()
			return m
		}),
		after(a.loadLog()),
		after(func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := stashMsg{seq: seq}
			m.stashes, m.err = g.ListStashes(c)
			return m
		}),
		after(func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := reflogMsg{seq: seq}
			m.entries, m.err = g.ListReflog(c)
			return m
		}),
		after(func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := worktreesMsg{seq: seq}
			m.worktrees, m.err = g.ListWorktrees(c)
			return m
		}),
		after(func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := tagsMsg{seq: seq}
			m.tags, m.err = g.ListTags(c)
			return m
		}),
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
	if m.full {
		a.auto.watch, a.auto.stamp = m.watch, m.stamp
	}
	a.auto.files, a.auto.fileStamp = m.files, m.fileStamp
	if m.err != nil {
		a.sh.pendingOffer = nil
		a.err = errLine(m.err)
		return nil
	}
	a.repo, a.repoLoaded, a.op = m.status, true, m.op
	before := a.st.list.selectedID()
	a.st.set(m.status, m.unpushed, m.counts)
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
	a.lg.searching = false
	if m.err != nil {
		// Back to what is on screen: a scope or search that fails (a timeout on
		// a big repository) would otherwise be retried by every refresh.
		a.lg.all, a.lg.query = a.lg.shownAll, a.lg.shownQuery
		a.lg.pending = ""
		a.err = errLine(m.err)
		return nil
	}
	a.lg.set(m.rows)
	a.lg.shownAll, a.lg.shownQuery, a.lg.searchHead = m.all, m.query, m.head
	if hash := a.lg.pending; hash != "" {
		a.lg.pending = ""
		if !a.lg.list.selectID(hash) {
			a.err = "commit " + sanitize(shortHash(hash)) + " is not in the loaded history"
		}
	}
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
