package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// linked adds a worktree for "feature" and returns its path.
func linked(t *testing.T, r Runner, dir string) string {
	t.Helper()
	wt := filepath.Join(dir, "wt")
	g(t, r, "worktree", "add", "-q", "--", wt, "feature")
	return wt
}

// entry is what the UI would hold for path: the listed worktree, or a bare
// path when it is not listed.
func entry(t *testing.T, r Runner, path string) Worktree {
	t.Helper()
	list, _ := r.ListWorktrees(context.Background())
	for _, w := range list {
		if w.Path == path {
			return w
		}
	}
	return Worktree{Path: path}
}

func refused(t *testing.T, r Runner, path, want string) {
	t.Helper()
	err := r.RemoveWorktree(context.Background(), entry(t, r, path))
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("remove %s: err = %v, want %q", path, err, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("%s must still exist: %v", path, err)
	}
}

func TestRemoveWorktreeClean(t *testing.T) {
	r, dir := wtRepo(t)
	wt := linked(t, r, dir)
	if err := r.RemoveWorktree(context.Background(), entry(t, r, wt)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("directory left behind: %v", err)
	}
	if _, ok := worktreeAt(t, r, wt); ok {
		t.Error("still listed")
	}
	branchNamed(t, r, "feature") // the branch stays
}

func TestRemoveWorktreeRefusesWork(t *testing.T) {
	t.Run("modified", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		write(t, Runner{Dir: wt}, ".gitignore", "changed\n")
		refused(t, r, wt, "modified or untracked")
	})
	t.Run("staged", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		write(t, Runner{Dir: wt}, "new", "x\n")
		g(t, Runner{Dir: wt}, "add", "new")
		refused(t, r, wt, "modified or untracked")
	})
	t.Run("untracked hidden by config", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		g(t, r, "config", "status.showUntrackedFiles", "no")
		write(t, Runner{Dir: wt}, "new", "x\n")
		refused(t, r, wt, "modified or untracked")
	})
	t.Run("locked", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		g(t, r, "worktree", "lock", "--", wt)
		refused(t, r, wt, "locked")
	})
	t.Run("operation in progress", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		// A rebase stopped for editing leaves a clean tree.
		gitDir := strings.TrimSpace(g(t, Runner{Dir: wt}, "rev-parse", "--git-dir"))
		if err := os.MkdirAll(filepath.Join(gitDir, "rebase-merge"), 0o755); err != nil {
			t.Fatal(err)
		}
		refused(t, r, wt, "in progress")
	})
	t.Run("another worktree inside", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		inner := filepath.Join(wt, "ignored", "inner") // hidden from status
		g(t, r, "worktree", "add", "-q", "--detach", "--", inner)
		write(t, Runner{Dir: inner}, "work", "x\n")
		refused(t, r, wt, "inside it")
	})
	t.Run("directory replaced by another repository", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		if err := os.RemoveAll(wt); err != nil {
			t.Fatal(err)
		}
		g(t, r, "init", "-q", "--", wt)
		refused(t, r, wt, "no longer belongs")
	})
}

func TestRemoveWorktreeRefusesTargets(t *testing.T) {
	r, dir := wtRepo(t)
	wt := linked(t, r, dir)
	main, err := filepath.EvalSymlinks(r.Dir)
	if err != nil {
		t.Fatal(err)
	}
	refused(t, r, main, "main worktree")
	refused(t, Runner{Dir: wt}, wt, "running in this worktree")
	// Only the exact listed path is accepted.
	refused(t, r, wt+"/", "not a worktree")
	refused(t, r, dir, "not a worktree")
}

func TestIsInside(t *testing.T) {
	for _, tt := range []struct {
		path, dir string
		want      bool
	}{
		{"/a/b", "/a", true}, {"/a/b/c", "/a", true}, {"/a/..b", "/a", true},
		{"/a", "/a", false}, {"/ab", "/a", false}, {"/", "/a", false}, {"/x", "/a", false},
	} {
		if got := isInside(tt.path, tt.dir); got != tt.want {
			t.Errorf("isInside(%q, %q) = %v", tt.path, tt.dir, got)
		}
	}
}

func TestParseIndexFlags(t *testing.T) {
	got, err := parseIndexFlags("H plain\x00h assumed\x00S skipped\x00s both ç\nx\x00M unmerged\x00")
	want := []flaggedFile{{"assumed", true}, {"skipped", false}, {"both ç\nx", true}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	if got, err := parseIndexFlags(""); err != nil || got != nil {
		t.Errorf("empty: %+v, %v", got, err)
	}
	if _, err := parseIndexFlags("junk\x00"); err == nil {
		t.Error("malformed input must fail")
	}
}

func TestRemoveWorktreeHiddenEdits(t *testing.T) {
	for _, flag := range []string{"--assume-unchanged", "--skip-worktree"} {
		t.Run(flag, func(t *testing.T) {
			r, dir := wtRepo(t)
			wt := linked(t, r, dir)
			g(t, Runner{Dir: wt}, "update-index", flag, ".gitignore")
			write(t, Runner{Dir: wt}, ".gitignore", "local secret\n")
			refused(t, r, wt, "skip-worktree")
		})
	}
	// A sparse checkout's skipped files are absent and don't block removal.
	t.Run("skipped and absent", func(t *testing.T) {
		r, dir := wtRepo(t)
		wt := linked(t, r, dir)
		g(t, Runner{Dir: wt}, "update-index", "--skip-worktree", ".gitignore")
		if err := os.Remove(filepath.Join(wt, ".gitignore")); err != nil {
			t.Fatal(err)
		}
		if err := r.RemoveWorktree(context.Background(), entry(t, r, wt)); err != nil {
			t.Fatal(err)
		}
	})
}

func TestRemoveWorktreeStale(t *testing.T) {
	r, dir := wtRepo(t)
	wt := linked(t, r, dir)
	seen := entry(t, r, wt) // on "feature"
	g(t, Runner{Dir: wt}, "switch", "-q", "--detach")
	commit(t, Runner{Dir: wt}, "f", "1", "on no branch")
	if err := r.RemoveWorktree(context.Background(), seen); !errors.Is(err, ErrPreviewStale) {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Error(err)
	}
}

func TestRemoveWorktreeBisecting(t *testing.T) {
	r, dir := wtRepo(t)
	wt := linked(t, r, dir)
	g(t, Runner{Dir: wt}, "bisect", "start")
	refused(t, r, wt, "bisect")
}

// A worktree whose path the list can't express still protects its parent.
func TestRemoveWorktreeNestedNewlinePath(t *testing.T) {
	r, dir := wtRepo(t)
	wt := linked(t, r, dir)
	inner := filepath.Join(wt, "ignored", "a\nb")
	g(t, r, "worktree", "add", "-q", "--detach", "--", inner)
	list, err := r.ListWorktrees(context.Background())
	if err == nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	err = r.RemoveWorktree(context.Background(), list[1])
	if err == nil || !strings.Contains(err.Error(), "inside it") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(inner); err != nil {
		t.Error(err)
	}
}
