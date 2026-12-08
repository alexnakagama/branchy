package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func watched(t *testing.T, r Runner) []string {
	t.Helper()
	paths, err := r.WatchPaths(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// age backdates a path, so a following write can't land on the same mtime on a
// filesystem with coarse timestamps.
func age(t *testing.T, paths ...string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	for _, p := range paths {
		if err := filepath.WalkDir(p, func(path string, _ os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			return os.Chtimes(path, old, old)
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFingerprint(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "first")
	g(t, r, "update-ref", "refs/remotes/origin/deep/one", "HEAD")
	commit(t, r, "b.txt", "b\n", "second")
	paths := watched(t, r)

	tests := []struct {
		name   string
		change func()
	}{
		{"commit", func() { commit(t, r, "c.txt", "c\n", "third") }},
		{"branch create", func() { g(t, r, "branch", "topic") }},
		{"nested ref update", func() { g(t, r, "update-ref", "refs/remotes/origin/deep/one", "HEAD") }},
		{"switch", func() { g(t, r, "switch", "-q", "topic") }},
		{"staging", func() { write(t, r, "d.txt", "d\n"); g(t, r, "add", "--", "d.txt") }},
		{"config", func() { g(t, r, "config", "branch.topic.description", "x") }},
		{"listed file edit", func() { write(t, r, "a.txt", "changed\n") }},
		{"listed file removal", func() { os.Remove(filepath.Join(r.Dir, "a.txt")) }},
		{"stash", func() { write(t, r, "b.txt", "x\n"); g(t, r, "stash", "push", "-q") }},
	}
	files := []string{"a.txt"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			age(t, filepath.Join(r.Dir, ".git"), filepath.Join(r.Dir, "a.txt"))
			before := Fingerprint(paths, r.Dir, files)
			if again := Fingerprint(paths, r.Dir, files); again != before {
				t.Fatal("stamp changed with nothing happening")
			}
			tt.change()
			if Fingerprint(paths, r.Dir, files) == before {
				t.Error("change not noticed")
			}
		})
	}
}

func TestFingerprintLimits(t *testing.T) {
	dir := t.TempDir()
	refs := filepath.Join(dir, "refs")
	for i := range maxWatchDirs + 5 {
		if err := os.MkdirAll(filepath.Join(refs, fmt.Sprintf("d%05d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := make([]string, maxWatchFiles+5)
	for i := range files {
		files[i] = fmt.Sprintf("f%d", i)
	}
	// Past the limits the stamp must still be stable, or every poll refreshes.
	if Fingerprint([]string{refs}, dir, files) != Fingerprint([]string{refs}, dir, files) {
		t.Error("stamp past the limits is not stable")
	}
}

func TestFingerprintDoesNotFollowSymlinks(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	refs := filepath.Join(dir, "refs")
	if err := os.Mkdir(refs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(refs, "link")); err != nil {
		t.Skipf("symlinks: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "target"), filepath.Join(dir, "file")); err != nil {
		t.Fatal(err)
	}
	before := Fingerprint([]string{refs}, dir, []string{"file"})
	if err := os.WriteFile(filepath.Join(outside, "target"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Fingerprint([]string{refs}, dir, []string{"file"}) != before {
		t.Error("a symlink was followed")
	}
}

func TestWatchPathsLinkedWorktree(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "first")
	linked := filepath.Join(t.TempDir(), "wt")
	g(t, r, "worktree", "add", "-q", "-b", "side", "--", linked)
	paths := watched(t, Runner{Dir: linked})

	var head, refs string
	for _, p := range paths {
		switch filepath.Base(p) {
		case "HEAD":
			if !strings.Contains(p, "logs") {
				head = p
			}
		case "refs":
			refs = p
		}
	}
	if !strings.HasSuffix(filepath.ToSlash(head), ".git/worktrees/wt/HEAD") {
		t.Errorf("HEAD = %q, want the worktree's own", head)
	}
	if !sameDir(refs, filepath.Join(r.Dir, ".git", "refs")) {
		t.Errorf("refs = %q, want the shared directory", refs)
	}
}

func TestFingerprintOtherWorktreeSwitch(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "first")
	g(t, r, "branch", "other")
	linked := filepath.Join(t.TempDir(), "wt")
	g(t, r, "worktree", "add", "-q", "-b", "side", "--", linked)
	paths := watched(t, r)
	age(t, filepath.Join(r.Dir, ".git"))
	before := Fingerprint(paths, r.Dir, nil)
	g(t, Runner{Dir: linked}, "switch", "-q", "other")
	if Fingerprint(paths, r.Dir, nil) == before {
		t.Error("a switch in another worktree went unnoticed")
	}
}

// A status or diff that rewrote the index would change the stamp and make the
// UI refresh forever. cleanEnv's GIT_OPTIONAL_LOCKS=0 prevents it.
func TestFingerprintStableAcrossStatus(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "first")
	paths := watched(t, r)
	// A stale stat cache is what makes git want to rewrite the index.
	age(t, filepath.Join(r.Dir, "a.txt"), filepath.Join(r.Dir, ".git"))
	before := Fingerprint(paths, r.Dir, nil)

	if _, err := r.Status(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.FileDiff(context.Background(), FileChange{Path: "a.txt", X: '.', Y: 'M'}, false); err != nil {
		t.Fatal(err)
	}
	if Fingerprint(paths, r.Dir, nil) != before {
		t.Error("reading the status changed the stamp")
	}
}
