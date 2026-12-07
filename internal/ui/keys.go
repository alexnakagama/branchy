package ui

import "charm.land/bubbles/v2/key"

// Key bindings. Update docs/keys.md when these change.
var (
	kQuit     = key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit"))
	kView1    = key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "branches"))
	kView2    = key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "status"))
	kView3    = key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "log"))
	kView4    = key.NewBinding(key.WithKeys("4"), key.WithHelp("4", "stash"))
	kView5    = key.NewBinding(key.WithKeys("5"), key.WithHelp("5", "reflog"))
	kView6    = key.NewBinding(key.WithKeys("6"), key.WithHelp("6", "worktrees"))
	kTab      = key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "switch pane"))
	kHelp     = key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help"))
	kRefresh  = key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh"))
	kFetch    = key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "fetch"))
	kPull     = key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "pull (ff-only)"))
	kPush     = key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "push"))
	kForce    = key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "force push (with lease)"))
	kAbort    = key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "abort merge/rebase/cherry-pick"))
	kContinue = key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "continue merge/rebase/cherry-pick"))
	kSkip     = key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "skip commit in rebase/cherry-pick"))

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
  1 - 6      Branches / Status / Log / Stash / Reflog / Worktrees
  tab        switch between list and detail pane
  r          refresh          ?  toggle help      q  quit
  f          fetch            p  pull (fast-forward only)
  P          push             F  force push (with lease, confirm)
  C          continue a merge, rebase or cherry-pick once conflicts are staged
  S          skip the commit a rebase or cherry-pick stopped on (confirm)
  X          abort an in-progress merge, rebase or cherry-pick (confirm)

Lists
  j k        move             g G  top / bottom   ctrl+d ctrl+u  page
  /          filter           esc  clear filter / close modal

Branches
  enter      switch (remote branch: create tracking branch)
  n          new branch from HEAD      R  rename
  d D        delete / force delete (confirm)
  m          merge into HEAD           b  rebase HEAD onto it
             (both preview what happens and confirm first)
  K          cherry-pick: pick commits of the branch that HEAD lacks
             (tick them in a list, then confirm; X undoes the whole pick)
  c          clean up: delete merged, squash-merged and gone branches
             (pick them in a list, then confirm; merged ones are pre-ticked)

  w          new worktree with the branch checked out (prompt for the path)
             (wt marks a branch checked out in another worktree)
  v          compare: files the branch changes against the base, with diffs

Status
  space      stage / unstage           a  stage all (confirm if conflicted)
  x          discard changes (confirm)
  c          commit                    A  amend last commit
  s          stash all changes (optional message)
  O T        conflicted file: take ours / theirs whole (confirm)
  e          conflicted file: open in your git editor
             (then space marks it resolved)
  tab        diff pane: hunk mode
    n N      next / previous hunk
    space    stage hunk (unstage in the staged section)
    x        discard hunk (confirm, unstaged only)

Log
  enter      toggle patch / stat

Stash
  enter      apply (keeps the stash)   o  pop (drops only if clean)
  d          drop (confirm)            s  stash all changes

Compare (v on a branch; read-only)
  j k        pick a file, its diff shows on the right
  t          compare with HEAD instead of the default base, and back
  esc        back to Branches        r  recompute

Reflog
  enter      toggle patch / stat
  n          new branch at the entry (no switch; a deleted branch keeps its name)
  R          reset the current branch to the entry (confirm; keeps uncommitted work)

Worktrees
  d          remove a clean worktree (confirm)
  c          prune entries whose directory is gone (confirm)`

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
	kCompare  = key.NewBinding(key.WithKeys("v"))
	kWorktree = key.NewBinding(key.WithKeys("w"))
	kPrune    = key.NewBinding(key.WithKeys("c"))

	kToggleBase = key.NewBinding(key.WithKeys("t"))

	kSpace    = key.NewBinding(key.WithKeys("space", " "))
	kStageAll = key.NewBinding(key.WithKeys("a"))
	kDiscard  = key.NewBinding(key.WithKeys("x"))
	kCommit   = key.NewBinding(key.WithKeys("c"))
	kAmend    = key.NewBinding(key.WithKeys("A"))
	kOurs     = key.NewBinding(key.WithKeys("O"))
	kTheirs   = key.NewBinding(key.WithKeys("T"))
	kEdit     = key.NewBinding(key.WithKeys("e"))

	kNextHunk = key.NewBinding(key.WithKeys("n"))
	kPrevHunk = key.NewBinding(key.WithKeys("N"))

	kStash = key.NewBinding(key.WithKeys("s"))
	kPop   = key.NewBinding(key.WithKeys("o"))
)
