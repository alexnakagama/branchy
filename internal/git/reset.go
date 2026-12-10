package git

import (
	"context"
	"errors"
	"fmt"
)

// ResetMode is what Reset does with the index and the work tree.
type ResetMode string

// Reset modes, named after the `git reset` flags.
const (
	ResetSoft  ResetMode = "soft"  // keeps the index and the work tree
	ResetMixed ResetMode = "mixed" // resets the index, keeps the work tree
	ResetKeep  ResetMode = "keep"  // resets both, keeping uncommitted changes
	ResetHard  ResetMode = "hard"  // resets both, discarding uncommitted changes
)

// Reset moves the branch wantBranch (which must be the checked-out one) to the
// commit target. ResetHard discards uncommitted changes, so the caller must
// confirm first; with ResetKeep git refuses when the move would overwrite one.
// wantHead and wantBranch are what the user saw when confirming; the reset is
// refused with ErrPreviewStale if HEAD or the checked-out branch changed since.
// It is also refused on a detached or unborn HEAD and while an operation is in
// progress.
func (r Runner) Reset(ctx context.Context, mode ResetMode, wantBranch, wantHead, target string) error {
	switch mode {
	case ResetSoft, ResetMixed, ResetKeep, ResetHard:
	default:
		return fmt.Errorf("invalid reset mode %q", mode)
	}
	if !isFullHash(wantHead) {
		return errors.New("no valid HEAD to check against")
	}
	if !isFullHash(target) {
		return fmt.Errorf("invalid commit id %q", target)
	}
	head, err := r.resolveCommit(ctx, "HEAD")
	if err != nil {
		return err
	}
	if head != wantHead {
		return fmt.Errorf("HEAD %w", ErrPreviewStale)
	}
	op, err := r.InProgress(ctx)
	if err != nil {
		return err
	}
	if op != OpNone {
		return fmt.Errorf("a %s is already in progress", op)
	}
	st, err := r.Status(ctx)
	if err != nil {
		return err
	}
	switch {
	case st.Detached:
		return errors.New("HEAD is detached: switch to a branch first")
	case st.Initial:
		return errors.New("needs at least one commit")
	case wantBranch == "" || st.Branch != wantBranch:
		return fmt.Errorf("the checked-out branch %w", ErrPreviewStale)
	}
	got, err := r.resolveCommit(ctx, target)
	if err != nil {
		return fmt.Errorf("commit %s: %w", target[:7], err)
	}
	if got != target {
		return fmt.Errorf("commit %s: unexpected id %s", target[:7], got)
	}
	_, err = r.Run(ctx, nil, "reset", "--"+string(mode), "--end-of-options", target, "--")
	return err
}

// ResetKeep is Reset with the mode ResetKeep.
func (r Runner) ResetKeep(ctx context.Context, wantBranch, wantHead, target string) error {
	return r.Reset(ctx, ResetKeep, wantBranch, wantHead, target)
}
