package git

import (
	"context"
	"errors"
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
	tip := strings.TrimSpace(g(t, r, "rev-parse", "refs/heads/feature/y"))
	if h, err := r.DeleteBranch(ctx, "feature/y", false); err == nil || h != "" {
		t.Errorf("unmerged delete without force: want error and no hash, got %q, %v", h, err)
	}
	if h, err := r.DeleteBranch(ctx, "feature/y", true); err != nil || h != tip {
		t.Errorf("forced delete = %q, %v; want %q", h, err, tip)
	}
	if _, err := r.DeleteBranch(ctx, "main", true); err == nil {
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

// conflictRepo returns a repo where main and feature both changed a.txt from
// a common base, so merging or rebasing either way conflicts.
func conflictRepo(t *testing.T) Runner {
	t.Helper()
	r := newRepo(t)
	commit(t, r, "a.txt", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "a.txt", "feature\n", "feature change")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "a.txt", "main\n", "main change")
	return r
}

func localBranch(name string) Branch {
	return Branch{Name: name, Short: name, Ref: "refs/heads/" + name}
}

func preview(t *testing.T, r Runner, b Branch) Integration {
	t.Helper()
	in, err := r.Integration(context.Background(), b.Ref)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func inProgress(t *testing.T, r Runner) Operation {
	t.Helper()
	op, err := r.InProgress(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return op
}

// parents returns the number of parents of HEAD.
func parents(t *testing.T, r Runner) int {
	t.Helper()
	return len(strings.Fields(g(t, r, "rev-list", "--parents", "-n", "1", "HEAD"))) - 1
}

func TestMergeFastForwardAndCommit(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	g(t, r, "config", "merge.ff", "true")
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "f.txt", "1", "f1")
	g(t, r, "switch", "-q", "main")

	feature := localBranch("feature")
	if err := r.Merge(ctx, feature, preview(t, r, feature)); err != nil {
		t.Fatal(err)
	}
	if revParse(t, r, "HEAD") != revParse(t, r, "feature") || parents(t, r) != 1 {
		t.Error("fast-forward merge did not move HEAD to feature")
	}

	// Diverged without conflicts: a merge commit, made without an editor.
	g(t, r, "switch", "-q", "feature")
	commit(t, r, "f2.txt", "2", "f2")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "m.txt", "1", "m1")
	if err := r.Merge(ctx, feature, preview(t, r, feature)); err != nil {
		t.Fatal(err)
	}
	if parents(t, r) != 2 {
		t.Error("want a merge commit with 2 parents")
	}
	if msg, _ := r.LastMessage(ctx); !strings.HasPrefix(msg, "Merge branch 'feature'") {
		t.Errorf("merge message = %q", msg)
	}
	if inProgress(t, r) != OpNone {
		t.Error("merge left an operation in progress")
	}
}

func TestMergeAmbiguousNameUsesFullRef(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "tag", "feature") // a tag that shadows the branch name
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "f.txt", "1", "f1")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "m.txt", "1", "m1")

	feature := localBranch("feature")
	if err := r.Merge(ctx, feature, preview(t, r, feature)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "f.txt")); err != nil {
		t.Error("merged the tag instead of the branch")
	}
}

func TestMergeConflictThenContinue(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	feature := localBranch("feature")
	if err := r.Merge(ctx, feature, preview(t, r, feature)); err == nil {
		t.Fatal("conflicting merge: want error")
	}
	if inProgress(t, r) != OpMerge {
		t.Fatal("conflict must leave the merge in progress")
	}
	if err := r.Continue(ctx, OpMerge); err == nil {
		t.Error("continue with unresolved conflicts: want error")
	}
	if inProgress(t, r) != OpMerge {
		t.Fatal("a failed continue must keep the merge in progress")
	}
	if err := r.Continue(ctx, OpRebase); err == nil {
		t.Error("continue of the wrong operation: want error")
	}
	if err := r.Skip(ctx, OpRebase); err == nil {
		t.Error("skip during a merge: want error")
	}

	write(t, r, "a.txt", "resolved\n")
	g(t, r, "add", "--", "a.txt")
	if err := r.Continue(ctx, OpMerge); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || parents(t, r) != 2 {
		t.Error("continue did not create the merge commit")
	}
}

func TestMergeRebaseRefusals(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "f.txt", "1", "f1")
	g(t, r, "switch", "-q", "main")
	feature := localBranch("feature")
	head := revParse(t, r, "HEAD")

	// Bad refs.
	in := preview(t, r, feature)
	for _, b := range []Branch{
		{Name: "feature", Ref: "feature"},
		{Name: "v1", Ref: "refs/tags/v1"},
		{Name: "x", Ref: "--all"},
	} {
		if err := r.Merge(ctx, b, in); err == nil {
			t.Errorf("merge %q: want error", b.Ref)
		}
		if err := r.Rebase(ctx, b, in); err == nil {
			t.Errorf("rebase %q: want error", b.Ref)
		}
	}
	if err := r.Merge(ctx, feature, Integration{}); err == nil {
		t.Error("merge without a preview: want error")
	}

	// HEAD moved since the preview.
	commit(t, r, "m.txt", "1", "m1")
	if err := r.Merge(ctx, feature, in); !errors.Is(err, ErrPreviewStale) {
		t.Errorf("stale HEAD: err = %v", err)
	}
	if err := r.Rebase(ctx, feature, in); !errors.Is(err, ErrPreviewStale) {
		t.Errorf("stale HEAD (rebase): err = %v", err)
	}
	head = revParse(t, r, "HEAD")

	// The target moved since the preview.
	in = preview(t, r, feature)
	g(t, r, "branch", "-q", "-f", "feature", "main~1")
	if err := r.Merge(ctx, feature, in); !errors.Is(err, ErrPreviewStale) {
		t.Errorf("stale target: err = %v", err)
	}
	if revParse(t, r, "HEAD") != head || parents(t, r) != 1 {
		t.Error("a refused merge changed HEAD")
	}

	// Tracked changes refuse; untracked files don't.
	g(t, r, "branch", "-q", "-f", "feature", "main")
	g(t, r, "switch", "-q", "feature")
	commit(t, r, "f2.txt", "2", "f2")
	g(t, r, "switch", "-q", "main")
	write(t, r, "a.txt", "dirty")
	in = preview(t, r, feature)
	if err := r.Merge(ctx, feature, in); !errors.Is(err, ErrTrackedChanges) {
		t.Errorf("dirty merge: err = %v", err)
	}
	if err := r.Rebase(ctx, feature, in); !errors.Is(err, ErrTrackedChanges) {
		t.Errorf("dirty rebase: err = %v", err)
	}
	g(t, r, "checkout", "--", "a.txt")
	write(t, r, "untracked.txt", "u")
	if err := r.Merge(ctx, feature, in); err != nil {
		t.Errorf("merge with an untracked file: %v", err)
	}

	// Continue and skip with nothing in progress.
	for _, op := range []Operation{OpNone, OpMerge, OpRebase, OpCherryPick, OpRevert, OpAm} {
		if err := r.Continue(ctx, op); err == nil {
			t.Errorf("continue %q with nothing in progress: want error", op)
		}
	}
	if err := r.Skip(ctx, OpRebase); err == nil {
		t.Error("skip with nothing in progress: want error")
	}
}

func TestRebaseCleanConflictContinueSkip(t *testing.T) {
	ctx := context.Background()

	// Clean rebase: main's own commit is replayed on top of feature.
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "f.txt", "1", "f1")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "m.txt", "1", "m1")
	feature := localBranch("feature")
	if err := r.Rebase(ctx, feature, preview(t, r, feature)); err != nil {
		t.Fatal(err)
	}
	if revParse(t, r, "HEAD~1") != revParse(t, r, "feature") || inProgress(t, r) != OpNone {
		t.Error("clean rebase did not replay main on top of feature")
	}

	// Conflict, then continue after resolving.
	r = conflictRepo(t)
	if err := r.Rebase(ctx, feature, preview(t, r, feature)); err == nil {
		t.Fatal("conflicting rebase: want error")
	}
	if inProgress(t, r) != OpRebase {
		t.Fatal("conflict must leave the rebase in progress")
	}
	if err := r.Continue(ctx, OpRebase); err == nil {
		t.Error("continue with unresolved conflicts: want error")
	}
	if inProgress(t, r) != OpRebase {
		t.Fatal("a failed continue must keep the rebase in progress")
	}
	if err := r.Continue(ctx, OpMerge); err == nil {
		t.Error("continue of the wrong operation: want error")
	}
	write(t, r, "a.txt", "resolved\n")
	g(t, r, "add", "--", "a.txt")
	if err := r.Continue(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || revParse(t, r, "HEAD~1") != revParse(t, r, "feature") {
		t.Error("continue did not finish the rebase")
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "resolved\n" {
		t.Errorf("a.txt = %q", b)
	}

	// Conflict, then skip: the conflicting commit is dropped.
	r = conflictRepo(t)
	if err := r.Rebase(ctx, feature, preview(t, r, feature)); err == nil {
		t.Fatal("conflicting rebase: want error")
	}
	if err := r.Skip(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || revParse(t, r, "HEAD") != revParse(t, r, "feature") {
		t.Error("skip did not drop the conflicting commit")
	}
}

func TestMergeRebaseRefuseDetachedAndInProgress(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	feature := localBranch("feature")

	// Detached HEAD, with a preview that still matches.
	g(t, r, "switch", "-q", "--detach")
	in := preview(t, r, feature)
	if err := r.Merge(ctx, feature, in); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Errorf("detached merge: err = %v", err)
	}
	if err := r.Rebase(ctx, feature, in); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Errorf("detached rebase: err = %v", err)
	}
	g(t, r, "switch", "-q", "main")

	// A merge in progress: start a second operation with a matching preview.
	in = preview(t, r, feature)
	if err := r.Merge(ctx, feature, in); err == nil {
		t.Fatal("want a conflict")
	}
	g(t, r, "add", "--", "a.txt") // resolved, so only the in-progress check is left
	g(t, r, "branch", "-q", "other", "feature")
	other := localBranch("other")
	if err := r.Rebase(ctx, other, preview(t, r, other)); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Errorf("rebase during a merge: err = %v", err)
	}
	if inProgress(t, r) != OpMerge {
		t.Error("the merge in progress must be left alone")
	}
}
