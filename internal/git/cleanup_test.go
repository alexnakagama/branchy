package git

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseRefList(t *testing.T) {
	rec := func(refs ...string) string {
		var sb strings.Builder
		for _, r := range refs {
			sb.WriteString(r + "\x00\n")
		}
		return sb.String()
	}
	tests := []struct {
		name string
		in   string
		want []string
		bad  bool
	}{
		{"empty", "", nil, false},
		{"slash and unicode", rec("refs/heads/feature/x", "refs/heads/héllo/日本"), []string{"refs/heads/feature/x", "refs/heads/héllo/日本"}, false},
		{"truncated", "refs/heads/a", nil, true},
	}
	for _, tt := range tests {
		got, err := parseRefList(tt.in)
		if (err != nil) != tt.bad || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, %v", tt.name, got, err)
		}
	}
}

func TestParseRefHashes(t *testing.T) {
	h := strings.Repeat("a", 40)
	got, err := parseRefHashes("refs/heads/a\x00" + h + "\x00\nrefs/heads/b/c\x00" + h + "\x00\n")
	if err != nil || len(got) != 2 || got["refs/heads/b/c"] != h {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := parseRefHashes("refs/heads/a\x00nothex\x00\n"); err == nil {
		t.Error("a bad hash must be an error")
	}
	if got, err := parseRefHashes(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
}

func TestParseCherry(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	got, err := parseCherry("- " + a + "\n+ " + b + "\n")
	want := []cherryLine{{false, a}, {true, b}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := parseCherry(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
	for _, bad := range []string{"* " + a + "\n", "-" + a + "\n", "- zz\n"} {
		if _, err := parseCherry(bad); err == nil {
			t.Errorf("%q must be an error", bad)
		}
	}
}

func TestParsePatchIDs(t *testing.T) {
	id, c := strings.Repeat("1", 40), strings.Repeat("2", 40)
	got, err := parsePatchIDs(id + " " + c + "\n" + id + " " + strings.Repeat("0", 40) + "\n")
	if err != nil || len(got) != 2 || got[0] != (patchID{id, c}) {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := parsePatchIDs(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
	if _, err := parsePatchIDs(id + "\n"); err == nil {
		t.Error("a line without a commit must be an error")
	}
}

func TestDefaultBase(t *testing.T) {
	ctx := context.Background()

	t.Run("origin HEAD wins over local main", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		addRemote(t, r)
		g(t, r, "push", "-q", "-u", "origin", "main")
		g(t, r, "remote", "set-head", "origin", "main")
		got, err := r.DefaultBase(ctx)
		if err != nil || got != "refs/remotes/origin/main" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("origin HEAD names a different branch", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		g(t, r, "branch", "trunk")
		addRemote(t, r)
		g(t, r, "push", "-q", "origin", "main", "trunk")
		g(t, r, "remote", "set-head", "origin", "trunk")
		if got, err := r.DefaultBase(ctx); err != nil || got != "refs/remotes/origin/trunk" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("only remote is not called origin", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		bare := addRemote(t, r)
		g(t, r, "remote", "rename", "origin", "up")
		_ = bare
		g(t, r, "push", "-q", "up", "main")
		g(t, r, "remote", "set-head", "up", "main")
		if got, err := r.DefaultBase(ctx); err != nil || got != "refs/remotes/up/main" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("remote without a HEAD falls back to main", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		addRemote(t, r)
		if got, err := r.DefaultBase(ctx); err != nil || got != "refs/heads/main" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("dangling origin HEAD falls back", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		addRemote(t, r)
		g(t, r, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
		if got, err := r.DefaultBase(ctx); err != nil || got != "refs/heads/main" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("only main", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		g(t, r, "switch", "-q", "-c", "other")
		if got, err := r.DefaultBase(ctx); err != nil || got != "refs/heads/main" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("only master", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		g(t, r, "branch", "-m", "master")
		g(t, r, "switch", "-q", "-c", "other")
		if got, err := r.DefaultBase(ctx); err != nil || got != "refs/heads/master" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("main beats master", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		g(t, r, "branch", "master")
		if got, err := r.DefaultBase(ctx); err != nil || got != "refs/heads/main" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("no main, no master, no remote", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a", "1", "first")
		g(t, r, "branch", "-m", "dev")
		if got, err := r.DefaultBase(ctx); err != nil || got != "" {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("empty repository", func(t *testing.T) {
		r := newRepo(t)
		if got, err := r.DefaultBase(ctx); err != nil || got != "" {
			t.Errorf("got %q, %v", got, err)
		}
		if _, err := r.MergedInto(ctx, ""); !errors.Is(err, ErrNoBase) {
			t.Errorf("MergedInto without a base: %v", err)
		}
		if _, err := r.CleanupCandidates(ctx, "", nil); !errors.Is(err, ErrNoBase) {
			t.Errorf("CleanupCandidates without a base: %v", err)
		}
		if _, err := r.MergedInto(ctx, "HEAD"); err == nil {
			t.Error("HEAD is not a usable base")
		}
	})
}

func TestMergedInto(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a", "1", "first")
	g(t, r, "switch", "-q", "-c", "merged")
	commit(t, r, "b", "1", "on merged")
	g(t, r, "switch", "-q", "main")
	g(t, r, "merge", "-q", "--no-ff", "-m", "merge", "merged")
	g(t, r, "switch", "-q", "-c", "unmerged")
	commit(t, r, "c", "1", "on unmerged")
	g(t, r, "switch", "-q", "main")

	got, err := r.MergedInto(ctx, "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"refs/heads/main": true, "refs/heads/merged": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	if _, err := r.MergedInto(ctx, "--all"); err == nil {
		t.Error("a base that is not a ref must be refused")
	}
}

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
