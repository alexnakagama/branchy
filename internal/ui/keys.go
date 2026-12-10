package ui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Key bindings. Update docs/keys.md when these change.
var (
	kQuit      = key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit"))
	kView1     = key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "branches"))
	kView2     = key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "status"))
	kView3     = key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "log"))
	kView4     = key.NewBinding(key.WithKeys("4"), key.WithHelp("4", "stash"))
	kView5     = key.NewBinding(key.WithKeys("5"), key.WithHelp("5", "reflog"))
	kView6     = key.NewBinding(key.WithKeys("6"), key.WithHelp("6", "worktrees"))
	kView7     = key.NewBinding(key.WithKeys("7"), key.WithHelp("7", "tags"))
	kTab       = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "switch pane"))
	kHelp      = key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help"))
	kPalette   = key.NewBinding(key.WithKeys("ctrl+p", ":"), key.WithHelp(":", "commands"))
	kMouse     = key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "toggle mouse"))
	kDiffSplit = key.NewBinding(key.WithKeys("|"), key.WithHelp("|", "toggle split diff"))
	kRefresh   = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh"))
	kFetch     = key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "fetch"))
	kPull      = key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pull (ff-only)"))
	kPush      = key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "push"))
	kForce     = key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "force push (with lease)"))
	kAbort     = key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "abort merge/rebase/cherry-pick/revert"))
	kContinue  = key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "continue merge/rebase/cherry-pick/revert"))
	kSkip      = key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "skip commit in rebase/cherry-pick/revert"))

	kUp     = key.NewBinding(key.WithKeys("k", "up"))
	kDown   = key.NewBinding(key.WithKeys("j", "down"))
	kTop    = key.NewBinding(key.WithKeys("g", "home"))
	kBottom = key.NewBinding(key.WithKeys("G", "end"))
	kPgUp   = key.NewBinding(key.WithKeys("ctrl+u", "pgup"))
	kPgDown = key.NewBinding(key.WithKeys("ctrl+d", "pgdown"))
	kFilter = key.NewBinding(key.WithKeys("/"))
	kEsc    = key.NewBinding(key.WithKeys("esc"))
	kEnter  = key.NewBinding(key.WithKeys("enter"))
)

// helpText is what the `?` overlay shows.
const helpText = `Global
  1 - 7      Branches / Status / Log / Stash / Reflog / Worktrees / Tags
  tab        switch between list and detail pane
  r          refresh          ?  toggle help      q  quit
  : ctrl+p   command palette: search the actions of this view and run one
  ctrl+o     mouse on / off (off: the terminal selects text as usual)
             (click selects, double click is enter, the wheel scrolls)
  |          diffs side by side / unified (side by side on its own when the
             diff pane is wide)
  f          fetch            p  pull (fast-forward only)
  P          push             F  force push (confirm lists what is overwritten)
             (asks for a remote if there are several and no upstream; if the
             remote is ahead it fetches and offers a rebase)
  C          continue a merge, rebase, cherry-pick or revert once conflicts
             are staged
  S          skip the commit a rebase, cherry-pick or revert stopped on
             (confirm)
  X          abort an in-progress merge, rebase, cherry-pick or revert
             (confirm)

Lists
  j k        move             g G  top / bottom   ctrl+d ctrl+u  page
  /          filter           esc  clear filter / close modal

Branches
  enter      switch (remote branch: create tracking branch)
  n          new branch from HEAD      R  rename
  d D        delete / force delete (confirm)
             (d on a remote branch deletes it ON THE REMOTE)
  u          set the upstream (empty input unsets it)
  m          merge into HEAD           b  rebase HEAD onto it
             (both preview what happens and confirm first)
  i          interactive rebase of the current branch (see below)
  K          cherry-pick: pick commits of the branch that HEAD lacks
             (tick them in a list, then confirm; X undoes the whole pick)
  c          clean up: delete merged, squash-merged and gone branches
             (pick them in a list, then confirm; merged ones are pre-ticked)

  w          new worktree with the branch checked out (prompt for the path)
             (wt marks a branch checked out in another worktree)
  v          compare: files the branch changes against the base, with diffs
  t          tag the branch tip (the detail shows the latest tag it contains)
  o          open the branch's pull request in the browser
             (#12 marks one; needs the gh CLI, --no-forge turns it off)

Status
  space      stage / unstage           a  stage all (confirm if conflicted)
  x          discard changes (confirm)
  c          commit                    A  amend last commit
             (the editor lists the staged files; esc keeps your draft)
  M          fold the staged changes into an earlier commit (confirm)
  s          stash all changes (optional message)
  O T        conflicted file: take ours / theirs whole (confirm)
  e          conflicted file: open in your git editor
             (then space marks it resolved)
  L          history of the file (see File history)
  tab        diff pane: hunk mode
    n N      next / previous hunk
    space    stage hunk (unstage in the staged section)
    x        discard hunk (confirm, unstaged only)
    v        select lines of the hunk; space and x then act on them
      j k    move               J K  extend the selection
      esc v  back to the hunk

Log
  enter      toggle patch / stat
  a          show the history of HEAD / of all branches and tags
  y          copy the full commit hash (the terminal must allow OSC 52)
  n          new branch at the commit (no switch)
  t          tag the commit
  V          revert the commit on HEAD (confirm; not for merges)
  K          cherry-pick it onto HEAD (confirm; not for merges)
  R          reset the current branch to it (pick soft / mixed / keep / hard,
             then confirm)
  o          check it out with a detached HEAD (confirm)
  L          history of one of its files (asks which)
  ctrl+f     search the whole history   esc  clear the search
             words: in the message      @name: author
             +text: added or removed    ~regex: in changed lines
             path:p: touching p         "..." keeps spaces

Stash
  enter      apply (keeps the stash)   o  pop (drops only if clean)
  d          drop (confirm)            s  stash all changes

Interactive rebase (i on the current branch)
  p s f d    pick / squash / fixup / drop the commit
  r          reword it (enter keeps the message)
  J K        move it down / up
  enter      run the plan (confirm)   esc  back, discarding it

Compare (v on a branch; read-only)
  j k        pick a file, its diff shows on the right
  t          compare with HEAD instead of the default base, and back
  L          history of the file on HEAD
  esc        back to Branches        r  recompute

File history (L on a file; read-only)
  j k        pick a commit, what it did to the file shows on the right
  B          blame the file as of that commit, and back
  esc        back to where you came from
  in blame:
    enter    show the line's commit in the history
    ,        blame the version before the line's commit
    esc B    back to the history

Reflog
  enter      toggle patch / stat
  n          new branch at the entry (no switch; a deleted branch keeps its name)
  R          reset the current branch to the entry (confirm; keeps uncommitted work)

Worktrees
  d          remove a clean worktree (confirm)
  c          prune entries whose directory is gone (confirm)

Tags
  enter      go to the tagged commit in Log
  n          new tag at HEAD (name, then message; esc cancels)
  t          (Branches, Log) tag the selected branch tip / commit
  P          push the tag        T  push all tags
  d          delete the local tag (confirm)
  D          delete it locally and on a remote (confirm)`

// View-specific bindings.
var (
	kNew      = key.NewBinding(key.WithKeys("n"))
	kRename   = key.NewBinding(key.WithKeys("R"))
	kDelete   = key.NewBinding(key.WithKeys("d"))
	kForceDel = key.NewBinding(key.WithKeys("D"))
	kMerge    = key.NewBinding(key.WithKeys("m"))
	kRebase   = key.NewBinding(key.WithKeys("b"))
	kCleanup  = key.NewBinding(key.WithKeys("c"))
	kPick     = key.NewBinding(key.WithKeys("K"))
	kReset    = key.NewBinding(key.WithKeys("R"))
	kRevert   = key.NewBinding(key.WithKeys("V"))
	kCompare  = key.NewBinding(key.WithKeys("v"))
	kWorktree = key.NewBinding(key.WithKeys("w"))
	kUpstream = key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "set upstream"))
	kPrune    = key.NewBinding(key.WithKeys("c"))
	kOpenPR   = key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open PR"))

	kInteractive = key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "interactive rebase"))
	kStepPick    = key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pick"))
	kStepSquash  = key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "squash"))
	kStepFixup   = key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "fixup"))
	kStepDrop    = key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "drop"))
	kStepReword  = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reword"))
	kStepDown    = key.NewBinding(key.WithKeys("J"), key.WithHelp("J", "move commit down"))
	kStepUp      = key.NewBinding(key.WithKeys("K"), key.WithHelp("K", "move commit up"))

	kPushTags   = key.NewBinding(key.WithKeys("T"))
	kTag        = key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tag"))
	kToggleBase = key.NewBinding(key.WithKeys("t"))

	kSpace    = key.NewBinding(key.WithKeys("space", " "))
	kStageAll = key.NewBinding(key.WithKeys("a"))
	kDiscard  = key.NewBinding(key.WithKeys("x"))
	kCommit   = key.NewBinding(key.WithKeys("c"))
	kAmend    = key.NewBinding(key.WithKeys("A"))
	kMeld     = key.NewBinding(key.WithKeys("M"), key.WithHelp("M", "fixup an earlier commit"))
	kOurs     = key.NewBinding(key.WithKeys("O"))
	kTheirs   = key.NewBinding(key.WithKeys("T"))
	kEdit     = key.NewBinding(key.WithKeys("e"))

	kNextHunk = key.NewBinding(key.WithKeys("n"))
	kPrevHunk = key.NewBinding(key.WithKeys("N"))

	kLineMode   = key.NewBinding(key.WithKeys("v"))
	kExtendDown = key.NewBinding(key.WithKeys("J"))
	kExtendUp   = key.NewBinding(key.WithKeys("K"))
	kLeaveLines = key.NewBinding(key.WithKeys("esc"))

	kCopy = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy commit hash"))

	kStash = key.NewBinding(key.WithKeys("s"))
	kPop   = key.NewBinding(key.WithKeys("o"))

	kCheckoutDetached = key.NewBinding(key.WithKeys("o"))

	kFileLog     = key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "file history"))
	kBlame       = key.NewBinding(key.WithKeys("B"), key.WithHelp("B", "blame"))
	kBlameParent = key.NewBinding(key.WithKeys(","), key.WithHelp(",", "blame parent"))
	kSearch      = key.NewBinding(key.WithKeys("ctrl+f"), key.WithHelp("ctrl+f", "search history"))
)

func (a *App) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == "ctrl+c" {
		return a.quit()
	}
	if a.modal != nil {
		return a.modalUpdate(msg)
	}
	if a.pal != nil {
		return a.paletteKey(msg)
	}
	// Unlike `:`, ctrl+p is never text, so it also works from help and filters.
	if msg.String() == "ctrl+p" {
		a.openPalette()
		return nil
	}
	// Nor is ctrl+o: it must also free the terminal's selection over those.
	if key.Matches(msg, kMouse) {
		a.toggleMouse()
		return nil
	}
	if a.help {
		a.helpKey(msg)
		return nil
	}
	if l := a.list(); l.filtering {
		l.handleKey(msg)
		return a.syncDetail(false)
	}
	// `|` is text, so unlike ctrl+o it comes after help and filters.
	if key.Matches(msg, kDiffSplit) {
		return a.toggleDiff()
	}

	if a.view == viewRebase {
		if cmd, ok := a.rebaseKey(msg); ok {
			return cmd
		}
	}

	// P pushes the selected tag here, not the branch.
	if a.view == viewTags && !a.detailFocus && key.Matches(msg, kPush) {
		if t, ok := a.tg.selected(); ok {
			return a.pushTag(t)
		}
		return nil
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
	case key.Matches(msg, kView7):
		return a.setView(viewTags)
	case key.Matches(msg, kTab):
		if a.detailFocus {
			a.detailFocus = false
		} else {
			a.enterDetail()
		}
		return nil
	case key.Matches(msg, kHelp):
		a.openHelp()
		return nil
	case key.Matches(msg, kPalette):
		a.openPalette()
		return nil
	case key.Matches(msg, kRefresh):
		a.err, a.info = "", ""
		return tea.Batch(a.refresh(), a.loadPRs())
	case key.Matches(msg, kFetch):
		return a.mutate("fetch", remoteTimeout, a.git.Fetch)
	case key.Matches(msg, kPull):
		return a.mutate("pull", remoteTimeout, a.git.Pull)
	case key.Matches(msg, kPush):
		return a.push()
	case key.Matches(msg, kForce):
		return a.startForcePush()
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
	case viewTags:
		return a.tagsKey(msg)
	case viewCompare:
		return a.compareKey(msg)
	case viewFileLog:
		return a.fileLogKey(msg)
	case viewRebase:
		return a.navigate(msg)
	default:
		return a.logKey(msg)
	}
}
