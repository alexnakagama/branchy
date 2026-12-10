package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Revert commits the inverse of the commit hash on top of HEAD, with git's
// default message. wantHead is the HEAD the user saw when confirming; the
// revert is refused with ErrPreviewStale if HEAD moved since. Merge commits are
// refused. On conflicts git leaves the revert in progress and returns an error.
func (r Runner) Revert(ctx context.Context, wantHead, hash string) error {
	if !isFullHash(wantHead) {
		return errors.New("no valid HEAD to check against")
	}
	if !isFullHash(hash) {
		return fmt.Errorf("invalid commit id %q", hash)
	}
	head, err := r.resolveCommit(ctx, "HEAD")
	if err != nil {
		return err
	}
	if head != wantHead {
		return fmt.Errorf("HEAD %w", ErrPreviewStale)
	}
	if err := r.preflight(ctx); err != nil {
		return err
	}
	// The commit id followed by one id per parent.
	res, err := r.Run(ctx, nil, "rev-list", "--parents", "-n", "1", "--end-of-options", hash+"^{commit}", "--")
	if err != nil {
		return fmt.Errorf("commit %s: %w", hash[:7], err)
	}
	if len(strings.Fields(res.Stdout)) > 2 {
		return errors.New("can't revert a merge commit")
	}
	_, err = r.Run(ctx, nil, "revert", "--no-edit", "--end-of-options", hash)
	return err
}
