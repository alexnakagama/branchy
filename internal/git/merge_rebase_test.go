package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
