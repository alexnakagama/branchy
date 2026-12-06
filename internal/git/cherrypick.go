package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// maxCherryCandidates caps how many commits CherryCandidates returns.
const maxCherryCandidates = 200

// maxCherryPick caps how many commits one CherryPick call accepts, so the
// argument list stays small.
const maxCherryPick = 1000

// isFullHash reports whether h is a full commit id (SHA-1 or SHA-256), never an abbreviation.
func isFullHash(h string) bool {
	return (len(h) == 40 || len(h) == 64) && hashRe.MatchString(h)
}

// CherryScan is the result of CherryCandidates.
type CherryScan struct {
	// Head is the full hash of HEAD the scan was made against; pass it to
	// CherryPick so the pick is refused if HEAD moved since.
	Head string
	// Commits are the candidates, oldest first (at most 200, the newest ones).
	Commits []Commit
	// Total is how many candidates there are, which can exceed len(Commits).
	Total int
}

// CherryCandidates lists the commits of ref (a full refs/heads/ or
// refs/remotes/ ref) that HEAD lacks, oldest first: merge commits and commits
// whose change is already in HEAD are left out. At most 200 are returned, the
// newest ones; Total is how many there are.
func (r Runner) CherryCandidates(ctx context.Context, ref string) (CherryScan, error) {
	if err := checkIntegrationRef(ref); err != nil {
		return CherryScan{}, err
	}
	// One hash each for the whole scan, so the count and the list agree.
	head, target, err := r.resolveIntegration(ctx, ref)
	if err != nil {
		return CherryScan{}, err
	}
	scan := CherryScan{Head: head}
	rng := head + "..." + target
	res, err := r.Run(ctx, nil, "rev-list", "--count", "--cherry-pick", "--right-only", "--no-merges", "--end-of-options", rng, "--")
	if err != nil {
		return CherryScan{}, err
	}
	if scan.Total, err = parseCount(strings.TrimSuffix(res.Stdout, "\n")); err != nil {
		return CherryScan{}, err
	}
	if scan.Total == 0 {
		return scan, nil
	}
	res, err = r.Run(ctx, nil, "log", commitFormat, "--cherry-pick", "--right-only", "--no-merges", "--reverse",
		"-n", strconv.Itoa(maxCherryCandidates), "--end-of-options", rng, "--")
	if err != nil {
		return CherryScan{}, err
	}
	if scan.Commits, err = parseCommits(res.Stdout); err != nil {
		return CherryScan{}, err
	}
	for _, c := range scan.Commits {
		if !isFullHash(c.Hash) {
			return CherryScan{}, fmt.Errorf("log: unexpected commit id %q", c.Hash)
		}
	}
	return scan, nil
}

// CherryPick applies the commits, in the order given (oldest first), onto
// HEAD. wantHead is the HEAD the user saw when choosing; the pick is refused
// with ErrPreviewStale if HEAD moved since. On conflicts git leaves the
// cherry-pick in progress and returns an error.
func (r Runner) CherryPick(ctx context.Context, wantHead string, hashes []string) error {
	if len(hashes) == 0 {
		return errors.New("no commits to cherry-pick")
	}
	if len(hashes) > maxCherryPick {
		return fmt.Errorf("too many commits to cherry-pick at once (max %d)", maxCherryPick)
	}
	if !isFullHash(wantHead) {
		return errors.New("no valid HEAD to check against")
	}
	seen := make(map[string]bool, len(hashes))
	for _, h := range hashes {
		if !isFullHash(h) {
			return fmt.Errorf("invalid commit id %q", h)
		}
		if seen[h] {
			return fmt.Errorf("commit %s listed twice", h[:7])
		}
		seen[h] = true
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
	// Each id must still name a commit; rev-parse would also accept a tag or
	// a tree-ish, which cherry-pick would then misread.
	for _, h := range hashes {
		if _, err := r.resolveCommit(ctx, h); err != nil {
			return fmt.Errorf("commit %s: %w", h[:7], err)
		}
	}
	args := append([]string{"cherry-pick", "--end-of-options"}, hashes...)
	_, err = r.Run(ctx, nil, args...)
	return err
}
