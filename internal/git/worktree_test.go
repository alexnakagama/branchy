package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
