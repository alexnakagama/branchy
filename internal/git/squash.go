package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// maxBaseCommits caps check (b): when the base has more commits than this
// since a branch forked, the branch is not checked for a squash merge.
const maxBaseCommits = 2000

// diffFlags pin the patch format so user config can't change patch-ids
// (ADR 0005 rule 3). --binary makes binary changes part of the id.
var diffFlags = []string{"--no-ext-diff", "--no-textconv", "--no-renames", "--no-relative", "--no-color",
	"--binary", "-U3", "--src-prefix=a/", "--dst-prefix=b/"}

// cherryLine is one line of `git cherry`: a commit of the branch and whether
// the upstream has no equivalent of it ("+") or has one ("-").
type cherryLine struct {
	Missing bool
	Hash    string
}

// parseCherry parses `git cherry` output: "+ <sha>" or "- <sha>" per line.
func parseCherry(out string) ([]cherryLine, error) {
	var lines []cherryLine
	for _, l := range strings.Split(out, "\n") {
		if l == "" {
			continue
		}
		sign, hash, ok := strings.Cut(l, " ")
		if !ok || (sign != "+" && sign != "-") || !hashRe.MatchString(hash) {
			return nil, fmt.Errorf("parse cherry: malformed line %q", l)
		}
		lines = append(lines, cherryLine{Missing: sign == "+", Hash: hash})
	}
	return lines, nil
}

// patchID is one line of `git patch-id`: the id and the commit it was read
// from (all zeros when the input had no commit header).
type patchID struct{ ID, Commit string }

// parsePatchIDs parses `git patch-id` output: "<patch-id> <commit>" per line.
func parsePatchIDs(out string) ([]patchID, error) {
	var ids []patchID
	for _, l := range strings.Split(out, "\n") {
		if l == "" {
			continue
		}
		id, commit, ok := strings.Cut(l, " ")
		if !ok || !hashRe.MatchString(id) || !hashRe.MatchString(commit) {
			return nil, fmt.Errorf("parse patch-id: malformed line %q", l)
		}
		ids = append(ids, patchID{ID: id, Commit: commit})
	}
	return ids, nil
}

// squashCheck decides whether a branch tip was squash- or rebase-merged into
// the base. It caches the base's patch-ids per merge-base, since many
// branches fork from the same commit.
type squashCheck struct {
	r        Runner
	baseHash string
	// baseIDs maps a merge-base to the patch-ids of the base commits after it;
	// a nil value means the base side could not be read (too large, too long).
	baseIDs map[string]map[string]bool
}

func (s *squashCheck) check(ctx context.Context, tip string) (bool, error) {
	res, err := s.r.RunAllow(ctx, nil, []int{1}, "merge-base", s.baseHash, tip)
	if err != nil {
		return false, err
	}
	mb := strings.TrimSpace(res.Stdout)
	if mb == "" {
		return false, nil // unrelated histories
	}
	if !hashRe.MatchString(mb) {
		return false, fmt.Errorf("merge-base: unexpected output %q", mb)
	}
	if ok, err := s.rebased(ctx, tip); ok || err != nil {
		return ok, err
	}
	return s.squashed(ctx, mb, tip)
}

// rebased is check (a): every commit of the branch has a patch-equivalent
// commit in the base. git cherry skips merge commits, so a branch with merges
// of its own (fewer cherry lines than commits) is left to check (b).
func (s *squashCheck) rebased(ctx context.Context, tip string) (bool, error) {
	res, err := s.r.Run(ctx, nil, "cherry", s.baseHash, tip)
	if err != nil {
		return false, err
	}
	lines, err := parseCherry(res.Stdout)
	if err != nil || len(lines) == 0 {
		return false, err
	}
	for _, l := range lines {
		if l.Missing {
			return false, nil
		}
	}
	cnt, err := s.r.Run(ctx, nil, "rev-list", "--count", s.baseHash+".."+tip, "--")
	if err != nil {
		return false, err
	}
	n, err := parseCount(strings.TrimSuffix(cnt.Stdout, "\n"))
	if err != nil {
		return false, err
	}
	return n == len(lines), nil
}

// squashed is check (b): the combined change of the branch since it forked
// has the same patch-id as one commit of the base.
func (s *squashCheck) squashed(ctx context.Context, mb, tip string) (bool, error) {
	ids, ok := s.baseIDs[mb]
	if !ok {
		var err error
		if ids, err = s.readBaseIDs(ctx, mb); err != nil {
			return false, err
		}
		s.baseIDs[mb] = ids
	}
	if len(ids) == 0 {
		return false, nil
	}
	diff, err := s.r.Run(ctx, nil, append(append([]string{"diff"}, diffFlags...), mb, tip, "--")...)
	if errors.Is(err, ErrOutputTooLarge) || (err == nil && diff.Stdout == "") {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	got, err := s.r.patchIDs(ctx, diff.Stdout)
	if err != nil {
		return false, err
	}
	return len(got) == 1 && ids[got[0].ID], nil
}

// readBaseIDs returns the patch-ids of the non-merge commits in mb..base, or
// nil when there are too many to read.
func (s *squashCheck) readBaseIDs(ctx context.Context, mb string) (map[string]bool, error) {
	cnt, err := s.r.Run(ctx, nil, "rev-list", "--count", mb+".."+s.baseHash, "--")
	if err != nil {
		return nil, err
	}
	n, err := parseCount(strings.TrimSuffix(cnt.Stdout, "\n"))
	if err != nil {
		return nil, err
	}
	if n == 0 || n > maxBaseCommits {
		return nil, nil
	}
	args := append([]string{"log", "--no-merges", "-p", "--no-show-signature"}, diffFlags...)
	log, err := s.r.Run(ctx, nil, append(args, mb+".."+s.baseHash, "--")...)
	if errors.Is(err, ErrOutputTooLarge) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	got, err := s.r.patchIDs(ctx, log.Stdout)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(got))
	for _, p := range got {
		ids[p.ID] = true
	}
	return ids, nil
}

// patchIDs feeds a diff or `log -p` output to `git patch-id --stable`.
func (r Runner) patchIDs(ctx context.Context, patch string) ([]patchID, error) {
	res, err := r.Run(ctx, []byte(patch), "patch-id", "--stable")
	if err != nil {
		return nil, err
	}
	return parsePatchIDs(res.Stdout)
}
