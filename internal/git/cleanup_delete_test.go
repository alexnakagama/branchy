package git

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestDeleteBranches(t *testing.T) {
	ctx := context.Background()
	r := cleanupRepo(t)
	g(t, r, "branch", "one")
	g(t, r, "branch", "two")
	g(t, r, "branch", "three")
	g(t, r, "branch", "--", "we\u00a0ird") // exotic but valid branch names must work
	cands := scan(t, r, "refs/heads/main")
	if len(cands) != 4 {
		t.Fatalf("setup: %v", cands)
	}
	deleted, err := r.DeleteBranches(ctx, cands)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(deleted, cands) {
		t.Errorf("deleted %v, want %v", deleted, cands)
	}
	for _, c := range deleted {
		if !isFullHash(c.Hash) {
			t.Errorf("%s: hash %q is not a full hash", c.Name, c.Hash)
		}
	}
	left := strings.Fields(g(t, r, "for-each-ref", "--format=%(refname:short)", "refs/heads/"))
	if !reflect.DeepEqual(left, []string{"main"}) {
		t.Errorf("left %v", left)
	}
	if _, err := r.DeleteBranches(ctx, nil); err != nil {
		t.Errorf("nothing to delete: %v", err)
	}
}

func TestDeleteBranchesGuards(t *testing.T) {
	ctx := context.Background()
	r := cleanupRepo(t)
	g(t, r, "branch", "moved")
	g(t, r, "branch", "kept-ok-1")
	g(t, r, "branch", "kept-ok-2")
	cands := scan(t, r, "refs/heads/main")

	// "moved" gets a commit after the scan; "checked" is checked out after it.
	g(t, r, "switch", "-q", "moved")
	commit(t, r, "m", "1", "late work")
	g(t, r, "switch", "-q", "main")
	g(t, r, "branch", "checked")
	cands = append(cands, Candidate{Name: "checked", Hash: strings.TrimSpace(g(t, r, "rev-parse", "checked")), Reason: ReasonMerged})
	g(t, r, "switch", "-q", "checked")
	cands = append(cands, Candidate{Name: "ghost", Hash: strings.Repeat("a", 40), Reason: ReasonMerged})
	cands = append(cands, Candidate{Name: "nohash", Hash: "", Reason: ReasonMerged})

	deleted, err := r.DeleteBranches(ctx, cands)
	if err == nil {
		t.Fatal("want an error naming the kept branches")
	}
	// Only what was really deleted is returned, even though the call failed.
	var names []string
	for _, c := range deleted {
		names = append(names, c.Name)
	}
	if !reflect.DeepEqual(names, []string{"kept-ok-1", "kept-ok-2"}) {
		t.Errorf("deleted %v", names)
	}
	for _, name := range []string{"moved", "checked", "ghost", "nohash"} {
		if !strings.Contains(err.Error(), name+" kept") {
			t.Errorf("error should name %s: %v", name, err)
		}
	}
	left := strings.Fields(g(t, r, "for-each-ref", "--format=%(refname:short)", "refs/heads/"))
	if !reflect.DeepEqual(left, []string{"checked", "main", "moved"}) {
		t.Errorf("left %v", left)
	}
	if strings.Contains(err.Error(), "kept-ok") {
		t.Errorf("the others must be deleted: %v", err)
	}
}

func TestDeleteBranchesTagDoesNotAnswerForBranch(t *testing.T) {
	ctx := context.Background()
	r := cleanupRepo(t)
	g(t, r, "branch", "dup")
	cands := scan(t, r, "refs/heads/main")
	// A tag named like the branch, on another commit, must not fool the guard.
	commit(t, r, "z", "1", "later")
	g(t, r, "tag", "dup")
	if _, err := r.DeleteBranches(ctx, cands); err != nil {
		t.Fatal(err)
	}
	if out := g(t, r, "for-each-ref", "refs/heads/dup"); out != "" {
		t.Errorf("branch should be gone: %q", out)
	}
}
