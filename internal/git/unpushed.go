package git

import (
	"context"
	"fmt"
	"strings"
)

// Unpushed is what HEAD's commits change that its upstream, or the default
// base, doesn't have. The zero value means there is nothing to compare with.
type Unpushed struct {
	Comparison
	// ViaUpstream is true when Base is HEAD's upstream, and false when it is
	// the default base because there is no usable upstream.
	ViaUpstream bool
}

// Unpushed compares HEAD with its upstream from their merge-base, so commits
// that are only on the upstream never show. With no upstream (none configured,
// gone, or detached HEAD) it compares with DefaultBase. An unborn HEAD, or no
// base at all, gives the zero value and no error.
//
// prev is an earlier result, or the zero value. When neither hash moved since,
// its files are reused instead of diffing again.
func (r Runner) Unpushed(ctx context.Context, prev Unpushed) (Unpushed, error) {
	born, err := r.commitExists(ctx, "HEAD")
	if err != nil || !born {
		return Unpushed{}, err
	}
	base, err := r.upstreamRef(ctx)
	if err != nil {
		return Unpushed{}, err
	}
	u := Unpushed{ViaUpstream: base != ""}
	if base == "" {
		// "" with no error means the repository has no default branch.
		if base, err = r.DefaultBase(ctx); err != nil || base == "" {
			return Unpushed{}, err
		}
	}
	if err := checkBase(base); err != nil {
		return Unpushed{}, err
	}
	u.Base, u.Target = base, "HEAD"
	if u.BaseHash, err = r.resolveCommit(ctx, base); err != nil {
		return Unpushed{}, err
	}
	if u.TipHash, err = r.resolveCommit(ctx, u.Target); err != nil {
		return Unpushed{}, err
	}
	// Everything a comparison holds follows from its two hashes.
	if prev.MergeBase != "" && prev.BaseHash == u.BaseHash && prev.TipHash == u.TipHash {
		name := u.Base
		u.Comparison = prev.Comparison
		u.Base = name
		return u, nil
	}
	if err := r.compareHashes(ctx, &u.Comparison); err != nil {
		return Unpushed{}, err
	}
	return u, nil
}

// upstreamRef returns the full ref name of HEAD's upstream, or "" when there
// is none.
func (r Runner) upstreamRef(ctx context.Context) (string, error) {
	// Exit 1 with --quiet means no upstream (none configured, gone, or detached).
	// No --end-of-options: rev-parse echoes it with --symbolic-full-name, and
	// the only argument is a constant.
	res, err := r.RunAllow(ctx, nil, []int{1}, "rev-parse", "--symbolic-full-name", "--verify", "--quiet", "@{upstream}")
	if err != nil {
		return "", err
	}
	ref := strings.TrimSuffix(res.Stdout, "\n")
	if strings.ContainsAny(ref, "\n\x00") {
		return "", fmt.Errorf("rev-parse @{upstream}: unexpected output %q", ref)
	}
	return ref, nil
}
