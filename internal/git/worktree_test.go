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

func TestParseWorktrees(t *testing.T) {
	h := strings.Repeat("a", 40)
	main := "worktree /repo\nHEAD " + h + "\nbranch refs/heads/main\n\n"
	rec := func(path string, extra ...string) string {
		return "worktree " + path + "\nHEAD " + h + "\n" + strings.Join(extra, "\n") + "\n\n"
	}
	wMain := Worktree{Path: "/repo", Head: h, Branch: "main", Main: true}
	tests := []struct {
		name, in string
		want     []Worktree
		bad      bool
	}{
		{name: "empty"},
		{name: "main only", in: main, want: []Worktree{wMain}},
		{name: "linked", in: main + rec("/wt", "branch refs/heads/feature/x"),
			want: []Worktree{wMain, {Path: "/wt", Head: h, Branch: "feature/x"}}},
		{name: "detached", in: main + rec("/d", "detached"),
			want: []Worktree{wMain, {Path: "/d", Head: h, Detached: true}}},
		{name: "locked with reason", in: main + rec("/l", "detached", `locked "a\nb"`),
			want: []Worktree{wMain, {Path: "/l", Head: h, Detached: true, Locked: true}}},
		{name: "locked and prunable", in: main + rec("/p", "detached", "locked", "prunable gitdir file points to non-existent location"),
			want: []Worktree{wMain, {Path: "/p", Head: h, Detached: true, Locked: true, Prunable: true}}},
		{name: "unicode and spaces", in: main + rec("/tmp/trabalho ção 日本", "detached"),
			want: []Worktree{wMain, {Path: "/tmp/trabalho ção 日本", Head: h, Detached: true}}},
		{name: "bare main", in: "worktree /bare.git\nbare\n\n",
			want: []Worktree{{Path: "/bare.git", Bare: true, Main: true}}},
		{name: "unknown label", in: main + rec("/n", "detached", "sparse yes"),
			want: []Worktree{wMain, {Path: "/n", Head: h, Detached: true}}},
		{name: "newline in path", in: main + "worktree /nl\nx\nHEAD " + h + "\ndetached\n\n" + rec("/ok", "detached"),
			want: []Worktree{wMain, {Path: "/ok", Head: h, Detached: true}}, bad: true},
		{name: "blank line in path", in: main + "worktree /nl\n\nx\nHEAD " + h + "\n\n",
			want: []Worktree{wMain}, bad: true},
		{name: "unreadable main is not replaced", in: "worktree /m\nx\n\n" + rec("/wt", "detached"),
			want: []Worktree{{Path: "/wt", Head: h, Detached: true}}, bad: true},
		{name: "bad hash", in: "worktree /r\nHEAD zz\n\n", bad: true},
		{name: "bad branch", in: rec("/r", "branch refs/tags/x"), bad: true},
	}
	for _, tt := range tests {
		got, err := parseWorktrees(tt.in)
		if (err != nil) != tt.bad {
			t.Errorf("%s: err = %v", tt.name, err)
		}
		if len(got) != len(tt.want) {
			t.Errorf("%s: got %+v", tt.name, got)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("%s[%d] = %+v, want %+v", tt.name, i, got[i], tt.want[i])
			}
		}
	}
}

// wtRepo is a repo with one commit and a branch "feature", plus an empty
// directory (symlinks resolved, as git prints paths) to put worktrees in.
func wtRepo(t *testing.T) (Runner, string) {
	t.Helper()
	r := newRepo(t)
	commit(t, r, ".gitignore", "ignored/\n", "first")
	g(t, r, "branch", "feature")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r, dir
}

func branchNamed(t *testing.T, r Runner, name string) Branch {
	t.Helper()
	bs, err := r.ListBranches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("no branch %s in %+v", name, bs)
	return Branch{}
}

func worktreeAt(t *testing.T, r Runner, path string) (Worktree, bool) {
	t.Helper()
	list, err := r.ListWorktrees(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range list {
		if w.Path == path {
			return w, true
		}
	}
	return Worktree{}, false
}

func TestListWorktreesIntegration(t *testing.T) {
	r, dir := wtRepo(t)
	wt := filepath.Join(dir, "wt")
	g(t, r, "worktree", "add", "-q", "--", wt, "feature")
	list, err := r.ListWorktrees(context.Background())
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if m := list[0]; !m.Main || !m.Current || m.Branch != "main" {
		t.Errorf("main = %+v", m)
	}
	if l := list[1]; l.Main || l.Current || l.Branch != "feature" || l.Path != wt || !hashRe.MatchString(l.Head) {
		t.Errorf("linked = %+v", l)
	}
	// From inside the linked worktree it is the current one.
	list, err = Runner{Dir: wt}.ListWorktrees(context.Background())
	if err != nil || list[0].Current || !list[1].Current {
		t.Errorf("from linked: %+v, %v", list, err)
	}
}

func TestAddWorktreeLocal(t *testing.T) {
	ctx := context.Background()
	r, dir := wtRepo(t)
	g(t, r, "tag", "feature") // an ambiguous name must still check out the branch
	wt := filepath.Join(dir, "wt")
	if err := r.AddWorktree(ctx, wt, branchNamed(t, r, "feature")); err != nil {
		t.Fatal(err)
	}
	if w, ok := worktreeAt(t, r, wt); !ok || w.Branch != "feature" {
		t.Fatalf("worktree = %+v %v", w, ok)
	}
	// already checked out
	if err := r.AddWorktree(ctx, filepath.Join(dir, "again"), branchNamed(t, r, "feature")); err == nil {
		t.Error("a branch checked out elsewhere must be refused")
	}
	if err := r.AddWorktree(ctx, filepath.Join(dir, "cur"), branchNamed(t, r, "main")); err == nil {
		t.Error("the current branch must be refused")
	}
}

func TestAddWorktreeRemoteTracks(t *testing.T) {
	ctx := context.Background()
	r, dir := wtRepo(t)
	addRemote(t, r)
	g(t, r, "push", "-q", "origin", "main:topic")
	g(t, r, "fetch", "-q", "origin")
	wt := filepath.Join(dir, "topic")
	if err := r.AddWorktree(ctx, wt, branchNamed(t, r, "origin/topic")); err != nil {
		t.Fatal(err)
	}
	if b := branchNamed(t, r, "topic"); b.Upstream != "origin/topic" || !sameDir(b.Worktree, wt) {
		t.Errorf("topic = %+v", b)
	}
}

func TestAddWorktreeRefusals(t *testing.T) {
	ctx := context.Background()
	r, dir := wtRepo(t)
	feature := branchNamed(t, r, "feature")

	empty := filepath.Join(dir, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", empty, dangling, r.Dir, filepath.Join(dir, "a\nb"), "~/wt", "~"} {
		if err := r.AddWorktree(ctx, p, feature); err == nil {
			t.Errorf("%q must be refused", p)
		}
	}
	// A deleted branch is not replaced by a tag of the same name.
	g(t, r, "tag", "gone")
	gone := Branch{Name: "gone", Short: "gone", Ref: "refs/heads/gone"}
	if err := r.AddWorktree(ctx, filepath.Join(dir, "g"), gone); err == nil {
		t.Error("a missing branch must be refused")
	}
	bad := Branch{Name: "origin/x", Short: "x", Remote: "origin", Ref: "--force"}
	if err := r.AddWorktree(ctx, filepath.Join(dir, "x"), bad); err == nil {
		t.Error("a ref that is not under refs/remotes must be refused")
	}
	if list, err := r.ListWorktrees(ctx); err != nil || len(list) != 1 {
		t.Errorf("nothing may have been created: %+v %v", list, err)
	}
}

// A path starting with "-" is never read as an option.
func TestAddWorktreeDashPath(t *testing.T) {
	r, _ := wtRepo(t)
	if err := r.AddWorktree(context.Background(), "--force", branchNamed(t, r, "feature")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "--force", ".git")); err != nil {
		t.Error(err)
	}
}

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

func TestPruneWorktrees(t *testing.T) {
	ctx := context.Background()
	r, dir := wtRepo(t)
	wt := linked(t, r, dir)
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	if w, ok := worktreeAt(t, r, wt); !ok || !w.Prunable {
		t.Fatalf("want prunable, got %+v %v", w, ok)
	}
	if err := r.RemoveWorktree(ctx, entry(t, r, wt)); err == nil || !strings.Contains(err.Error(), "prune") {
		t.Errorf("remove of a missing dir: %v", err)
	}
	if err := r.PruneWorktrees(ctx, nil); !errors.Is(err, ErrPreviewStale) {
		t.Errorf("prune with a stale set: %v", err)
	}
	if err := r.PruneWorktrees(ctx, []string{wt}); err != nil {
		t.Fatal(err)
	}
	if _, ok := worktreeAt(t, r, wt); ok {
		t.Error("still listed after prune")
	}
	if b := branchNamed(t, r, "feature"); b.Worktree != "" {
		t.Errorf("feature = %+v", b)
	}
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

// git older than 2.31 prints neither "locked" nor "prunable".
func TestCheckRegisteredFillsState(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone")
	list := []Worktree{{Path: "/main", Main: true}, {Path: gone}, {Path: gone + "-locked"}}
	got, err := checkRegistered(list, []registration{{path: gone}, {path: gone + "-locked", locked: true}})
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	if got[0].Prunable || !got[1].Prunable || got[1].Locked || got[2].Prunable || !got[2].Locked {
		t.Errorf("got %+v", got)
	}
	// forged and duplicated records are dropped
	got, err = checkRegistered([]Worktree{{Path: "/main", Main: true}, {Path: "/forged"}, {Path: gone}, {Path: gone}},
		[]registration{{path: gone}})
	if err == nil || len(got) != 1 {
		t.Errorf("%+v, %v", got, err)
	}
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

func TestListWorktreesSeparateGitDir(t *testing.T) {
	base := t.TempDir()
	r := Runner{Dir: filepath.Join(base, "work")}
	g(t, Runner{Dir: base}, "init", "-q", "--initial-branch=main", "--separate-git-dir="+filepath.Join(base, "gd"), r.Dir)
	list, err := r.ListWorktrees(context.Background())
	if err != nil || len(list) != 1 || !list[0].Main || !list[0].Current {
		t.Errorf("list = %+v, %v", list, err)
	}
}

// An unreadable entry would be pruned without the user having seen it.
func TestPruneRefusedWithUnreadableEntry(t *testing.T) {
	r, dir := wtRepo(t)
	wt := linked(t, r, dir)
	hidden := filepath.Join(dir, "a\nb")
	g(t, r, "worktree", "add", "-q", "--detach", "--", hidden)
	for _, p := range []string{wt, hidden} {
		if err := os.RemoveAll(p); err != nil {
			t.Fatal(err)
		}
	}
	err := r.PruneWorktrees(context.Background(), []string{wt})
	if err == nil || !strings.Contains(err.Error(), "prune with git") {
		t.Errorf("err = %v", err)
	}
	if reg, err := registeredWorktrees(filepath.Join(r.Dir, ".git")); err != nil || len(reg) != 2 {
		t.Errorf("nothing may be pruned: %+v, %v", reg, err)
	}
}

func TestRegisteredWorktreesRelativeLinkThroughSymlink(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// <base>/store/git is the real git directory, <base>/repo/a/.git a symlink
	// to it from another depth.
	real := filepath.Join(base, "store", "git")
	write(t, Runner{Dir: real}, "worktrees/w/gitdir", "../../../../wt/.git\n")
	link := filepath.Join(base, "repo", "a", ".git")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	reg, err := registeredWorktrees(link)
	if err != nil || len(reg) != 1 || reg[0].path != filepath.Join(base, "wt") {
		t.Errorf("reg = %+v, %v", reg, err)
	}
}
