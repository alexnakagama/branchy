package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Integration previews merging a branch into HEAD or rebasing HEAD onto it.
// The counts are computed from the two hashes, so they describe exactly the
// commits named by Head and Target (ADR 0006 rule 1).
type Integration struct {
	// Head and Target are the full commit hashes when the preview was taken.
	Head, Target string
	// Incoming counts the commits in Target that are not in HEAD (HEAD..Target).
	Incoming int
	// Outgoing counts the commits in HEAD that are not in Target (Target..HEAD):
	// the ones a merge keeps beside the incoming ones and a rebase rewrites.
	Outgoing int
	// Replayed counts the Outgoing commits a rebase actually replays: merge
	// commits and commits whose change is already in Target are dropped.
	Replayed int
	// Pushed counts how many of the Outgoing commits are already on HEAD's
	// upstream. It is 0 when HEAD has no upstream.
	Pushed int
}

// UpToDate reports whether Target has nothing HEAD lacks.
func (in Integration) UpToDate() bool { return in.Incoming == 0 }

// checkIntegrationRef refuses anything but a full local or remote-tracking
// branch ref, so a ref can never be read as an option or a revision expression.
func checkIntegrationRef(ref string) error {
	if !strings.HasPrefix(ref, "refs/heads/") && !strings.HasPrefix(ref, "refs/remotes/") {
		return fmt.Errorf("not a branch ref: %q", ref)
	}
	return nil
}

// resolveCommit returns the full hash of the commit rev names.
func (r Runner) resolveCommit(ctx context.Context, rev string) (string, error) {
	res, err := r.Run(ctx, nil, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return "", err
	}
	h := strings.TrimSpace(res.Stdout)
	if !hashRe.MatchString(h) {
		return "", fmt.Errorf("rev-parse %s: unexpected output %q", rev, h)
	}
	return h, nil
}

// resolveIntegration returns the current hashes of HEAD and ref.
func (r Runner) resolveIntegration(ctx context.Context, ref string) (head, target string, err error) {
	if head, err = r.resolveCommit(ctx, "HEAD"); err != nil {
		return "", "", err
	}
	if target, err = r.resolveCommit(ctx, ref); err != nil {
		return "", "", err
	}
	return head, target, nil
}

// Integration previews integrating the branch ref (a full refs/heads/ or
// refs/remotes/ ref) with HEAD.
func (r Runner) Integration(ctx context.Context, ref string) (Integration, error) {
	if err := checkIntegrationRef(ref); err != nil {
		return Integration{}, err
	}
	head, target, err := r.resolveIntegration(ctx, ref)
	if err != nil {
		return Integration{}, err
	}
	in := Integration{Head: head, Target: target}

	// Left side is HEAD only (Outgoing), right side is Target only (Incoming).
	res, err := r.Run(ctx, nil, "rev-list", "--left-right", "--count", "--end-of-options", head+"..."+target, "--")
	if err != nil {
		return Integration{}, err
	}
	if in.Outgoing, in.Incoming, err = parseLeftRight(res.Stdout); err != nil {
		return Integration{}, err
	}
	if in.Outgoing == 0 {
		return in, nil
	}

	// What `git rebase` replays by default: no merges, no cherry-picked twins.
	res, err = r.Run(ctx, nil, "rev-list", "--count", "--no-merges", "--cherry-pick", "--left-only",
		"--end-of-options", head+"..."+target, "--")
	if err != nil {
		return Integration{}, err
	}
	if in.Replayed, err = parseCount(strings.TrimSuffix(res.Stdout, "\n")); err != nil {
		return Integration{}, err
	}
	if in.Replayed > in.Outgoing {
		return Integration{}, fmt.Errorf("rev-list: %d replayed of %d outgoing commits", in.Replayed, in.Outgoing)
	}

	upstream, err := r.upstreamHash(ctx)
	if err != nil {
		return Integration{}, err
	}
	if upstream == "" {
		return in, nil
	}
	res, err = r.Run(ctx, nil, "rev-list", "--count", "--end-of-options", head, "^"+target, "^"+upstream, "--")
	if err != nil {
		return Integration{}, err
	}
	unpushed, err := parseCount(strings.TrimSuffix(res.Stdout, "\n"))
	if err != nil {
		return Integration{}, err
	}
	if unpushed > in.Outgoing {
		return Integration{}, fmt.Errorf("rev-list: %d unpushed of %d outgoing commits", unpushed, in.Outgoing)
	}
	in.Pushed = in.Outgoing - unpushed
	return in, nil
}

// upstreamHash returns the commit HEAD's upstream points at, or "" when there
// is none.
func (r Runner) upstreamHash(ctx context.Context) (string, error) {
	// Exit 1 with --quiet means no upstream (none configured, gone, or detached).
	up, err := r.RunAllow(ctx, nil, []int{1}, "rev-parse", "--verify", "--quiet", "--end-of-options", "@{upstream}")
	if err != nil {
		return "", err
	}
	upstream := strings.TrimSpace(up.Stdout)
	if upstream != "" && !hashRe.MatchString(upstream) {
		return "", fmt.Errorf("rev-parse @{upstream}: unexpected output %q", upstream)
	}
	return upstream, nil
}

// parseLeftRight parses `rev-list --left-right --count` output: "<left>\t<right>\n".
func parseLeftRight(out string) (left, right int, err error) {
	l, rest, ok := strings.Cut(strings.TrimSuffix(out, "\n"), "\t")
	if !ok {
		return 0, 0, fmt.Errorf("parse rev-list counts: malformed output %q", out)
	}
	if left, err = parseCount(l); err != nil {
		return 0, 0, err
	}
	if right, err = parseCount(rest); err != nil {
		return 0, 0, err
	}
	return left, right, nil
}

// parseCount parses one non-negative decimal count, without a newline.
func parseCount(s string) (int, error) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, fmt.Errorf("parse rev-list count: malformed output %q", s)
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("parse rev-list count: malformed output %q", s)
	}
	return n, nil
}

// ErrPreviewStale is returned by Merge and Rebase when HEAD or the target
// branch no longer points where the preview said.
var ErrPreviewStale = errors.New("changed since the preview; refresh")

// ErrTrackedChanges is returned by Merge and Rebase when tracked files have
// staged or unstaged changes (ADR 0006 rule 2).
var ErrTrackedChanges = errors.New("commit or stash your changes first; untracked files are fine")

// Merge merges a local or remote-tracking branch into HEAD without opening
// an editor. want is the preview the user confirmed; the merge is refused if
// HEAD or the branch moved since. On conflicts git leaves the merge in
// progress and returns an error.
func (r Runner) Merge(ctx context.Context, b Branch, want Integration) error {
	rev, err := r.prepareIntegration(ctx, b, want)
	if err != nil {
		return err
	}
	_, err = r.Run(ctx, nil, "merge", "--no-edit", "--no-autostash", "--end-of-options", rev)
	return err
}

// Rebase rebases HEAD onto a local or remote-tracking branch. want is the
// preview the user confirmed; the rebase is refused if HEAD or the branch
// moved since. On conflicts git leaves the rebase in progress and returns an
// error.
func (r Runner) Rebase(ctx context.Context, b Branch, want Integration) error {
	rev, err := r.prepareIntegration(ctx, b, want)
	if err != nil {
		return err
	}
	_, err = r.Run(ctx, nil, "rebase", "--no-autostash", "--end-of-options", rev)
	return err
}

// prepareIntegration runs the checks shared by Merge and Rebase and returns
// the revision to pass to git: the branch's display name when it names
// exactly b.Ref (so a merge commit reads "Merge branch 'feature'"), else the
// full ref.
func (r Runner) prepareIntegration(ctx context.Context, b Branch, want Integration) (string, error) {
	if err := checkIntegrationRef(b.Ref); err != nil {
		return "", err
	}
	if !hashRe.MatchString(want.Head) || !hashRe.MatchString(want.Target) {
		return "", errors.New("no valid preview to check against")
	}
	rev := b.Ref
	if b.Name != "" && !strings.HasPrefix(b.Name, "-") {
		res, err := r.RunAllow(ctx, nil, []int{1}, "rev-parse", "--verify", "--quiet", "--symbolic-full-name", "--end-of-options", b.Name)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(res.Stdout) == b.Ref {
			rev = b.Name
		}
	}
	head, target, err := r.resolveIntegration(ctx, b.Ref)
	if err != nil {
		return "", err
	}
	if head != want.Head || target != want.Target {
		name := b.Name
		if name == "" {
			name = b.Ref
		}
		return "", fmt.Errorf("HEAD or %s %w", name, ErrPreviewStale)
	}
	if err := r.preflight(ctx); err != nil {
		return "", err
	}
	return rev, nil
}

// preflight refuses when HEAD can't take a merge, rebase or cherry-pick: an
// operation in progress, a detached or unborn HEAD, or tracked changes. Same
// rules and order as the UI preflight (ADR 0006 rule 2).
func (r Runner) preflight(ctx context.Context) error {
	op, err := r.InProgress(ctx)
	if err != nil {
		return err
	}
	if op != OpNone {
		return fmt.Errorf("a %s is already in progress", op)
	}
	st, err := r.Status(ctx)
	if err != nil {
		return err
	}
	switch {
	case st.Detached:
		return errors.New("HEAD is detached: switch to a branch first")
	case st.Initial:
		return errors.New("needs at least one commit")
	case st.HasTrackedChanges():
		return ErrTrackedChanges
	}
	return nil
}
