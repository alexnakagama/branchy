package git

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// cleanupRepo builds a repo with a base "main" and returns it.
func cleanupRepo(t *testing.T) Runner {
	t.Helper()
	r := newRepo(t)
	commit(t, r, "a", "1\n2\n3\n", "first")
	return r
}

func names(c []Candidate) map[string]Reason {
	m := map[string]Reason{}
	for _, x := range c {
		m[x.Name] = x.Reason
	}
	return m
}

func scan(t *testing.T, r Runner, base string) []Candidate {
	t.Helper()
	ctx := context.Background()
	bs, err := r.ListBranches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c, err := r.CleanupCandidates(ctx, base, bs)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCleanupCandidatesReasons(t *testing.T) {
	r := cleanupRepo(t)

	// true merge
	g(t, r, "switch", "-q", "-c", "merged")
	commit(t, r, "m", "1", "m1")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "a", "1\n2\n3\n4\n", "diverge") // so the merge is not a fast-forward
	g(t, r, "merge", "-q", "--no-ff", "-m", "merge merged", "merged")

	// single-commit squash
	g(t, r, "switch", "-q", "-c", "squash1", "main~2")
	commit(t, r, "s1", "x\n", "s1")
	g(t, r, "switch", "-q", "main")
	g(t, r, "merge", "-q", "--squash", "squash1")
	g(t, r, "commit", "-q", "-m", "squash s1")

	// multi-commit squash touching two files
	g(t, r, "switch", "-q", "-c", "squashN", "main")
	commit(t, r, "n1", "1\n", "n1")
	commit(t, r, "n2", "2\n", "n2")
	commit(t, r, "n1", "1\nmore\n", "n1 again")
	g(t, r, "switch", "-q", "main")
	g(t, r, "merge", "-q", "--squash", "squashN")
	g(t, r, "commit", "-q", "-m", "squash n")

	// rebase merge: every commit cherry-picked
	g(t, r, "switch", "-q", "-c", "rebased", "main")
	commit(t, r, "r1", "1\n", "r1")
	commit(t, r, "r2", "2\n", "r2")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "pad", "1", "pad") // a new parent, so the picks are new commits
	g(t, r, "cherry-pick", "rebased~1", "rebased")

	// unmerged: one commit that is nowhere else
	g(t, r, "switch", "-q", "-c", "unmerged", "main")
	commit(t, r, "u", "1\n", "u1")
	g(t, r, "switch", "-q", "main")

	// partly cherry-picked: still unmerged
	g(t, r, "switch", "-q", "-c", "partial", "main")
	commit(t, r, "p1", "1\n", "p1")
	commit(t, r, "p2", "2\n", "p2")
	g(t, r, "switch", "-q", "main")
	g(t, r, "cherry-pick", "partial~1")

	// same file, different change than the squash on main: unmerged
	g(t, r, "switch", "-q", "-c", "lookalike", "main~8")
	commit(t, r, "s1", "y\n", "other s1")
	g(t, r, "switch", "-q", "main")

	got := names(scan(t, r, "refs/heads/main"))
	want := map[string]Reason{
		"merged":  ReasonMerged,
		"squash1": ReasonSquashed,
		"squashN": ReasonSquashed,
		"rebased": ReasonSquashed,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestCleanupCandidatesHashesAndOrder(t *testing.T) {
	r := cleanupRepo(t)
	g(t, r, "branch", "b-one")
	g(t, r, "branch", "a-two")
	g(t, r, "switch", "-q", "-c", "current")
	c := scan(t, r, "refs/heads/main")
	var order []string
	for _, x := range c {
		order = append(order, x.Name)
		want := strings.TrimSpace(g(t, r, "rev-parse", "refs/heads/"+x.Name))
		if x.Hash != want {
			t.Errorf("%s: hash %q want %q", x.Name, x.Hash, want)
		}
	}
	// The checked-out branch and the base are never candidates.
	if !reflect.DeepEqual(order, []string{"a-two", "b-one"}) {
		t.Errorf("order %v", order)
	}
}

func TestCleanupCandidatesGone(t *testing.T) {
	r := cleanupRepo(t)
	bare := addRemote(t, r)
	g(t, r, "push", "-q", "-u", "origin", "main")
	g(t, r, "remote", "set-head", "origin", "main")

	// gone and unmerged
	g(t, r, "switch", "-q", "-c", "goneun")
	commit(t, r, "g", "1", "g1")
	g(t, r, "push", "-q", "-u", "origin", "goneun")
	// gone but merged
	g(t, r, "switch", "-q", "-c", "gonemerged", "main")
	g(t, r, "push", "-q", "-u", "origin", "gonemerged")
	// unmerged and not gone
	g(t, r, "switch", "-q", "-c", "alive", "main")
	commit(t, r, "al", "1", "al1")
	g(t, r, "push", "-q", "-u", "origin", "alive")
	g(t, r, "switch", "-q", "main")

	g(t, bare, "branch", "-D", "goneun", "gonemerged")
	g(t, r, "fetch", "-q", "--prune")

	got := names(scan(t, r, "refs/remotes/origin/main"))
	want := map[string]Reason{"goneun": ReasonGone, "gonemerged": ReasonEmpty}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestCleanupCandidatesTwinOfRemoteBase(t *testing.T) {
	r := cleanupRepo(t)
	addRemote(t, r)
	g(t, r, "push", "-q", "-u", "origin", "main")
	g(t, r, "remote", "set-head", "origin", "main")
	g(t, r, "switch", "-q", "-c", "other")
	// Local main is fully merged into origin/main but must stay.
	got := names(scan(t, r, "refs/remotes/origin/main"))
	if len(got) != 0 {
		t.Errorf("the base's local twin and the current branch must stay: %v", got)
	}
}

func TestCleanupCandidatesDiffConfig(t *testing.T) {
	r := cleanupRepo(t)
	g(t, r, "config", "diff.noprefix", "true")
	g(t, r, "config", "diff.context", "1")
	g(t, r, "config", "diff.renames", "copies")
	g(t, r, "config", "diff.algorithm", "patience")
	g(t, r, "switch", "-q", "-c", "feat")
	commit(t, r, "a", "1\n2\n3\n4\n5\n", "f1")
	commit(t, r, "n", "new\n", "f2")
	g(t, r, "switch", "-q", "main")
	g(t, r, "merge", "-q", "--squash", "feat")
	g(t, r, "commit", "-q", "-m", "squash")
	got := names(scan(t, r, "refs/heads/main"))
	if !reflect.DeepEqual(got, map[string]Reason{"feat": ReasonSquashed}) {
		t.Errorf("got %v", got)
	}
}

func TestCleanupCandidatesBinaryAndMode(t *testing.T) {
	r := cleanupRepo(t)
	write(t, r, "bin", "\x00\x01\x02")
	g(t, r, "add", "bin")
	g(t, r, "commit", "-q", "-m", "bin")
	g(t, r, "switch", "-q", "-c", "binsame")
	write(t, r, "bin", "\x00\x01\x03")
	g(t, r, "commit", "-q", "-am", "same change")
	g(t, r, "switch", "-q", "-c", "bindiff", "main")
	write(t, r, "bin", "\x00\x09\x09")
	g(t, r, "commit", "-q", "-am", "other change")
	g(t, r, "switch", "-q", "main")
	g(t, r, "merge", "-q", "--squash", "binsame")
	g(t, r, "commit", "-q", "-m", "squash bin")
	got := names(scan(t, r, "refs/heads/main"))
	if !reflect.DeepEqual(got, map[string]Reason{"binsame": ReasonSquashed}) {
		t.Errorf("a different binary change must not match: %v", got)
	}
}

func TestCleanupCandidatesMergeCommitInBranch(t *testing.T) {
	// A branch that merged main into itself and then was squash-merged.
	r := cleanupRepo(t)
	g(t, r, "switch", "-q", "-c", "feat")
	commit(t, r, "f", "1\n", "f1")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "m", "1\n", "m1")
	g(t, r, "switch", "-q", "feat")
	g(t, r, "merge", "-q", "--no-ff", "-m", "sync", "main")
	commit(t, r, "f", "1\n2\n", "f2")
	g(t, r, "switch", "-q", "main")
	g(t, r, "merge", "-q", "--squash", "feat")
	g(t, r, "commit", "-q", "-m", "squash feat")
	got := names(scan(t, r, "refs/heads/main"))
	if !reflect.DeepEqual(got, map[string]Reason{"feat": ReasonSquashed}) {
		t.Errorf("got %v", got)
	}
}

func TestCleanupCandidatesUnrelatedHistory(t *testing.T) {
	r := cleanupRepo(t)
	g(t, r, "switch", "-q", "--orphan", "orphan")
	commit(t, r, "o", "1", "orphan")
	g(t, r, "switch", "-q", "main")
	if got := names(scan(t, r, "refs/heads/main")); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestCleanupCandidatesEmptyAndLongLived(t *testing.T) {
	r := cleanupRepo(t)
	g(t, r, "branch", "fresh") // no work of its own
	g(t, r, "branch", "master")
	g(t, r, "branch", "develop")
	g(t, r, "switch", "-q", "-c", "other")
	got := names(scan(t, r, "refs/heads/main"))
	if !reflect.DeepEqual(got, map[string]Reason{"fresh": ReasonEmpty}) {
		t.Errorf("got %v", got)
	}
}

func TestCleanupCandidatesBadBase(t *testing.T) {
	r := cleanupRepo(t)
	if _, err := r.CleanupCandidates(context.Background(), "--all", nil); err == nil {
		t.Error("a base that is not a ref must be refused")
	}
}

func TestCleanupSkipsBranchesInOtherWorktrees(t *testing.T) {
	r := cleanupRepo(t)
	g(t, r, "branch", "free")
	g(t, r, "branch", "held")
	g(t, r, "worktree", "add", "-q", "--", filepath.Join(t.TempDir(), "wt"), "held")
	got := names(scan(t, r, "refs/heads/main"))
	if _, ok := got["held"]; ok {
		t.Errorf("a branch checked out in another worktree is not a candidate: %v", got)
	}
	if _, ok := got["free"]; !ok {
		t.Errorf("free should be a candidate: %v", got)
	}
}
