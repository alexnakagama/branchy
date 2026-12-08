package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrAmbiguousRemote means a branch has no upstream and there are several
// remotes, so the caller has to choose one (see PushTo).
var ErrAmbiguousRemote = errors.New("push: branch has no upstream and there are several remotes")

// AmbiguousRemoteError says which branch Push could not place and where it
// could go. It matches ErrAmbiguousRemote.
type AmbiguousRemoteError struct {
	Branch  string
	Remotes []string
}

func (e *AmbiguousRemoteError) Error() string { return ErrAmbiguousRemote.Error() }

// Unwrap makes errors.Is(err, ErrAmbiguousRemote) true.
func (e *AmbiguousRemoteError) Unwrap() error { return ErrAmbiguousRemote }

// Fetch fetches all remotes and prunes deleted branches.
func (r Runner) Fetch(ctx context.Context) error {
	_, err := r.Run(ctx, nil, append(r.batchSSH(ctx), "fetch", "--all", "--prune", "--quiet")...)
	return err
}

// Pull fast-forwards the current branch from its upstream; it never creates a
// merge commit or rewrites history on its own.
func (r Runner) Pull(ctx context.Context) error {
	_, err := r.Run(ctx, nil, append(r.batchSSH(ctx), "pull", "--ff-only", "--quiet")...)
	return err
}

// Push pushes the current branch, never forcing, and says what was sent. The
// remote and the one refspec are always spelled out, so config such as a
// mirror remote or a "+" push refspec can't force or delete anything. A
// branch without an upstream is pushed to the only configured remote; with
// several it returns an *AmbiguousRemoteError. A ref the remote refused is a
// *PushRejectedError.
func (r Runner) Push(ctx context.Context) (string, error) {
	name, detached, err := r.CurrentBranch(ctx)
	if err != nil {
		return "", err
	}
	// Any failure here (typically exit 128) just means "no upstream configured";
	// push itself reports real problems.
	res, err := r.Run(ctx, nil, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	hasUpstream := err == nil && strings.TrimSpace(res.Stdout) != ""
	var target pushTarget
	var set []string // --set-upstream, for a first push
	var dest string
	if hasUpstream {
		if target, err = r.branchTarget(ctx, name); err != nil {
			return "", err
		}
		if dest, err = r.pushDest(ctx, name, target); err != nil {
			return "", err
		}
	} else {
		if detached {
			return "", errors.New("push: HEAD is detached; switch to a branch first")
		}
		// An upstream that is configured but whose remote branch is gone must
		// not be silently re-created by push.
		configured, err := r.upstreamConfigured(ctx, name)
		if err != nil {
			return "", err
		}
		if configured {
			return "", errors.New("push: the upstream branch no longer exists on the remote; set a new upstream first")
		}
		remotes, err := r.Remotes(ctx)
		if err != nil {
			return "", err
		}
		switch {
		case len(remotes) > 1:
			return "", &AmbiguousRemoteError{Branch: name, Remotes: remotes}
		case len(remotes) == 0 || strings.HasPrefix(remotes[0], "-"):
			return "", errors.New("push: branch has no upstream and there is no remote to push to")
		}
		target.remote = remotes[0]
		set, dest = []string{"--set-upstream"}, "refs/heads/"+name
	}
	results, err := r.runPush(ctx, r.pushArgs(ctx, target.remote, "refs/heads/"+name+":"+dest, set...))
	if err != nil {
		var rejected *PushRejectedError
		if errors.As(err, &rejected) && !rejected.Partial {
			rejected.Branch, rejected.Upstream = name, target.rebaseOnto(name, rejected.Refs)
		}
		return "", err
	}
	return r.pushSummary(ctx, target.remote, results), nil
}

// PushTo pushes a local branch that has no upstream to the branch of the same
// name on remote, makes that its upstream and says what was sent. It never
// forces. The branch is named rather than HEAD, so a checkout made meanwhile
// can't change what is pushed.
func (r Runner) PushTo(ctx context.Context, branch, remote string) (string, error) {
	if err := r.validateExisting(ctx, branch); err != nil {
		return "", err
	}
	if err := r.checkRemote(ctx, remote); err != nil {
		return "", err
	}
	configured, err := r.upstreamConfigured(ctx, branch)
	if err != nil {
		return "", err
	}
	if configured {
		return "", fmt.Errorf("push: %s already has an upstream configured", branch)
	}
	ref := "refs/heads/" + branch
	results, err := r.runPush(ctx, r.pushArgs(ctx, remote, ref+":"+ref, "--set-upstream"))
	if err != nil {
		return "", err
	}
	return r.pushSummary(ctx, remote, results), nil
}

// SetUpstream makes the remote-tracking branch remoteRef ("refs/remotes/…")
// the upstream of the local branch name.
func (r Runner) SetUpstream(ctx context.Context, name, remoteRef string) error {
	if err := r.validateExisting(ctx, name); err != nil {
		return err
	}
	if !strings.HasPrefix(remoteRef, "refs/remotes/") || strings.HasSuffix(remoteRef, "/HEAD") {
		return fmt.Errorf("%s is not a remote branch", remoteRef)
	}
	// show-ref takes an exact ref name, unlike rev-parse, which would accept
	// revision syntax such as "…/main~1".
	if _, err := r.Run(ctx, nil, "show-ref", "--verify", "--quiet", remoteRef); err != nil {
		return fmt.Errorf("no such remote branch: %s", strings.TrimPrefix(remoteRef, "refs/remotes/"))
	}
	_, err := r.Run(ctx, nil, "branch", "--set-upstream-to="+remoteRef, "--", name)
	return err
}

// UnsetUpstream removes the upstream of the local branch name. It does nothing
// when none is configured.
func (r Runner) UnsetUpstream(ctx context.Context, name string) error {
	if err := r.validateExisting(ctx, name); err != nil {
		return err
	}
	// Config is asked, not the branch list, which shows no upstream when the
	// configured one can't be mapped to a tracking ref.
	configured, err := r.upstreamConfigured(ctx, name)
	if err != nil || !configured {
		return err
	}
	_, err = r.Run(ctx, nil, "branch", "--unset-upstream", "--", name)
	return err
}

// DeleteRemoteBranch deletes, on its remote, the branch that the
// remote-tracking branch b stands for. The delete is leased on b.Hash, so git
// refuses it if the branch has moved on the remote since it was last fetched.
func (r Runner) DeleteRemoteBranch(ctx context.Context, b Branch) error {
	if !b.IsRemote() || b.Short == "" || b.Short == "HEAD" || b.Ref != "refs/remotes/"+b.Remote+"/"+b.Short {
		return fmt.Errorf("%s is not a remote branch", b.Name)
	}
	if err := r.checkRemote(ctx, b.Remote); err != nil {
		return err
	}
	branch := "refs/heads/" + b.Short
	if err := r.checkTracking(ctx, b, branch); err != nil {
		return err
	}
	// The lease must be on the commit that was shown. An empty expected value
	// means something else to git, and a ref named like the abbreviation would
	// win over the commit, so both are ruled out.
	if !hashRe.MatchString(b.Hash) {
		return fmt.Errorf("delete %s: invalid commit id %q", b.Name, b.Hash)
	}
	full, err := r.resolveCommit(ctx, b.Hash)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(full, b.Hash) {
		return fmt.Errorf("delete %s: commit id %s is ambiguous", b.Name, b.Hash)
	}
	_, err = r.Run(ctx, nil, append(r.batchSSH(ctx),
		"push", "--quiet", "--no-follow-tags", "--force-with-lease="+branch+":"+full,
		"--delete", "--end-of-options", b.Remote, branch)...)
	return err
}

// upstreamConfigured reports whether the branch has an upstream in config,
// whether or not it still exists.
func (r Runner) upstreamConfigured(ctx context.Context, name string) (bool, error) {
	res, err := r.RunAllow(ctx, nil, []int{1}, "config", "--get", "branch."+name+".merge")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(res.Stdout) != "", nil
}

// checkRemote refuses anything but the name of a configured remote: git would
// read another string as a path or URL to push to.
func (r Runner) checkRemote(ctx context.Context, remote string) error {
	remotes, err := r.Remotes(ctx)
	if err != nil {
		return err
	}
	if strings.HasPrefix(remote, "-") || !slices.Contains(remotes, remote) {
		return fmt.Errorf("%q is not a configured remote", remote)
	}
	return nil
}

// checkTracking refuses unless b's tracking ref is filled by the fetch
// refspecs of b's remote from branch, and by no other remote: with nested
// names ("a" and "a/b") the ref alone doesn't say where it came from.
func (r Runner) checkTracking(ctx context.Context, b Branch, branch string) error {
	remotes, err := r.Remotes(ctx)
	if err != nil {
		return err
	}
	for _, remote := range remotes {
		res, err := r.RunAllow(ctx, nil, []int{1}, "config", "--get-all", "remote."+remote+".fetch")
		if err != nil {
			return err
		}
		specs := strings.Split(res.Stdout, "\n")
		if remote == b.Remote {
			if !tracksBranch(specs, branch, b.Ref) {
				return fmt.Errorf("%s does not track a branch named %s on %s; delete it with git", b.Name, b.Short, b.Remote)
			}
			continue
		}
		for _, spec := range specs {
			if _, ok := refspecSource(spec, b.Ref); ok {
				return fmt.Errorf("%s is also fetched from remote %s; delete it with git", b.Name, remote)
			}
		}
	}
	return nil
}

// tracksBranch reports whether the fetch refspecs fill the tracking ref from
// the remote's branch, and from nothing else.
func tracksBranch(refspecs []string, branch, tracking string) bool {
	found := false
	for _, spec := range refspecs {
		src, ok := refspecSource(spec, tracking)
		if !ok {
			continue
		}
		if src != branch {
			return false
		}
		found = true
	}
	return found
}

// refspecSource returns the remote ref that spec fetches into dst, if any.
// Negative refspecs ("^…") map nothing.
func refspecSource(spec, dst string) (string, bool) {
	src, pattern, ok := strings.Cut(strings.TrimPrefix(spec, "+"), ":")
	if !ok || src == "" || strings.HasPrefix(src, "^") {
		return "", false
	}
	if pre, post, glob := strings.Cut(pattern, "*"); glob {
		if len(dst) < len(pre)+len(post) || !strings.HasPrefix(dst, pre) || !strings.HasSuffix(dst, post) {
			return "", false
		}
		src = strings.Replace(src, "*", dst[len(pre):len(dst)-len(post)], 1)
	} else if pattern != dst {
		return "", false
	}
	if !strings.HasPrefix(src, "refs/") {
		src = "refs/heads/" + src
	}
	return src, true
}
