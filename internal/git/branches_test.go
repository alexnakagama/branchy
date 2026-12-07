package git

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseTrack(t *testing.T) {
	tests := []struct {
		in            string
		ahead, behind int
		gone          bool
	}{
		{"", 0, 0, false},
		{"[ahead 1]", 1, 0, false},
		{"[behind 2]", 0, 2, false},
		{"[ahead 3, behind 4]", 3, 4, false},
		{"[gone]", 0, 0, true},
		{"[ahead x]", 0, 0, false},
	}
	for _, tt := range tests {
		a, b, gone := parseTrack(tt.in)
		if a != tt.ahead || b != tt.behind || gone != tt.gone {
			t.Errorf("parseTrack(%q) = %d,%d,%v", tt.in, a, b, gone)
		}
	}
}

func TestParseBranches(t *testing.T) {
	rec := func(f ...string) string {
		return strings.Join(f, "\x00") + "\x00\n"
	}
	in := rec("refs/heads/main", "abc1234", "origin/main", "[ahead 1, behind 2]", "1700000000", "*", "fix: thing", "/repo") +
		rec("refs/heads/feature/x", "def5678", "", "", "1700000100", " ", "subject \x1f with \x1e separators", "/wt/a b\nc") +
		rec("refs/heads/old", "0000000", "origin/old", "[gone]", "1700000200", " ", "", "") +
		rec("refs/remotes/origin/HEAD", "abc1234", "", "", "1700000000", " ", "x", "") +
		rec("refs/remotes/origin/main", "abc1234", "", "", "1700000000", " ", "x", "") +
		rec("refs/remotes/my/remote/feat/y", "abc1234", "", "", "1700000000", " ", "x", "")
	got, err := parseBranches(in, []string{"origin", "my/remote"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("got %d branches: %+v", len(got), got)
	}
	m := got[0]
	if m.Name != "main" || !m.Current || m.Ahead != 1 || m.Behind != 2 || m.Upstream != "origin/main" || m.Date.Unix() != 1700000000 {
		t.Errorf("main: %+v", m)
	}
	if got[1].Name != "feature/x" || got[1].Subject != "subject \x1f with \x1e separators" || got[1].IsRemote() {
		t.Errorf("feature/x: %+v", got[1])
	}
	if m.Worktree != "/repo" || m.Elsewhere() {
		t.Errorf("the current branch is not elsewhere: %+v", m)
	}
	if got[1].Worktree != "/wt/a b\nc" || !got[1].Elsewhere() {
		t.Errorf("elsewhere: %+v", got[1])
	}
	if got[2].Worktree != "" || got[2].Elsewhere() {
		t.Errorf("no worktree: %+v", got[2])
	}
	if !got[2].Gone {
		t.Errorf("old should be gone: %+v", got[2])
	}
	if o := got[3]; o.Name != "origin/main" || o.Remote != "origin" || o.Short != "main" || !o.IsRemote() {
		t.Errorf("origin/main: %+v", o)
	}
	if o := got[4]; o.Remote != "my/remote" || o.Short != "feat/y" {
		t.Errorf("nested remote: %+v", o)
	}
}

func TestParseBranchesEdge(t *testing.T) {
	if got, err := parseBranches("", nil); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
	for _, bad := range []string{"only\x00two\x00", "a\x00b\x00c\x00d\x00e\x00f\x00g\x00h\x00i", "x\x00"} {
		if _, err := parseBranches(bad, nil); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestListBranchesIntegration(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)

	// Empty repo: no branches, unborn current branch, no commits.
	if got, err := r.ListBranches(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty repo: %v %v", got, err)
	}
	if name, det, err := r.CurrentBranch(ctx); err != nil || name != "main" || det {
		t.Fatalf("unborn: %q %v %v", name, det, err)
	}
	if has, err := r.HasCommits(ctx); err != nil || has {
		t.Fatalf("HasCommits on empty: %v %v", has, err)
	}

	commit(t, r, "a.txt", "1", "first")
	remote := addRemote(t, r)
	_ = remote
	g(t, r, "push", "-q", "-u", "origin", "main")
	commit(t, r, "a.txt", "2", "second")
	g(t, r, "branch", "feature/x")

	got, err := r.ListBranches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range got {
		names = append(names, b.Name)
	}
	if want := []string{"feature/x", "main", "origin/main"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for _, b := range got {
		if b.Name == "main" && (!b.Current || b.Ahead != 1 || b.Upstream != "origin/main" || b.Subject != "second") {
			t.Errorf("main: %+v", b)
		}
	}
	if has, _ := r.HasCommits(ctx); !has {
		t.Error("HasCommits should be true")
	}

	wt := filepath.Join(t.TempDir(), "wt")
	g(t, r, "worktree", "add", "-q", "--", wt, "feature/x")
	got, err = r.ListBranches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range got {
		switch b.Name {
		case "feature/x":
			if !b.Elsewhere() || !sameDir(b.Worktree, wt) {
				t.Errorf("feature/x: %+v", b)
			}
		case "main":
			if b.Elsewhere() || b.Worktree == "" {
				t.Errorf("main: %+v", b)
			}
		default:
			if b.Worktree != "" {
				t.Errorf("%s: %+v", b.Name, b)
			}
		}
	}

	g(t, r, "checkout", "-q", "--detach")
	if name, det, err := r.CurrentBranch(ctx); err != nil || name != "" || !det {
		t.Errorf("detached: %q %v %v", name, det, err)
	}
}
