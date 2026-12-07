package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// RemoveWorktree deletes a linked worktree's directory. want is the
// ListWorktrees entry the user confirmed; the removal is refused if what it
// has checked out changed since. It never forces: anything that could be lost,
// apart from ignored files, refuses the removal. The caller must confirm first.
func (r Runner) RemoveWorktree(ctx context.Context, want Worktree) error {
	// An unreadable entry doesn't block removing another: the target must be a
	// record that parsed and that git has registered.
	list, listErr := r.ListWorktrees(ctx)
	var target *Worktree
	for i := range list {
		if list[i].Path == want.Path {
			target = &list[i]
		}
	}
	switch {
	case target == nil && listErr != nil:
		return listErr
	case target == nil:
		return errors.New("not a worktree of this repository; refresh")
	case target.Main:
		return errors.New("the main worktree can't be removed")
	case target.Current:
		return errors.New("branchy is running in this worktree")
	case target.Bare:
		return errors.New("a bare repository can't be removed")
	case target.Locked:
		return errors.New("the worktree is locked; unlock it with git first")
	case target.Head != want.Head || target.Branch != want.Branch || target.Detached != want.Detached:
		// The confirm said what would survive; that is no longer true.
		return fmt.Errorf("the worktree %w", ErrPreviewStale)
	}
	path := target.Path
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return errors.New("the directory is gone; prune instead")
	} else if err != nil {
		return err
	}
	if err := r.checkNothingInside(ctx, path); err != nil {
		return err
	}
	if err := r.checkRemovable(ctx, path); err != nil {
		return err
	}
	_, err := r.Run(ctx, nil, "worktree", "remove", "--", path)
	return err
}

// checkNothingInside refuses a directory that holds another worktree: an
// ignored directory can hide one from the status check. It reads git's
// registry, so a path the list can't express is still seen.
func (r Runner) checkNothingInside(ctx context.Context, path string) error {
	common, err := r.commonDir(ctx)
	if err != nil {
		return err
	}
	reg, err := registeredWorktrees(common)
	if err != nil {
		return err
	}
	others := []string{r.Dir, common}
	for _, g := range reg {
		others = append(others, g.path)
	}
	dir := realPath(path)
	for _, o := range others {
		if isInside(realPath(o), dir) {
			return fmt.Errorf("another worktree or the repository is inside it: %s", o)
		}
	}
	return nil
}

// realPath resolves symlinks, falling back to the cleaned path.
func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}

// checkRemovable refuses a worktree directory that holds work: an operation in
// progress, modified or untracked files, or files git was told not to check.
func (r Runner) checkRemovable(ctx context.Context, path string) error {
	other := Runner{Dir: path}
	// git status runs filters named in the repository's config, so first make
	// sure the directory still belongs to this repository.
	ours, err := r.commonDir(ctx)
	if err != nil {
		return err
	}
	theirs, err := other.commonDir(ctx)
	if err != nil {
		return err
	}
	if !sameDir(ours, theirs) {
		return errors.New("the directory no longer belongs to this repository")
	}
	op, err := other.InProgress(ctx)
	if err != nil {
		return err
	}
	if op != OpNone {
		return fmt.Errorf("a %s is in progress there; finish or abort it first", op)
	}
	bisect, err := other.gitPath(ctx, "--git-path", "BISECT_LOG")
	if err != nil {
		return err
	}
	if _, err := os.Lstat(bisect); err == nil {
		return errors.New("a bisect is in progress there; reset it first")
	}
	// Explicit flags: with status.showUntrackedFiles=no git's own check would
	// delete untracked files without a word.
	st, err := other.Status(ctx)
	if err != nil {
		return err
	}
	if len(st.Files) > 0 {
		return fmt.Errorf("it has %d modified or untracked files; commit or remove them first", len(st.Files))
	}
	return other.checkIndexFlags(ctx)
}

// checkIndexFlags refuses when edits could be hidden from status: git reports
// no change to an assume-unchanged or skip-worktree file, and removes it.
func (r Runner) checkIndexFlags(ctx context.Context) error {
	res, err := r.Run(ctx, nil, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	files, err := parseIndexFlags(res.Stdout)
	if err != nil {
		return err
	}
	for _, f := range files {
		if !f.assumeUnchanged {
			// A sparse checkout's skipped files are not on disk: nothing to lose.
			if _, err := os.Lstat(filepath.Join(r.Dir, f.path)); errors.Is(err, fs.ErrNotExist) {
				continue
			}
		}
		return fmt.Errorf("%s is marked assume-unchanged or skip-worktree, so edits to it can't be seen; clear the flag first", f.path)
	}
	return nil
}

// flaggedFile is an index entry that status does not look at.
type flaggedFile struct {
	path            string
	assumeUnchanged bool
}

// parseIndexFlags parses `ls-files -v -z`: "<tag> <path>" records, where a
// lowercase tag means assume-unchanged and S or s means skip-worktree. Only
// flagged entries are returned.
func parseIndexFlags(out string) ([]flaggedFile, error) {
	var files []flaggedFile
	for _, rec := range strings.Split(out, "\x00") {
		if rec == "" {
			continue
		}
		if len(rec) < 3 || rec[1] != ' ' {
			return nil, fmt.Errorf("parse ls-files: malformed entry %q", rec)
		}
		assume := unicode.IsLower(rune(rec[0]))
		if assume || rec[0] == 'S' {
			files = append(files, flaggedFile{path: rec[2:], assumeUnchanged: assume})
		}
	}
	return files, nil
}

// isInside reports whether path is below dir.
func isInside(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
