package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStageUnstageDiscardCommit(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)

	// Hostile names: glob chars, pathspec magic, leading dash, spaces.
	names := []string{"*.txt", ":(top)x", "-rf", "sp ace.txt", "[a]b"}
	for _, n := range names {
		write(t, r, n, "x\n")
	}
	write(t, r, "other.txt", "y\n")

	// In an empty repo: stage one, only that one is staged.
	if err := r.Stage(ctx, FileChange{Path: "*.txt", X: '?', Y: '?'}); err != nil {
		t.Fatal(err)
	}
	st, _ := r.Status(ctx)
	staged := 0
	for _, f := range st.Files {
		if f.Staged() {
			staged++
			if f.Path != "*.txt" {
				t.Errorf("glob staged extra file %q", f.Path)
			}
		}
	}
	if staged != 1 {
		t.Fatalf("staged = %d", staged)
	}

	// Unstage in an empty repo (no HEAD) works.
	if err := r.Unstage(ctx, FileChange{Path: "*.txt", X: 'A', Y: '.'}); err != nil {
		t.Fatal(err)
	}
	if st, _ = r.Status(ctx); anyStaged(st) {
		t.Fatal("still staged after unstage")
	}

	if err := r.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(ctx, "  \n", false); err == nil {
		t.Error("empty message: want error")
	}
	if err := r.Commit(ctx, "first: multi\n\nbody line; $(touch pwned) `x`\n", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "pwned")); err == nil {
		t.Fatal("commit message was interpreted by a shell")
	}
	if msg, _ := r.LastMessage(ctx); !strings.Contains(msg, "$(touch pwned)") {
		t.Errorf("message mangled: %q", msg)
	}

	// Amend changes the message without adding a commit.
	if err := r.Commit(ctx, "amended", true); err != nil {
		t.Fatal(err)
	}
	if cs, _ := r.ListCommits(ctx, "HEAD", 10); len(cs) != 1 || cs[0].Subject != "amended" {
		t.Errorf("amend: %+v", cs)
	}

	// Tracked modification: unstage + discard.
	write(t, r, "other.txt", "changed\n")
	st, _ = r.Status(ctx)
	f := findFile(st, "other.txt")
	if f.Path == "" || !f.Unstaged() {
		t.Fatalf("other.txt: %+v", st.Files)
	}
	if err := r.Stage(ctx, f); err != nil {
		t.Fatal(err)
	}
	st, _ = r.Status(ctx)
	if f = findFile(st, "other.txt"); !f.Staged() {
		t.Fatalf("not staged: %+v", f)
	}
	if err := r.Unstage(ctx, f); err != nil {
		t.Fatal(err)
	}
	st, _ = r.Status(ctx)
	f = findFile(st, "other.txt")
	if f.Staged() || !f.Unstaged() {
		t.Fatalf("unstage: %+v", f)
	}
	if err := r.Discard(ctx, f); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "other.txt")); string(b) != "y\n" {
		t.Errorf("discard did not restore: %q", b)
	}

	// Discard untracked: only the named file goes.
	write(t, r, "junk.txt", "j")
	write(t, r, "keep.txt", "k")
	if err := r.Discard(ctx, FileChange{Path: "junk.txt", X: '?', Y: '?'}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "junk.txt")); err == nil {
		t.Error("junk.txt not removed")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "keep.txt")); err != nil {
		t.Error("keep.txt was removed")
	}

	// Discard a newly added (staged) file and a staged rename.
	write(t, r, "added.txt", "a")
	g(t, r, "add", "--", "added.txt")
	if err := r.Discard(ctx, FileChange{Path: "added.txt", X: 'A', Y: '.'}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "added.txt")); err == nil {
		t.Error("added.txt not removed")
	}
	g(t, r, "mv", "--", "other.txt", "moved.txt")
	if err := r.Discard(ctx, FileChange{Path: "moved.txt", OrigPath: "other.txt", X: 'R', Y: '.'}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "other.txt")); err != nil {
		t.Error("rename source not restored")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "moved.txt")); err == nil {
		t.Error("rename target not removed")
	}
	if err := r.Discard(ctx, FileChange{Path: "x", Conflict: true}); err == nil {
		t.Error("discarding a conflicted file must be refused")
	}
}

func anyStaged(st Status) bool {
	for _, f := range st.Files {
		if f.Staged() {
			return true
		}
	}
	return false
}

func findFile(st Status, path string) FileChange {
	for _, f := range st.Files {
		if f.Path == path {
			return f
		}
	}
	return FileChange{}
}

func TestStagedChanges(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	write(t, r, "first.txt", "1\n")
	g(t, r, "add", "--", "first.txt")
	// An unborn repository already has staged changes to show.
	got, err := r.StagedChanges(ctx)
	if err != nil || len(got) != 1 || got[0] != (ChangedFile{Path: "first.txt", Added: 1}) {
		t.Fatalf("unborn: %+v, %v", got, err)
	}
	commit(t, r, "mod.txt", "a\nb\n", "base")
	commit(t, r, "old name.txt", "one\ntwo\nthree\n", "to rename")
	if got, err = r.StagedChanges(ctx); err != nil || len(got) != 0 {
		t.Fatalf("clean: %+v, %v", got, err)
	}
	write(t, r, "added.txt", "x\ny\n")
	write(t, r, "mod.txt", "a\nc\n")
	write(t, r, "bin", "\x00\x01")
	g(t, r, "mv", "old name.txt", "new name.txt")
	g(t, r, "add", "--all")
	write(t, r, "mod.txt", "unstaged\n") // not part of the commit

	got, err = r.StagedChanges(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []ChangedFile{
		{Path: "added.txt", Added: 2},
		{Path: "bin", Binary: true},
		{Path: "mod.txt", Added: 1, Deleted: 1},
		{Path: "new name.txt"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStagedChangesShowsHiddenSubmodule(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	head := strings.TrimSpace(g(t, r, "rev-parse", "HEAD"))
	// A gitlink needs no real submodule to be staged.
	g(t, r, "update-index", "--add", "--cacheinfo", "160000,"+head+",sub")
	g(t, r, "config", "diff.ignoreSubmodules", "all")
	got, err := r.StagedChanges(ctx)
	if err != nil || len(got) != 1 || got[0].Path != "sub" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestLineCountsUnborn(t *testing.T) {
	r := newRepo(t)
	write(t, r, "first.txt", "1\n2\n")
	g(t, r, "add", "--", "first.txt")
	lc, err := r.LineCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := lc.Staged["first.txt"]; got.Added != 2 || got.Deleted != 0 {
		t.Errorf("staged = %+v", got)
	}
	if len(lc.Unstaged) != 0 {
		t.Errorf("unstaged = %+v", lc.Unstaged)
	}
}

func TestLineCounts(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "mod.txt", "a\nb\nc\n", "base")
	commit(t, r, "old.txt", "one\ntwo\nthree\n", "to rename")
	write(t, r, "mod.txt", "a\nB\nc\nd\n") // staged: +2 -1
	g(t, r, "add", "--", "mod.txt")
	write(t, r, "mod.txt", "a\nB\nc\nd\ne\n") // unstaged: +1
	write(t, r, "bin", "\x00\x01")
	g(t, r, "add", "--", "bin")
	g(t, r, "mv", "old.txt", "new.txt")
	write(t, r, "untracked.txt", "u\n")

	lc, err := r.LineCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantStaged := map[string]ChangedFile{
		"mod.txt": {Path: "mod.txt", Added: 2, Deleted: 1},
		"bin":     {Path: "bin", Binary: true},
		"old.txt": {Path: "old.txt", Deleted: 3},
		"new.txt": {Path: "new.txt", Added: 3},
	}
	if len(lc.Staged) != len(wantStaged) {
		t.Errorf("staged = %+v", lc.Staged)
	}
	for k, w := range wantStaged {
		if lc.Staged[k] != w {
			t.Errorf("staged[%q] = %+v, want %+v", k, lc.Staged[k], w)
		}
	}
	if got := lc.Unstaged["mod.txt"]; got != (ChangedFile{Path: "mod.txt", Added: 1}) {
		t.Errorf("unstaged mod.txt = %+v", got)
	}
	if _, ok := lc.Unstaged["untracked.txt"]; ok || len(lc.Unstaged) != 1 {
		t.Errorf("unstaged = %+v", lc.Unstaged)
	}
}
