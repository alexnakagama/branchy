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

// CheckoutDetached checks out the commit hash (a full id) with a detached HEAD.
// It is refused while an operation is in progress, and git refuses when local
// changes would be overwritten.
func (r Runner) CheckoutDetached(ctx context.Context, hash string) error {
	if !isFullHash(hash) {
		return fmt.Errorf("invalid commit id %q", hash)
	}
	op, err := r.InProgress(ctx)
	if err != nil {
		return err
	}
	if op != OpNone {
		return fmt.Errorf("a %s is already in progress", op)
	}
	if _, err := r.resolveCommit(ctx, hash); err != nil {
		return fmt.Errorf("commit %s: %w", hash[:7], err)
	}
	_, err = r.Run(ctx, nil, "switch", "--detach", "--end-of-options", hash)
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
