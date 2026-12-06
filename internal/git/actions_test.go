package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateBranchName(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	for _, ok := range []string{"main", "feature/x", "fix-123", "v1.0", "ünï"} {
		if err := r.ValidateBranchName(ctx, ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-x", "--force", "a b", "a\nb", "a..b", "a~b", "a:b", "@{-1}", "@", "x.lock", "/x", "x/", "a\x1bb", "HEAD^"} {
		if err := r.ValidateBranchName(ctx, bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestBranchActions(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")

	if err := r.CreateBranch(ctx, "feature/x"); err != nil {
		t.Fatal(err)
	}
	if name, _, _ := r.CurrentBranch(ctx); name != "feature/x" {
		t.Fatalf("current = %q", name)
	}
	if err := r.CreateBranch(ctx, "feature/x"); err == nil {
		t.Error("duplicate create: want error")
	}
	if err := r.Switch(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	if err := r.Switch(ctx, "nope"); err == nil {
		t.Error("switch to missing: want error")
	}

	if err := r.RenameBranch(ctx, "feature/x", "feature/y"); err != nil {
		t.Fatal(err)
	}
	if err := r.RenameBranch(ctx, "feature/y", "main"); err == nil {
		t.Error("rename over existing branch must fail")
	}
	if err := r.RenameBranch(ctx, "feature/y", "--force"); err == nil {
		t.Error("flag-like name must be rejected")
	}

	// Delete: unmerged needs force.
	g(t, r, "switch", "-q", "feature/y")
	commit(t, r, "b.txt", "2", "unmerged work")
	g(t, r, "switch", "-q", "main")
	if err := r.DeleteBranch(ctx, "feature/y", false); err == nil {
		t.Error("unmerged delete without force: want error")
	}
	if err := r.DeleteBranch(ctx, "feature/y", true); err != nil {
		t.Errorf("forced delete: %v", err)
	}
	if err := r.DeleteBranch(ctx, "main", true); err == nil {
		t.Error("deleting the current branch must fail")
	}
}

func TestSwitchTrackAndRemoteOps(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	addRemote(t, r)

	// Push with no upstream and a single remote sets the upstream.
	if err := r.Push(ctx, false); err != nil {
		t.Fatal(err)
	}
	st, _ := r.Status(ctx)
	if st.Upstream != "origin/main" {
		t.Fatalf("upstream = %q", st.Upstream)
	}

	g(t, r, "switch", "-q", "-c", "topic")
	commit(t, r, "t.txt", "t", "topic work")
	if err := r.Push(ctx, false); err != nil {
		t.Fatal(err)
	}
	g(t, r, "switch", "-q", "main")
	g(t, r, "branch", "-q", "-D", "topic")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	bs, _ := r.ListBranches(ctx)
	var remote Branch
	for _, b := range bs {
		if b.Name == "origin/topic" {
			remote = b
		}
	}
	if remote.Ref == "" {
		t.Fatalf("origin/topic missing: %+v", bs)
	}
	if err := r.SwitchTrack(ctx, remote); err != nil {
		t.Fatal(err)
	}
	if st, _ := r.Status(ctx); st.Branch != "topic" || st.Upstream != "origin/topic" {
		t.Errorf("tracking not set: %+v", st)
	}
	if err := r.SwitchTrack(ctx, Branch{Name: "main", Short: "main"}); err == nil {
		t.Error("SwitchTrack on local branch: want error")
	}

	// Pull is fast-forward only: diverged history must fail, not merge.
	commit(t, r, "t2.txt", "t2", "local only")
	g(t, r, "push", "-q")
	g(t, r, "reset", "-q", "--hard", "HEAD~1")
	commit(t, r, "t3.txt", "t3", "diverging local")
	if err := r.Pull(ctx); err == nil {
		t.Error("pull of diverged branch should fail with --ff-only")
	}
	// Force push uses a lease; plain push of the diverged branch is rejected.
	if err := r.Push(ctx, false); err == nil {
		t.Error("non-fast-forward push should be rejected")
	}
	if err := r.Push(ctx, true); err != nil {
		t.Errorf("force-with-lease push: %v", err)
	}
}

func TestPushNoUpstreamAmbiguous(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	if err := r.Push(context.Background(), false); err == nil {
		t.Error("no remotes: want error")
	}
}

func TestStageUnstageDiscardCommit(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)

	// Hostile names: glob chars, pathspec magic, leading dash, spaces.
	names := []string{"*.txt", ":(top)x", "-rf", "sp ace.txt", "[a]b"}
	for _, n := range names {
		write(t, r, n, "x\n")
	}
	write(t, r, "other.txt", "y\n")

	// In an empty repo: stage one, only that one is staged.
	if err := r.Stage(ctx, FileChange{Path: "*.txt", X: '?', Y: '?'}); err != nil {
		t.Fatal(err)
	}
	st, _ := r.Status(ctx)
	staged := 0
	for _, f := range st.Files {
		if f.Staged() {
			staged++
			if f.Path != "*.txt" {
				t.Errorf("glob staged extra file %q", f.Path)
			}
		}
	}
	if staged != 1 {
		t.Fatalf("staged = %d", staged)
	}

	// Unstage in an empty repo (no HEAD) works.
	if err := r.Unstage(ctx, FileChange{Path: "*.txt", X: 'A', Y: '.'}); err != nil {
		t.Fatal(err)
	}
	if st, _ = r.Status(ctx); anyStaged(st) {
		t.Fatal("still staged after unstage")
	}

	if err := r.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(ctx, "  \n", false); err == nil {
		t.Error("empty message: want error")
	}
	if err := r.Commit(ctx, "first: multi\n\nbody line; $(touch pwned) `x`\n", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "pwned")); err == nil {
		t.Fatal("commit message was interpreted by a shell")
	}
	if msg, _ := r.LastMessage(ctx); !strings.Contains(msg, "$(touch pwned)") {
		t.Errorf("message mangled: %q", msg)
	}

	// Amend changes the message without adding a commit.
	if err := r.Commit(ctx, "amended", true); err != nil {
		t.Fatal(err)
	}
	if cs, _ := r.ListCommits(ctx, "HEAD", 10); len(cs) != 1 || cs[0].Subject != "amended" {
		t.Errorf("amend: %+v", cs)
	}

	// Tracked modification: unstage + discard.
	write(t, r, "other.txt", "changed\n")
	st, _ = r.Status(ctx)
	f := findFile(st, "other.txt")
	if f.Path == "" || !f.Unstaged() {
		t.Fatalf("other.txt: %+v", st.Files)
	}
	if err := r.Stage(ctx, f); err != nil {
		t.Fatal(err)
	}
	st, _ = r.Status(ctx)
	if f = findFile(st, "other.txt"); !f.Staged() {
		t.Fatalf("not staged: %+v", f)
	}
	if err := r.Unstage(ctx, f); err != nil {
		t.Fatal(err)
	}
	st, _ = r.Status(ctx)
	f = findFile(st, "other.txt")
	if f.Staged() || !f.Unstaged() {
		t.Fatalf("unstage: %+v", f)
	}
	if err := r.Discard(ctx, f); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "other.txt")); string(b) != "y\n" {
		t.Errorf("discard did not restore: %q", b)
	}

	// Discard untracked: only the named file goes.
	write(t, r, "junk.txt", "j")
	write(t, r, "keep.txt", "k")
	if err := r.Discard(ctx, FileChange{Path: "junk.txt", X: '?', Y: '?'}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "junk.txt")); err == nil {
		t.Error("junk.txt not removed")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "keep.txt")); err != nil {
		t.Error("keep.txt was removed")
	}

	// Discard a newly added (staged) file and a staged rename.
	write(t, r, "added.txt", "a")
	g(t, r, "add", "--", "added.txt")
	if err := r.Discard(ctx, FileChange{Path: "added.txt", X: 'A', Y: '.'}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "added.txt")); err == nil {
		t.Error("added.txt not removed")
	}
	g(t, r, "mv", "--", "other.txt", "moved.txt")
	if err := r.Discard(ctx, FileChange{Path: "moved.txt", OrigPath: "other.txt", X: 'R', Y: '.'}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "other.txt")); err != nil {
		t.Error("rename source not restored")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "moved.txt")); err == nil {
		t.Error("rename target not removed")
	}
	if err := r.Discard(ctx, FileChange{Path: "x", Conflict: true}); err == nil {
		t.Error("discarding a conflicted file must be refused")
	}
}

func anyStaged(st Status) bool {
	for _, f := range st.Files {
		if f.Staged() {
			return true
		}
	}
	return false
}

func findFile(st Status, path string) FileChange {
	for _, f := range st.Files {
		if f.Path == path {
			return f
		}
	}
	return FileChange{}
}
