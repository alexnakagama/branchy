// Package ui holds the Bubble Tea models.
package ui

import (
	"context"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/forge"
	"github.com/alexnakagama/branchy/internal/git"
)

const (
	minWidth  = 60
	minHeight = 15

	readTimeout   = 30 * time.Second
	localTimeout  = 2 * time.Minute // commits may run hooks; rebases take a while
	remoteTimeout = 10 * time.Minute
	// Killing a rebase half-way is worse than waiting: hooks run per commit.
	rebaseTimeout = 30 * time.Minute

	// Diff pane widths: below splitMinWidth the two sides are unreadable,
	// from splitAutoWidth on auto mode draws them.
	splitMinWidth  = 70
	splitAutoWidth = 120
)

type viewID int

const (
	viewBranches viewID = iota
	viewStatus
	viewLog
	viewStash
	viewReflog
	viewWorktrees
	viewTags
	viewCompare // opened with v on a branch; no number key
	viewRebase  // opened with i on the current branch; no number key
	viewFileLog // opened with L on a file; no number key
)

// App is the root model.
type App struct {
	ctx    context.Context
	cancel context.CancelFunc
	git    git.Runner
	root   string
	forge  prLister // nil when pull request status is off

	width, height int
	view          viewID
	detailFocus   bool
	seq           int // generation of the latest refresh; older results are dropped

	br    branchesView
	st    statusView
	lg    logView
	sh    stashView
	rl    reflogView
	cv    compareView
	wt    worktreesView
	tg    tagsView
	rb    rebaseView
	fl    fileLogView
	dt    detail
	dtGen int // generation of the latest detail load
	diff  diffMode
	// resizeSeq counts width changes, so only the last of a burst redraws.
	resizeSeq int
	// dtCancel stops the superseded detail load's git process.
	dtCancel context.CancelFunc

	repo       git.Status // latest status, for the header and banner
	repoLoaded bool
	op         git.Operation

	auto autoState // autorefresh.go

	mouse     bool  // mouse support is on (mouse.go)
	lastClick click // the click a second one would double

	modal *modal
	busy  string // name of the running mutating operation, "" when idle
	spin  spinner.Model
	err   string
	info  string
	help  bool
	// helpVP scrolls the `?` overlay (help.go).
	helpVP viewport.Model
	pal    *paletteModel // the command palette, nil when closed
}

// New returns the root model for the repository at root.
func New(root string) *App { return NewWithContext(context.Background(), root) }

// NewWithContext is New with a parent context; cancelling it stops any
// running git command.
func NewWithContext(parent context.Context, root string) *App {
	ctx, cancel := context.WithCancel(parent)
	a := &App{
		ctx: ctx, cancel: cancel,
		git:  git.Runner{Dir: root},
		root: root,
		dt:   newDetail(),
		diff: diffDefault,
		spin: spinner.New(spinner.WithSpinner(spinner.Dot)),
		// Terminals without focus reporting never say they are focused.
		auto:  autoState{focused: true},
		mouse: mouseDefault,
	}
	if forgeDefault {
		a.forge = forge.Client{Dir: root}
	}
	return a
}

// Init implements tea.Model.
func (a *App) Init() tea.Cmd {
	load := tea.Batch(a.refresh(), a.loadPRs())
	if !autoRefresh {
		return load
	}
	return tea.Batch(load, a.tick())
}

// splitAt reports whether a diff pane width cells wide is drawn side by side.
func (a *App) splitAt(width int) bool {
	switch a.diff {
	case diffSplit:
		return width >= splitMinWidth
	case diffAuto:
		return width >= splitAutoWidth
	}
	return false
}

// toggleDiff handles `|`: it switches to the opposite of what is on screen,
// for the rest of the session.
func (a *App) toggleDiff() tea.Cmd {
	mode, state := diffSplit, "split diff"
	if a.dt.split {
		mode, state = diffUnified, "unified diff"
	} else if a.dt.vp.Width() < splitMinWidth {
		a.err, a.info = "too narrow for split diff", ""
		return nil
	}
	a.diff = mode
	a.err, a.info = "", state
	return a.renderDetail()
}

// quit cancels running git commands and exits.
func (a *App) quit() tea.Cmd {
	a.cancel()
	return tea.Quit
}

// Update implements tea.Model.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.update(msg)
	a.settlePalette()
	a.layout()
	a.paintHunks()
	return a, cmd
}

func (a *App) update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case branchesMsg, statusMsg, logMsg, stashMsg, reflogMsg, worktreesMsg, tagsMsg, compareMsg, fileLogMsg:
		a.auto.landed()
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		width := a.dt.vp.Width()
		a.layout()
		if a.dt.vp.Width() == width {
			return nil
		}
		return a.redrawLater()
	case tea.KeyPressMsg:
		a.lastClick = click{} // a key between two clicks is no double click
		return a.handleKey(msg)
	case tea.MouseClickMsg, tea.MouseWheelMsg:
		return a.handleMouse(msg.(tea.MouseMsg))
	case tea.MouseReleaseMsg, tea.MouseMotionMsg:
		return nil // nothing drags, and a modal must not see them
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
	case fileLogMsg:
		return a.onFileLog(msg)
	case commitFilesMsg:
		return a.onCommitFiles(msg)
	case blameMsg:
		return a.onBlame(msg)
	case worktreesMsg:
		return a.onWorktrees(msg)
	case tagsMsg:
		return a.onTags(msg)
	case prsMsg:
		return a.onPRs(msg)
	case openedMsg:
		return a.onOpened(msg)
	case detailMsg:
		return a.onDetail(msg)
	case renderedMsg:
		return a.onRendered(msg)
	case resizeSettledMsg:
		return a.onResizeSettled(msg)
	case opDoneMsg:
		return a.onOpDone(msg)
	case integrateMsg:
		return a.onIntegrate(msg)
	case editorReadyMsg:
		return a.onEditorReady(msg)
	case editorDoneMsg:
		return a.onEditorDone(msg)
	case cleanupMsg:
		return a.onCleanup(msg)
	case rebaseScanMsg:
		return a.onRebaseScan(msg)
	case rebaseMessageMsg:
		return a.onRebaseMessage(msg)
	case pickMsg:
		return a.onPick(msg)
	case amendMsg:
		return a.onAmend(msg)
	case stagedMsg:
		return a.onStaged(msg)
	case forcePreviewMsg:
		return a.onForcePreview(msg)
	case autoTickMsg:
		return a.onAutoTick(msg)
	case pollMsg:
		return a.onPoll(msg)
	case tea.FocusMsg:
		return a.onFocus()
	case tea.BlurMsg:
		a.auto.focused = false
		return nil
	}
	// Anything else (cursor blink, ...) belongs to the active modal.
	return a.modalUpdate(msg)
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
	case viewTags:
		return &a.tg.list
	case viewCompare:
		return &a.cv.list
	case viewRebase:
		return &a.rb.list
	case viewFileLog:
		if a.fl.blame.on {
			return &a.fl.blame.list
		}
		return &a.fl.list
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
	if a.view == viewRebase && v != viewRebase {
		a.leaveRebase()
	}
	if a.view == viewFileLog && v != viewFileLog {
		a.leaveFileLog()
	}
	a.view = v
	a.detailFocus = false
	return a.syncDetail(true)
}
