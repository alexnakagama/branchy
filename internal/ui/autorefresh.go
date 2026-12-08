package ui

import (
	"context"
	"reflect"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// Auto-refresh (ADR 0021): notice changes made outside branchy. A tick stats
// the files git writes and the ones Status lists; while the Status view is
// focused it also runs `git status` now and then. Anything different runs the
// ordinary refresh.

const (
	pollInterval       = 2 * time.Second
	statusPollInterval = 5 * time.Second
)

// autoRefresh is set once, before the program starts.
var autoRefresh = true

// SetAutoRefresh turns noticing outside changes off for "off"; any other value
// leaves it on.
func SetAutoRefresh(v string) { autoRefresh = v != "off" }

// autoState is what auto-refresh remembers between ticks.
type autoState struct {
	watch []string // git.WatchPaths, resolved by the first refresh
	files []string // work-tree files of the latest status
	// stamp and fileStamp are of watch and files as the latest refresh saw them.
	stamp, fileStamp git.Stamp
	focused          bool
	tickGen          int // generation of the pending tick; others are dropped
	lastStatusPoll   time.Time
	// inflight counts refresh loads that have not answered yet. Polling waits
	// for them: a refresh slower than the tick would otherwise be superseded,
	// and its results dropped, again and again.
	inflight int
}

// landed counts an answer to a refresh load, stale or not.
func (s *autoState) landed() { s.inflight = max(s.inflight-1, 0) }

// quiet reports whether the screen may change under the user: not while a
// dialog, help, the palette or a plan being edited is up, or an operation runs.
func (a *App) quiet() bool {
	return a.modal == nil && a.pal == nil && a.busy == "" && !a.help && a.view != viewRebase && !a.rb.running
}

// tick schedules the next poll.
func (a *App) tick() tea.Cmd {
	a.auto.tickGen++
	gen := a.auto.tickGen
	return tea.Tick(pollInterval, func(time.Time) tea.Msg { return autoTickMsg{gen} })
}

// onAutoTick polls, unless something else must finish first. The next tick is
// scheduled when the poll answers, so slow polls never pile up. While gated the
// stamps are left alone, so a later tick still sees what changed.
func (a *App) onAutoTick(m autoTickMsg) tea.Cmd {
	if m.gen != a.auto.tickGen {
		return nil
	}
	if !a.quiet() || a.auto.inflight > 0 {
		return a.tick()
	}
	return a.poll()
}

func (a *App) poll() tea.Cmd {
	seq, g, ctx, root := a.seq, a.git, a.ctx, a.root
	watch, files := a.auto.watch, a.auto.files // replaced, never modified
	withStatus := a.auto.focused && a.view == viewStatus && a.repoLoaded &&
		time.Since(a.auto.lastStatusPoll) >= statusPollInterval
	return func() tea.Msg {
		m := pollMsg{
			seq:       seq,
			stamp:     git.Fingerprint(watch, root, nil),
			fileStamp: git.Fingerprint(nil, root, files),
		}
		if withStatus {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m.polledStatus = true
			// A failure is silent: the next refresh reports what is wrong.
			if st, err := g.Status(c); err == nil {
				m.status = &st
			}
		}
		return m
	}
}

// onPoll refreshes when the repository moved since the latest refresh. Edits to
// work-tree files only re-read the status: a file being written to constantly
// must not re-read the history every tick.
func (a *App) onPoll(m pollMsg) tea.Cmd {
	if m.polledStatus {
		a.auto.lastStatusPoll = time.Now()
	}
	next := a.tick()
	// The state may have moved on while polling.
	if m.seq != a.seq || !a.quiet() || a.auto.inflight > 0 {
		return next
	}
	switch {
	case m.stamp != a.auto.stamp:
		return tea.Batch(a.refresh(), next)
	case m.fileStamp != a.auto.fileStamp, m.status != nil && !reflect.DeepEqual(*m.status, a.repo):
		a.seq++ // nothing else is loading; this drops a poll of the old state
		return tea.Batch(a.loadStatus(), next)
	}
	return next
}

// onFocus refreshes at once when the terminal regains focus: the user is
// likely back from changing something.
func (a *App) onFocus() tea.Cmd {
	a.auto.focused = true
	if !autoRefresh || !a.quiet() || a.auto.inflight > 0 {
		return nil
	}
	return a.refresh()
}

// statusPaths are the work-tree files a status lists.
func statusPaths(st git.Status) []string {
	paths := make([]string, len(st.Files))
	for i, f := range st.Files {
		paths[i] = f.Path
	}
	return paths
}
