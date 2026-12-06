package git

import (
	"context"
	"strings"
	"testing"
)

func TestParseLeftRight(t *testing.T) {
	cases := []struct {
		in          string
		left, right int
		ok          bool
	}{
		{"3\t5\n", 3, 5, true},
		{"0\t0\n", 0, 0, true},
		{"12\t0", 12, 0, true}, // missing newline
		{"", 0, 0, false},
		{"3 5\n", 0, 0, false},
		{"x\t1\n", 0, 0, false},
		{"1\tx\n", 0, 0, false},
		{"-1\t2\n", 0, 0, false},
		{"+1\t2\n", 0, 0, false},
		{"1\t2\t3\n", 0, 0, false},
		{"1\t\n", 0, 0, false},
		{"1\t2\n\n", 0, 0, false},
	}
	for _, c := range cases {
		l, r, err := parseLeftRight(c.in)
		if (err == nil) != c.ok {
			t.Errorf("%q: err = %v, want ok = %v", c.in, err, c.ok)
			continue
		}
		if c.ok && (l != c.left || r != c.right) {
			t.Errorf("%q: got %d/%d, want %d/%d", c.in, l, r, c.left, c.right)
		}
	}
}

// revParse returns the full hash of rev.
func revParse(t *testing.T, r Runner, rev string) string {
	t.Helper()
	return strings.TrimSpace(g(t, r, "rev-parse", "--verify", rev))
}

func TestIntegrationCounts(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "f1.txt", "1", "f1")
	commit(t, r, "f2.txt", "2", "f2")
	g(t, r, "switch", "-q", "main")

	// Fast-forward: main is behind feature by 2 and has nothing of its own.
	in, err := r.Integration(ctx, "refs/heads/feature")
	if err != nil {
		t.Fatal(err)
	}
	if in.Incoming != 2 || in.Outgoing != 0 || in.Pushed != 0 || in.UpToDate() {
		t.Errorf("fast-forward: %+v", in)
	}
	if in.Head != revParse(t, r, "main") || in.Target != revParse(t, r, "feature") {
		t.Errorf("hashes: %+v", in)
	}

	// Diverged: one commit of main's own.
	commit(t, r, "m.txt", "1", "m1")
	if in, err = r.Integration(ctx, "refs/heads/feature"); err != nil {
		t.Fatal(err)
	}
	if in.Incoming != 2 || in.Outgoing != 1 || in.Replayed != 1 {
		t.Errorf("diverged: %+v", in)
	}

	// Up to date: feature has everything; HEAD has n of its own.
	g(t, r, "switch", "-q", "feature")
	g(t, r, "merge", "-q", "--no-edit", "main")
	commit(t, r, "f3.txt", "3", "f3")
	if in, err = r.Integration(ctx, "refs/heads/main"); err != nil {
		t.Fatal(err)
	}
	if in.Incoming != 0 || in.Outgoing != 4 || !in.UpToDate() {
		t.Errorf("up to date: %+v", in)
	}
}

func TestIntegrationRefusals(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	for _, ref := range []string{"main", "HEAD", "--all", "refs/tags/v1", "refs/heads/missing", ""} {
		if _, err := r.Integration(ctx, ref); err == nil {
			t.Errorf("%q: want error", ref)
		}
	}
}

func TestIntegrationRemoteAndPushed(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	addRemote(t, r)
	g(t, r, "push", "-q", "--set-upstream", "origin", "main")

	// A remote-tracking target: origin/other is two commits ahead of main.
	g(t, r, "switch", "-q", "-c", "other")
	commit(t, r, "o1.txt", "1", "o1")
	commit(t, r, "o2.txt", "2", "o2")
	g(t, r, "push", "-q", "origin", "other")
	g(t, r, "switch", "-q", "main")
	g(t, r, "branch", "-q", "-D", "other")
	in, err := r.Integration(ctx, "refs/remotes/origin/other")
	if err != nil {
		t.Fatal(err)
	}
	if in.Incoming != 2 || in.Outgoing != 0 || in.Pushed != 0 {
		t.Errorf("remote target: %+v", in)
	}

	// Two commits of main's own, one of them already on origin/main.
	commit(t, r, "m1.txt", "1", "m1")
	g(t, r, "push", "-q")
	commit(t, r, "m2.txt", "2", "m2")
	if in, err = r.Integration(ctx, "refs/remotes/origin/other"); err != nil {
		t.Fatal(err)
	}
	if in.Incoming != 2 || in.Outgoing != 2 || in.Pushed != 1 {
		t.Errorf("pushed: %+v", in)
	}
}

func TestIntegrationNoUpstream(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "branch", "feature")
	commit(t, r, "m.txt", "1", "m1")
	g(t, r, "switch", "-q", "feature")
	commit(t, r, "f.txt", "1", "f1")
	g(t, r, "switch", "-q", "main")

	in, err := r.Integration(ctx, "refs/heads/feature")
	if err != nil {
		t.Fatal(err)
	}
	if in.Incoming != 1 || in.Outgoing != 1 || in.Pushed != 0 {
		t.Errorf("no upstream: %+v", in)
	}

	// A configured upstream whose remote branch is gone counts as none.
	g(t, r, "config", "branch.main.remote", "origin")
	g(t, r, "config", "branch.main.merge", "refs/heads/main")
	if in, err = r.Integration(ctx, "refs/heads/feature"); err != nil {
		t.Fatal(err)
	}
	if in.Pushed != 0 {
		t.Errorf("gone upstream: %+v", in)
	}
}

func TestIntegrationReplayedSkipsMergesAndCherryPicks(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "base")
	g(t, r, "branch", "feature")
	g(t, r, "branch", "side")
	commit(t, r, "x.txt", "x", "x") // also made on feature: dropped by rebase
	g(t, r, "switch", "-q", "feature")
	commit(t, r, "x.txt", "x", "x again")
	g(t, r, "switch", "-q", "side")
	commit(t, r, "s.txt", "s", "s")
	g(t, r, "switch", "-q", "main")
	g(t, r, "merge", "-q", "--no-edit", "side") // a merge commit: dropped by rebase
	commit(t, r, "m.txt", "m", "m")

	in, err := r.Integration(ctx, "refs/heads/feature")
	if err != nil {
		t.Fatal(err)
	}
	if in.Incoming != 1 || in.Outgoing != 4 || in.Replayed != 2 {
		t.Fatalf("counts: %+v", in)
	}
	// The count matches what git rebase actually replays.
	if err := r.Rebase(ctx, localBranch("feature"), in); err != nil {
		t.Fatal(err)
	}
	if n := strings.TrimSpace(g(t, r, "rev-list", "--count", "feature..HEAD")); n != "2" {
		t.Errorf("rebase replayed %s commits, preview said 2", n)
	}
}
