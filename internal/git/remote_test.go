package git

import (
	"context"
	"errors"
	"slices"
	"testing"
)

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
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	if err := r.Push(ctx, false); err == nil || errors.Is(err, ErrAmbiguousRemote) {
		t.Errorf("no remotes: err = %v", err)
	}
	addRemote(t, r)
	addNamedRemote(t, r, "upstream")
	for _, force := range []bool{false, true} {
		err := r.Push(ctx, force)
		var amb *AmbiguousRemoteError
		if !errors.Is(err, ErrAmbiguousRemote) || !errors.As(err, &amb) {
			t.Fatalf("two remotes: err = %v", err)
		}
		if amb.Branch != "main" || !slices.Equal(amb.Remotes, []string{"origin", "upstream"}) {
			t.Errorf("error = %+v", amb)
		}
	}
	g(t, r, "switch", "-q", "--detach")
	if err := r.Push(ctx, false); err == nil || errors.Is(err, ErrAmbiguousRemote) {
		t.Errorf("detached: err = %v", err)
	}
}

func TestPushTo(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	origin := addRemote(t, r)
	up := addNamedRemote(t, r, "upstream")
	g(t, r, "switch", "-q", "-c", "topic")
	commit(t, r, "t.txt", "t", "topic work")
	want := g(t, r, "rev-parse", "HEAD")
	// The named branch is pushed even though HEAD has moved on.
	g(t, r, "switch", "-q", "main")

	for _, bad := range []string{"", "nope", "--mirror", up.Dir} {
		if err := r.PushTo(ctx, "topic", bad); err == nil {
			t.Errorf("PushTo remote %q: want error", bad)
		}
	}
	if err := r.PushTo(ctx, "missing", "upstream"); err == nil {
		t.Error("missing branch: want error")
	}
	if err := r.PushTo(ctx, "topic", "upstream"); err != nil {
		t.Fatal(err)
	}
	if got := g(t, up, "rev-parse", "refs/heads/topic"); got != want {
		t.Errorf("pushed %q, want %q", got, want)
	}
	if got := g(t, origin, "for-each-ref"); got != "" {
		t.Errorf("origin was written: %q", got)
	}
	if got := findBranch(t, r, "topic").Upstream; got != "upstream/topic" {
		t.Errorf("upstream = %q", got)
	}
	if err := r.PushTo(ctx, "topic", "origin"); err == nil {
		t.Error("branch with an upstream: want error")
	}
}

func TestSetAndUnsetUpstream(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	addRemote(t, r)
	g(t, r, "push", "-q", "origin", "main")
	g(t, r, "branch", "topic")

	for _, bad := range []string{
		"", "origin/main", "refs/heads/main", "refs/remotes/origin/nope",
		"refs/remotes/origin/main~0", "refs/remotes/origin/HEAD",
	} {
		if err := r.SetUpstream(ctx, "topic", bad); err == nil {
			t.Errorf("SetUpstream %q: want error", bad)
		}
	}
	if err := r.SetUpstream(ctx, "--all", "refs/remotes/origin/main"); err == nil {
		t.Error("option-like branch name: want error")
	}
	if err := r.SetUpstream(ctx, "topic", "refs/remotes/origin/main"); err != nil {
		t.Fatal(err)
	}
	if got := findBranch(t, r, "topic").Upstream; got != "origin/main" {
		t.Errorf("upstream = %q", got)
	}
	if err := r.UnsetUpstream(ctx, "topic"); err != nil {
		t.Fatal(err)
	}
	if got := findBranch(t, r, "topic").Upstream; got != "" {
		t.Errorf("upstream after unset = %q", got)
	}
	if err := r.UnsetUpstream(ctx, "topic"); err != nil {
		t.Errorf("unset with nothing configured: %v", err)
	}
	// Configured, but no tracking ref to show for it.
	g(t, r, "config", "branch.topic.remote", "origin")
	g(t, r, "config", "branch.topic.merge", "refs/heads/elsewhere")
	g(t, r, "config", "remote.origin.fetch", "+refs/heads/main:refs/remotes/origin/main")
	if err := r.UnsetUpstream(ctx, "topic"); err != nil {
		t.Fatal(err)
	}
	if configured, err := r.upstreamConfigured(ctx, "topic"); err != nil || configured {
		t.Errorf("configured=%v err=%v", configured, err)
	}
}

// pushedTopic returns a repo whose "topic" branch is on the bare origin, with
// the tracking branch for it.
func pushedTopic(t *testing.T) (r, origin Runner, remote Branch) {
	t.Helper()
	r = newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	origin = addRemote(t, r)
	g(t, r, "push", "-q", "origin", "main", "main:topic")
	return r, origin, findBranch(t, r, "origin/topic")
}

func TestDeleteRemoteBranch(t *testing.T) {
	r, origin, b := pushedTopic(t)
	// A tag of the same name must survive: only the branch is deleted.
	g(t, origin, "tag", "topic", "refs/heads/topic")
	if err := r.DeleteRemoteBranch(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	if got := g(t, origin, "for-each-ref", "refs/heads/topic"); got != "" {
		t.Errorf("branch still on the remote: %q", got)
	}
	if got := g(t, origin, "for-each-ref", "refs/tags/topic"); got == "" {
		t.Error("tag was deleted")
	}
	if got := g(t, r, "for-each-ref", "refs/remotes/origin/topic"); got != "" {
		t.Errorf("tracking ref left behind: %q", got)
	}
}

func TestDeleteRemoteBranchStale(t *testing.T) {
	r, origin, b := pushedTopic(t)
	// Someone else moves the branch after our last fetch.
	other := Runner{Dir: t.TempDir()}
	g(t, other, "clone", "-q", "--branch", "topic", origin.Dir, ".")
	g(t, other, "config", "user.name", "Other")
	g(t, other, "config", "user.email", "other@example.com")
	g(t, other, "config", "commit.gpgsign", "false")
	commit(t, other, "o.txt", "o", "their work")
	g(t, other, "push", "-q")
	theirs := g(t, other, "rev-parse", "HEAD")

	if err := r.DeleteRemoteBranch(context.Background(), b); err == nil {
		t.Fatal("stale delete must be refused")
	}
	if got := g(t, origin, "rev-parse", "refs/heads/topic"); got != theirs {
		t.Errorf("remote topic = %q, want %q", got, theirs)
	}
	// A fetch in between must not renew the lease: it covers what was shown.
	g(t, r, "fetch", "-q")
	if err := r.DeleteRemoteBranch(context.Background(), b); err == nil {
		t.Fatal("delete leased on the old commit must be refused after a fetch")
	}
}

func TestDeleteRemoteBranchRefusals(t *testing.T) {
	ctx := context.Background()
	r, origin, b := pushedTopic(t)
	with := func(f func(*Branch)) Branch {
		c := b
		f(&c)
		return c
	}
	for name, bad := range map[string]Branch{
		"local":          findBranch(t, r, "main"),
		"empty hash":     with(func(c *Branch) { c.Hash = "" }),
		"revision hash":  with(func(c *Branch) { c.Hash = "HEAD" }),
		"mismatched ref": with(func(c *Branch) { c.Short = "main" }),
		"unknown remote": with(func(c *Branch) {
			c.Remote, c.Ref = origin.Dir, "refs/remotes/"+origin.Dir+"/topic"
		}),
	} {
		if err := r.DeleteRemoteBranch(ctx, bad); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	// Another remote writes the same tracking ref.
	g(t, r, "config", "remote.fork.url", origin.Dir)
	g(t, r, "config", "remote.fork.fetch", "+refs/heads/*:refs/remotes/origin/*")
	if err := r.DeleteRemoteBranch(ctx, b); err == nil {
		t.Error("ref shared with another remote: want error")
	}
	g(t, r, "config", "--remove-section", "remote.fork")
	// The tracking ref is filled from somewhere else than refs/heads/topic.
	g(t, r, "config", "remote.origin.fetch", "+refs/pull/*:refs/remotes/origin/*")
	if err := r.DeleteRemoteBranch(ctx, b); err == nil {
		t.Error("foreign refspec: want error")
	}
	if got := g(t, origin, "for-each-ref", "refs/heads/topic"); got == "" {
		t.Error("a refused delete removed the branch")
	}
}

func TestTracksBranch(t *testing.T) {
	const branch, tracking = "refs/heads/a/b", "refs/remotes/origin/a/b"
	std := "+refs/heads/*:refs/remotes/origin/*"
	for _, tc := range []struct {
		name  string
		specs []string
		want  bool
	}{
		{"standard", []string{std, ""}, true},
		{"single branch", []string{"+refs/heads/a/b:refs/remotes/origin/a/b"}, true},
		{"short source", []string{"a/b:refs/remotes/origin/a/b"}, true},
		{"negative ignored", []string{std, "^refs/heads/x"}, true},
		{"unrelated ignored", []string{std, "+refs/pull/*/head:refs/remotes/origin/pr/*"}, true},
		{"none", nil, false},
		{"no destination", []string{"refs/heads/a/b"}, false},
		{"other namespace", []string{"+refs/pull/*:refs/remotes/origin/*"}, false},
		{"renamed", []string{"+refs/heads/x:refs/remotes/origin/a/b"}, false},
		{"conflicting", []string{std, "+refs/other/*:refs/remotes/origin/*"}, false},
		{"other remote", []string{"+refs/heads/*:refs/remotes/fork/*"}, false},
	} {
		if got := tracksBranch(tc.specs, branch, tracking); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
}

// A tag named like the branch makes git's short form "heads/main"; push must
// still act on the branch.
func TestPushWithTagNamedLikeBranch(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	g(t, r, "tag", "--no-sign", "main")
	origin := addRemote(t, r)
	addNamedRemote(t, r, "upstream")

	var amb *AmbiguousRemoteError
	if err := r.Push(ctx, false); !errors.As(err, &amb) || amb.Branch != "main" {
		t.Fatalf("err = %v, %+v", err, amb)
	}
	if err := r.PushTo(ctx, amb.Branch, "origin"); err != nil {
		t.Fatal(err)
	}
	// With the upstream gone, push must not re-create the branch.
	g(t, origin, "update-ref", "-d", "refs/heads/main")
	g(t, r, "fetch", "-q", "--prune", "origin")
	g(t, r, "remote", "remove", "upstream")
	if err := r.Push(ctx, false); err == nil {
		t.Error("gone upstream: want error")
	}
	if got := g(t, origin, "for-each-ref", "refs/heads"); got != "" {
		t.Errorf("branch re-created: %q", got)
	}
}
