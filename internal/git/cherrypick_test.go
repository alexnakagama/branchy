package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// pickRepo: main has "base"; feature has f1, f2, f3 (each its own file).
// HEAD is on main.
func pickRepo(t *testing.T) Runner {
	t.Helper()
	r := newRepo(t)
	commit(t, r, "a.txt", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "f1.txt", "1\n", "f1")
	commit(t, r, "f2.txt", "2\n", "f2")
	commit(t, r, "f3.txt", "3\n", "f3")
	g(t, r, "switch", "-q", "main")
	return r
}

func hashes(cs []Commit) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Hash
	}
	return out
}

func subjects(cs []Commit) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Subject
	}
	return out
}

func TestCherryCandidatesOldestFirstAndCleanPick(t *testing.T) {
	ctx := context.Background()
	r := pickRepo(t)
	scan, err := r.CherryCandidates(ctx, "refs/heads/feature")
	cs, total := scan.Commits, scan.Total
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || strings.Join(subjects(cs), ",") != "f1,f2,f3" {
		t.Fatalf("total=%d subjects=%v", total, subjects(cs))
	}
	head := revParse(t, r, "HEAD")
	if scan.Head != head {
		t.Errorf("scan.Head = %q, want %q", scan.Head, head)
	}
	// Pick 2 of 3 (f1 and f3), in order.
	if err := r.CherryPick(ctx, head, []string{cs[0].Hash, cs[2].Hash}); err != nil {
		t.Fatal(err)
	}
	log := g(t, r, "log", "--format=%s", "-n", "3")
	if log != "f3\nf1\nbase\n" {
		t.Errorf("log = %q", log)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "f2.txt")); err == nil {
		t.Error("f2 must not be picked")
	}
	// The picked commits are hidden now; f2 is left.
	scan, err = r.CherryCandidates(ctx, "refs/heads/feature")
	cs, total = scan.Commits, scan.Total
	if err != nil || total != 1 || strings.Join(subjects(cs), ",") != "f2" {
		t.Errorf("after pick: total=%d subjects=%v err=%v", total, subjects(cs), err)
	}
}

func TestCherryCandidatesHidesMergesAndNothingToPick(t *testing.T) {
	ctx := context.Background()
	r := pickRepo(t)
	g(t, r, "switch", "-q", "feature")
	g(t, r, "switch", "-q", "-c", "side", "main")
	commit(t, r, "s.txt", "s\n", "side")
	g(t, r, "switch", "-q", "feature")
	g(t, r, "merge", "-q", "--no-ff", "-m", "merge side", "side")
	g(t, r, "switch", "-q", "main")
	scan, err := r.CherryCandidates(ctx, "refs/heads/feature")
	cs, total := scan.Commits, scan.Total
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range subjects(cs) {
		if s == "merge side" {
			t.Errorf("merge commit listed: %v", subjects(cs))
		}
	}
	if total != len(cs) {
		t.Errorf("total=%d, listed %d", total, len(cs))
	}
	// A branch HEAD already contains has nothing to pick.
	g(t, r, "merge", "-q", "--ff-only", "feature")
	scan, err = r.CherryCandidates(ctx, "refs/heads/feature")
	cs, total = scan.Commits, scan.Total
	if err != nil || len(cs) != 0 || total != 0 {
		t.Errorf("up to date: %v %d %v", cs, total, err)
	}
}

func TestCherryCandidatesHidesAlreadyAppliedChange(t *testing.T) {
	ctx := context.Background()
	r := pickRepo(t)
	// Same change as f1 on main, under a different commit id.
	commit(t, r, "f1.txt", "1\n", "f1 again")
	scan, err := r.CherryCandidates(ctx, "refs/heads/feature")
	cs, total := scan.Commits, scan.Total
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || strings.Join(subjects(cs), ",") != "f2,f3" {
		t.Errorf("total=%d subjects=%v", total, subjects(cs))
	}
}

func TestCherryCandidatesCapKeepsNewest(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	// Each commit changes n.txt differently, so none is hidden as a twin.
	for i := 0; i < maxCherryCandidates+5; i++ {
		commit(t, r, "n.txt", strings.Repeat("x", i+1)+"\n", "c"+strconv.Itoa(i))
	}
	g(t, r, "switch", "-q", "main")
	scan, err := r.CherryCandidates(ctx, "refs/heads/feature")
	cs, total := scan.Commits, scan.Total
	if err != nil {
		t.Fatal(err)
	}
	if total != maxCherryCandidates+5 || len(cs) != maxCherryCandidates {
		t.Fatalf("total=%d len=%d", total, len(cs))
	}
	if cs[len(cs)-1].Subject != "c"+strconv.Itoa(maxCherryCandidates+4) {
		t.Errorf("last = %q: the newest commits must be kept, oldest first", cs[len(cs)-1].Subject)
	}
}

func TestCherryCandidatesRemoteTrackingAndBadRef(t *testing.T) {
	ctx := context.Background()
	r := pickRepo(t)
	addRemote(t, r)
	g(t, r, "push", "-q", "origin", "feature")
	g(t, r, "fetch", "-q", "origin")
	g(t, r, "branch", "-D", "feature")
	scan, err := r.CherryCandidates(ctx, "refs/remotes/origin/feature")
	cs, total := scan.Commits, scan.Total
	if err != nil || total != 3 || len(cs) != 3 {
		t.Fatalf("remote source: total=%d len=%d err=%v", total, len(cs), err)
	}
	for _, bad := range []string{"feature", "--all", "refs/tags/x", "HEAD", ""} {
		if _, err := r.CherryCandidates(ctx, bad); err == nil {
			t.Errorf("ref %q: want error", bad)
		}
	}
}

func TestCherryPickConflictLeavesOperation(t *testing.T) {
	ctx := context.Background()
	r := conflictRepo(t)
	scan, err := r.CherryCandidates(ctx, "refs/heads/feature")
	cs := scan.Commits
	if err != nil || len(cs) != 1 {
		t.Fatalf("%v %v", cs, err)
	}
	if err := r.CherryPick(ctx, revParse(t, r, "HEAD"), hashes(cs)); err == nil {
		t.Fatal("conflicting pick: want error")
	}
	if inProgress(t, r) != OpCherryPick {
		t.Fatal("conflict must leave the cherry-pick in progress")
	}
	// A second pick is refused while one is in progress.
	if err := r.CherryPick(ctx, revParse(t, r, "HEAD"), hashes(cs)); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Errorf("pick during pick: %v", err)
	}
	if err := r.Abort(ctx, OpCherryPick); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone {
		t.Error("abort did not end the cherry-pick")
	}
}

func TestCherryPickRefusals(t *testing.T) {
	ctx := context.Background()
	r := pickRepo(t)
	scan, err := r.CherryCandidates(ctx, "refs/heads/feature")
	cs := scan.Commits
	if err != nil {
		t.Fatal(err)
	}
	head := revParse(t, r, "HEAD")
	// Stale HEAD.
	commit(t, r, "m.txt", "m\n", "m1")
	err = r.CherryPick(ctx, head, hashes(cs))
	if !errors.Is(err, ErrPreviewStale) {
		t.Errorf("stale HEAD: err = %v", err)
	}
	head = revParse(t, r, "HEAD")

	// Bad hashes: abbreviated, option-like, expression, ref name, duplicate, empty.
	full := cs[0].Hash
	for _, bad := range [][]string{
		{cs[0].Short}, {"--abort"}, {"HEAD~1"}, {"feature"}, {full + "^"},
		{strings.ToUpper(full)}, {full, full}, {}, {full, ""},
	} {
		if err := r.CherryPick(ctx, head, bad); err == nil {
			t.Errorf("hashes %q: want error", bad)
		}
	}
	// Bad wantHead.
	if err := r.CherryPick(ctx, "HEAD", []string{full}); err == nil {
		t.Error("wantHead HEAD: want error")
	}
	// A full hash that is not a commit (a tree).
	tree := revParse(t, r, "HEAD^{tree}")
	if err := r.CherryPick(ctx, head, []string{tree}); err == nil {
		t.Error("tree id: want error")
	}

	// Tracked changes.
	write(t, r, "a.txt", "dirty\n")
	if err := r.CherryPick(ctx, head, []string{full}); !errors.Is(err, ErrTrackedChanges) {
		t.Errorf("tracked changes: err = %v", err)
	}
	g(t, r, "checkout", "-q", "--", "a.txt")

	// Detached HEAD.
	g(t, r, "switch", "-q", "--detach")
	if err := r.CherryPick(ctx, head, []string{full}); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Errorf("detached: err = %v", err)
	}
	g(t, r, "switch", "-q", "main")

	if _, err := os.Stat(filepath.Join(r.Dir, "f1.txt")); err == nil {
		t.Error("a refused pick must change nothing")
	}
}

func TestCherryPickUnbornHEADRefused(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	if err := r.CherryPick(ctx, strings.Repeat("a", 40), []string{strings.Repeat("b", 40)}); err == nil {
		t.Error("unborn HEAD: want error")
	}
}

func TestCherryPickContinueAndSkip(t *testing.T) {
	ctx := context.Background()

	// Conflict, resolve, continue.
	r := conflictRepo(t)
	scan, _ := r.CherryCandidates(ctx, "refs/heads/feature")
	cs := scan.Commits
	if err := r.CherryPick(ctx, revParse(t, r, "HEAD"), hashes(cs)); err == nil {
		t.Fatal("want conflict")
	}
	if err := r.Continue(ctx, OpCherryPick); err == nil {
		t.Error("continue with unresolved conflicts: want error")
	}
	if inProgress(t, r) != OpCherryPick {
		t.Fatal("a failed continue must keep the cherry-pick in progress")
	}
	if err := r.Continue(ctx, OpMerge); err == nil {
		t.Error("continue of the wrong operation: want error")
	}
	write(t, r, "a.txt", "resolved\n")
	g(t, r, "add", "--", "a.txt")
	if err := r.Continue(ctx, OpCherryPick); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || strings.TrimSpace(g(t, r, "log", "-1", "--format=%s")) != "feature change" {
		t.Error("continue did not finish the cherry-pick")
	}

	// Conflict, skip: nothing is picked.
	r = conflictRepo(t)
	before := revParse(t, r, "HEAD")
	scan, _ = r.CherryCandidates(ctx, "refs/heads/feature")
	cs = scan.Commits
	if err := r.CherryPick(ctx, before, hashes(cs)); err == nil {
		t.Fatal("want conflict")
	}
	if err := r.Skip(ctx, OpMerge); err == nil {
		t.Error("skip of a merge: want error")
	}
	if err := r.Skip(ctx, OpRebase); err == nil {
		t.Error("skip of the wrong operation: want error")
	}
	if err := r.Skip(ctx, OpCherryPick); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || revParse(t, r, "HEAD") != before {
		t.Error("skip did not drop the commit")
	}
}

func TestInProgressStalledPickSequence(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "b.txt", "f\n", "f1")
	commit(t, r, "c.txt", "f\n", "f2")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "b.txt", "m\n", "m1")
	scan, err := r.CherryCandidates(ctx, "refs/heads/feature")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.CherryPick(ctx, scan.Head, hashes(scan.Commits)); err == nil {
		t.Fatal("want conflict")
	}
	// The user resolves and commits by hand: CHERRY_PICK_HEAD goes away, the
	// sequencer (commit 2) is still waiting.
	write(t, r, "b.txt", "resolved\n")
	g(t, r, "add", "b.txt")
	g(t, r, "commit", "-q", "-m", "manual")
	if op := inProgress(t, r); op != OpCherryPick {
		t.Fatalf("op = %q, want the stalled cherry-pick", op)
	}
	if err := r.Skip(ctx, OpNone); err == nil || !strings.Contains(err.Error(), "nothing to skip") {
		t.Errorf("skip none: %v", err)
	}
	if err := r.Abort(ctx, OpCherryPick); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone {
		t.Error("abort must clear the sequencer")
	}
}
