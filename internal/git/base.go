package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrNoBase is returned when the repository has no default branch to compare
// with: no remote HEAD, no main and no master. Comparing with whatever is
// checked out would call every ancestor of it "merged" (ADR 0007 rule 1).
var ErrNoBase = errors.New("can't tell the default branch: no remote HEAD, main or master")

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
