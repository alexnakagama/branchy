package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// forceListLimit caps the commits a ForcePlan lists on each side.
const forceListLimit = 50

// ForcePlan is what a force push of the current branch would do, as of the last
// fetch. ForcePush carries out exactly this plan or nothing.
type ForcePlan struct {
	// Branch is the local branch; RemoteRef is the ref on Remote it replaces
	// and Tracking the local copy of that ref.
	Branch, Remote, RemoteRef, Tracking string
	// Head and Hash are the full hashes of Branch and Tracking.
	Head, Hash string
	// Outgoing are the commits being sent, Overwritten the ones the remote
	// loses, newest first and capped; the totals are not capped.
	Outgoing, Overwritten           []Commit
	OutgoingTotal, OverwrittenTotal int
}

// UpToDate reports that the remote already has exactly this branch.
func (p ForcePlan) UpToDate() bool { return p.Head == p.Hash }

// forceTarget resolves where a force push of the current branch goes, filling
// every field of the plan but the commit lists. It only allows the case where
// a plain push would go to the upstream too: otherwise (say "topic" tracking
// origin/main) forcing the upstream would destroy another branch.
func (r Runner) forceTarget(ctx context.Context) (ForcePlan, error) {
	name, detached, err := r.CurrentBranch(ctx)
	if err != nil {
		return ForcePlan{}, err
	}
	if detached {
		return ForcePlan{}, errors.New("force push: HEAD is detached; switch to a branch first")
	}
	t, err := r.branchTarget(ctx, name)
	if err != nil {
		return ForcePlan{}, err
	}
	if t.upstream == "" || t.upRemote == "" {
		return ForcePlan{}, fmt.Errorf("force push: %s has no upstream; push it with P first", name)
	}
	if !strings.HasPrefix(t.upstream, "refs/remotes/") || !strings.HasPrefix(t.upRef, "refs/heads/") {
		return ForcePlan{}, fmt.Errorf("force push: the upstream of %s is not a remote branch", name)
	}
	if t.push != t.upstream || t.remote != t.upRemote {
		return ForcePlan{}, fmt.Errorf("force push: a plain push of %s would not go to its upstream %s; use git for this", name, shortRef(t.upstream))
	}
	if err := r.checkRemote(ctx, t.upRemote); err != nil {
		return ForcePlan{}, err
	}
	p := ForcePlan{Branch: name, Remote: t.upRemote, RemoteRef: t.upRef, Tracking: t.upstream}
	if p.Head, err = r.resolveCommit(ctx, "refs/heads/"+name); err != nil {
		return ForcePlan{}, err
	}
	if p.Hash, err = r.resolveCommit(ctx, t.upstream); err != nil {
		return ForcePlan{}, fmt.Errorf("force push: %s no longer exists; fetch, or set a new upstream", shortRef(t.upstream))
	}
	return p, nil
}

// ForcePreview describes a force push of the current branch.
func (r Runner) ForcePreview(ctx context.Context) (ForcePlan, error) {
	p, err := r.forceTarget(ctx)
	if err != nil {
		return ForcePlan{}, err
	}
	res, err := r.Run(ctx, nil, "rev-list", "--left-right", "--count", "--end-of-options", p.Head+"..."+p.Hash, "--")
	if err != nil {
		return ForcePlan{}, err
	}
	if p.OutgoingTotal, p.OverwrittenTotal, err = parseLeftRight(res.Stdout); err != nil {
		return ForcePlan{}, err
	}
	if p.Outgoing, err = r.ListCommits(ctx, p.Hash+".."+p.Head, forceListLimit); err != nil {
		return ForcePlan{}, err
	}
	if p.Overwritten, err = r.ListCommits(ctx, p.Head+".."+p.Hash, forceListLimit); err != nil {
		return ForcePlan{}, err
	}
	return p, nil
}

// ForcePush replaces the remote branch with the previewed commit. It refuses
// with ErrPreviewStale if the branch, its upstream or the tracking ref changed,
// and git refuses if the remote is no longer where the preview saw it: the
// lease names that hash. (--force-if-includes would be a no-op with an explicit
// expected hash, so it is not passed.)
func (r Runner) ForcePush(ctx context.Context, want ForcePlan) (string, error) {
	if !isFullHash(want.Head) || !isFullHash(want.Hash) {
		return "", errors.New("force push: no valid preview to check against")
	}
	now, err := r.forceTarget(ctx)
	if err != nil {
		return "", err
	}
	if now.Branch != want.Branch || now.Remote != want.Remote || now.RemoteRef != want.RemoteRef ||
		now.Tracking != want.Tracking || now.Head != want.Head || now.Hash != want.Hash {
		return "", fmt.Errorf("%s or %s %w", want.Branch, shortRef(want.Tracking), ErrPreviewStale)
	}
	// The source is the hash, so a commit made meanwhile is not sent.
	if _, err := r.runPush(ctx, r.pushArgs(ctx, want.Remote, want.Head+":"+want.RemoteRef,
		"--no-follow-tags", "--force-with-lease="+want.RemoteRef+":"+want.Hash)); err != nil {
		return "", err
	}
	msg := "force pushed " + want.Branch + " to " + shortRef(want.Tracking)
	switch n := want.OverwrittenTotal; {
	case n == 1:
		msg += " (overwrote 1 commit)"
	case n > 1:
		msg += fmt.Sprintf(" (overwrote %d commits)", n)
	}
	return msg, nil
}
