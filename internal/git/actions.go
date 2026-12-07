package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ValidateBranchName checks a user-supplied branch name. It rejects anything
// git would refuse, anything that could be read as an option, and special
// forms such as "@{-1}" that `check-ref-format --branch` would expand.
func (r Runner) ValidateBranchName(ctx context.Context, name string) error {
	return r.validateName(ctx, name, true)
}

// validateExisting checks the name of a branch that already exists. Git allows
// exotic whitespace (NBSP, U+2003) in names, so only the checks that matter
// for safety apply; the name is always passed after `--`.
func (r Runner) validateExisting(ctx context.Context, name string) error {
	return r.validateName(ctx, name, false)
}

func (r Runner) validateName(ctx context.Context, name string, strict bool) error {
	if name == "" {
		return errors.New("branch name is empty")
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("invalid branch name %q: must not start with '-'", name)
	}
	if name == "@" {
		return fmt.Errorf("invalid branch name %q", name)
	}
	for _, c := range name {
		if unicode.IsControl(c) || (strict && unicode.IsSpace(c)) || c == ' ' || c == '\t' {
			return fmt.Errorf("invalid branch name %q: whitespace or control character", name)
		}
	}
	res, err := r.Run(ctx, nil, "check-ref-format", "--branch", name)
	if err != nil {
		return fmt.Errorf("invalid branch name %q", name)
	}
	if strings.TrimSpace(res.Stdout) != name {
		return fmt.Errorf("invalid branch name %q", name)
	}
	return nil
}

// Switch checks out an existing local branch.
func (r Runner) Switch(ctx context.Context, name string) error {
	if err := r.validateExisting(ctx, name); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "switch", "--", name)
	return err
}

// SwitchTrack creates a local branch tracking a remote-tracking branch and
// checks it out. b must be a remote branch.
func (r Runner) SwitchTrack(ctx context.Context, b Branch) error {
	if !b.IsRemote() {
		return fmt.Errorf("%s is not a remote branch", b.Name)
	}
	if err := r.ValidateBranchName(ctx, b.Short); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "switch", "--create", b.Short, "--track", b.Ref)
	return err
}

// CreateBranch creates a branch at HEAD and switches to it.
func (r Runner) CreateBranch(ctx context.Context, name string) error {
	if err := r.ValidateBranchName(ctx, name); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "switch", "--create", name)
	return err
}

// RenameBranch renames a local branch. It never overwrites an existing one.
func (r Runner) RenameBranch(ctx context.Context, oldName, newName string) error {
	if err := r.validateExisting(ctx, oldName); err != nil {
		return err
	}
	if err := r.ValidateBranchName(ctx, newName); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "branch", "--move", "--", oldName, newName)
	return err
}

// DeleteBranch deletes a local branch and returns the full hash it pointed
// at, so the deletion can be undone. Without force, git refuses branches that
// are not fully merged.
func (r Runner) DeleteBranch(ctx context.Context, name string, force bool) (string, error) {
	if err := r.validateExisting(ctx, name); err != nil {
		return "", err
	}
	// Resolve the full ref, so a tag of the same name can't answer for it.
	hash, err := r.resolveCommit(ctx, "refs/heads/"+name)
	if err != nil {
		return "", err
	}
	args := []string{"branch", "--delete"}
	if force {
		args = append(args, "--force")
	}
	if _, err := r.Run(ctx, nil, append(args, "--", name)...); err != nil {
		return "", err
	}
	return hash, nil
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

// Continue finishes an in-progress merge, rebase or cherry-pick after its conflicts were
// resolved and staged. op is the operation the caller saw; it is refused if
// another one is in progress now. git's prepared message is used as is
// (GIT_EDITOR=true), so no editor opens.
func (r Runner) Continue(ctx context.Context, op Operation) error {
	if op != OpMerge && op != OpRebase && op != OpCherryPick {
		if op == OpNone {
			return errors.New("nothing to continue")
		}
		return fmt.Errorf("continue the %s outside branchy", op)
	}
	if err := r.expectInProgress(ctx, op); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, string(op), "--continue")
	if err != nil && op == OpCherryPick && r.pickIsEmpty(ctx) {
		return ErrEmptyPick
	}
	return err
}

// ErrEmptyPick is returned by Continue when resolving the conflicts left
// nothing of the commit being picked.
var ErrEmptyPick = errors.New("nothing is left of this commit: skip it (S)")

// pickIsEmpty reports whether a commit is being picked and nothing is staged.
func (r Runner) pickIsEmpty(ctx context.Context) bool {
	if _, err := r.Run(ctx, nil, "rev-parse", "--verify", "--quiet", "CHERRY_PICK_HEAD"); err != nil {
		return false
	}
	_, err := r.Run(ctx, nil, "diff", "--cached", "--quiet", "--no-ext-diff")
	return err == nil
}

// Skip drops the commit an in-progress rebase or cherry-pick stopped on and
// goes on with the rest. The caller must confirm first: the commit's changes,
// including any conflict resolution, are dropped. op is the operation the
// caller saw; it is refused if another one is in progress now.
func (r Runner) Skip(ctx context.Context, op Operation) error {
	if op == OpNone {
		return errors.New("nothing to skip")
	}
	if op != OpRebase && op != OpCherryPick {
		return fmt.Errorf("skip does not apply to a %s", op)
	}
	if err := r.expectInProgress(ctx, op); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, string(op), "--skip")
	return err
}

// expectInProgress refuses unless op is the operation in progress.
func (r Runner) expectInProgress(ctx context.Context, op Operation) error {
	cur, err := r.InProgress(ctx)
	if err != nil {
		return err
	}
	switch cur {
	case op:
		return nil
	case OpNone:
		return fmt.Errorf("no %s in progress; refresh", op)
	}
	return fmt.Errorf("a %s is in progress, not a %s; refresh", cur, op)
}

// Abort aborts an in-progress operation.
func (r Runner) Abort(ctx context.Context, op Operation) error {
	switch op {
	case OpMerge, OpRebase, OpAm, OpCherryPick, OpRevert:
		_, err := r.Run(ctx, nil, string(op), "--abort")
		return err
	}
	return errors.New("nothing to abort")
}

// Stage adds a file (including deletions) to the index.
func (r Runner) Stage(ctx context.Context, f FileChange) error {
	_, err := r.Run(ctx, nil, "add", "--all", "--", f.Path)
	return err
}

// StageAll stages everything in the work tree.
func (r Runner) StageAll(ctx context.Context) error {
	_, err := r.Run(ctx, nil, "add", "--all")
	return err
}

// Unstage removes a file's changes from the index, keeping the work tree.
func (r Runner) Unstage(ctx context.Context, f FileChange) error {
	paths := []string{f.Path}
	if f.OrigPath != "" {
		paths = append(paths, f.OrigPath)
	}
	has, err := r.HasCommits(ctx)
	if err != nil {
		return err
	}
	if !has {
		_, err = r.Run(ctx, nil, append([]string{"rm", "--cached", "--quiet", "-r", "--"}, paths...)...)
		return err
	}
	_, err = r.Run(ctx, nil, append([]string{"restore", "--staged", "--"}, paths...)...)
	return err
}

// Discard throws away all local changes to a file: untracked files are
// deleted, tracked files are restored to HEAD. The caller must confirm first.
func (r Runner) Discard(ctx context.Context, f FileChange) error {
	if f.Conflict {
		return errors.New("resolve the conflict before discarding")
	}
	if f.Untracked() {
		_, err := r.Run(ctx, nil, "clean", "--force", "--quiet", "--", f.Path)
		return err
	}
	has, err := r.HasCommits(ctx)
	if err != nil {
		return err
	}
	// A path that was added, copied or renamed to has nothing in HEAD to
	// restore from: remove it from the index and the work tree instead.
	inHEAD := has && !strings.ContainsRune("ACR", rune(f.X)) && f.Y != 'A'
	if !inHEAD {
		if _, err := r.Run(ctx, nil, "rm", "--force", "--quiet", "--", f.Path); err != nil {
			return err
		}
		if f.OrigPath == "" || !has {
			return nil
		}
		_, err = r.Run(ctx, nil, "restore", "--source=HEAD", "--staged", "--worktree", "--", f.OrigPath)
		return err
	}
	_, err = r.Run(ctx, nil, "restore", "--source=HEAD", "--staged", "--worktree", "--", f.Path)
	return err
}

// Commit creates a commit from the index. The message is passed on stdin.
func (r Runner) Commit(ctx context.Context, message string, amend bool) error {
	if strings.TrimSpace(message) == "" {
		return errors.New("commit message is empty")
	}
	args := []string{"commit", "--quiet", "--cleanup=whitespace", "--file", "-"}
	if amend {
		args = append(args, "--amend")
	}
	_, err := r.Run(ctx, []byte(message), args...)
	return err
}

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
