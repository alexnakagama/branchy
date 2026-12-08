package git

import (
	"context"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Noticing outside changes without running git: stat the files git writes.

// Stamp summarizes the mtime and size of a set of paths. Two stamps of the same
// paths differ when one of them was written in between.
type Stamp string

const (
	// maxWatchDirs and maxWatchFiles bound the cost of one Fingerprint, which
	// runs every few seconds. Past them, changes are missed rather than polled.
	maxWatchDirs  = 2000
	maxWatchFiles = 2000
)

// worktreeState are the watched names under this worktree's git directory, and
// sharedState those under the one all worktrees share.
var (
	worktreeState = []string{
		"HEAD", "index", "logs/HEAD", "FETCH_HEAD", "MERGE_HEAD", "CHERRY_PICK_HEAD",
		"REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "reftable/tables.list",
	}
	sharedState = []string{
		"packed-refs", "config", "logs/refs/stash", "worktrees", "reftable/tables.list", "refs",
	}
)

// WatchPaths returns the absolute paths whose change means the repository's
// state moved. They need not exist. The list stays valid while the repository
// does, so it is asked for once.
func (r Runner) WatchPaths(ctx context.Context) ([]string, error) {
	own, err := r.gitPath(ctx, "--git-dir")
	if err != nil {
		return nil, err
	}
	common, err := r.commonDir(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(worktreeState)+len(sharedState))
	for _, n := range worktreeState {
		out = append(out, filepath.Join(own, n))
	}
	for _, n := range sharedState {
		out = append(out, filepath.Join(common, n))
	}
	return out, nil
}

// Fingerprint stamps paths and files; relative files are taken from root. It
// only stats and lists directories: nothing is opened and git is not run. A
// directory named "refs" is walked, because git replaces a ref by renaming over
// it, which only changes the mtime of the directory holding it. In one named
// "worktrees" each HEAD is stamped, for the same reason.
func Fingerprint(paths []string, root string, files []string) Stamp {
	h := sha256.New()
	dirs := 0
	for _, p := range paths {
		// Stat, not Lstat: a git directory may reach these through a symlink.
		info, err := os.Stat(p)
		stampOne(h, p, info, err)
		if err != nil || !info.IsDir() {
			continue
		}
		switch filepath.Base(p) {
		case "refs":
			walkDirs(h, p, &dirs)
		case "worktrees":
			stampHeads(h, p)
		}
	}
	for i, f := range files {
		if i == maxWatchFiles {
			io.WriteString(h, "more files\x00")
			break
		}
		if !filepath.IsAbs(f) {
			f = filepath.Join(root, f)
		}
		// Lstat: a tracked symlink is the file, whatever it points at.
		info, err := os.Lstat(f)
		stampOne(h, f, info, err)
	}
	return Stamp(h.Sum(nil))
}

func stampOne(h hash.Hash, path string, info fs.FileInfo, err error) {
	if err != nil {
		fmt.Fprintf(h, "%s\x00absent\x00", path)
		return
	}
	fmt.Fprintf(h, "%s\x00%d %d %d\x00", path, info.ModTime().UnixNano(), info.Size(), info.Mode())
}

// stampHeads stamps what each linked worktree has checked out. Not their
// indexes: work in another worktree would otherwise refresh this one.
func stampHeads(h hash.Hash, dir string) {
	entries, _ := os.ReadDir(dir)
	for i, e := range entries {
		if i == maxWatchDirs {
			io.WriteString(h, "overflow\x00")
			return
		}
		for _, name := range []string{"HEAD", "reftable/tables.list"} {
			p := filepath.Join(dir, e.Name(), name)
			info, err := os.Stat(p)
			stampOne(h, p, info, err)
		}
	}
}

// walkDirs stamps the directories below dir, not following symlinks. ReadDir
// sorts by name, so the same tree is walked in the same order.
func walkDirs(h hash.Hash, dir string, n *int) {
	entries, _ := os.ReadDir(dir) // what was read before an error still counts
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if *n >= maxWatchDirs {
			io.WriteString(h, "overflow\x00")
			return
		}
		*n++
		p := filepath.Join(dir, e.Name())
		info, err := e.Info()
		stampOne(h, p, info, err)
		walkDirs(h, p, n)
	}
}
