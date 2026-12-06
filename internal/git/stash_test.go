package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseStashes(t *testing.T) {
	h1 := strings.Repeat("a", 40)
	h2 := strings.Repeat("b", 40)
	h3 := strings.Repeat("c", 40)
	h4 := strings.Repeat("d", 40)
	tests := []struct {
		name string
		out  string
		want []Stash // Hash, Branch, Message checked
	}{
		{"empty", "", nil},
		{"on branch", h1 + "\x00aaaa\x001700000000\x00On main: my work\x00", []Stash{{Hash: h1, Branch: "main", Message: "my work"}}},
		{"wip", h1 + "\x00aaaa\x001700000000\x00WIP on feat/x: 1234abc subject here\x00", []Stash{{Hash: h1, Branch: "feat/x", Message: "1234abc subject here"}}},
		{"detached", h1 + "\x00aaaa\x001700000000\x00WIP on (no branch): 1234abc s\x00", []Stash{{Hash: h1, Branch: "(no branch)", Message: "1234abc s"}}},
		{"unknown form", h1 + "\x00aaaa\x001700000000\x00custom subject\x00", []Stash{{Hash: h1, Branch: "", Message: "custom subject"}}},
		{"message with colon", h1 + "\x00aaaa\x001700000000\x00On main: fix: thing\x00", []Stash{{Hash: h1, Branch: "main", Message: "fix: thing"}}},
		{"unicode", h1 + "\x00aaaa\x001700000000\x00On ramă: ünï 日本\x00", []Stash{{Hash: h1, Branch: "ramă", Message: "ünï 日本"}}},
		{"several", h1 + "\x00aaaa\x001700000001\x00On a: one\x00\n" + h2 + "\x00bbbb\x001700000000\x00On b: two\x00\n" + h3 + "\x00cccc\x001\x00On c: three\x00\n" + h4 + "\x00dddd\x001\x00x\x00",
			[]Stash{{Hash: h1, Branch: "a", Message: "one"}, {Hash: h2, Branch: "b", Message: "two"}, {Hash: h3, Branch: "c", Message: "three"}, {Hash: h4, Message: "x"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseStashes(tc.out)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %d stashes, want %d", len(got), len(tc.want))
			}
			for i, w := range tc.want {
				if got[i].Hash != w.Hash || got[i].Branch != w.Branch || got[i].Message != w.Message {
					t.Errorf("stash %d = %+v, want %+v", i, got[i], w)
				}
			}
		})
	}
}

func TestParseStashesErrors(t *testing.T) {
	for name, out := range map[string]string{
		"truncated":  "abc\x00abc\x00170",
		"bad date":   strings.Repeat("a", 40) + "\x00aaaa\x00nope\x00On x: y\x00",
		"bad fields": "a\x00b\x00",
	} {
		if _, err := parseStashes(out); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestStashSubjectCannotShiftFields(t *testing.T) {
	// A subject can't contain NUL, so a hostile message stays inside its field.
	h := strings.Repeat("a", 40)
	got, err := parseStashes(h + "\x00aaaa\x001\x00On x: \x1b[2J\n" + h + "\x00\x00")
	if err == nil && len(got) == 1 && !strings.Contains(got[0].Message, "\x1b") {
		t.Error("control characters must be preserved for the UI to sanitize")
	}
}

func TestValidateStashMessage(t *testing.T) {
	ok := []string{"", "wip", "-leading dash", "日本語 ok", strings.Repeat("x", MaxStashMessage)}
	for _, m := range ok {
		if err := ValidateStashMessage(m); err != nil {
			t.Errorf("%q: %v", m, err)
		}
	}
	bad := []string{"a\nb", "a\x1b[2J", "tab\there", "nul\x00", strings.Repeat("x", MaxStashMessage+1), "\u0085"}
	for _, m := range bad {
		if err := ValidateStashMessage(m); err == nil {
			t.Errorf("%q should be rejected", m)
		}
	}
}

func stashes(t *testing.T, r Runner) []Stash {
	t.Helper()
	s, err := r.ListStashes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStashPushListApplyPopDrop(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "one\n", "first")

	if got := stashes(t, r); len(got) != 0 {
		t.Fatalf("fresh repo has stashes: %v", got)
	}

	write(t, r, "a.txt", "two\n")
	if err := r.StashPush(ctx, "my message"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "one\n" {
		t.Errorf("work tree not cleaned: %q", b)
	}
	list := stashes(t, r)
	if len(list) != 1 || list[0].Message != "my message" || list[0].Branch != "main" {
		t.Fatalf("list = %+v", list)
	}

	// apply keeps the stash
	if err := r.StashApply(ctx, list[0].Hash); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "two\n" {
		t.Errorf("apply did not restore: %q", b)
	}
	if len(stashes(t, r)) != 1 {
		t.Error("apply must keep the stash")
	}

	// pop on a clean tree drops it
	g(t, r, "checkout", "--", "a.txt")
	if err := r.StashPop(ctx, list[0].Hash); err != nil {
		t.Fatal(err)
	}
	if len(stashes(t, r)) != 0 {
		t.Error("pop must drop the stash")
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "two\n" {
		t.Errorf("pop did not restore: %q", b)
	}

	// drop
	g(t, r, "stash", "push", "-q")
	list = stashes(t, r)
	if err := r.StashDrop(ctx, list[0].Hash); err != nil {
		t.Fatal(err)
	}
	if len(stashes(t, r)) != 0 {
		t.Error("drop must remove the stash")
	}
}

func TestStashIncludesUntrackedAndRestoresIndex(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "new.txt", "untracked\n")
	write(t, r, "ignored.log", "x\n")
	write(t, r, ".gitignore", "*.log\n")
	write(t, r, "a.txt", "staged\n")
	g(t, r, "add", "a.txt")

	if err := r.StashPush(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "new.txt")); !os.IsNotExist(err) {
		t.Error("untracked file should be stashed")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "ignored.log")); err != nil {
		t.Error("ignored file must stay")
	}

	s := stashes(t, r)[0]
	show, err := r.StashShow(ctx, s.Hash)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"+staged", "Untracked files (2)", "  new.txt", "  .gitignore"} {
		if !strings.Contains(show, want) {
			t.Errorf("show missing %q:\n%s", want, show)
		}
	}
	if strings.Contains(show, "ignored.log") {
		t.Error("ignored files must not be listed")
	}

	if err := r.StashPop(ctx, s.Hash); err != nil {
		t.Fatal(err)
	}
	if st := g(t, r, "status", "--porcelain"); !strings.Contains(st, "M  a.txt") {
		t.Errorf("--index should restore staged state: %q", st)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "new.txt")); string(b) != "untracked\n" {
		t.Error("untracked file not restored")
	}
}

func TestStashShowWithoutUntracked(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "two\n")
	if err := r.StashPush(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	show, err := r.StashShow(context.Background(), stashes(t, r)[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(show, "+two") || strings.Contains(show, "Untracked") {
		t.Errorf("show = %q", show)
	}
}

func TestStashNothingToStash(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "one\n", "first")
	err := r.StashPush(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "nothing to stash") {
		t.Errorf("err = %v", err)
	}
	// Also when older stashes exist.
	write(t, r, "a.txt", "two\n")
	if err := r.StashPush(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if err := r.StashPush(context.Background(), ""); err == nil {
		t.Error("second push with a clean tree must report nothing to stash")
	}
	if len(stashes(t, r)) != 1 {
		t.Error("no extra stash expected")
	}
}

func TestStashUnbornRepo(t *testing.T) {
	r := newRepo(t)
	write(t, r, "a.txt", "x\n")
	err := r.StashPush(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "at least one commit") {
		t.Errorf("err = %v", err)
	}
}

func TestStashMessageStartingWithDash(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "two\n")
	if err := r.StashPush(context.Background(), "--keep-index"); err != nil {
		t.Fatal(err)
	}
	if s := stashes(t, r); len(s) != 1 || s[0].Message != "--keep-index" {
		t.Errorf("stashes = %+v", s)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "one\n" {
		t.Error("the message must not be parsed as an option")
	}
}

func TestStashRejectsBadMessage(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "two\n")
	if err := r.StashPush(context.Background(), "a\nb"); err == nil {
		t.Error("multi-line message must be refused")
	}
	if len(stashes(t, r)) != 0 {
		t.Error("nothing may be stashed on a refused message")
	}
}

func TestStashStaleHashIsRefused(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "two\n")
	if err := r.StashPush(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	old := stashes(t, r)[0].Hash
	write(t, r, "a.txt", "three\n")
	if err := r.StashPush(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	// "old" moved from stash@{0} to stash@{1}; dropping by hash must hit it, not "new".
	if err := r.StashDrop(ctx, old); err != nil {
		t.Fatal(err)
	}
	if s := stashes(t, r); len(s) != 1 || s[0].Message != "new" {
		t.Fatalf("wrong stash dropped: %+v", s)
	}
	// Now it is gone: every action must refuse and change nothing.
	for name, fn := range map[string]func() error{
		"apply": func() error { return r.StashApply(ctx, old) },
		"pop":   func() error { return r.StashPop(ctx, old) },
		"drop":  func() error { return r.StashDrop(ctx, old) },
	} {
		if err := fn(); !errors.Is(err, ErrStashChanged) {
			t.Errorf("%s of a gone stash: err = %v", name, err)
		}
	}
	if len(stashes(t, r)) != 1 {
		t.Error("a refused action must not touch other stashes")
	}
}

func TestStashRejectsUnsafeHashes(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "two\n")
	ctx := context.Background()
	if err := r.StashPush(ctx, ""); err != nil {
		t.Fatal(err)
	}
	full := stashes(t, r)[0].Hash
	for _, h := range []string{"", "--all", "stash@{0}", "HEAD", "-h", "zzzz", full + "; rm", full[:8]} {
		for name, fn := range map[string]func() error{
			"apply": func() error { return r.StashApply(ctx, h) },
			"pop":   func() error { return r.StashPop(ctx, h) },
			"drop":  func() error { return r.StashDrop(ctx, h) },
			"show":  func() error { _, err := r.StashShow(ctx, h); return err },
		} {
			if name == "show" && h == full[:8] {
				continue // show only needs a valid object name
			}
			if err := fn(); err == nil {
				t.Errorf("%s(%q) should fail", name, h)
			}
		}
	}
	if len(stashes(t, r)) != 1 {
		t.Error("an unsafe hash must not change the stash list")
	}
}

func TestStashPopConflictKeepsStash(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "stashed\n")
	if err := r.StashPush(ctx, ""); err != nil {
		t.Fatal(err)
	}
	commit(t, r, "a.txt", "committed\n", "conflicting change")
	h := stashes(t, r)[0].Hash

	if err := r.StashPop(ctx, h); err == nil {
		t.Fatal("pop must fail on a conflict")
	}
	if len(stashes(t, r)) != 1 {
		t.Error("a conflicted pop must keep the stash")
	}
	st, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.HasConflict {
		t.Error("the conflict should show in status")
	}
}

func TestStashApplyRefusesWhenIndexCannotBeRestored(t *testing.T) {
	// No silent retry without --index: git's refusal is returned.
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "a.txt", "two\n")
	g(t, r, "add", "a.txt")
	if err := r.StashPush(ctx, ""); err != nil {
		t.Fatal(err)
	}
	h := stashes(t, r)[0].Hash
	write(t, r, "a.txt", "dirty\n") // blocks apply
	if err := r.StashApply(ctx, h); err == nil {
		t.Fatal("apply over conflicting local changes must fail")
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "dirty\n" {
		t.Errorf("local changes were touched: %q", b)
	}
}

func TestStashPushRemovesUntrackedWithLiteralPathspecs(t *testing.T) {
	// Regression: the runner sets GIT_LITERAL_PATHSPECS=1, under which
	// `stash -u` keeps the untracked files in the work tree.
	r := newRepo(t)
	commit(t, r, "a.txt", "one\n", "first")
	write(t, r, "only-untracked.txt", "x\n")
	if err := r.StashPush(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "only-untracked.txt")); !os.IsNotExist(err) {
		t.Error("untracked file must leave the work tree")
	}
}
