package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// maxCompareFiles caps how many changed files Compare returns, so a huge
// branch can't make the list unbounded.
const maxCompareFiles = 5000

// ErrNoCommonHistory is returned by Compare when the two commits share no
// ancestor, so there is no merge-base to diff from.
var ErrNoCommonHistory = errors.New("no common history")

// compareFlags pin the diff format against user config (ADR 0010 rule 5).
var compareFlags = []string{"--no-color", "--no-ext-diff", "--no-textconv", "--no-relative",
	"--src-prefix=a/", "--dst-prefix=b/", "-M"}

// ChangedFile is one file a branch changes against its merge-base.
type ChangedFile struct {
	// Status is the first letter of git's status: M, A, D, T, R or C.
	Status string
	// Path is the path in the branch (the new path for R and C).
	Path string
	// OldPath is the source path of an R or C, else "".
	OldPath string
	// Added and Deleted are the line counts; both are 0 for a binary file.
	Added, Deleted int
	Binary         bool
}

// Comparison is a branch compared with a base, pinned to commit hashes.
type Comparison struct {
	// Base and Target are the refs the comparison was asked for.
	Base, Target string
	// BaseHash, TipHash and MergeBase are full hashes. Every diff is taken
	// between MergeBase and TipHash, so refs moving later changes nothing.
	BaseHash, TipHash, MergeBase string
	// Ahead counts the commits in Target that Base lacks; Behind the reverse.
	Ahead, Behind int
	// Files are the changed files, at most 5000, sorted by git.
	Files []ChangedFile
	// TotalFiles is how many files changed, which can exceed len(Files).
	TotalFiles int
	// Added and Deleted total the lines of every changed file, including the
	// ones cut from Files.
	Added, Deleted int
}

// checkCompareRef allows a full branch ref, or "HEAD" when allowHead is set.
func checkCompareRef(ref string, allowHead bool) error {
	if allowHead && ref == "HEAD" {
		return nil
	}
	return checkIntegrationRef(ref)
}

// Compare diffs target (a full branch ref) against base (a full branch ref or
// "HEAD") from their merge-base, like a pull request does.
func (r Runner) Compare(ctx context.Context, base, target string) (Comparison, error) {
	if err := checkCompareRef(base, true); err != nil {
		return Comparison{}, err
	}
	if err := checkCompareRef(target, false); err != nil {
		return Comparison{}, err
	}
	c := Comparison{Base: base, Target: target}
	var err error
	if c.BaseHash, err = r.resolveCommit(ctx, base); err != nil {
		return Comparison{}, err
	}
	if c.TipHash, err = r.resolveCommit(ctx, target); err != nil {
		return Comparison{}, err
	}
	if err := r.compareHashes(ctx, &c); err != nil {
		return Comparison{}, err
	}
	return c, nil
}

// compareHashes fills the merge-base, counts and files of c from its BaseHash
// and TipHash, which the caller resolved. Base only names the base in errors.
// On error c is partly filled and must be discarded.
func (r Runner) compareHashes(ctx context.Context, c *Comparison) error {
	// Exit 1 means the commits have no common ancestor.
	mb, err := r.RunAllow(ctx, nil, []int{1}, "merge-base", "--end-of-options", c.BaseHash, c.TipHash)
	if err != nil {
		return err
	}
	c.MergeBase = strings.TrimSpace(mb.Stdout)
	if c.MergeBase == "" {
		return fmt.Errorf("%w with %s", ErrNoCommonHistory, shortRef(c.Base))
	}
	if !isFullHash(c.MergeBase) {
		return fmt.Errorf("merge-base: unexpected output %q", c.MergeBase)
	}

	// Left side is the base only (Behind), right side the target only (Ahead).
	res, err := r.Run(ctx, nil, "rev-list", "--left-right", "--count", "--end-of-options", c.BaseHash+"..."+c.TipHash, "--")
	if err != nil {
		return err
	}
	if c.Behind, c.Ahead, err = parseLeftRight(res.Stdout); err != nil {
		return err
	}

	diff := func(mode string) (string, error) {
		args := append([]string{"diff", mode, "-z"}, compareFlags...)
		args = append(args, "--end-of-options", c.MergeBase, c.TipHash, "--")
		res, err := r.Run(ctx, nil, args...)
		return res.Stdout, err
	}
	ns, err := diff("--name-status")
	if err != nil {
		return tooLarge(err)
	}
	nu, err := diff("--numstat")
	if err != nil {
		return tooLarge(err)
	}
	files, err := parseNameStatus(ns)
	if err != nil {
		return err
	}
	stats, err := parseNumstat(nu)
	if err != nil {
		return err
	}
	if c.Files, err = joinChanges(files, stats); err != nil {
		return err
	}
	c.TotalFiles = len(c.Files)
	for _, f := range c.Files {
		c.Added += f.Added
		c.Deleted += f.Deleted
	}
	if len(c.Files) > maxCompareFiles {
		c.Files = c.Files[:maxCompareFiles]
	}
	return nil
}

// shortRef drops the refs/heads/ or refs/remotes/ prefix for messages.
func shortRef(ref string) string {
	for _, p := range []string{"refs/heads/", "refs/remotes/"} {
		if s, ok := strings.CutPrefix(ref, p); ok {
			return s
		}
	}
	return ref
}

// CompareDiff returns the diff of one file of c, between its pinned hashes.
func (r Runner) CompareDiff(ctx context.Context, c Comparison, f ChangedFile) (string, error) {
	if !isFullHash(c.MergeBase) || !isFullHash(c.TipHash) {
		return "", fmt.Errorf("compare diff: invalid hashes %q %q", c.MergeBase, c.TipHash)
	}
	if f.Path == "" {
		return "", errors.New("compare diff: empty path")
	}
	args := append([]string{"diff"}, compareFlags...)
	args = append(args, "--end-of-options", c.MergeBase, c.TipHash, "--")
	if f.OldPath != "" {
		args = append(args, f.OldPath)
	}
	args = append(args, f.Path)
	res, err := r.Run(ctx, nil, args...)
	if err != nil {
		return "", err
	}
	return res.Stdout, nil
}

// parseNameStatus parses `diff --name-status -z -M`: "<status>\0<path>\0", and
// "<R|C><score>\0<old>\0<new>\0" for renames and copies.
func parseNameStatus(out string) ([]ChangedFile, error) {
	if out == "" {
		return nil, nil
	}
	parts := strings.Split(out, "\x00")
	if parts[len(parts)-1] != "" {
		return nil, errors.New("parse name-status: truncated output")
	}
	parts = parts[:len(parts)-1]
	var files []ChangedFile
	for i := 0; i < len(parts); {
		st := parts[i]
		i++
		if st == "" || !strings.ContainsRune("MADTRC", rune(st[0])) {
			return nil, fmt.Errorf("parse name-status: bad status %q", st)
		}
		f := ChangedFile{Status: st[:1]}
		if f.Status == "R" || f.Status == "C" {
			if i+2 > len(parts) {
				return nil, errors.New("parse name-status: truncated rename")
			}
			f.OldPath, f.Path = parts[i], parts[i+1]
			i += 2
		} else {
			if i+1 > len(parts) {
				return nil, errors.New("parse name-status: truncated record")
			}
			f.Path = parts[i]
			i++
		}
		if f.Path == "" {
			return nil, errors.New("parse name-status: empty path")
		}
		files = append(files, f)
	}
	return files, nil
}

// numstat is one record of `diff --numstat -z`, keyed by the new path.
type numstat struct {
	path           string
	added, deleted int
	binary         bool
}

// parseNumstat parses `diff --numstat -z -M`: "<add>\t<del>\t<path>\0", and
// "<add>\t<del>\t\0<old>\0<new>\0" for renames and copies. Binary files have
// "-" counts.
func parseNumstat(out string) ([]numstat, error) {
	if out == "" {
		return nil, nil
	}
	parts := strings.Split(out, "\x00")
	if parts[len(parts)-1] != "" {
		return nil, errors.New("parse numstat: truncated output")
	}
	parts = parts[:len(parts)-1]
	var stats []numstat
	for i := 0; i < len(parts); {
		fields := strings.SplitN(parts[i], "\t", 3)
		i++
		if len(fields) != 3 {
			return nil, fmt.Errorf("parse numstat: malformed record %q", parts[i-1])
		}
		n := numstat{path: fields[2]}
		if fields[0] == "-" && fields[1] == "-" {
			n.binary = true
		} else {
			var err error
			if n.added, err = parseCount(fields[0]); err != nil {
				return nil, fmt.Errorf("parse numstat: %w", err)
			}
			if n.deleted, err = parseCount(fields[1]); err != nil {
				return nil, fmt.Errorf("parse numstat: %w", err)
			}
		}
		if n.path == "" { // rename or copy: old and new path follow
			if i+2 > len(parts) {
				return nil, errors.New("parse numstat: truncated rename")
			}
			n.path = parts[i+1]
			i += 2
		}
		if n.path == "" {
			return nil, errors.New("parse numstat: empty path")
		}
		stats = append(stats, n)
	}
	return stats, nil
}

// joinChanges adds the line counts to the files, matching by path. Both lists
// come from the same two commits, so they must describe the same files.
func joinChanges(files []ChangedFile, stats []numstat) ([]ChangedFile, error) {
	if len(files) != len(stats) {
		return nil, fmt.Errorf("compare: %d files in name-status but %d in numstat", len(files), len(stats))
	}
	byPath := make(map[string]numstat, len(stats))
	for _, s := range stats {
		byPath[s.path] = s
	}
	out := make([]ChangedFile, len(files))
	for i, f := range files {
		s, ok := byPath[f.Path]
		if !ok {
			return nil, fmt.Errorf("compare: no numstat for %q", f.Path)
		}
		f.Added, f.Deleted, f.Binary = s.added, s.deleted, s.binary
		out[i] = f
	}
	return out, nil
}

// tooLarge turns the runner's output cap into a message the user can act on.
func tooLarge(err error) error {
	if errors.Is(err, ErrOutputTooLarge) {
		return errors.New("too many changes to compare")
	}
	return err
}
