package git

import (
	"context"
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

	// Exit 1 with --quiet means no upstream (none configured, gone, or detached).
	up, err := r.RunAllow(ctx, nil, []int{1}, "rev-parse", "--verify", "--quiet", "--end-of-options", "@{upstream}")
	if err != nil {
		return Integration{}, err
	}
	upstream := strings.TrimSpace(up.Stdout)
	if upstream == "" {
		return in, nil
	}
	if !hashRe.MatchString(upstream) {
		return Integration{}, fmt.Errorf("rev-parse @{upstream}: unexpected output %q", upstream)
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
