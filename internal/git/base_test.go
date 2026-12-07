package git

import (
	"context"
	"errors"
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
