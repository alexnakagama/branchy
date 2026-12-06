package git

import (
	"context"
	"strings"
	"testing"
)

func TestParseStatus(t *testing.T) {
	z := func(recs ...string) string { return strings.Join(recs, "\x00") + "\x00" }
	h := "1 .M N... 100644 100644 100644 aaaa bbbb "
	tests := []struct {
		name  string
		in    string
		check func(t *testing.T, st Status)
	}{
		{"empty", "", func(t *testing.T, st Status) {
			if len(st.Files) != 0 {
				t.Error("want no files")
			}
		}},
		{"initial repo", z("# branch.oid (initial)", "# branch.head main", "? new.txt"), func(t *testing.T, st Status) {
			if !st.Initial || st.Branch != "main" || len(st.Files) != 1 || !st.Files[0].Untracked() {
				t.Errorf("%+v", st)
			}
		}},
		{"detached", z("# branch.oid abc", "# branch.head (detached)"), func(t *testing.T, st Status) {
			if !st.Detached || st.Branch != "" || st.Initial {
				t.Errorf("%+v", st)
			}
		}},
		{"upstream ahead behind", z("# branch.oid abc", "# branch.head main", "# branch.upstream origin/main", "# branch.ab +2 -3"), func(t *testing.T, st Status) {
			if st.Upstream != "origin/main" || st.Ahead != 2 || st.Behind != 3 {
				t.Errorf("%+v", st)
			}
		}},
		{"path with spaces and newline", z(h+"my file\nname.txt", "? other file.txt"), func(t *testing.T, st Status) {
			if st.Files[0].Path != "my file\nname.txt" || st.Files[1].Path != "other file.txt" {
				t.Errorf("%+v", st.Files)
			}
		}},
		{"staged and unstaged", z("1 MM N... 100644 100644 100644 aaaa bbbb a.go"), func(t *testing.T, st Status) {
			f := st.Files[0]
			if !f.Staged() || !f.Unstaged() || f.Untracked() || f.Conflict {
				t.Errorf("%+v", f)
			}
		}},
		{"rename", z("2 R. N... 100644 100644 100644 aaaa bbbb R100 new name.txt", "old name.txt"), func(t *testing.T, st Status) {
			f := st.Files[0]
			if f.Path != "new name.txt" || f.OrigPath != "old name.txt" || f.X != 'R' || len(st.Files) != 1 {
				t.Errorf("%+v", st.Files)
			}
		}},
		{"unmerged", z("u UU N... 100644 100644 100644 100644 a b c conflict.txt"), func(t *testing.T, st Status) {
			if !st.HasConflict || !st.Files[0].Conflict || st.Files[0].Staged() || st.Files[0].Unstaged() {
				t.Errorf("%+v", st)
			}
		}},
		{"ignored skipped", z("! ignored.log"), func(t *testing.T, st Status) {
			if len(st.Files) != 0 {
				t.Error("ignored should be skipped")
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, err := parseStatus(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, st)
		})
	}
}

func TestParseStatusErrors(t *testing.T) {
	for _, bad := range []string{
		"1 .M short\x00",
		"2 R. N... 100644 100644 100644 aaaa bbbb R100 new\x00", // missing orig path
		"u UU too short\x00",
		"?\x00",
		"# branch.ab +x -y\x00",
		"Z weird\x00",
	} {
		if _, err := parseStatus(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestStatusAndDiffIntegration(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	st, err := r.Status(ctx)
	if err != nil || !st.Initial || st.Branch != "main" {
		t.Fatalf("initial: %+v %v", st, err)
	}

	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "one\ntwo\n")
	write(t, r, "new dir/b file.txt", "hello\n")
	g(t, r, "mv", "a.txt", "renamed.txt")

	st, err = r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]FileChange{}
	for _, f := range st.Files {
		got[f.Path] = f
	}
	if f := got["renamed.txt"]; !f.Staged() || !f.Unstaged() {
		t.Errorf("renamed.txt: %+v", f)
	}
	if f := got["a.txt"]; f.X != 'D' {
		t.Errorf("a.txt (--no-renames shows delete): %+v", f)
	}
	nf := got["new dir/b file.txt"]
	if !nf.Untracked() {
		t.Fatalf("untracked not listed per-file: %+v", st.Files)
	}

	d, err := r.FileDiff(ctx, nf, false)
	if err != nil || !strings.Contains(d, "+hello") {
		t.Errorf("untracked diff: %v\n%s", err, d)
	}
	d, err = r.FileDiff(ctx, got["renamed.txt"], false)
	if err != nil || !strings.Contains(d, "+two") {
		t.Errorf("unstaged diff: %v\n%s", err, d)
	}
	d, err = r.FileDiff(ctx, got["a.txt"], true)
	if err != nil || !strings.Contains(d, "-one") {
		t.Errorf("staged diff: %v\n%s", err, d)
	}
}

func TestInProgressAndConflict(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "f.txt", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "other")
	commit(t, r, "f.txt", "other\n", "other change")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "f.txt", "main\n", "main change")

	if op, err := r.InProgress(ctx); err != nil || op != OpNone {
		t.Fatalf("clean: %q %v", op, err)
	}
	other := Branch{Name: "other", Ref: "refs/heads/other"}
	err := r.Merge(ctx, other, preview(t, r, other))
	if err == nil {
		t.Fatal("merge should conflict")
	}
	if strings.Contains(err.Error(), "exit status") {
		t.Errorf("conflict error should carry git's message, got %v", err)
	}
	if op, _ := r.InProgress(ctx); op != OpMerge {
		t.Errorf("want merge in progress, got %q", op)
	}
	st, _ := r.Status(ctx)
	if !st.HasConflict {
		t.Error("conflict not detected")
	}
	if err := r.Abort(ctx, OpMerge); err != nil {
		t.Fatal(err)
	}
	if op, _ := r.InProgress(ctx); op != OpNone {
		t.Errorf("after abort: %q", op)
	}

	if err := r.Rebase(ctx, other, preview(t, r, other)); err == nil {
		t.Fatal("rebase should conflict")
	}
	if op, _ := r.InProgress(ctx); op != OpRebase {
		t.Errorf("want rebase in progress, got %q", op)
	}
	if err := r.Abort(ctx, OpRebase); err != nil {
		t.Fatal(err)
	}
	if err := r.Abort(ctx, OpNone); err == nil {
		t.Error("abort with nothing in progress: want error")
	}
}

func TestInProgressOtherOperations(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "f.txt", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "other")
	commit(t, r, "f.txt", "other\n", "other change")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "f.txt", "main\n", "main change")

	// cherry-pick conflict
	if _, err := r.Run(ctx, nil, "cherry-pick", "other"); err == nil {
		t.Fatal("cherry-pick should conflict")
	}
	if op, _ := r.InProgress(ctx); op != OpCherryPick {
		t.Errorf("want cherry-pick, got %q", op)
	}
	if err := r.Abort(ctx, OpCherryPick); err != nil {
		t.Fatal(err)
	}
	// revert conflict
	if _, err := r.Run(ctx, nil, "revert", "--no-edit", "HEAD~1"); err == nil {
		t.Fatal("revert should conflict")
	}
	if op, _ := r.InProgress(ctx); op != OpRevert {
		t.Errorf("want revert, got %q", op)
	}
	if err := r.Abort(ctx, OpRevert); err != nil {
		t.Fatal(err)
	}
	// git am with a patch that can't apply
	patch := g(t, r, "format-patch", "--stdout", "-1", "other")
	g(t, r, "reset", "-q", "--hard", "HEAD~1")
	commit(t, r, "f.txt", "diverged\n", "diverged")
	if _, err := r.Run(ctx, []byte(patch), "am"); err == nil {
		t.Fatal("am should fail to apply")
	}
	if op, _ := r.InProgress(ctx); op != OpAm {
		t.Errorf("want am, got %q", op)
	}
	if err := r.Abort(ctx, OpAm); err != nil {
		t.Fatal(err)
	}
	if op, _ := r.InProgress(ctx); op != OpNone {
		t.Errorf("after abort: %q", op)
	}
}
