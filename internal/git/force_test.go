package git

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// diverged is a repo whose main and origin/main each have a commit of their
// own, already fetched.
func diverged(t *testing.T) (r, bare Runner) {
	t.Helper()
	r, bare = pushedRepo(t)
	otherPush(t, bare, "theirs.txt", "their work")
	commit(t, r, "mine.txt", "m", "my work")
	if err := r.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	return r, bare
}

func TestForcePush(t *testing.T) {
	ctx := context.Background()
	r, bare := diverged(t)
	p, err := r.ForcePreview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Branch != "main" || p.Remote != "origin" || p.RemoteRef != "refs/heads/main" || p.UpToDate() {
		t.Errorf("plan = %+v", p)
	}
	if p.OutgoingTotal != 1 || p.OverwrittenTotal != 1 || p.Outgoing[0].Subject != "my work" || p.Overwritten[0].Subject != "their work" {
		t.Errorf("commits = %+v / %+v", p.Outgoing, p.Overwritten)
	}
	msg, err := r.ForcePush(ctx, p)
	if err != nil || msg != "force pushed main to origin/main (overwrote 1 commit)" {
		t.Fatalf("%q, %v", msg, err)
	}
	if got := strings.TrimSpace(g(t, bare, "rev-parse", "refs/heads/main")); got != p.Head {
		t.Errorf("remote at %s, want %s", got, p.Head)
	}
	if p, err = r.ForcePreview(ctx); err != nil || !p.UpToDate() {
		t.Errorf("after push: %+v, %v", p, err)
	}
}

func TestForcePushRefusals(t *testing.T) {
	ctx := context.Background()

	t.Run("remote moved after the preview", func(t *testing.T) {
		r, bare := diverged(t)
		p, err := r.ForcePreview(ctx)
		if err != nil {
			t.Fatal(err)
		}
		otherPush(t, bare, "later.txt", "later work")
		before := g(t, bare, "rev-parse", "refs/heads/main")
		_, err = r.ForcePush(ctx, p)
		var rej *PushRejectedError
		if !errors.As(err, &rej) || !strings.Contains(err.Error(), "changed since your last fetch") {
			t.Errorf("err = %v", err)
		}
		if got := g(t, bare, "rev-parse", "refs/heads/main"); got != before {
			t.Error("remote was overwritten")
		}
	})

	t.Run("tracking ref or branch moved", func(t *testing.T) {
		r, bare := diverged(t)
		p, err := r.ForcePreview(ctx)
		if err != nil {
			t.Fatal(err)
		}
		otherPush(t, bare, "later.txt", "later work")
		if err := r.Fetch(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ForcePush(ctx, p); !errors.Is(err, ErrPreviewStale) {
			t.Errorf("tracking ref moved: %v", err)
		}
		if p, err = r.ForcePreview(ctx); err != nil {
			t.Fatal(err)
		}
		commit(t, r, "more.txt", "m", "more")
		if _, err := r.ForcePush(ctx, p); !errors.Is(err, ErrPreviewStale) {
			t.Errorf("branch moved: %v", err)
		}
		if _, err := r.ForcePush(ctx, ForcePlan{}); err == nil {
			t.Error("empty plan: want error")
		}
	})

	t.Run("no upstream and detached", func(t *testing.T) {
		r := newRepo(t)
		commit(t, r, "a.txt", "1", "first")
		addRemote(t, r)
		if _, err := r.ForcePreview(ctx); err == nil || !strings.Contains(err.Error(), "no upstream") {
			t.Errorf("no upstream: %v", err)
		}
		g(t, r, "switch", "-q", "--detach")
		if _, err := r.ForcePreview(ctx); err == nil || !strings.Contains(err.Error(), "detached") {
			t.Errorf("detached: %v", err)
		}
	})

	// Forcing here would replace main with topic.
	t.Run("upstream with another name", func(t *testing.T) {
		r, _ := pushedRepo(t)
		g(t, r, "switch", "-q", "-c", "topic", "--track", "origin/main")
		commit(t, r, "t.txt", "t", "topic work")
		if _, err := r.ForcePreview(ctx); err == nil || !strings.Contains(err.Error(), "would not go to its upstream") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("pushes to another remote", func(t *testing.T) {
		r, _ := pushedRepo(t)
		addNamedRemote(t, r, "fork")
		g(t, r, "config", "branch.main.pushRemote", "fork")
		if _, err := r.ForcePreview(ctx); err == nil || !strings.Contains(err.Error(), "would not go to its upstream") {
			t.Errorf("err = %v", err)
		}
	})
}
