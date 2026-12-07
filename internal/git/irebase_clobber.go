package git

// git treats ignored files as expendable when it checks out a commit. A rebase
// checks out older commits, so a file that history tracked and the branch later
// untracked (a committed .env, say) would be overwritten and then deleted, with
// nothing in git to recover it from.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// checkClobber refuses a rebase of rng if an untracked file, ignored or not,
// is where one of its commits (or extra) has a path.
func (r Runner) checkClobber(ctx context.Context, rng string, extra []string) error {
	res, err := r.Run(ctx, nil, "log", "-z", "--format=", "--name-only", "--no-renames", "--no-show-signature",
		"--end-of-options", rng, "--")
	if err != nil {
		return err
	}
	idx, err := r.Run(ctx, nil, "ls-files", "-z")
	if err != nil {
		return err
	}
	tracked := make(map[string]bool)
	for _, p := range parsePaths(idx.Stdout) {
		tracked[p] = true
	}
	for _, p := range append(parsePaths(res.Stdout), extra...) {
		if tracked[p] {
			continue
		}
		found, err := r.untrackedAt(p, tracked)
		if err != nil {
			return err
		}
		if found != "" {
			return fmt.Errorf("untracked file %s would be overwritten or deleted: move it away first", found)
		}
	}
	return nil
}

// parsePaths splits a NUL-terminated path list.
func parsePaths(out string) []string {
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// untrackedAt returns the untracked file that checking out p would destroy, or
// "". p is a path from git, relative to the root and not in tracked.
func (r Runner) untrackedAt(p string, tracked map[string]bool) (string, error) {
	full := func(rel string) string { return filepath.Join(r.Dir, filepath.FromSlash(rel)) }
	// A file where p needs a directory is replaced as well.
	parts := strings.Split(p, "/")
	for i := 1; i <= len(parts); i++ {
		at := path.Join(parts[:i]...)
		info, err := os.Lstat(full(at))
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
			return "", nil
		case err != nil:
			return "", err
		case !info.IsDir():
			if tracked[at] {
				return "", nil // git replaces its own files safely
			}
			return at, nil
		}
	}
	// p is a directory now: whatever git doesn't track in it would be lost.
	found := ""
	err := filepath.WalkDir(full(p), func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(r.Dir, name)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); !tracked[rel] {
			found = rel
			return fs.SkipAll
		}
		return nil
	})
	return found, err
}
