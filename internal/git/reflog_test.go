package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	hA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	hB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestParseReflogFixtures(t *testing.T) {
	out := hA + "\x00aaaaaaa\x00HEAD@{1700000100}\x00commit: add thing: now\x00" +
		"\n" + hB + "\x00bbbbbbb\x00HEAD@{1700000050}\x00checkout: moving from main to feature\x00" +
		"\n" + hA + "\x00aaaaaaa\x00HEAD@{1700000040}\x00rebase (finish): returning to refs/heads/x\x00" +
		"\n" + hB + "\x00bbbbbbb\x00HEAD@{1700000030}\x00reset: moving to HEAD~1\x00" +
		"\n" + hA + "\x00aaaaaaa\x00HEAD@{1700000020}\x00no separator here\x00" +
		"\n" + hB + "\x00bbbbbbb\x00HEAD@{1700000010}\x00commit: añadir ✓ 日本語\x00"
	got, err := parseReflog(out)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ sel, action, msg string }{
		{"HEAD@{0}", "commit", "add thing: now"},
		{"HEAD@{1}", "checkout", "moving from main to feature"},
		{"HEAD@{2}", "rebase (finish)", "returning to refs/heads/x"},
		{"HEAD@{3}", "reset", "moving to HEAD~1"},
		{"HEAD@{4}", "", "no separator here"},
		{"HEAD@{5}", "commit", "añadir ✓ 日本語"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i, w := range want {
		e := got[i]
		if e.Selector != w.sel || e.Action != w.action || e.Message != w.msg {
			t.Errorf("entry %d = %+v, want %+v", i, e, w)
		}
	}
	if got[0].Hash != hA || got[0].Short != "aaaaaaa" || !got[0].Date.Equal(time.Unix(1700000100, 0)) {
		t.Errorf("entry 0 = %+v", got[0])
	}
}

func TestParseReflogEmptyAndMalformed(t *testing.T) {
	if got, err := parseReflog(""); err != nil || len(got) != 0 {
		t.Errorf("empty = %v, %v", got, err)
	}
	for name, in := range map[string]string{
		"truncated":     hA + "\x00aaaaaaa\x00HEAD@{1}\x00commit: x",
		"bad hash":      "zz\x00zz\x00HEAD@{1}\x00commit: x\x00",
		"short hash":    "abcd\x00abcd\x00HEAD@{1}\x00commit: x\x00",
		"bad selector":  hA + "\x00aaaaaaa\x00HEAD~1\x00commit: x\x00",
		"bad time":      hA + "\x00aaaaaaa\x00HEAD@{yesterday}\x00commit: x\x00",
		"missing field": hA + "\x00aaaaaaa\x00HEAD@{1}\x00",
	} {
		if _, err := parseReflog(in); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestListReflog(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	if got, err := r.ListReflog(ctx); err != nil || len(got) != 0 {
		t.Fatalf("unborn: %v, %v", got, err)
	}
	commit(t, r, "a.txt", "1", "first: with colon")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "b.txt", "2", "second")
	g(t, r, "switch", "-q", "main")
	got, err := r.ListReflog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	if got[0].Action != "checkout" || got[0].Message != "moving from feature to main" {
		t.Errorf("newest = %+v", got[0])
	}
	if got[1].Action != "commit" || got[1].Message != "second" {
		t.Errorf("entry 1 = %+v", got[1])
	}
	if got[3].Action != "commit (initial)" || got[3].Message != "first: with colon" {
		t.Errorf("oldest = %+v", got[3])
	}
	for _, e := range got {
		if !isFullHash(e.Hash) || !strings.HasPrefix(e.Hash, e.Short) || e.Date.IsZero() {
			t.Errorf("bad entry %+v", e)
		}
	}
}

func head(t *testing.T, r Runner) string {
	t.Helper()
	return strings.TrimSpace(g(t, r, "rev-parse", "HEAD"))
}

func TestCreateBranchAt(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	old := head(t, r)
	commit(t, r, "a.txt", "2", "second")

	if err := r.CreateBranchAt(ctx, "rescue", old); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(g(t, r, "rev-parse", "refs/heads/rescue")); got != old {
		t.Errorf("rescue at %s, want %s", got, old)
	}
	if cur := strings.TrimSpace(g(t, r, "branch", "--show-current")); cur != "main" {
		t.Errorf("switched to %q", cur)
	}

	tree := strings.TrimSpace(g(t, r, "rev-parse", "HEAD^{tree}"))
	for name, c := range map[string]struct{ name, hash string }{
		"existing name": {"rescue", old},
		"bad hash":      {"x", "nothex"},
		"short hash":    {"x", old[:7]},
		"missing":       {"x", strings.Repeat("1", 40)},
		"tree":          {"x", tree},
		"option name":   {"--force", old},
		"bad name":      {"a b", old},
		"empty name":    {"", old},
	} {
		if err := r.CreateBranchAt(ctx, c.name, c.hash); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if got := strings.TrimSpace(g(t, r, "rev-parse", "refs/heads/rescue")); got != old {
		t.Errorf("rescue moved to %s", got)
	}
}

func TestResetKeep(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	commit(t, r, "a.txt", "2", "second")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "b.txt", "3", "third")
	before := head(t, r)
	// Rewrite the commit, as a rebase or amend would.
	g(t, r, "commit", "-q", "--amend", "-m", "third, reworded")
	after := head(t, r)
	if before == after {
		t.Fatal("setup: amend did not change HEAD")
	}

	// reset back to the pre-rewrite commit, with an unrelated dirty file kept
	write(t, r, "c.txt", "dirty")
	if err := r.ResetKeep(ctx, "feature", after, before); err != nil {
		t.Fatal(err)
	}
	if head(t, r) != before {
		t.Errorf("HEAD = %s, want %s", head(t, r), before)
	}
	if cur := strings.TrimSpace(g(t, r, "branch", "--show-current")); cur != "feature" {
		t.Errorf("branch = %q", cur)
	}
	if got := strings.TrimSpace(g(t, r, "status", "--porcelain")); got != "?? c.txt" {
		t.Errorf("status = %q", got)
	}
}

func TestResetKeepRefusals(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	first := head(t, r)
	commit(t, r, "a.txt", "2", "second")
	second := head(t, r)

	t.Run("overlapping dirty file", func(t *testing.T) {
		write(t, r, "a.txt", "dirty")
		defer g(t, r, "checkout", "--", "a.txt")
		if err := r.ResetKeep(ctx, "main", second, first); err == nil {
			t.Fatal("want git's refusal")
		}
		if head(t, r) != second || readTest(t, r, "a.txt") != "dirty" {
			t.Error("a refused reset changed something")
		}
	})
	t.Run("stale head", func(t *testing.T) {
		err := r.ResetKeep(ctx, "main", first, first)
		if !errors.Is(err, ErrPreviewStale) {
			t.Fatalf("err = %v, want ErrPreviewStale", err)
		}
		if head(t, r) != second {
			t.Error("HEAD moved")
		}
	})
	t.Run("other branch at the same commit", func(t *testing.T) {
		g(t, r, "branch", "twin")
		g(t, r, "switch", "-q", "twin")
		defer g(t, r, "switch", "-q", "main")
		if err := r.ResetKeep(ctx, "main", second, first); !errors.Is(err, ErrPreviewStale) {
			t.Fatalf("err = %v, want ErrPreviewStale", err)
		}
		if head(t, r) != second {
			t.Error("twin was reset")
		}
		if err := r.ResetKeep(ctx, "", second, first); err == nil {
			t.Error("an empty branch must be refused")
		}
	})
	t.Run("bad ids", func(t *testing.T) {
		for _, c := range [][2]string{{"", first}, {second, ""}, {second, "HEAD~1"}, {second, first[:7]}, {second, "--hard"}, {"nope", first}} {
			if err := r.ResetKeep(ctx, "main", c[0], c[1]); err == nil {
				t.Errorf("ResetKeep(%q, %q): want an error", c[0], c[1])
			}
		}
	})
	t.Run("missing commit", func(t *testing.T) {
		if err := r.ResetKeep(ctx, "main", second, strings.Repeat("1", 40)); err == nil {
			t.Error("want an error")
		}
	})
	t.Run("detached", func(t *testing.T) {
		g(t, r, "switch", "-q", "--detach", second)
		defer g(t, r, "switch", "-q", "main")
		if err := r.ResetKeep(ctx, "main", second, first); err == nil || !strings.Contains(err.Error(), "detached") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("operation in progress", func(t *testing.T) {
		g(t, r, "switch", "-q", "-c", "other", first)
		commit(t, r, "a.txt", "other", "other")
		g(t, r, "switch", "-q", "main")
		if _, err := r.Run(ctx, nil, "merge", "--no-edit", "other"); err == nil {
			t.Fatal("setup: merge should conflict")
		}
		defer g(t, r, "merge", "--abort")
		if err := r.ResetKeep(ctx, "main", second, first); err == nil || !strings.Contains(err.Error(), "in progress") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("unborn", func(t *testing.T) {
		u := newRepo(t)
		if err := u.ResetKeep(ctx, "main", second, first); err == nil {
			t.Error("want an error")
		}
	})
}

func readTest(t *testing.T, r Runner, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
