package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFixupSteps(t *testing.T) {
	scan := fakeScan() // a b c, c being the fixup! commit
	scan.Commits = append(scan.Commits, Commit{Hash: fakeHash('d')})
	for target, want := range map[byte]string{
		'a': "pa fd pb pc",
		'b': "pa pb fd pc",
		'c': "pa pb pc fd",
	} {
		got, err := fixupSteps(scan, fakeHash(target))
		if err != nil || !slices.Equal(got, plan(want)) {
			t.Errorf("target %c: %v, %v; want %s", target, got, err, want)
			continue
		}
		if err := scan.Validate(got); err != nil {
			t.Errorf("target %c: invalid plan: %v", target, err)
		}
	}
	for _, target := range []string{fakeHash('e'), fakeHash('d'), ""} {
		if _, err := fixupSteps(scan, target); err == nil {
			t.Errorf("target %q accepted", target)
		}
	}
}

// stage writes a file and stages it.
func stage(t *testing.T, r Runner, name, content string) {
	t.Helper()
	write(t, r, name, content)
	g(t, r, "add", "--", name)
}

func scanFixup(t *testing.T, r Runner) RebaseScan {
	t.Helper()
	s, err := r.FixupScan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func hook(t *testing.T, r Runner, name, script string) {
	t.Helper()
	p := filepath.Join(r.Dir, ".git", "hooks", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestFixup(t *testing.T) {
	for name, at := range map[string]int{"first": 0, "middle": 1, "tip": 2} {
		t.Run(name, func(t *testing.T) {
			r := featureRepo(t, "one", "#2 two\n\n# a body line", "three")
			file := "f" + string(rune('0'+at))
			stage(t, r, file, "fixed\n")
			write(t, r, "untracked", "u\n")
			s := scanFixup(t, r)
			if !slices.Equal(s.Staged, []string{file}) {
				t.Fatalf("staged = %q", s.Staged)
			}

			if err := r.Fixup(context.Background(), s, s.Commits[at].Hash); err != nil {
				t.Fatal(err)
			}
			if got := ownSubjects(t, r); !slices.Equal(got, []string{"one", "#2 two", "three"}) {
				t.Fatalf("subjects = %q", got)
			}
			rev := []string{"HEAD~2", "HEAD~1", "HEAD"}[at]
			if got := g(t, r, "show", rev+":"+file); got != "fixed\n" {
				t.Errorf("%s:%s = %q", rev, file, got)
			}
			if got := message(t, r, "HEAD~1"); got != "#2 two\n\n# a body line" {
				t.Errorf("message = %q", got)
			}
			if st := g(t, r, "status", "--porcelain"); st != "?? untracked\n" {
				t.Errorf("status = %q", st)
			}
			if inProgress(t, r) != OpNone || rebaseFilesExist(t, r) {
				t.Error("rebase left state behind")
			}
		})
	}
}

func TestFixupRefusedChangesNothing(t *testing.T) {
	tests := []struct {
		name, want string
		// setup runs after the scan; it may return another target.
		setup func(t *testing.T, r Runner, s *RebaseScan) string
	}{
		{"nothing staged", "nothing staged", nil},
		{"index changed", "staged changes changed", func(t *testing.T, r Runner, _ *RebaseScan) string {
			stage(t, r, "secrets", "s\n")
			return ""
		}},
		{"unstaged changes", "unstaged changes in f1", func(t *testing.T, r Runner, _ *RebaseScan) string {
			write(t, r, "f1", "y\n")
			return ""
		}},
		{"stale head", ErrPreviewStale.Error(), func(t *testing.T, r Runner, _ *RebaseScan) string {
			commit(t, r, "later", "l\n", "later")
			stage(t, r, "f0", "x\n")
			return ""
		}},
		{"target not on the branch", "not on the branch", func(t *testing.T, r Runner, _ *RebaseScan) string {
			stage(t, r, "f0", "x\n")
			return revParse(t, r, "main")
		}},
		{"option as target", "not on the branch", func(t *testing.T, r Runner, _ *RebaseScan) string {
			stage(t, r, "f0", "x\n")
			return "--all"
		}},
		{"range full", "at most", func(t *testing.T, r Runner, s *RebaseScan) string {
			stage(t, r, "f0", "x\n")
			for len(s.Commits) < maxRebaseCommits {
				s.Commits = append(s.Commits, s.Commits[0])
			}
			return ""
		}},
		{"commit hook rejects", "hook says no", func(t *testing.T, r Runner, _ *RebaseScan) string {
			stage(t, r, "f0", "x\n")
			hook(t, r, "pre-commit", "echo hook says no >&2; exit 1")
			return ""
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := featureRepo(t, "one", "two")
			if tc.setup != nil {
				stage(t, r, "f0", "x\n")
			}
			s := scanFixup(t, r)
			target := s.Commits[0].Hash
			if tc.setup != nil {
				if other := tc.setup(t, r, &s); other != "" {
					target = other
				}
			}
			head, status := revParse(t, r, "HEAD"), g(t, r, "status", "--porcelain")

			err := r.Fixup(context.Background(), s, target)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if revParse(t, r, "HEAD") != head || g(t, r, "status", "--porcelain") != status {
				t.Error("the refusal changed the repository")
			}
		})
	}
}

func TestFixupRebaseRefusedKeepsCommit(t *testing.T) {
	r := featureRepo(t, "one", "two")
	stage(t, r, "f0", "x\n")
	s := scanFixup(t, r)
	hook(t, r, "pre-rebase", "echo not now >&2; exit 1")

	err := r.Fixup(context.Background(), s, s.Commits[0].Hash)
	if err == nil || !strings.Contains(err.Error(), "left on the branch") || !strings.Contains(err.Error(), "not now") {
		t.Fatalf("err = %v", err)
	}
	var stopped *RebaseStoppedError
	if errors.As(err, &stopped) || inProgress(t, r) != OpNone {
		t.Fatal("reported as stopped")
	}
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"one", "two", "fixup! one"}) {
		t.Errorf("subjects = %q", got)
	}
}

func TestFixupHookAddsCommit(t *testing.T) {
	r := featureRepo(t, "one", "two")
	stage(t, r, "f0", "x\n")
	s := scanFixup(t, r)
	hook(t, r, "post-commit", `test -e .git/once || { : >.git/once; git commit -q --allow-empty -m extra; }`)

	err := r.Fixup(context.Background(), s, s.Commits[0].Hash)
	if !errors.Is(err, ErrPreviewStale) {
		t.Fatalf("err = %v", err)
	}
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"one", "two", "fixup! one", "extra"}) {
		t.Errorf("subjects = %q", got)
	}
}

func TestFixupConflict(t *testing.T) {
	ctx := context.Background()
	r := featureRepo(t, "one")
	commit(t, r, "c.txt", "1\n", "#add c")
	commit(t, r, "c.txt", "2\n", "change c")
	stage(t, r, "c.txt", "3\n") // depends on "change c"
	s := scanFixup(t, r)

	err := r.Fixup(ctx, s, s.Commits[1].Hash)
	var stopped *RebaseStoppedError
	if !errors.As(err, &stopped) || inProgress(t, r) != OpRebase {
		t.Fatalf("err = %v, op = %q", err, inProgress(t, r))
	}
	stage(t, r, "c.txt", "3\n")
	// "change c" then conflicts in turn.
	if err := r.Continue(ctx, OpRebase); err == nil {
		t.Fatal("expected the next commit to conflict")
	}
	stage(t, r, "c.txt", "4\n")
	if err := r.Continue(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if got := ownSubjects(t, r); !slices.Equal(got, []string{"one", "#add c", "change c"}) {
		t.Errorf("subjects = %q", got)
	}
	if inProgress(t, r) != OpNone || rebaseFilesExist(t, r) {
		t.Error("rebase left state behind")
	}
}

func TestFixupCommitKilledAfterCommitting(t *testing.T) {
	r := featureRepo(t, "one")
	stage(t, r, "f0", "x\n")
	s := scanFixup(t, r)
	hook(t, r, "post-commit", "sleep 10")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := r.Fixup(ctx, s, s.Head)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "left on the branch") {
		t.Fatalf("err = %v", err)
	}
}

func TestFixupEmptiesTarget(t *testing.T) {
	for name, at := range map[string]int{"middle": 0, "tip": 1} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			r := featureRepo(t, "one", "two")
			g(t, r, "rm", "-q", "f"+string(rune('0'+at)))
			s := scanFixup(t, r)
			err := r.Fixup(ctx, s, s.Commits[at].Hash)
			var stopped *RebaseStoppedError
			if !errors.As(err, &stopped) || !strings.Contains(err.Error(), "empties the commit") {
				t.Fatalf("err = %v", err)
			}
			if err := r.Abort(ctx, OpRebase); err != nil {
				t.Fatal(err)
			}
		})
	}
}
