package git

import (
	"context"
	"errors"
	"strings"
)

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

// StagedChanges lists what a commit would record, with line counts. Only Path
// (the new path of a rename), Added, Deleted and Binary are set.
func (r Runner) StagedChanges(ctx context.Context) ([]ChangedFile, error) {
	// Config or .gitmodules must not hide a staged submodule from the list.
	args := append([]string{"diff", "--cached", "--numstat", "-z", "--ignore-submodules=none"}, compareFlags...)
	res, err := r.Run(ctx, nil, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	stats, err := parseNumstat(res.Stdout)
	if err != nil {
		return nil, err
	}
	files := make([]ChangedFile, len(stats))
	for i, s := range stats {
		files[i] = ChangedFile{Path: s.path, Added: s.added, Deleted: s.deleted, Binary: s.binary}
	}
	return files, nil
}

// LineCounts holds the added/deleted line counts of the changed files in the
// index (Staged) and in the work tree (Unstaged), keyed by path. Only Path,
// Added, Deleted and Binary are set. Renames show up as a delete plus an add,
// like Status does (--no-renames). Untracked files have no entry.
type LineCounts struct {
	Staged, Unstaged map[string]ChangedFile
}

// LineCounts reads the per-file line counts for staged and unstaged changes.
func (r Runner) LineCounts(ctx context.Context) (LineCounts, error) {
	read := func(cached bool) (map[string]ChangedFile, error) {
		args := []string{"diff"}
		if cached {
			args = append(args, "--cached")
		}
		args = append(args, "--numstat", "-z", "--no-renames", "--ignore-submodules=none",
			"--no-color", "--no-ext-diff", "--no-textconv", "--no-relative", "--")
		res, err := r.Run(ctx, nil, args...)
		if err != nil {
			return nil, err
		}
		stats, err := parseNumstat(res.Stdout)
		if err != nil {
			return nil, err
		}
		m := make(map[string]ChangedFile, len(stats))
		for _, s := range stats {
			m[s.path] = ChangedFile{Path: s.path, Added: s.added, Deleted: s.deleted, Binary: s.binary}
		}
		return m, nil
	}
	var lc LineCounts
	var err error
	if lc.Staged, err = read(true); err != nil {
		return LineCounts{}, err
	}
	if lc.Unstaged, err = read(false); err != nil {
		return LineCounts{}, err
	}
	return lc, nil
}
