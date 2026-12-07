package git

// Fixup folds the staged changes into an earlier commit of the current branch
// (ADR 0015). It commits them as a `fixup!` commit and runs the interactive
// rebase of ADR 0014 with that commit moved behind its target.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// leftCommit wraps a failure that happened after the fixup! commit was made.
const leftCommit = "the fixup! commit was left on the branch (i folds it, 5 undoes it): %w"

// FixupScan is RebaseScan that also pins what is staged, so Fixup folds only
// what the user saw.
func (r Runner) FixupScan(ctx context.Context) (RebaseScan, error) {
	s, err := r.RebaseScan(ctx)
	if err != nil {
		return RebaseScan{}, err
	}
	// The tree is read first: a later change to the index makes it stale.
	if s.Index, err = r.indexTree(ctx); err != nil {
		return RebaseScan{}, err
	}
	st, err := r.Status(ctx)
	if err != nil {
		return RebaseScan{}, err
	}
	s.Staged = stagedPaths(st)
	return s, nil
}

// indexTree names the content of the index; it fails with conflicts in it.
func (r Runner) indexTree(ctx context.Context) (string, error) {
	res, err := r.Run(ctx, nil, "write-tree")
	if err != nil {
		return "", err
	}
	tree := strings.TrimSpace(res.Stdout)
	if !isFullHash(tree) {
		return "", fmt.Errorf("write-tree: unexpected output %q", tree)
	}
	return tree, nil
}

func stagedPaths(st Status) []string {
	var paths []string
	for _, f := range st.Files {
		if f.Staged() {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

// fixupSteps is the plan that folds the last commit of scan into target: every
// other commit is picked in order. target is a full hash.
func fixupSteps(scan RebaseScan, target string) ([]RebaseStep, error) {
	last := len(scan.Commits) - 1
	at := slices.IndexFunc(scan.Commits, func(c Commit) bool { return c.Hash == target })
	if at < 0 || at == last {
		return nil, fmt.Errorf("commit %s is not on the branch", short(target))
	}
	steps := make([]RebaseStep, 0, len(scan.Commits))
	for i, c := range scan.Commits[:last] {
		steps = append(steps, RebaseStep{Action: ActionPick, Commit: c})
		if i == at {
			steps = append(steps, RebaseStep{Action: ActionFixup, Commit: scan.Commits[last]})
		}
	}
	return steps, nil
}

// Fixup folds the staged changes into target, a commit of want, which comes
// from FixupScan. The caller must confirm first, as it rewrites history. Commit
// hooks run.
//
// Nothing changes if it refuses before committing, which it does when the
// branch or the index moved since want (ErrPreviewStale), the work tree isn't
// ready or the rebase would destroy an untracked file. A
// conflict returns a *RebaseStoppedError. Any other failure after the commit
// leaves the `fixup!` commit at the tip and says so: nothing is undone behind
// the user's back.
func (r Runner) Fixup(ctx context.Context, want RebaseScan, target string) error {
	if err := r.fixupPreflight(ctx, want, target); err != nil {
		return err
	}
	// target is one of the scanned commits, so a validated full hash.
	if _, err := r.Run(ctx, nil, "commit", "--quiet", "--no-edit", "--fixup="+target); err != nil {
		// git can fail after committing: a hook that outlives the timeout.
		after, cancel := afterContext(ctx)
		defer cancel()
		if head, headErr := r.resolveCommit(after, "HEAD"); headErr == nil && head != want.Head {
			return fmt.Errorf(leftCommit, err)
		}
		return err
	}
	err := r.foldTip(ctx, want, target)
	var stopped *RebaseStoppedError
	switch {
	case err == nil:
		return nil
	case !errors.As(err, &stopped):
		return fmt.Errorf(leftCommit, err)
	}
	after, cancel := afterContext(ctx)
	defer cancel()
	if r.foldEmptied(after) {
		return &RebaseStoppedError{fmt.Errorf("this empties the commit: C keeps it empty, X aborts (then drop it with i): %w", stopped.Err)}
	}
	return err
}

// afterContext is for reading the state ctx may have left behind.
func afterContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
}

// foldEmptied reports whether the rebase stopped because the fixup undoes
// everything its target does.
func (r Runner) foldEmptied(ctx context.Context) bool {
	done, err := r.readGitFile(ctx, "rebase-merge/done")
	if err != nil || !strings.HasPrefix(lastLine(done), "fixup ") {
		return false
	}
	// Exit 0 means the index matches the target's parent; conflicts differ.
	_, err = r.Run(ctx, nil, "diff", "--cached", "--quiet", "--no-ext-diff", "--ignore-submodules=none", "HEAD^", "--")
	return err == nil
}

// fixupPreflight refuses everything that can be known to make Fixup fail, so a
// refusal doesn't leave a commit behind.
func (r Runner) fixupPreflight(ctx context.Context, want RebaseScan, target string) error {
	if !isFullHash(want.Head) || !isFullHash(want.MergeBase) {
		return errors.New("no valid scan to check against")
	}
	if !isFullHash(target) || !slices.ContainsFunc(want.Commits, func(c Commit) bool { return c.Hash == target }) {
		return fmt.Errorf("commit %s is not on the branch", short(target))
	}
	// The fixup! commit has to fit in the range as well.
	if len(want.Commits) >= maxRebaseCommits {
		return fmt.Errorf("at most %d commits can be fixed up here", maxRebaseCommits-1)
	}
	op, err := r.InProgress(ctx)
	if err != nil {
		return err
	}
	if op != OpNone {
		return fmt.Errorf("a %s is already in progress", op)
	}
	cur, err := r.rebaseRange(ctx)
	if err != nil {
		return err
	}
	if cur.Branch != want.Branch || cur.Head != want.Head || cur.MergeBase != want.MergeBase {
		return fmt.Errorf("HEAD or the base %w", ErrPreviewStale)
	}
	st, err := r.Status(ctx)
	if err != nil {
		return err
	}
	for _, f := range st.Files {
		if f.Conflict || f.Unstaged() {
			return fmt.Errorf("there are unstaged changes in %s: stage or stash them first", f.Path)
		}
	}
	staged := stagedPaths(st)
	if len(staged) == 0 {
		return errors.New("nothing staged to fix up with")
	}
	tree, err := r.indexTree(ctx)
	if err != nil {
		return err
	}
	if tree != want.Index {
		return fmt.Errorf("the staged changes %w", ErrPreviewStale)
	}
	// A file removed from the index only is untracked once committed.
	return r.checkClobber(ctx, want.MergeBase+".."+want.Head, staged)
}

// foldTip rebases the commit just made on want.Head into target.
func (r Runner) foldTip(ctx context.Context, want RebaseScan, target string) error {
	scan, err := r.RebaseScan(ctx)
	if err != nil {
		return err
	}
	// The range has no merges, so it is a chain: exactly one commit on top of
	// the scanned head, or something else moved the branch.
	n := len(want.Commits)
	if scan.Branch != want.Branch || scan.MergeBase != want.MergeBase ||
		len(scan.Commits) != n+1 || scan.Commits[n-1].Hash != want.Head {
		return fmt.Errorf("HEAD or the base %w", ErrPreviewStale)
	}
	steps, err := fixupSteps(scan, target)
	if err != nil {
		return err
	}
	return r.InteractiveRebase(ctx, scan, steps)
}
