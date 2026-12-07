package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// maxReflog caps how many reflog entries ListReflog returns.
const maxReflog = 500

// ReflogEntry is one entry of HEAD's reflog.
type ReflogEntry struct {
	// Hash is the full commit id HEAD pointed at after the action; Short is its abbreviation.
	Hash, Short string
	// Selector is the position at load time ("HEAD@{3}"), for orientation only:
	// positions shift after every action, so nothing addresses an entry by it.
	Selector string
	// Action is the kind of entry ("commit", "checkout", "rebase (finish)"),
	// "" when the subject has an unknown form.
	Action string
	// Message is the rest of the subject, or the whole subject when Action is "".
	Message string
	Date    time.Time
}

const (
	reflogFields = 4
	// --date=unix makes %gd print HEAD@{<unix time>}; the time is taken from
	// it and the selector is rebuilt from the position.
	reflogFormat = "--format=%H%x00%h%x00%gd%x00%gs%x00"
)

// ListReflog lists HEAD's reflog, newest first, at most 500 entries. A
// repository without commits (or with an empty reflog) gives an empty list.
func (r Runner) ListReflog(ctx context.Context) ([]ReflogEntry, error) {
	has, err := r.HasCommits(ctx)
	if err != nil || !has {
		return nil, err
	}
	res, err := r.Run(ctx, nil, "reflog", "show", "--date=unix", reflogFormat, "-n", strconv.Itoa(maxReflog), "--end-of-options", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	return parseReflog(res.Stdout)
}

func parseReflog(out string) ([]ReflogEntry, error) {
	recs, err := splitFields(out, reflogFields, "reflog")
	if err != nil {
		return nil, err
	}
	var entries []ReflogEntry
	for i, f := range recs {
		if !isFullHash(f[0]) {
			return nil, fmt.Errorf("parse reflog: bad commit id %q", f[0])
		}
		ts, err := parseSelectorTime(f[2])
		if err != nil {
			return nil, err
		}
		action, msg := splitReflogSubject(f[3])
		entries = append(entries, ReflogEntry{
			Hash: f[0], Short: f[1], Selector: "HEAD@{" + strconv.Itoa(i) + "}",
			Action: action, Message: msg, Date: time.Unix(ts, 0),
		})
	}
	return entries, nil
}

// parseSelectorTime extracts the unix time from "HEAD@{1700000000}".
func parseSelectorTime(sel string) (int64, error) {
	_, rest, ok := strings.Cut(sel, "@{")
	if ok {
		if n, ok := strings.CutSuffix(rest, "}"); ok {
			if ts, err := strconv.ParseInt(n, 10, 64); err == nil {
				return ts, nil
			}
		}
	}
	return 0, fmt.Errorf("parse reflog: bad selector %q", sel)
}

// splitReflogSubject splits "commit: msg" into its action and message. A
// subject without ": " has no action.
func splitReflogSubject(s string) (action, msg string) {
	if a, m, ok := strings.Cut(s, ": "); ok {
		return a, m
	}
	return "", s
}

// CreateBranchAt creates the local branch name at the commit hash without
// switching to it. It never overwrites an existing branch. hash must be a full
// commit id, such as the ones a reflog entry carries.
func (r Runner) CreateBranchAt(ctx context.Context, name, hash string) error {
	if !isFullHash(hash) {
		return fmt.Errorf("invalid commit id %q", hash)
	}
	if err := r.ValidateBranchName(ctx, name); err != nil {
		return err
	}
	// rev-parse would also accept a tag or tree-ish; the id must be a commit
	// that still exists (gc may have pruned it).
	got, err := r.resolveCommit(ctx, hash)
	if err != nil {
		return fmt.Errorf("commit %s: %w", hash[:7], err)
	}
	if got != hash {
		return fmt.Errorf("commit %s: unexpected id %s", hash[:7], got)
	}
	// Without --force, git refuses a name that is already taken.
	_, err = r.Run(ctx, nil, "branch", "--end-of-options", name, hash)
	return err
}

// ResetKeep moves the branch wantBranch (which must be the checked-out one) to the commit target with
// `git reset --keep`: uncommitted changes are kept, and git refuses when the
// move would overwrite one. wantHead and wantBranch are what the user saw when
// confirming; the reset is refused with ErrPreviewStale if HEAD or the
// checked-out branch changed since. It is also
// refused on a detached or unborn HEAD and while an operation is in progress.
func (r Runner) ResetKeep(ctx context.Context, wantBranch, wantHead, target string) error {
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
	_, err = r.Run(ctx, nil, "reset", "--keep", "--end-of-options", target, "--")
	return err
}
