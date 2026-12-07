package git

import (
	"context"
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
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	if err := r.Push(context.Background(), false); err == nil {
		t.Error("no remotes: want error")
	}
}
