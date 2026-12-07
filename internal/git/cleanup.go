package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Branch cleanup (ADR 0007): find local branches whose work is already in the
// default branch, and delete them in bulk behind a stale-hash guard.

// Reason says why a branch is a cleanup candidate.
type Reason string

// Candidate reasons.
const (
	// ReasonMerged: the branch tip is reachable from the base.
	ReasonMerged Reason = "merged"
	// ReasonSquashed: the base has the branch's changes under other commits
	// (a squash merge or a rebase merge).
	ReasonSquashed Reason = "squash-merged"
	// ReasonEmpty: the branch points at the base's own commit, so it has no
	// work of its own (typically a branch created and not yet committed to).
	ReasonEmpty Reason = "empty"
	// ReasonGone: the branch's upstream was deleted, but the branch is not
	// merged, so deleting it can lose commits.
	ReasonGone Reason = "gone"
)

// Candidate is a local branch that can be deleted. Hash is the full hash the
// branch had when it was analysed; DeleteBranches refuses the branch if it
// points anywhere else by then.
type Candidate struct {
	Name   string
	Hash   string
	Reason Reason
}

// neverDelete are long-lived branch names that are never candidates, even when
// they are ancestors of the base (a develop-based layout keeps main behind it).
var neverDelete = []string{"main", "master", "develop", "trunk"}

// CleanupCandidates scans the local branches in branches and returns those
// that can be deleted, in the same order: merged into base, squash- or
// rebase-merged into it, empty, or gone. Never candidates: a branch checked
// out here or in another worktree, base itself, the local twin of a remote
// base and main/master/develop/trunk. Every branch is analysed at the hash
// read here, which is what DeleteBranches later checks.
func (r Runner) CleanupCandidates(ctx context.Context, base string, branches []Branch) ([]Candidate, error) {
	if err := checkBase(base); err != nil {
		return nil, err
	}
	baseHash, err := r.resolveCommit(ctx, base)
	if err != nil {
		return nil, err
	}
	current, _, err := r.CurrentBranch(ctx)
	if err != nil {
		return nil, err
	}

	skip := map[string]bool{base: true}
	for _, n := range neverDelete {
		skip["refs/heads/"+n] = true
	}
	if current != "" {
		skip["refs/heads/"+current] = true
	}
	for _, b := range branches {
		// git refuses to delete a branch another worktree has checked out.
		if b.Elsewhere() {
			skip[b.Ref] = true
		}
	}
	if strings.HasPrefix(base, "refs/remotes/") {
		for _, b := range branches {
			if b.IsRemote() && b.Ref == base {
				skip["refs/heads/"+b.Short] = true
			}
		}
	}

	// Merged first, with the hashes it matched; then every tip for the rest.
	// A branch is analysed at exactly one hash.
	out, err := r.mergedRefs(ctx, base, "%(refname)%00%(objectname)%00")
	if err != nil {
		return nil, err
	}
	merged, err := parseRefHashes(out)
	if err != nil {
		return nil, err
	}
	res, err := r.Run(ctx, nil, "for-each-ref", "--format=%(refname)%00%(objectname)%00", "refs/heads/")
	if err != nil {
		return nil, err
	}
	tips, err := parseRefHashes(res.Stdout)
	if err != nil {
		return nil, err
	}

	sq := &squashCheck{r: r, baseHash: baseHash, baseIDs: map[string]map[string]bool{}}
	var cands []Candidate
	for _, b := range branches {
		if b.IsRemote() || !strings.HasPrefix(b.Ref, "refs/heads/") || skip[b.Ref] {
			continue
		}
		name := strings.TrimPrefix(b.Ref, "refs/heads/")
		if h, ok := merged[b.Ref]; ok {
			reason := ReasonMerged
			if h == baseHash {
				reason = ReasonEmpty
			}
			cands = append(cands, Candidate{Name: name, Hash: h, Reason: reason})
			continue
		}
		tip, ok := tips[b.Ref]
		if !ok {
			continue // deleted since the list was read
		}
		squashed, err := sq.check(ctx, tip)
		if err != nil {
			return nil, err
		}
		switch {
		case squashed:
			cands = append(cands, Candidate{Name: name, Hash: tip, Reason: ReasonSquashed})
		case b.Gone:
			cands = append(cands, Candidate{Name: name, Hash: tip, Reason: ReasonGone})
		}
	}
	return cands, nil
}

// DeleteBranches force-deletes the candidates. -D is needed because -d
// compares with HEAD and the upstream, not with the base; the guard is that
// each branch must still point at the hash it was analysed at and must not be
// checked out. A branch that fails is kept and named in the returned error;
// the others are still deleted. The candidates actually deleted are returned
// even when the error is not nil.
func (r Runner) DeleteBranches(ctx context.Context, cands []Candidate) ([]Candidate, error) {
	var errs []error
	var deleted []Candidate
	for _, c := range cands {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if err := r.deleteCandidate(ctx, c); err != nil {
			// One line each, so a few failures all fit in the UI's error line.
			errs = append(errs, fmt.Errorf("%s kept: %s", c.Name, strings.TrimPrefix(lastLineOf(err), "git branch: ")))
			continue
		}
		deleted = append(deleted, c)
	}
	return deleted, errors.Join(errs...)
}

// lastLineOf is the last non-empty line of err's text: the message git ends with.
func lastLineOf(err error) string { return lastLine(err.Error()) }

// errMovedSinceScan is why DeleteBranches keeps a branch whose tip changed.
var errMovedSinceScan = errors.New("it moved since the scan; scan again")

func (r Runner) deleteCandidate(ctx context.Context, c Candidate) error {
	if err := r.validateExisting(ctx, c.Name); err != nil {
		return err
	}
	if !hashRe.MatchString(c.Hash) {
		return errors.New("no hash to check against")
	}
	// Resolve the full ref, so a tag of the same name can't answer for it.
	now, err := r.resolveCommit(ctx, "refs/heads/"+c.Name)
	if err != nil {
		return err
	}
	if now != c.Hash {
		return errMovedSinceScan
	}
	cur, _, err := r.CurrentBranch(ctx)
	if err != nil {
		return err
	}
	if cur == c.Name {
		return errors.New("it is checked out now")
	}
	_, err = r.Run(ctx, nil, "branch", "--delete", "--force", "--", c.Name)
	return err
}
