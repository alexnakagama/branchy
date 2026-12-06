package git

import (
	"context"
	"strings"
	"testing"
)

func TestParseCommits(t *testing.T) {
	in := "aaaa\x00abc\x00Ada\x001700000000\x00subject\x00\nbbbb\x00def\x00Bo\x1fb\x1e\x001700000100\x00a\x1fb\x1e\x00\n"
	got, err := parseCommits(in)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	if got[0].Short != "abc" || got[0].Author != "Ada" || got[0].Date.Unix() != 1700000000 {
		t.Errorf("%+v", got[0])
	}
	if got[1].Subject != "a\x1fb\x1e" || got[1].Author != "Bo\x1fb\x1e" {
		t.Errorf("subject with separator: %q", got[1].Subject)
	}
	if got, err := parseCommits(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
	for _, bad := range []string{"a\x00b\x00", "a\x00b\x00c\x00notanumber\x00d\x00"} {
		if _, err := parseCommits(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestListCommitsAndShow(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	g(t, r, "switch", "-q", "-c", "feature")
	commit(t, r, "b.txt", "2", "second")
	commit(t, r, "c.txt", "3", "third")

	all, err := r.ListCommits(ctx, "HEAD", 0)
	if err != nil || len(all) != 3 || all[0].Subject != "third" || all[0].Author != "Test" {
		t.Fatalf("HEAD: %+v %v", all, err)
	}
	ahead, err := r.ListCommits(ctx, "main..feature", 10)
	if err != nil || len(ahead) != 2 {
		t.Fatalf("range: %+v %v", ahead, err)
	}
	if one, _ := r.ListCommits(ctx, "HEAD", 1); len(one) != 1 {
		t.Errorf("limit: %d", len(one))
	}
	if _, err := r.ListCommits(ctx, "--output=/tmp/x", 1); err == nil {
		t.Error("flag-like revision must not be accepted as an option")
	}
	if _, err := r.ListCommits(ctx, "", 1); err == nil {
		t.Error("empty rev: want error")
	}

	out, err := r.Show(ctx, all[0].Hash, true)
	if err != nil || !strings.Contains(out, "c.txt") || !strings.Contains(out, "third") {
		t.Errorf("show: %v\n%s", err, out)
	}
	stat, err := r.Show(ctx, all[0].Hash, false)
	if err != nil || !strings.Contains(stat, "c.txt") || strings.Contains(stat, "@@") {
		t.Errorf("stat-only show: %v\n%s", err, stat)
	}
	for _, bad := range []string{"", "--help", "HEAD", "abc;rm", "ZZZZ"} {
		if _, err := r.Show(ctx, bad, true); err == nil {
			t.Errorf("Show(%q): want error", bad)
		}
	}
	if msg, err := r.LastMessage(ctx); err != nil || msg != "third" {
		t.Errorf("LastMessage = %q, %v", msg, err)
	}
}
