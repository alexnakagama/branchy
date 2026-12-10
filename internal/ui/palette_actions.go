package ui

import (
	"charm.land/bubbles/v2/key"

	"github.com/alexnakagama/branchy/internal/git"
)

// The registry behind the command palette (ADR 0022). An action is a name for
// a key: running it replays the key, so every guard and confirm of the key
// handlers applies. Keep it in step with those handlers.

// sectionGlobal marks the actions that work from either pane.
const sectionGlobal = "Global"

type action struct {
	name, section string
	bind          key.Binding
	// avail says why the action can't run now, "" when it can. nil is always.
	avail func(*App) string
}

// reason says why the action can't run now, or returns "".
func (x action) reason(a *App) string {
	if x.avail == nil {
		return ""
	}
	return x.avail(a)
}

// key is the label of the key that runs the action, and what is replayed.
func (x action) key() string { return x.bind.Keys()[0] }

// when combines checks: the first reason wins.
func when(checks ...func(*App) string) func(*App) string {
	return func(a *App) string {
		for _, c := range checks {
			if r := c(a); r != "" {
				return r
			}
		}
		return ""
	}
}

func idle(a *App) string {
	if a.busy != "" {
		return "busy: " + a.busy + " is running"
	}
	return ""
}

func selection(a *App) string {
	if a.list().selected() < 0 {
		return "nothing selected"
	}
	return ""
}

func hasPR(a *App) string {
	if b, ok := a.br.selected(); ok {
		if _, ok := a.br.prOf(b); ok {
			return ""
		}
	}
	return "no PR for this branch"
}

// worktreeRow is selection for the Status actions that change a file.
func worktreeRow(a *App) string {
	e, ok := a.st.selected()
	switch {
	case !ok:
		return "nothing selected"
	case e.sec == secCommitted:
		return "already committed"
	}
	return ""
}

func conflictRow(a *App) string {
	if e, ok := a.st.selected(); !ok || e.sec != secConflict {
		return "not a conflicted file"
	}
	return ""
}

func inProgress(a *App) string {
	if a.op == git.OpNone {
		return "no operation in progress"
	}
	return ""
}

func canContinue(a *App) string {
	if r := inProgress(a); r != "" {
		return r
	}
	return continueRefusal(a.repo, a.op)
}

func canSkip(a *App) string { return skipRefusal(a.op) }

// canPush allows a branch with no upstream: pushing it sets one.
func canPush(a *App) string {
	switch {
	case !a.repoLoaded || pushable(a.repo):
		return ""
	case a.repo.Detached:
		return "HEAD is detached"
	}
	return "the upstream branch is gone"
}

func hasUpstream(a *App) string {
	if a.repoLoaded && a.repo.Upstream == "" {
		return "no upstream"
	}
	return ""
}

// actions lists what the palette offers now: the current view's actions, then
// the global ones. In the rebase view it follows rebaseKey and fixupKey, which
// take the keys of several global actions.
func (a *App) actions() []action {
	var view []action
	var section string
	add := func(name string, bind key.Binding, avail ...func(*App) string) {
		view = append(view, action{name: name, section: section, bind: bind, avail: when(avail...)})
	}
	filter := func() { add("Filter the list", kFilter) }

	switch a.view {
	case viewBranches:
		section = "Branches"
		add("Switch to branch", kEnter, idle, selection)
		add("New branch from HEAD", kNew, idle)
		add("Rename branch", kRename, idle, selection)
		add("Delete branch", kDelete, idle, selection)
		add("Force delete branch", kForceDel, idle, selection)
		add("Set upstream", kUpstream, idle, selection)
		add("Merge into HEAD", kMerge, idle, selection)
		add("Rebase HEAD onto branch", kRebase, idle, selection)
		add("Interactive rebase", kInteractive, idle, selection)
		add("Cherry-pick commits from branch", kPick, idle, selection)
		add("Clean up old branches", kCleanup, idle)
		add("New worktree for branch", kWorktree, idle, selection)
		add("Compare branch with base", kCompare, selection)
		add("Tag this branch", kTag, idle, selection)
		add("Open pull request", kOpenPR, idle, selection, hasPR)
		filter()
	case viewStatus:
		section = "Status"
		add("Stage or unstage file", kSpace, idle, worktreeRow)
		add("Stage all changes", kStageAll, idle)
		add("Discard all changes to file", kDiscard, idle, worktreeRow)
		add("Commit", kCommit, idle)
		add("Amend last commit", kAmend, idle)
		add("Fix up an earlier commit", kMeld, idle)
		add("Stash all changes", kStash, idle)
		add("File history", kFileLog, selection)
		add("Take our side of conflict", kOurs, idle, conflictRow)
		add("Take their side of conflict", kTheirs, idle, conflictRow)
		add("Open conflict in editor", kEdit, idle, conflictRow)
		filter()
	case viewLog:
		section = "Log"
		add("Toggle patch or stat", kEnter, selection)
		add("File history", kFileLog, idle, selection)
		add("Show HEAD or all history", kStageAll)
		add("Search history", kSearch, idle)
		if a.lg.inSearch() {
			// esc clears a local filter before the search.
			add("Clear search", kEsc, func(a *App) string {
				if a.lg.list.filter != "" {
					return "clear the filter first"
				}
				return ""
			})
		}
		add("Copy commit hash", kCopy, selection)
		add("New branch at commit", kNew, idle, selection)
		add("Tag this commit", kTag, idle, selection)
		add("Revert commit", kRevert, idle, selection)
		add("Cherry-pick onto HEAD", kPick, idle, selection)
		add("Reset current branch here", kReset, idle, selection)
		add("Check out commit (detached)", kCheckoutDetached, idle, selection)
		filter()
	case viewStash:
		section = "Stash"
		add("Apply stash", kEnter, idle, selection)
		add("Pop stash", kPop, idle, selection)
		add("Drop stash", kDelete, idle, selection)
		add("Stash all changes", kStash, idle)
		filter()
	case viewReflog:
		section = "Reflog"
		add("Toggle patch or stat", kEnter, selection)
		add("New branch at entry", kNew, idle, selection)
		add("Reset current branch to entry", kReset, idle, selection)
		filter()
	case viewWorktrees:
		section = "Worktrees"
		add("Remove worktree", kDelete, idle, selection)
		add("Prune missing worktrees", kPrune, idle)
		filter()
	case viewTags:
		section = "Tags"
		add("New tag at HEAD", kNew, idle)
		add("Push tag", kPush, idle, selection)
		add("Push all tags", kPushTags, idle)
		add("Delete tag", kDelete, idle, selection)
		add("Delete tag locally and on a remote", kForceDel, idle, selection)
		add("Go to tagged commit", kEnter, selection)
		filter()
	case viewCompare:
		section = "Compare"
		add("File history", kFileLog, selection)
		add("Toggle compare base", kToggleBase, func(a *App) string {
			if !a.cv.canToggle() {
				return "no other base"
			}
			return ""
		})
		add("Back to Branches", kEsc, func(a *App) string {
			if a.cv.list.filter != "" {
				return "clear the filter first"
			}
			return ""
		})
		filter()
	case viewFileLog:
		unfiltered := func(a *App) string {
			if a.list().filter != "" {
				return "clear the filter first"
			}
			return ""
		}
		if a.fl.blame.on {
			section = "Blame"
			add("Show commit in history", kEnter, selection)
			add("Blame parent", kBlameParent, selection)
			add("Back to history", kBlame)
		} else {
			section = "File history"
			add("Blame file", kBlame, selection)
			add("Back", kEsc, unfiltered)
		}
		filter()
	case viewRebase:
		switch {
		case a.rb.running: // only the globals rebaseKey lets through
		case a.rb.fixup:
			section = "Fixup"
			add("Fold staged changes into commit", kEnter, idle, selection)
			add("Back to Status", kEsc)
		default:
			section = "Interactive rebase"
			add("Pick commit", kStepPick, selection)
			add("Squash commit", kStepSquash, selection)
			add("Fix up commit", kStepFixup, selection)
			add("Drop commit", kStepDrop, selection)
			add("Reword commit", kStepReword, selection)
			add("Move commit down", kStepDown, selection)
			add("Move commit up", kStepUp, selection)
			add("Run the rebase plan", kEnter, idle)
			add("Discard plan and go back", kEsc)
		}
	}
	return append(view, a.globalActions()...)
}

func (a *App) globalActions() []action {
	var out []action
	add := func(name string, bind key.Binding, avail ...func(*App) string) {
		out = append(out, action{name: name, section: sectionGlobal, bind: bind, avail: when(avail...)})
	}
	rebasing := a.view == viewRebase
	// rebaseKey swallows nearly everything while the plan runs, and fixupKey
	// everything but moving around.
	running := rebasing && a.rb.running
	picking := rebasing && a.rb.fixup

	if !running {
		add("Go to Branches", kView1)
		add("Go to Status", kView2)
		add("Go to Log", kView3)
		add("Go to Stash", kView4)
		add("Go to Reflog", kView5)
		add("Go to Worktrees", kView6)
		add("Go to Tags", kView7)
	}
	add("Switch pane", kTab)
	add("Toggle mouse", kMouse)
	add("Toggle split diff", kDiffSplit)
	// The plan editor takes f, p and r, and refuses P and F.
	if !rebasing {
		add("Refresh", kRefresh)
		add("Fetch", kFetch, idle)
		add("Pull (fast-forward only)", kPull, idle, hasUpstream)
		if a.view != viewTags { // P pushes the selected tag there
			add("Push", kPush, idle, canPush)
		}
		add("Force push (with lease)", kForce, idle, hasUpstream)
	}
	if !running && !picking {
		add("Continue operation", kContinue, idle, canContinue)
		add("Skip commit", kSkip, idle, canSkip)
		add("Abort operation", kAbort, idle, inProgress)
	}
	add("Show help", kHelp)
	add("Quit", kQuit)
	return out
}
