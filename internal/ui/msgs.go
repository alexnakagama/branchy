package ui

import (
	"os/exec"

	"github.com/alexnakagama/branchy/internal/forge"
	"github.com/alexnakagama/branchy/internal/git"
)

// Messages produced by tea.Cmds. Every git call reports back through one of
// these; nothing blocks in Update or View.

// branchesMsg carries a fresh branch list.
type branchesMsg struct {
	seq      int
	branches []git.Branch
	head     string // current branch name, "" when detached
	detached bool
	// base is the ref branches are compared with for the `merged` tag
	// ("" when it could not be worked out); merged holds the local refs
	// already merged into it.
	base   string
	merged map[string]bool
	// remotes are the configured remote names.
	remotes []string
	err     error
}

// statusMsg carries a fresh work-tree status.
type statusMsg struct {
	seq    int
	status git.Status
	op     git.Operation
	// unpushed is empty when there is nothing to push or it couldn't be read.
	unpushed git.Unpushed
	// counts is empty when there are no changes or it couldn't be read.
	counts git.LineCounts
	err    error
	// The rest is for auto-refresh. full says this is part of a whole refresh,
	// whose watch and stamp were taken before any of it read, so a change during
	// it is seen by the next poll. files and fileStamp are the listed files,
	// which are only known after status ran.
	full      bool
	watch     []string
	stamp     git.Stamp
	files     []string
	fileStamp git.Stamp
}

// prsMsg carries the pull requests by branch name. seq is App.br.prSeq.
type prsMsg struct {
	seq int
	prs map[string]forge.PR
	err error
}

// openedMsg says whether the browser was started for pull request number.
type openedMsg struct {
	number int
	err    error
}

// autoTickMsg asks for a poll; gen drops all but the pending tick.
type autoTickMsg struct{ gen int }

// pollMsg carries what a poll saw. seq is the refresh it is to be compared
// with. status is nil unless polledStatus ran `git status` and it worked.
type pollMsg struct {
	seq              int
	stamp, fileStamp git.Stamp
	polledStatus     bool
	status           *git.Status
}

// logMsg carries the Log view's rows. seq is logView.seq, not App.seq, and all
// and query are the scope and search ("" for none) the rows were read with.
// head is HEAD's commit id, set only for a search.
type logMsg struct {
	seq   int
	all   bool
	query string
	head  string
	rows  []git.GraphRow
	err   error
}

// stashMsg carries the stash list.
type stashMsg struct {
	seq     int
	stashes []git.Stash
	err     error
}

// reflogMsg carries HEAD's reflog.
type reflogMsg struct {
	seq     int
	entries []git.ReflogEntry
	err     error
}

// worktreesMsg carries the worktree list. err can come with a partial list
// when only some entries could not be read.
type worktreesMsg struct {
	seq       int
	worktrees []git.Worktree
	err       error
}

// tagsMsg carries the tag list.
type tagsMsg struct {
	seq  int
	tags []git.Tag
	err  error
}

// compareMsg carries a branch comparison (`v`). base and target say what it
// was computed for, so an answer for a view that has moved on is dropped.
type compareMsg struct {
	seq          int
	base, target string
	cmp          git.Comparison
	err          error
}

// fileLogMsg carries the commits that touched a file (`L`). seq is
// fileLogView.seq.
type fileLogMsg struct {
	seq     int
	path    string
	commits []git.FileCommit
	err     error
}

// commitFilesMsg carries the files of a commit, to pick one for its history
// (`L` in Log). seq is logView.filesSeq.
type commitFilesMsg struct {
	seq   int
	hash  string
	files []git.ChangedFile
	err   error
}

// blameMsg carries a blame (`B`, `,`), with its rows already drawn. seq is
// blameState.seq.
type blameMsg struct {
	seq       int
	rev, path string
	lines     []git.BlameLine
	rows      []string
	err       error
}

// detailMsg carries what was loaded for the right pane. key and gen identify
// the request so a slow answer for a stale selection or an older load is
// dropped. res is already sanitized and capped; it is drawn by a render Cmd.
type detailMsg struct {
	key string
	gen int // load generation; only the latest load for a key is shown
	res detailResult
	err error
}

// renderedMsg carries the right pane drawn for one width and diff mode. It is
// dropped when the load, the width or the mode has moved on.
type renderedMsg struct {
	key   string
	gen   int
	width int
	split bool // drawn side by side
	rows  []string
	// rowOf maps a line index of the loaded text to its row.
	rowOf []int
	err   error
}

// resizeSettledMsg ends the debounce of a resize; seq says which one.
type resizeSettledMsg struct{ seq int }

// opDoneMsg reports the end of a mutating git operation.
type opDoneMsg struct {
	name string
	err  error
	// info says what a successful operation did; "" shows "name: done".
	info string
	// deleted are the branches the operation really deleted, even when err is
	// set; they are remembered for the Reflog view.
	deleted []git.Candidate
}

// forcePreviewMsg carries what a force push (`F`) would do, or why it can't.
type forcePreviewMsg struct {
	plan git.ForcePlan
	err  error
}

// stagedMsg carries the staged changes listed under the commit editor (`c`).
// into is the dialog that asked, so a late answer can't land in another one.
type stagedMsg struct {
	into  *modal
	files []git.ChangedFile
	err   error
}

// amendMsg carries the message of the commit being amended.
type amendMsg struct {
	message string
	err     error
}

// integrateMsg carries the preview for a merge (`m`) or rebase (`b`), or why
// it can't start: refusal is a preflight message from fresh state.
type integrateMsg struct {
	kind    string // kindMerge or kindRebase
	branch  git.Branch
	head    string // the checked-out branch when the preview was taken
	in      git.Integration
	refusal string
	err     error
}

// rebaseScanMsg carries the commits for an interactive rebase (`i`) or a fixup
// (`M`), or why it can't start: refusal is a preflight message from fresh state.
type rebaseScanMsg struct {
	fixup   bool
	scan    git.RebaseScan
	refusal string
	err     error
}

// rebaseMessageMsg carries the message of a commit about to be reworded. seq
// drops one that arrives after the view was left or reopened.
type rebaseMessageMsg struct {
	seq     int
	commit  git.Commit
	message string
	err     error
}

// pickMsg carries the cherry-pick candidates of a branch (`K`), or why the
// pick can't start: refusal is a preflight message from fresh state.
type pickMsg struct {
	branch  git.Branch
	head    string // the checked-out branch when the scan was taken
	scan    git.CherryScan
	refusal string
	err     error
}

// cleanupMsg carries the result of the branch cleanup scan (`c`).
type cleanupMsg struct {
	base  string
	cands []git.Candidate
	err   error
}

// editorReadyMsg carries the editor command for a conflicted file, built by
// internal/git; the UI only hands it to tea.ExecProcess.
type editorReadyMsg struct {
	cmd *exec.Cmd
	err error
}

// editorDoneMsg reports that the editor exited and the TUI is back.
type editorDoneMsg struct{ err error }
