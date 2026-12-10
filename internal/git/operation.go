package git

import (
	"context"
	"errors"
	"fmt"
)

// Continue finishes an in-progress merge, rebase, cherry-pick or revert after
// its conflicts were resolved and staged. op is the operation the caller saw; it is refused if
// another one is in progress now. git's prepared message is used as is
// (GIT_EDITOR=true), so no editor opens.
func (r Runner) Continue(ctx context.Context, op Operation) error {
	if op != OpMerge && op != OpRebase && op != OpCherryPick && op != OpRevert {
		if op == OpNone {
			return errors.New("nothing to continue")
		}
		return fmt.Errorf("continue the %s outside branchy", op)
	}
	if err := r.expectInProgress(ctx, op); err != nil {
		return err
	}
	cfg, _ := r.resumeState(ctx, op)
	_, err := r.Run(ctx, nil, append(cfg, string(op), "--continue")...)
	defer r.tidyRebaseFiles(context.WithoutCancel(ctx))
	if err != nil && op == OpCherryPick && r.pickIsEmpty(ctx) {
		return ErrEmptyPick
	}
	return err
}

// ErrEmptyPick is returned by Continue when resolving the conflicts left
// nothing of the commit being picked.
var ErrEmptyPick = errors.New("nothing is left of this commit: skip it (S)")

// pickIsEmpty reports whether a commit is being picked and nothing is staged.
func (r Runner) pickIsEmpty(ctx context.Context) bool {
	if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "--quiet", "CHERRY_PICK_HEAD"); err != nil {
		return false
	}
	_, err := r.Run(ctx, nil, "diff", "--cached", "--quiet", "--no-ext-diff")
	return err == nil
}

// Skip drops the commit an in-progress rebase, cherry-pick or revert stopped on
// and goes on with the rest. The caller must confirm first: the commit's changes,
// including any conflict resolution, are dropped. op is the operation the
// caller saw; it is refused if another one is in progress now.
func (r Runner) Skip(ctx context.Context, op Operation) error {
	if op == OpNone {
		return errors.New("nothing to skip")
	}
	if op != OpRebase && op != OpCherryPick && op != OpRevert {
		return fmt.Errorf("skip does not apply to a %s", op)
	}
	if err := r.expectInProgress(ctx, op); err != nil {
		return err
	}
	cfg, ours := r.resumeState(ctx, op)
	// `--skip` can't skip an exec line: it would only run it again.
	if ours && r.stoppedOnExec(ctx) {
		return errors.New("the rebase stopped on a step, not a commit: C retries it, X aborts")
	}
	_, err := r.Run(ctx, nil, append(cfg, string(op), "--skip")...)
	r.tidyRebaseFiles(context.WithoutCancel(ctx))
	return err
}

// expectInProgress refuses unless op is the operation in progress.
func (r Runner) expectInProgress(ctx context.Context, op Operation) error {
	cur, err := r.InProgress(ctx)
	if err != nil {
		return err
	}
	switch cur {
	case op:
		return nil
	case OpNone:
		return fmt.Errorf("no %s in progress; refresh", op)
	}
	return fmt.Errorf("a %s is in progress, not a %s; refresh", cur, op)
}

// Abort aborts an in-progress operation.
func (r Runner) Abort(ctx context.Context, op Operation) error {
	switch op {
	case OpMerge, OpRebase, OpAm, OpCherryPick, OpRevert:
		_, err := r.Run(ctx, nil, string(op), "--abort")
		r.tidyRebaseFiles(context.WithoutCancel(ctx))
		return err
	}
	return errors.New("nothing to abort")
}
