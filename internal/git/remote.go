package git

import (
	"context"
	"errors"
	"strings"
)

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

// Push pushes the current branch. With force it uses --force-with-lease, which
// refuses to overwrite remote work you haven't seen. A branch without an
// upstream is pushed to the only configured remote, if there is exactly one.
func (r Runner) Push(ctx context.Context, force bool) error {
	args := append(r.batchSSH(ctx), "push", "--quiet")
	if force {
		args = append(args, "--force-with-lease")
	}
	// Any failure here (typically exit 128) just means "no upstream configured";
	// push itself reports real problems.
	res, err := r.Run(ctx, nil, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	hasUpstream := err == nil && strings.TrimSpace(res.Stdout) != ""
	if !hasUpstream {
		// An upstream that is configured but whose remote branch is gone must
		// not be silently re-created by push.
		if name, detached, bErr := r.CurrentBranch(ctx); bErr == nil && !detached && name != "" {
			cfg, cErr := r.RunAllow(ctx, nil, []int{1}, "config", "--get", "branch."+name+".merge")
			if cErr == nil && strings.TrimSpace(cfg.Stdout) != "" {
				return errors.New("push: the upstream branch no longer exists on the remote; set a new upstream first")
			}
		}
		remotes, err := r.Remotes(ctx)
		if err != nil {
			return err
		}
		if len(remotes) != 1 || strings.HasPrefix(remotes[0], "-") {
			return errors.New("push: branch has no upstream and there is not exactly one remote to push to")
		}
		args = append(args, "--set-upstream", remotes[0], "HEAD")
	}
	_, err = r.Run(ctx, nil, args...)
	return err
}
