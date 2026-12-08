package git

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParsePushPorcelain(t *testing.T) {
	const to = "To /srv/r.git\n"
	ref := "refs/heads/main"
	line := func(flag byte, src, summary, reason string) PushResult {
		return PushResult{Flag: flag, Src: src, Dst: ref, Summary: summary, Reason: reason}
	}
	for name, tc := range map[string]struct {
		out  string
		want []PushResult
	}{
		"empty":        {"", nil},
		"fast-forward": {to + " \trefs/heads/main:refs/heads/main\t1a2b3c4..5d6e7f8\nDone\n", []PushResult{line(' ', ref, "1a2b3c4..5d6e7f8", "")}},
		"new branch": {to + "*\tHEAD:refs/heads/main\t[new branch]\nbranch 'main' set up to track 'origin/main'.\nDone\n",
			[]PushResult{line('*', "HEAD", "[new branch]", "")}},
		"forced":     {to + "+\trefs/heads/main:refs/heads/main\t1a2b3c4...5d6e7f8 (forced update)\nDone\n", []PushResult{line('+', ref, "1a2b3c4...5d6e7f8", "forced update")}},
		"up to date": {to + "=\trefs/heads/main:refs/heads/main\t[up to date]\nDone\n", []PushResult{line('=', ref, "[up to date]", "")}},
		"fetch first": {to + "!\trefs/heads/main:refs/heads/main\t[rejected] (fetch first)\nDone\n",
			[]PushResult{line('!', ref, "[rejected]", "fetch first")}},
		"non-fast-forward": {to + "!\trefs/heads/main:refs/heads/main\t[rejected] (non-fast-forward)\n",
			[]PushResult{line('!', ref, "[rejected]", "non-fast-forward")}},
		"remote rejected": {to + "!\trefs/heads/main:refs/heads/main\t[remote rejected] (hook (x) declined)\nDone\n",
			[]PushResult{line('!', ref, "[remote rejected]", "hook (x) declined")}},
		"delete": {to + "-\t:refs/heads/main\t[deleted]\nDone\n", []PushResult{line('-', "", "[deleted]", "")}},
		// A pre-push hook writes to the same stdout, before git does.
		"hook noise": {"*\tfake:refs/heads/main\t[new branch]\nDone\n", nil},
	} {
		got, err := parsePushPorcelain(tc.out)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %+v, %v; want %+v", name, got, err, tc.want)
		}
	}
	for _, bad := range []string{to + "!\trefs/heads/main\n", to + "!\tmain\t[rejected]\n", to + "!\ta:\t[rejected]\n"} {
		if _, err := parsePushPorcelain(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestParsePushTarget(t *testing.T) {
	out := "refs/heads/a/b\x00\x00\x00\x00\x00\x00\x00\n" +
		"refs/heads/a\x00refs/remotes/o/a\x00o\x00refs/for/a\x00refs/remotes/o/a\x00o\x00refs/heads/a\x00\n"
	got, err := parsePushTarget(out, "refs/heads/a")
	want := pushTarget{push: "refs/remotes/o/a", remote: "o", pushRef: "refs/for/a", upstream: "refs/remotes/o/a", upRemote: "o", upRef: "refs/heads/a"}
	if err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	for _, bad := range []string{"", "refs/heads/a\x00x\x00", out[:len(out)-2]} {
		if _, err := parsePushTarget(bad, "refs/heads/a"); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestRebaseOnto(t *testing.T) {
	behind := []PushResult{{Flag: '!', Src: "refs/heads/main", Dst: "refs/heads/main", Summary: "[rejected]", Reason: "fetch first"}}
	same := pushTarget{push: "refs/remotes/origin/main", remote: "origin", upstream: "refs/remotes/origin/main", upRemote: "origin", upRef: "refs/heads/main"}
	if got := same.rebaseOnto("main", behind); got != same.upstream {
		t.Errorf("behind: %q", got)
	}
	fork := same
	fork.remote = "fork"
	if got := fork.rebaseOnto("main", behind); got != "" {
		t.Errorf("triangular: %q", got)
	}
	if got := same.rebaseOnto("other", behind); got != "" {
		t.Errorf("another ref: %q", got)
	}
	hook := []PushResult{{Flag: '!', Src: "refs/heads/main", Dst: "refs/heads/main", Summary: "[remote rejected]", Reason: "pre-receive hook declined"}}
	if got := same.rebaseOnto("main", hook); got != "" {
		t.Errorf("remote hook: %q", got)
	}
}

// pushedRepo returns a repo with main pushed to origin, and the bare remote.
func pushedRepo(t *testing.T) (r, bare Runner) {
	t.Helper()
	r = newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	bare = addRemote(t, r)
	if _, err := r.Push(context.Background()); err != nil {
		t.Fatal(err)
	}
	return r, bare
}

// otherPush pushes a commit to bare from a second clone.
func otherPush(t *testing.T, bare Runner, file, msg string) {
	t.Helper()
	other := newRepo(t)
	g(t, other, "remote", "add", "origin", bare.Dir)
	g(t, other, "fetch", "-q", "origin")
	g(t, other, "reset", "-q", "--hard", "origin/main")
	commit(t, other, file, "x", msg)
	g(t, other, "push", "-q", "origin", "main")
}

func TestPushSummaries(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	addRemote(t, r)
	check := func(want string) {
		t.Helper()
		if got, err := r.Push(ctx); err != nil || got != want {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
	check("new branch origin/main")
	check("already up to date")
	commit(t, r, "b.txt", "2", "second")
	check("pushed 1 commit to origin/main")
	commit(t, r, "c.txt", "3", "third")
	commit(t, r, "d.txt", "4", "fourth")
	check("pushed 2 commits to origin/main")
}

func TestPushRejected(t *testing.T) {
	ctx := context.Background()
	r, bare := pushedRepo(t)
	otherPush(t, bare, "theirs.txt", "theirs")
	commit(t, r, "mine.txt", "m", "mine")

	// First git only knows the remote has something else, then that it is behind.
	for range 2 {
		_, err := r.Push(ctx)
		var rej *PushRejectedError
		if !errors.As(err, &rej) || rej.Upstream != "refs/remotes/origin/main" {
			t.Fatalf("err = %#v", err)
		}
		if err := r.Fetch(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPushFailuresAreNotRejections(t *testing.T) {
	ctx := context.Background()
	r, bare := pushedRepo(t)
	commit(t, r, "b.txt", "2", "second")

	write(t, r, ".git/hooks/pre-push", "#!/bin/sh\necho no way >&2\nexit 1\n")
	g(t, r, "config", "core.hooksPath", ".git/hooks")
	chmodX(t, r, ".git/hooks/pre-push")
	_, err := r.Push(ctx)
	var rej *PushRejectedError
	if err == nil || errors.As(err, &rej) || !strings.Contains(err.Error(), "no way") {
		t.Errorf("pre-push hook: %v", err)
	}
	g(t, r, "config", "core.hooksPath", "/dev/null")

	write(t, bare, "hooks/pre-receive", "#!/bin/sh\necho policy says no >&2\nexit 1\n")
	chmodX(t, bare, "hooks/pre-receive")
	g(t, bare, "config", "core.hooksPath", "hooks")
	_, err = r.Push(ctx)
	if !errors.As(err, &rej) || rej.Upstream != "" || !strings.Contains(err.Error(), "policy says no") {
		t.Errorf("pre-receive hook: %v", err)
	}
}

// remoteRefs lists the refs of a bare remote with their commits.
func remoteRefs(t *testing.T, bare Runner) string {
	t.Helper()
	return g(t, bare, "for-each-ref", "--format=%(refname) %(objectname)")
}

// P must never force or delete, whatever the repository's config says.
func TestPushIgnoresDestructiveConfig(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (Runner, Runner) {
		r, bare := pushedRepo(t)
		g(t, r, "push", "-q", "origin", "main:keep", "main:victim")
		g(t, r, "branch", "victim") // behind or equal: a "+" push would rewind it
		otherPush(t, bare, "theirs.txt", "theirs")
		commit(t, r, "mine.txt", "m", "mine")
		return r, bare
	}

	t.Run("mirror", func(t *testing.T) {
		r, bare := setup(t)
		g(t, r, "config", "remote.origin.mirror", "true")
		before := remoteRefs(t, bare)
		if _, err := r.Push(ctx); err == nil || !strings.Contains(err.Error(), "mirror") {
			t.Errorf("err = %v", err)
		}
		if got := remoteRefs(t, bare); got != before {
			t.Errorf("remote changed:\n%s", got)
		}
	})

	t.Run("forced refspec", func(t *testing.T) {
		r, bare := setup(t)
		g(t, r, "config", "remote.origin.push", "+refs/heads/*:refs/heads/*")
		before := remoteRefs(t, bare)
		var rej *PushRejectedError
		if _, err := r.Push(ctx); !errors.As(err, &rej) {
			t.Errorf("err = %v", err)
		}
		if got := remoteRefs(t, bare); got != before {
			t.Errorf("remote changed:\n%s", got)
		}
	})

	t.Run("matching sends only the current branch", func(t *testing.T) {
		r, bare := pushedRepo(t)
		g(t, r, "branch", "side")
		g(t, r, "push", "-q", "origin", "side")
		side := g(t, bare, "rev-parse", "side")
		g(t, r, "switch", "-q", "side")
		commit(t, r, "s.txt", "s", "side work")
		g(t, r, "switch", "-q", "main")
		g(t, r, "config", "push.default", "matching")
		commit(t, r, "b.txt", "2", "second")
		if got, err := r.Push(ctx); err != nil || got != "pushed 1 commit to origin/main" {
			t.Errorf("%q, %v", got, err)
		}
		if g(t, bare, "rev-parse", "side") != side {
			t.Error("another branch was pushed")
		}
	})
}

func TestPushDestination(t *testing.T) {
	ctx := context.Background()
	r, bare := pushedRepo(t)
	g(t, r, "switch", "-q", "-c", "topic", "--track", "origin/main")
	commit(t, r, "t.txt", "t", "topic work")
	before := remoteRefs(t, bare)
	if _, err := r.Push(ctx); err == nil || !strings.Contains(err.Error(), "another name") {
		t.Errorf("simple: %v", err)
	}
	g(t, r, "config", "push.default", "nothing")
	if _, err := r.Push(ctx); err == nil {
		t.Error("nothing: want error")
	}
	if got := remoteRefs(t, bare); got != before {
		t.Errorf("remote changed:\n%s", got)
	}
	g(t, r, "config", "push.default", "upstream")
	if got, err := r.Push(ctx); err != nil || got != "pushed 1 commit to origin/main" {
		t.Errorf("upstream: %q, %v", got, err)
	}
	g(t, r, "config", "remote.origin.push", "refs/heads/*:refs/for/*")
	commit(t, r, "u.txt", "u", "for review")
	if _, err := r.Push(ctx); err != nil {
		t.Fatalf("refspec: %v", err)
	}
	if !strings.Contains(remoteRefs(t, bare), "refs/for/topic ") {
		t.Errorf("refspec destination ignored:\n%s", remoteRefs(t, bare))
	}
}

func TestPushPartlyRejected(t *testing.T) {
	ctx := context.Background()
	r, bare := pushedRepo(t)
	refuses := addNamedRemote(t, r, "second")
	g(t, r, "remote", "remove", "second")
	write(t, refuses, "hooks/pre-receive", "#!/bin/sh\nexit 1\n")
	chmodX(t, refuses, "hooks/pre-receive")
	g(t, refuses, "config", "core.hooksPath", "hooks")
	g(t, r, "config", "--add", "remote.origin.pushurl", bare.Dir)
	g(t, r, "config", "--add", "remote.origin.pushurl", refuses.Dir)
	commit(t, r, "b.txt", "2", "second")

	_, err := r.Push(ctx)
	var rej *PushRejectedError
	if !errors.As(err, &rej) || !rej.Partial || rej.Upstream != "" || !strings.Contains(err.Error(), "partly") {
		t.Errorf("err = %v", err)
	}
}

func TestPushSummaryWithTags(t *testing.T) {
	ctx := context.Background()
	r, _ := pushedRepo(t)
	g(t, r, "config", "push.followTags", "true")
	g(t, r, "tag", "-a", "-m", "v1", "v1")
	if got, err := r.Push(ctx); err != nil || got != "pushed 1 tag to origin" {
		t.Errorf("tag only: %q, %v", got, err)
	}
	commit(t, r, "b.txt", "2", "second")
	g(t, r, "tag", "-a", "-m", "v2", "v2")
	if got, err := r.Push(ctx); err != nil || got != "pushed 1 commit to origin/main and 1 tag" {
		t.Errorf("both: %q, %v", got, err)
	}
}

func TestPushSubmoduleGuard(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	for _, tc := range []struct {
		key, value string
		want       bool
	}{
		{"", "", false},
		{"submodule.recurse", "true", true},
		{"push.recurseSubmodules", "no", false},
		{"push.recurseSubmodules", "on-demand", true},
		{"push.recurseSubmodules", "only", true},
	} {
		if tc.key != "" {
			g(t, r, "config", tc.key, tc.value)
		}
		args := r.pushArgs(ctx, "origin", "a:b")
		if got := slices.Contains(args, "--recurse-submodules=check"); got != tc.want {
			t.Errorf("%s=%s: guard %v", tc.key, tc.value, got)
		}
	}
}
