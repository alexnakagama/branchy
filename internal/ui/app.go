// Package ui holds the Bubble Tea models.
package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

const (
	minWidth  = 60
	minHeight = 15

	readTimeout   = 30 * time.Second
	localTimeout  = 2 * time.Minute // commits may run hooks; rebases take a while
	remoteTimeout = 10 * time.Minute
)

type viewID int

const (
	viewBranches viewID = iota
	viewStatus
	viewLog
	viewStash
	viewReflog
	viewWorktrees
	viewCompare // opened with v on a branch; no number key
)

// modal is the active dialog, if any. Exactly one of the widgets is set.
type modal struct {
	confirm   *components.Confirm
	prompt    *components.Prompt
	editor    *components.Editor
	checklist *components.Checklist
	// accept runs when the dialog is accepted; value is the prompt or editor text.
	accept func(value string) tea.Cmd
	// acceptSel runs when a checklist is accepted, with the ticked rows.
	acceptSel func(selected []int) tea.Cmd
}

// App is the root model.
type App struct {
	ctx    context.Context
	cancel context.CancelFunc
	git    git.Runner
	root   string

	width, height int
	view          viewID
	detailFocus   bool
	seq           int // generation of the latest refresh; older results are dropped

	br branchesView
	st statusView
	lg logView
	sh stashView
	rl reflogView
	cv compareView
	wt worktreesView
	// deleted are the branches deleted in this session, newest first. They
	// live in memory only: branchy writes nothing to .git.
	deleted []deletedBranch
	dt      detail
	dtGen   int // generation of the latest detail load
	// dtCancel stops the superseded detail load's git process.
	dtCancel context.CancelFunc

	// patch is the parsed diff of the status entry shown in the right pane. It
	// is nil while that diff is loading or after a mutation, so a hunk action
	// can only ever use the diff that is on screen. patchKey is the detail key
	// it was loaded for.
	patch    *git.Patch
	patchKey string
	// hunkSel is the selected hunk of the file identified by hunkFile; it is
	// reset when another file or section is selected and clamped otherwise.
	hunkSel  int
	hunkFile string

	repo       git.Status // latest status, for the header and banner
	repoLoaded bool
	op         git.Operation

	// offer is the branch switch that is running, kept so a failure on a dirty
	// tree can offer "stash and switch".
	offer *stashOffer
	// pendingOffer is a failed switch waiting for the fresh status that
	// decides whether to offer "stash and switch".
	pendingOffer *stashOffer

	modal *modal
	busy  string // name of the running mutating operation, "" when idle
	spin  spinner.Model
	err   string
	info  string
	help  bool
}

// New returns the root model for the repository at root.
func New(root string) *App { return NewWithContext(context.Background(), root) }

// NewWithContext is New with a parent context; cancelling it stops any
// running git command.
func NewWithContext(parent context.Context, root string) *App {
	ctx, cancel := context.WithCancel(parent)
	return &App{
		ctx: ctx, cancel: cancel,
		git:  git.Runner{Dir: root},
		root: root,
		dt:   newDetail(),
		spin: spinner.New(spinner.WithSpinner(spinner.Dot)),
	}
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd { return a.refresh() }

// quit cancels running git commands and exits.
func (a *App) quit() tea.Cmd {
	a.cancel()
	return tea.Quit
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.update(msg)
	a.layout()
	a.paintHunks()
	return a, cmd
}

func (a *App) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return nil
	case tea.KeyPressMsg:
		return a.handleKey(msg)
	case spinner.TickMsg:
		if a.busy == "" {
			return nil
		}
		var cmd tea.Cmd
		a.spin, cmd = a.spin.Update(msg)
		return cmd
	case branchesMsg:
		return a.onBranches(msg)
	case statusMsg:
		return a.onStatus(msg)
	case logMsg:
		return a.onLog(msg)
	case stashMsg:
		return a.onStash(msg)
	case reflogMsg:
		return a.onReflog(msg)
	case compareMsg:
		return a.onCompare(msg)
	case worktreesMsg:
		return a.onWorktrees(msg)
	case detailMsg:
		if msg.key != a.dt.key || msg.gen != a.dtGen {
			return nil // stale answer for an earlier selection or load
		}
		if msg.err != nil {
			a.dt.show(msg.key, "error: "+sanitize(errLine(msg.err)), nil)
			return nil
		}
		a.dt.show(msg.key, msg.text, msg.lines)
		a.onPatch(msg)
		return nil
	case opDoneMsg:
		a.busy = ""
		a.dropDetail()
		a.recordDeleted(msg.deleted)
		offer := a.offer
		a.offer = nil
		a.pendingOffer = nil
		if msg.err != nil {
			a.err = errLine(msg.err)
			if offer != nil && !errors.Is(msg.err, context.Canceled) && !errors.Is(msg.err, context.DeadlineExceeded) {
				a.pendingOffer = offer // decided on the status loaded after the failure
			}
		} else {
			a.info = msg.name + ": done"
		}
		// state may have changed even on failure (conflicts)
		return a.refresh()
	case integrateMsg:
		return a.onIntegrate(msg)
	case editorReadyMsg:
		return a.onEditorReady(msg)
	case editorDoneMsg:
		return a.onEditorDone(msg)
	case cleanupMsg:
		return a.onCleanup(msg)
	case pickMsg:
		return a.onPick(msg)
	case amendMsg:
		a.busy = ""
		if msg.err != nil {
			a.err = errLine(msg.err)
			return nil
		}
		return a.openEditor("Amend commit", msg.message, true)
	}
	// Anything else (cursor blink, ...) belongs to the active modal.
	return a.modalUpdate(msg)
}

func (a *App) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		return a.quit()
	}
	if a.modal != nil {
		return a.modalUpdate(msg)
	}
	if a.help {
		a.help = false
		return nil
	}
	if l := a.list(); l.filtering {
		l.handleKey(msg)
		return a.syncDetail(false)
	}

	switch {
	case key.Matches(msg, kQuit):
		return a.quit()
	case key.Matches(msg, kView1):
		return a.setView(viewBranches)
	case key.Matches(msg, kView2):
		return a.setView(viewStatus)
	case key.Matches(msg, kView3):
		return a.setView(viewLog)
	case key.Matches(msg, kView4):
		return a.setView(viewStash)
	case key.Matches(msg, kView5):
		return a.setView(viewReflog)
	case key.Matches(msg, kView6):
		return a.setView(viewWorktrees)
	case key.Matches(msg, kTab):
		if a.detailFocus {
			a.detailFocus = false
		} else {
			a.enterDetail()
		}
		return nil
	case key.Matches(msg, kHelp):
		a.help = true
		return nil
	case key.Matches(msg, kRefresh):
		a.err, a.info = "", ""
		return a.refresh()
	case key.Matches(msg, kFetch):
		return a.mutate("fetch", remoteTimeout, a.git.Fetch)
	case key.Matches(msg, kPull):
		return a.mutate("pull", remoteTimeout, a.git.Pull)
	case key.Matches(msg, kPush):
		return a.mutate("push", remoteTimeout, func(ctx context.Context) error { return a.git.Push(ctx, false) })
	case key.Matches(msg, kForce):
		return a.confirm("Force push the current branch to its remote?\n(--force-with-lease: refuses if the remote has commits you haven't fetched.)", true,
			func() tea.Cmd {
				return a.mutate("force push", remoteTimeout, func(ctx context.Context) error { return a.git.Push(ctx, true) })
			})
	case key.Matches(msg, kAbort):
		return a.abortOp()
	case key.Matches(msg, kContinue):
		return a.continueOp()
	case key.Matches(msg, kSkip):
		return a.skipOp()
	}

	if a.detailFocus {
		if a.view == viewStatus {
			if cmd, ok := a.hunkKey(msg); ok {
				return cmd
			}
		}
		a.dt.handleKey(msg)
		return nil
	}
	switch a.view {
	case viewBranches:
		return a.branchesKey(msg)
	case viewStatus:
		return a.statusKey(msg)
	case viewStash:
		return a.stashKey(msg)
	case viewReflog:
		return a.reflogKey(msg)
	case viewWorktrees:
		return a.worktreesKey(msg)
	case viewCompare:
		return a.compareKey(msg)
	default:
		return a.logKey(msg)
	}
}

// list returns the list of the active view.
func (a *App) list() *listModel {
	switch a.view {
	case viewStatus:
		return &a.st.list
	case viewLog:
		return &a.lg.list
	case viewStash:
		return &a.sh.list
	case viewReflog:
		return &a.rl.list
	case viewWorktrees:
		return &a.wt.list
	case viewCompare:
		return &a.cv.list
	}
	return &a.br.list
}

// navigate feeds a navigation key to the active list and reloads the detail
// pane if the selection moved.
func (a *App) navigate(msg tea.KeyPressMsg) tea.Cmd {
	if a.list().handleKey(msg) {
		return a.syncDetail(false)
	}
	return nil
}

func (a *App) setView(v viewID) tea.Cmd {
	if a.view == viewCompare && v != viewCompare {
		a.leaveCompare()
	}
	a.view = v
	a.detailFocus = false
	return a.syncDetail(true)
}

// --- loading ---------------------------------------------------------------

// refresh re-reads branches, status, log, stashes, reflog and worktrees. Results carry a.seq, so a slow
// older refresh can't overwrite a newer one.
func (a *App) refresh() tea.Cmd {
	a.seq++
	seq, g, ctx := a.seq, a.git, a.ctx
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
			return m
		},
		func() tea.Msg {
			c, cancel := context.WithTimeout(ctx, readTimeout)
			defer cancel()
			m := logMsg{seq: seq}
			has, err := g.HasCommits(c)
			if err != nil {
				m.err = err
			} else if has {
				m.commits, m.err = g.ListCommits(c, "HEAD", 500)
			}
			return m
		},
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
	if a.view == viewBranches {
		return a.syncDetail(true)
	}
	return nil
}

func (a *App) onStatus(m statusMsg) tea.Cmd {
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		a.pendingOffer = nil
		a.err = errLine(m.err)
		return nil
	}
	a.repo, a.repoLoaded, a.op = m.status, true, m.op
	a.st.set(m.status)
	var ask tea.Cmd
	if o := a.pendingOffer; o != nil {
		a.pendingOffer = nil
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
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	a.lg.set(m.commits)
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
	a.rl.set(m.entries, a.deleted)
	if a.view == viewReflog {
		return a.syncDetail(true)
	}
	return nil
}

// syncDetail starts loading the right pane for the current selection. Unless
// force is set it does nothing when that content is already showing.
func (a *App) syncDetail(force bool) tea.Cmd {
	key, title, load := a.detailRequest()
	if load == nil {
		if a.dtCancel != nil {
			a.dtCancel()
			a.dtCancel = nil
		}
		a.patch = nil
		a.dt.clear()
		a.dt.title = ""
		return nil
	}
	a.dt.title = title
	if !force && key == a.dt.key {
		return nil
	}
	a.dt.loading(key)
	a.patch = nil
	a.dtGen++
	if a.dtCancel != nil {
		a.dtCancel()
	}
	ctx, dtCancel := context.WithCancel(a.ctx)
	a.dtCancel = dtCancel
	gen := a.dtGen
	return func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = detailMsg{key: key, gen: gen, err: fmt.Errorf("internal error: %v", r)}
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		res, err := load(c)
		if err != nil {
			return detailMsg{key: key, gen: gen, err: err}
		}
		text, lines := prepareDetail(res)
		return detailMsg{key: key, gen: gen, text: text, lines: lines, patch: res.patch}
	}
}

// dropDetail forgets the diff on screen after the repository may have changed:
// it is out of date until it reloads, and so is any load still in flight.
func (a *App) dropDetail() {
	a.patch = nil
	a.dtGen++
	if a.dtCancel != nil {
		a.dtCancel()
	}
}

// detailRequest describes what the right pane should show for the active
// view: a key identifying the request, a title, and a function that fetches it.
func (a *App) detailRequest() (key, title string, load detailLoader) {
	switch a.view {
	case viewStatus:
		return a.statusDetail()
	case viewLog:
		return a.logDetail()
	case viewStash:
		return a.stashDetail()
	case viewReflog:
		return a.reflogDetail()
	case viewWorktrees:
		return a.worktreeDetail()
	case viewCompare:
		return a.compareDetail()
	}
	return a.branchDetail()
}

// --- mutating operations ---------------------------------------------------

// mutate runs a mutating git operation off the UI goroutine. Only one runs at
// a time; a second request is refused rather than queued.
func (a *App) mutate(name string, timeout time.Duration, fn func(context.Context) error) tea.Cmd {
	return a.mutateDeleting(name, timeout, func(ctx context.Context) ([]git.Candidate, error) { return nil, fn(ctx) })
}

// mutateDeleting is mutate for an operation that deletes branches: fn returns
// the ones it deleted, which are recorded for the Reflog view.
func (a *App) mutateDeleting(name string, timeout time.Duration, fn func(context.Context) ([]git.Candidate, error)) tea.Cmd {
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
		deleted, err := fn(c)
		return opDoneMsg{name: name, err: err, deleted: deleted}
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
	return a.confirm(fmt.Sprintf("Abort the %s in progress? Work done so far in it is discarded.", op), true,
		func() tea.Cmd {
			return a.mutate("abort "+string(op), localTimeout, func(ctx context.Context) error { return a.git.Abort(ctx, op) })
		})
}

// --- modals ----------------------------------------------------------------

func (a *App) confirm(text string, destructive bool, onYes func() tea.Cmd) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	c := components.NewConfirm(text, destructive)
	a.modal = &modal{confirm: &c, accept: func(string) tea.Cmd { return onYes() }}
	return nil
}

func (a *App) openPrompt(title, initial string, validate func(string) error, onOK func(string) tea.Cmd) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	p, cmd := components.NewPrompt(title, initial, validate)
	a.modal = &modal{prompt: &p, accept: onOK}
	return cmd
}

func (a *App) openEditor(title, initial string, amend bool) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	e, cmd := components.NewEditor(title, initial)
	a.modal = &modal{editor: &e, accept: func(msg string) tea.Cmd {
		return a.mutate("commit", localTimeout, func(ctx context.Context) error { return a.git.Commit(ctx, msg, amend) })
	}}
	return cmd
}

func (a *App) modalUpdate(msg tea.Msg) tea.Cmd {
	m := a.modal
	if m == nil {
		return nil
	}
	var (
		res  components.Result
		cmd  tea.Cmd
		text string
	)
	switch {
	case m.confirm != nil:
		k, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return nil
		}
		var c components.Confirm
		c, res = m.confirm.Update(k)
		m.confirm = &c
	case m.prompt != nil:
		var p components.Prompt
		p, cmd, res = m.prompt.Update(msg)
		m.prompt, text = &p, p.Value()
	case m.editor != nil:
		var e components.Editor
		e, cmd, res = m.editor.Update(msg)
		m.editor, text = &e, e.Value()
	case m.checklist != nil:
		k, ok := msg.(tea.KeyPressMsg)
		if !ok {
			return nil
		}
		var c components.Checklist
		c, res = m.checklist.Update(k)
		m.checklist = &c
	}
	switch res {
	case components.Accepted:
		a.modal = nil
		if m.checklist != nil {
			return m.acceptSel(m.checklist.Selected())
		}
		return m.accept(text)
	case components.Cancelled:
		a.modal = nil
		return nil
	}
	return cmd
}

// --- rendering -------------------------------------------------------------

// tooSmall reports whether the terminal is below the supported size.
func (a *App) tooSmall() bool {
	return a.width > 0 && (a.width < minWidth || a.height < minHeight)
}

// bannerText is the warning shown under the header, if any.
func (a *App) bannerText() string { return bannerFor(a.repo, a.op) }

// geometry computes pane sizes from the window size.
func (a *App) geometry() (leftW, rightW, bodyH int) {
	bodyH = a.height - 3 // header + footer (2)
	if a.bannerText() != "" {
		bodyH--
	}
	leftW = min(max(a.width*2/5, 28), a.width-20)
	rightW = a.width - leftW
	return
}

// layout sizes the lists and the viewport after any change.
func (a *App) layout() {
	if a.width == 0 || a.tooSmall() {
		return
	}
	leftW, rightW, bodyH := a.geometry()
	listH := bodyH - 3 // borders + title row
	a.br.list.setHeight(listH)
	a.st.list.setHeight(listH)
	a.lg.list.setHeight(listH)
	a.sh.list.setHeight(listH)
	a.rl.list.setHeight(listH)
	a.wt.list.setHeight(listH)
	a.cv.list.setHeight(listH - len(a.cv.header()))
	a.dt.resize(rightW-2, listH)
	_ = leftW
}

// View implements tea.Model.
func (a *App) View() tea.View {
	var s string
	switch {
	case a.tooSmall():
		s = fmt.Sprintf("Terminal too small (%dx%d), need at least %dx%d.", a.width, a.height, minWidth, minHeight)
	case a.width == 0:
		s = "branchy: " + sanitize(a.root)
	default:
		s = a.render()
	}
	v := tea.NewView(s)
	v.AltScreen = true
	return v
}

func (a *App) render() string {
	leftW, rightW, bodyH := a.geometry()
	parts := []string{a.header()}
	if b := a.bannerText(); b != "" {
		parts = append(parts, styleBanner.Render(padTo(fit(b, a.width), a.width)))
	}

	var body string
	switch {
	case a.modal != nil:
		body = lipgloss.Place(a.width, bodyH, lipgloss.Center, lipgloss.Center, a.modalView(bodyH))
	case a.help:
		body = lipgloss.Place(a.width, bodyH, lipgloss.Center, lipgloss.Center,
			theme.Box.Render(helpText+"\n\n"+styleDim.Render("press any key to close")))
	default:
		left := pane(a.leftTitle(), a.leftBody(leftW-2), leftW, bodyH, !a.detailFocus)
		right := pane(sanitize(a.dt.title)+a.hunkTitle(), a.dt.vp.View(), rightW, bodyH, a.detailFocus)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	}
	parts = append(parts, body, a.statusLine(), a.hintLine())
	return strings.Join(parts, "\n")
}

func (a *App) modalView(bodyH int) string {
	m := a.modal
	switch {
	case m.confirm != nil:
		return m.confirm.View(theme, a.width)
	case m.prompt != nil:
		return m.prompt.View(theme, a.width)
	case m.checklist != nil:
		return m.checklist.View(theme, a.width, bodyH)
	default:
		return m.editor.View(theme, a.width, bodyH)
	}
}

// header is the tab bar and repository summary. When both don't fit, the
// inactive tabs shrink to their numbers.
func (a *App) header() string {
	h := a.headerLine(false)
	if lipgloss.Width(h) > a.width {
		h = a.headerLine(true)
	}
	return fit(h, a.width)
}

func (a *App) headerLine(compact bool) string {
	stash := " 4 Stash "
	if n := len(a.sh.stashes); n > 0 {
		stash = fmt.Sprintf(" 4 Stash (%d) ", n)
	}
	tabs := []string{" 1 Branches ", " 2 Status ", " 3 Log ", stash, " 5 Reflog ", " 6 Worktrees "}
	for i := range tabs {
		switch {
		case viewID(i) == a.view || (a.view == viewCompare && i == int(viewBranches)):
			tabs[i] = styleTabOn.Render(tabs[i])
		case compact:
			tabs[i] = styleTab.Render(fmt.Sprintf(" %d ", i+1))
		default:
			tabs[i] = styleTab.Render(tabs[i])
		}
	}
	h := styleHeader.Render("branchy") + " " + strings.Join(tabs, "")
	if a.repoLoaded {
		h += " " + a.repoSummary()
	}
	return h
}

func (a *App) repoSummary() string {
	r := a.repo
	name := r.Branch
	if r.Detached {
		name = "(detached HEAD)"
	}
	s := styleBold.Render(sanitize(name))
	if r.Upstream != "" {
		s += styleDim.Render(" → "+sanitize(r.Upstream)) + trackText(r.Ahead, r.Behind)
	}
	return s
}

func (a *App) statusLine() string {
	var s string
	switch {
	case a.busy != "":
		s = a.spin.View() + " " + styleBold.Render(sanitize(a.busy)) + "…"
	case a.err != "":
		s = styleErr.Render(a.err)
	case a.info != "":
		s = styleInfo.Render(sanitize(a.info))
	}
	return fit(s, a.width)
}

func (a *App) hintLine() string {
	var s string
	switch a.view {
	case viewBranches:
		s = "enter switch  n new  R ren  d del  m merge  b rebase  c clean  w tree"
	case viewStatus:
		s = "space stage  a all  x discard  c commit  A amend  s stash  tab hunks"
		if e, ok := a.st.selected(); ok && e.sec == secConflict {
			s = "O ours  T theirs  e edit  space resolved  c commit  s stash"
		}
		if a.detailFocus {
			s = "n/N hunk  space stage/unstage hunk  x discard hunk  j/k scroll  tab files"
		}
	case viewStash:
		s = "enter apply  o pop  d drop  s stash"
	case viewReflog:
		s = "enter patch/stat  n branch here  R reset here"
	case viewWorktrees:
		s = "d remove  c prune"
	case viewCompare:
		s = "j/k file  t base/HEAD  esc back"
	default:
		s = "enter patch/stat"
	}
	return styleDim.Render(fit(opHints(a.op)+s+"  / filter  f p P  ? help  q quit", a.width))
}

func (a *App) leftTitle() string {
	l := a.list()
	var name string
	switch a.view {
	case viewStatus:
		name = "Changes"
	case viewLog:
		name = "Commits"
	case viewStash:
		name = "Stashes"
	case viewReflog:
		name = "Reflog"
	case viewWorktrees:
		name = "Worktrees"
	case viewCompare:
		name = "Changed files"
	default:
		name = "Branches"
	}
	switch {
	case l.filtering:
		return styleBold.Render("/ " + sanitize(l.filter) + "▏")
	case l.filter != "":
		return styleBold.Render(name) + styleDim.Render(" (filter: "+sanitize(l.filter)+")")
	}
	return styleBold.Render(name) + styleDim.Render(fmt.Sprintf(" (%d)", len(l.ids)))
}

func (a *App) leftBody(w int) string {
	switch a.view {
	case viewStatus:
		return a.st.render(w)
	case viewLog:
		return a.lg.render(w)
	case viewStash:
		return a.sh.render(w)
	case viewReflog:
		return a.rl.render(w)
	case viewWorktrees:
		return a.wt.render(w)
	case viewCompare:
		return a.cv.render(w)
	}
	return a.br.render(w)
}

// pane draws a bordered pane with a title row, exactly w x h cells.
func pane(title, content string, w, h int, focused bool) string {
	inner := w - 2
	style := stylePane
	if focused {
		style = stylePaneOn
	}
	body := fit(title, inner) + "\n" + content
	return style.Width(w).Height(h).Render(body)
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

// trackText renders " ↑1 ↓2".
func trackText(ahead, behind int) string {
	var s string
	if ahead > 0 {
		s += styleGreen.Render(fmt.Sprintf(" ↑%d", ahead))
	}
	if behind > 0 {
		s += styleYellow.Render(fmt.Sprintf(" ↓%d", behind))
	}
	return s
}
