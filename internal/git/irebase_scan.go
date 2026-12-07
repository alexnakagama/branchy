package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// maxRebaseCommits caps the range an interactive rebase accepts.
const maxRebaseCommits = 200

// RebaseScan is the commits an interactive rebase of the current branch can
// edit, pinned to the hashes they were read from.
type RebaseScan struct {
	// Branch is the checked-out branch; Base is the full ref of the default base.
	Branch, Base string
	// Head and MergeBase are full hashes; the range is MergeBase..Head.
	Head, MergeBase string
	// Commits is the range, oldest first.
	Commits []Commit
	// Pushed marks the commits already on the branch's upstream.
	Pushed map[string]bool
	// Index is the tree of the staged content and Staged the files it changes.
	// Only FixupScan sets them.
	Index  string
	Staged []string
}

// RebaseScan reads the commits of the current branch since its merge-base with
// the default base. It also removes the files of a finished rebase.
func (r Runner) RebaseScan(ctx context.Context) (RebaseScan, error) {
	if err := r.cleanRebaseFiles(ctx); err != nil {
		return RebaseScan{}, err
	}
	scan, err := r.rebaseRange(ctx)
	if err != nil {
		return RebaseScan{}, err
	}
	rng := scan.MergeBase + ".." + scan.Head

	n, err := r.countRevs(ctx, rng)
	if err != nil {
		return RebaseScan{}, err
	}
	switch {
	case n == 0:
		return RebaseScan{}, fmt.Errorf("%s has no commits of its own since %s", scan.Branch, shortRef(scan.Base))
	case n > maxRebaseCommits:
		return RebaseScan{}, fmt.Errorf("%d commits since %s: at most %d can be rebased here", n, shortRef(scan.Base), maxRebaseCommits)
	}
	merges, err := r.countRevs(ctx, "--merges", rng)
	if err != nil {
		return RebaseScan{}, err
	}
	if merges > 0 {
		return RebaseScan{}, fmt.Errorf("there are merge commits since %s: interactive rebase would flatten them", shortRef(scan.Base))
	}

	res, err := r.Run(ctx, nil, "log", commitFormat, "--no-show-signature", "--reverse", "--topo-order", "--end-of-options", rng, "--")
	if err != nil {
		return RebaseScan{}, err
	}
	if scan.Commits, err = parseCommits(res.Stdout); err != nil {
		return RebaseScan{}, err
	}
	for _, c := range scan.Commits {
		if !isFullHash(c.Hash) {
			return RebaseScan{}, fmt.Errorf("log: unexpected commit id %q", c.Hash)
		}
	}
	if scan.Pushed, err = r.pushed(ctx, scan); err != nil {
		return RebaseScan{}, err
	}
	return scan, nil
}

// rebaseRange resolves the branch, HEAD, the base and their merge-base.
func (r Runner) rebaseRange(ctx context.Context) (RebaseScan, error) {
	var s RebaseScan
	// Exit 1 means HEAD is detached.
	res, err := r.RunAllow(ctx, nil, []int{1}, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return s, err
	}
	ref, ok := strings.CutPrefix(strings.TrimSuffix(res.Stdout, "\n"), "refs/heads/")
	if !ok {
		return s, errors.New("HEAD is detached: switch to a branch first")
	}
	s.Branch = ref
	if s.Head, err = r.resolveCommit(ctx, "HEAD"); err != nil {
		return s, err
	}
	if s.Base, err = r.DefaultBase(ctx); err != nil {
		return s, err
	}
	if err := checkBase(s.Base); err != nil {
		return s, err
	}
	base, err := r.resolveCommit(ctx, s.Base)
	if err != nil {
		return s, err
	}
	// Exit 1 means the commits have no common ancestor.
	mb, err := r.RunAllow(ctx, nil, []int{1}, "merge-base", "--end-of-options", s.Head, base)
	if err != nil {
		return s, err
	}
	s.MergeBase = strings.TrimSpace(mb.Stdout)
	if s.MergeBase == "" {
		return s, fmt.Errorf("%w with %s", ErrNoCommonHistory, shortRef(s.Base))
	}
	if !isFullHash(s.MergeBase) {
		return s, fmt.Errorf("merge-base: unexpected output %q", s.MergeBase)
	}
	return s, nil
}

// countRevs runs `rev-list --count`; the last argument is the range.
func (r Runner) countRevs(ctx context.Context, args ...string) (int, error) {
	opts, rng := args[:len(args)-1], args[len(args)-1]
	full := append([]string{"rev-list", "--count"}, opts...)
	res, err := r.Run(ctx, nil, append(full, "--end-of-options", rng, "--")...)
	if err != nil {
		return 0, err
	}
	return parseCount(strings.TrimSuffix(res.Stdout, "\n"))
}

// pushed returns the commits of the scan that are on the branch's upstream.
func (r Runner) pushed(ctx context.Context, s RebaseScan) (map[string]bool, error) {
	upstream, err := r.upstreamHash(ctx)
	if err != nil || upstream == "" {
		return nil, err
	}
	res, err := r.Run(ctx, nil, "rev-list", "-n", strconv.Itoa(maxRebaseCommits),
		"--end-of-options", s.Head, "^"+s.MergeBase, "^"+upstream, "--")
	if err != nil {
		return nil, err
	}
	unpushed := make(map[string]bool)
	for _, h := range strings.Fields(res.Stdout) {
		unpushed[h] = true
	}
	pushed := make(map[string]bool)
	for _, c := range s.Commits {
		if !unpushed[c.Hash] {
			pushed[c.Hash] = true
		}
	}
	return pushed, nil
}

// CommitMessage returns the full message of a commit, for rewording it.
func (r Runner) CommitMessage(ctx context.Context, hash string) (string, error) {
	if !isFullHash(hash) {
		return "", fmt.Errorf("invalid commit id %q", hash)
	}
	res, err := r.Run(ctx, nil, "log", "-1", "--format=%B", "--no-show-signature", "--end-of-options", hash, "--")
	return strings.TrimRight(res.Stdout, "\n"), err
}
