package git

import (
	"context"
	"strings"
	"testing"
)

// unpushed runs Unpushed and fails the test on error.
func unpushed(t *testing.T, r Runner) Unpushed {
	t.Helper()
	u, err := r.Unpushed(context.Background(), Unpushed{})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// changedPaths lists the paths of u as "<status> <path>".
func changedPaths(u Unpushed) string {
	var out []string
	for _, f := range u.Files {
		out = append(out, f.Status+" "+f.Path)
	}
	return strings.Join(out, ",")
}

func TestUnpushedAgainstUpstream(t *testing.T) {
	r, bare := pushedRepo(t)
	u := unpushed(t, r)
	if !u.ViaUpstream || u.Base != "refs/remotes/origin/main" || len(u.Files) != 0 {
		t.Fatalf("after push: %+v", u)
	}

	commit(t, r, "b.txt", "one\ntwo\n", "second")
	commit(t, r, "b.txt", "one\ntwo\nthree\n", "third")
	// A commit only the remote has must not show up.
	otherPush(t, bare, "theirs.txt", "theirs")
	if err := r.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}

	u = unpushed(t, r)
	if got := changedPaths(u); got != "A b.txt" {
		t.Fatalf("files = %q", got)
	}
	if u.Ahead != 2 || u.Behind != 1 || u.Files[0].Added != 3 || u.Target != "HEAD" {
		t.Errorf("unexpected %+v", u)
	}
	out, err := r.CompareDiff(context.Background(), u.Comparison, u.Files[0])
	if err != nil || !strings.Contains(out, "+three") {
		t.Errorf("diff = %q, %v", out, err)
	}
}

func TestUnpushedLocalUpstream(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	g(t, r, "switch", "-q", "-c", "topic", "--track", "main")
	commit(t, r, "b.txt", "2", "second")
	u := unpushed(t, r)
	if !u.ViaUpstream || u.Base != "refs/heads/main" || changedPaths(u) != "A b.txt" {
		t.Fatalf("%+v", u)
	}
}

func TestUnpushedFallsBackToDefaultBase(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	g(t, r, "switch", "-q", "-c", "topic")
	commit(t, r, "b.txt", "2", "second")

	check := func(name string) {
		t.Helper()
		u := unpushed(t, r)
		if u.ViaUpstream || u.Base != "refs/heads/main" || changedPaths(u) != "A b.txt" {
			t.Errorf("%s: %+v", name, u)
		}
	}
	check("no upstream")

	// An upstream whose branch is gone.
	g(t, r, "config", "branch.topic.remote", ".")
	g(t, r, "config", "branch.topic.merge", "refs/heads/deleted")
	check("gone upstream")

	g(t, r, "switch", "-q", "--detach")
	check("detached")
}

func TestUnpushedNothingToCompare(t *testing.T) {
	t.Run("unborn", func(t *testing.T) {
		if u := unpushed(t, newRepo(t)); u.Base != "" || len(u.Files) != 0 {
			t.Errorf("%+v", u)
		}
	})
	t.Run("no base", func(t *testing.T) {
		r := newRepo(t)
		g(t, r, "switch", "-q", "-c", "topic")
		commit(t, r, "a.txt", "1", "first")
		if u := unpushed(t, r); u.Base != "" || len(u.Files) != 0 {
			t.Errorf("%+v", u)
		}
	})
}

func TestUnpushedRename(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "old name.txt", "one\ntwo\nthree\n", "first")
	g(t, r, "switch", "-q", "-c", "topic")
	g(t, r, "mv", "old name.txt", "new name.txt")
	g(t, r, "commit", "-q", "-m", "rename")

	u := unpushed(t, r)
	if len(u.Files) != 1 {
		t.Fatalf("%+v", u)
	}
	if f := u.Files[0]; f.Status != "R" || f.OldPath != "old name.txt" || f.Path != "new name.txt" {
		t.Errorf("%+v", f)
	}
}

func TestUnpushedReusesUnmovedComparison(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	g(t, r, "switch", "-q", "-c", "topic")
	commit(t, r, "b.txt", "2", "second")
	first := unpushed(t, r)

	// A marker only a reused result can carry.
	prev := first
	prev.Files = []ChangedFile{{Status: "M", Path: "cached"}}
	again := func() Unpushed {
		t.Helper()
		u, err := r.Unpushed(context.Background(), prev)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	if u := again(); changedPaths(u) != "M cached" || u.Base != "refs/heads/main" || u.ViaUpstream {
		t.Errorf("unmoved: %+v", u)
	}

	// The same commit under another name: reused, but named after the new base.
	g(t, r, "branch", "other", "main")
	g(t, r, "branch", "-q", "--set-upstream-to=other", "topic")
	if u := again(); changedPaths(u) != "M cached" || u.Base != "refs/heads/other" || !u.ViaUpstream {
		t.Errorf("renamed base: %+v", u)
	}

	commit(t, r, "c.txt", "3", "third")
	if u := again(); changedPaths(u) != "A b.txt,A c.txt" {
		t.Errorf("moved tip: %q", changedPaths(u))
	}
}
