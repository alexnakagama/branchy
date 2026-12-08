package git

import (
	"context"
	"fmt"
	"strings"
)

// Where a branch pushes to, and the command that pushes there.

// pushTarget is where git says a local branch pushes to and tracks.
type pushTarget struct {
	// push is the tracking ref a plain push updates, "" when git would refuse
	// or has none; remote is the remote it pushes to; pushRef is the ref there
	// when a push refspec names it.
	push, remote, pushRef string
	// upstream is the tracking ref, upRemote and upRef the remote and the ref
	// on it that the branch tracks.
	upstream, upRemote, upRef string
}

const (
	targetFields = 7
	targetFormat = "--format=%(refname)%00%(push)%00%(push:remotename)%00%(push:remoteref)%00%(upstream)%00%(upstream:remotename)%00%(upstream:remoteref)%00"
)

// branchTarget reads the push and upstream settings of the local branch name.
func (r Runner) branchTarget(ctx context.Context, name string) (pushTarget, error) {
	ref := "refs/heads/" + name
	res, err := r.Run(ctx, nil, "for-each-ref", targetFormat, ref)
	if err != nil {
		return pushTarget{}, err
	}
	return parsePushTarget(res.Stdout, ref)
}

// parsePushTarget picks the record of ref: for-each-ref also matches refs
// below the pattern.
func parsePushTarget(out, ref string) (pushTarget, error) {
	recs, err := splitFields(out, targetFields, "push target")
	if err != nil {
		return pushTarget{}, err
	}
	for _, f := range recs {
		if f[0] == ref {
			return pushTarget{push: f[1], remote: f[2], pushRef: f[3], upstream: f[4], upRemote: f[5], upRef: f[6]}, nil
		}
	}
	return pushTarget{}, fmt.Errorf("push: no branch %s", shortRef(ref))
}

// rebaseOnto returns the upstream to rebase branch onto after a rejection, or
// "" when that would not help: another ref was refused, or the branch pushes
// somewhere other than what it tracks.
func (t pushTarget) rebaseOnto(branch string, rejected []PushResult) string {
	if t.remote != t.upRemote || !strings.HasPrefix(t.upstream, "refs/remotes/") {
		return ""
	}
	for _, p := range rejected {
		if p.behind() && p.Src == "refs/heads/"+branch && p.Dst == t.upRef {
			return t.upstream
		}
	}
	return ""
}

// pushDest returns the ref on t.remote that a plain `git push` of branch would
// update, following push.default and the remote's push refspecs. It refuses
// where git would, and for a mirror remote.
func (r Runner) pushDest(ctx context.Context, branch string, t pushTarget) (string, error) {
	if err := r.checkRemote(ctx, t.remote); err != nil {
		return "", fmt.Errorf("push: %w", err)
	}
	mirror, err := r.configValue(ctx, "--type=bool", "remote."+t.remote+".mirror")
	if err != nil {
		return "", err
	}
	if mirror == "true" {
		return "", fmt.Errorf("push: %s is a mirror remote; use git for this", t.remote)
	}
	if t.pushRef != "" {
		if !strings.HasPrefix(t.pushRef, "refs/") || strings.Contains(t.pushRef, "*") {
			return "", fmt.Errorf("push: unsupported push refspec for %s; use git for this", t.remote)
		}
		return t.pushRef, nil
	}
	mode, err := r.configValue(ctx, "push.default")
	if err != nil {
		return "", err
	}
	same := "refs/heads/" + branch
	switch mode {
	case "current", "matching":
		return same, nil
	case "", "simple":
		// In a triangular setup (another push remote) simple acts like current.
		if t.remote != t.upRemote || t.upRef == same {
			return same, nil
		}
		return "", fmt.Errorf("push: the upstream %s has another name than %s; set a matching upstream (u), or use git",
			shortRef(t.upstream), branch)
	case "upstream", "tracking":
		if t.remote == t.upRemote && strings.HasPrefix(t.upRef, "refs/heads/") {
			return t.upRef, nil
		}
	}
	return "", fmt.Errorf("push: push.default=%s does not say where %s goes; use git for this", mode, branch)
}

// configValue returns the value of a config key, "" when unset.
func (r Runner) configValue(ctx context.Context, args ...string) (string, error) {
	res, err := r.RunAllow(ctx, nil, []int{1}, append([]string{"config", "--get"}, args...)...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

// pushArgs builds the command for pushing one refspec to remote.
func (r Runner) pushArgs(ctx context.Context, remote, refspec string, flags ...string) []string {
	args := append(r.batchSSH(ctx), "push", "--porcelain")
	if r.pushesSubmodules(ctx) {
		// The user sees nothing about submodules here, so check, don't push.
		args = append(args, "--recurse-submodules=check")
	}
	args = append(args, flags...)
	return append(args, "--end-of-options", remote, refspec)
}

// pushesSubmodules reports config that makes a push also push submodules. A
// config that can't be read counts as one.
func (r Runner) pushesSubmodules(ctx context.Context) bool {
	mode, err := r.configValue(ctx, "push.recurseSubmodules")
	if err != nil || mode == "on-demand" || mode == "only" {
		return true
	}
	if mode != "" {
		return false
	}
	all, err := r.configValue(ctx, "--type=bool", "submodule.recurse")
	return err != nil || all == "true"
}
