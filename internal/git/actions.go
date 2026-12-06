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

// DeleteBranch deletes a local branch. Without force, git refuses branches
// that are not fully merged.
func (r Runner) DeleteBranch(ctx context.Context, name string, force bool) error {
	if err := r.validateExisting(ctx, name); err != nil {
		return err
	}
	args := []string{"branch", "--delete"}
	if force {
		args = append(args, "--force")
	}
	_, err := r.Run(ctx, nil, append(args, "--", name)...)
	return err
}

// Merge merges a local or remote-tracking branch into HEAD without opening
// an editor. On conflicts git leaves the merge in progress and returns an error.
func (r Runner) Merge(ctx context.Context, b Branch) error {
	_, err := r.Run(ctx, nil, "merge", "--no-edit", b.Ref)
	return err
}

// Rebase rebases HEAD onto a branch.
func (r Runner) Rebase(ctx context.Context, b Branch) error {
	_, err := r.Run(ctx, nil, "rebase", b.Ref)
	return err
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
		return errors.New("resolve the conflict outside branchy before discarding")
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
