package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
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

// maxBaseCommits caps check (b): when the base has more commits than this
// since a branch forked, the branch is not checked for a squash merge.
const maxBaseCommits = 2000

// diffFlags pin the patch format so user config can't change patch-ids
// (ADR 0005 rule 3). --binary makes binary changes part of the id.
var diffFlags = []string{"--no-ext-diff", "--no-textconv", "--no-renames", "--no-relative", "--no-color",
	"--binary", "-U3", "--src-prefix=a/", "--dst-prefix=b/"}

// ErrNoBase is returned when the repository has no default branch to compare
// with: no remote HEAD, no main and no master. Comparing with whatever is
// checked out would call every ancestor of it "merged" (ADR 0007 rule 1).
var ErrNoBase = errors.New("can't tell the default branch: no remote HEAD, main or master")

// neverDelete are long-lived branch names that are never candidates, even when
// they are ancestors of the base (a develop-based layout keeps main behind it).
var neverDelete = []string{"main", "master", "develop", "trunk"}

// checkBase refuses anything but a full local or remote-tracking ref, so a
// base can never be read as an option.
func checkBase(base string) error {
	if base == "" {
		return ErrNoBase
	}
	if strings.HasPrefix(base, "refs/heads/") || strings.HasPrefix(base, "refs/remotes/") {
		return nil
	}
	return fmt.Errorf("not a usable base: %q", base)
}

// commitExists reports whether ref (a full ref name or "HEAD") names a commit.
func (r Runner) commitExists(ctx context.Context, ref string) (bool, error) {
	res, err := r.RunAllow(ctx, nil, []int{1}, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(res.Stdout) != "", nil
}

// DefaultBase returns the ref the rest of the repository is compared with:
// the remote's HEAD (origin's, or the only remote's), else local main, else
// local master. It is a full ref name, or "" when there is none (ErrNoBase).
func (r Runner) DefaultBase(ctx context.Context) (string, error) {
	remotes, err := r.Remotes(ctx)
	if err != nil {
		return "", err
	}
	remote := ""
	switch {
	case slices.Contains(remotes, "origin"):
		remote = "origin"
	case len(remotes) == 1:
		remote = remotes[0]
	}
	if remote != "" {
		prefix := "refs/remotes/" + remote + "/"
		// 1: not a symbolic ref or missing. 128: a remote name git can't form a ref from.
		res, err := r.RunAllow(ctx, nil, []int{1, 128}, "symbolic-ref", "--quiet", prefix+"HEAD")
		if err != nil {
			return "", err
		}
		if ref := strings.TrimSpace(res.Stdout); strings.HasPrefix(ref, prefix) && ref != prefix+"HEAD" {
			ok, err := r.commitExists(ctx, ref)
			if err != nil {
				return "", err
			}
			if ok {
				return ref, nil
			}
		}
	}
	for _, ref := range []string{"refs/heads/main", "refs/heads/master"} {
		ok, err := r.commitExists(ctx, ref)
		if err != nil {
			return "", err
		}
		if ok {
			return ref, nil
		}
	}
	return "", nil
}

// MergedInto returns the full refs of the local branches already merged into
// base (their tip is reachable from it), including base itself when local.
func (r Runner) MergedInto(ctx context.Context, base string) (map[string]bool, error) {
	refs, err := r.mergedRefs(ctx, base, "%(refname)%00")
	if err != nil {
		return nil, err
	}
	recs, err := parseRefList(refs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(recs))
	for _, ref := range recs {
		out[ref] = true
	}
	return out, nil
}

// mergedRefs runs `for-each-ref --merged=<base>` over local branches with the
// given format.
func (r Runner) mergedRefs(ctx context.Context, base, format string) (string, error) {
	if err := checkBase(base); err != nil {
		return "", err
	}
	res, err := r.Run(ctx, nil, "for-each-ref", "--merged="+base, "--format="+format, "refs/heads/")
	if err != nil {
		return "", err
	}
	return res.Stdout, nil
}

// parseRefList parses `for-each-ref --format=%(refname)%00` output.
func parseRefList(out string) ([]string, error) {
	recs, err := splitFields(out, 1, "refs")
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, f := range recs {
		refs = append(refs, f[0])
	}
	return refs, nil
}

// parseRefHashes parses `for-each-ref --format=%(refname)%00%(objectname)%00`
// output into ref -> full hash.
func parseRefHashes(out string) (map[string]string, error) {
	recs, err := splitFields(out, 2, "refs")
	if err != nil {
		return nil, err
	}
	m := make(map[string]string, len(recs))
	for _, f := range recs {
		if !hashRe.MatchString(f[1]) {
			return nil, fmt.Errorf("parse refs: bad hash %q", f[1])
		}
		m[f[0]] = f[1]
	}
	return m, nil
}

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
