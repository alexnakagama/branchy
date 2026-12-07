package git

import (
	"context"
	"slices"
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
	if err != nil || !strings.Contains(out, "c.txt") || !strings.Contains(out, "@@") || strings.Contains(out, "Author") {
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

func TestParseCommitInfo(t *testing.T) {
	record := func(parents, author, refs, message, notes string) string {
		return strings.Join([]string{"aaaa1111", "aaaa", parents, author, "a@x.org", "1700000000 +0900",
			"Com", "c@x.org", "1700000100 -0330", refs, message, notes}, "\x00") + "\x00\n"
	}
	for name, tc := range map[string]struct {
		in      string
		parents int
		refs    []string
		author  string
		message string
	}{
		"root commit": {record("", "Ada", "", "first\n", ""), 0, nil, "Ada", "first"},
		"merge":       {record("bbbb cccc", "Ada", "HEAD -> refs/heads/main, tag: refs/tags/v1", "m\n", ""), 2, []string{"HEAD -> refs/heads/main", "tag: refs/tags/v1"}, "Ada", "m"},
		"empty refs":  {record("bbbb", "Ada", "", "s\n", ""), 1, nil, "Ada", "s"},
		"multi-line body": {record("bbbb", "Ada", "", "subject\n\n- one\x1f\x1e\n- two\n\n", ""), 1, nil, "Ada",
			"subject\n\n- one\x1f\x1e\n- two"},
		"unicode author": {record("bbbb", "Zoë 山田\x1f", "", "s", ""), 1, nil, "Zoë 山田\x1f", "s"},
	} {
		c, err := parseCommitInfo(tc.in)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(c.Parents) != tc.parents || !slices.Equal(c.Refs, tc.refs) || c.Author != tc.author || c.Message != tc.message {
			t.Errorf("%s: %+v", name, c)
		}
		if c.Hash != "aaaa1111" || c.Short != "aaaa" || c.AuthorEmail != "a@x.org" || c.Committer != "Com" ||
			c.AuthorDate.Unix() != 1700000000 || c.CommitDate.Unix() != 1700000100 {
			t.Errorf("%s: %+v", name, c)
		}
	}
	good := record("", "Ada", "", "s", "")
	for _, bad := range []string{"", "a\x00b\x00", good + good, strings.Replace(good, "1700000000 +0900", "soon", 1)} {
		if _, err := parseCommitInfo(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestCommitInfo(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	g(t, r, "tag", "v1")
	g(t, r, "notes", "add", "-m", "a note")
	// Neither setting may change what is parsed.
	g(t, r, "config", "log.showSignature", "true")
	g(t, r, "config", "log.decorate", "short")
	head, err := r.ListCommits(ctx, "HEAD", 1)
	if err != nil {
		t.Fatal(err)
	}
	c, err := r.CommitInfo(ctx, head[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if c.Message != "first" || c.Notes != "a note" || len(c.Parents) != 0 || c.Author != "Test" ||
		!slices.Contains(c.Refs, "HEAD -> refs/heads/main") || !slices.Contains(c.Refs, "tag: refs/tags/v1") {
		t.Errorf("%+v", c)
	}
	for _, bad := range []string{"", "--help", "HEAD", "abc;rm"} {
		if _, err := r.CommitInfo(ctx, bad); err == nil {
			t.Errorf("CommitInfo(%q): want error", bad)
		}
	}
}

func TestParseRawDate(t *testing.T) {
	for in, want := range map[string]string{
		"1700000000 +0900": "2023-11-15 07:13 +0900",
		"1700000000 -0330": "2023-11-14 18:43 -0330",
		"1700000000 +0000": "2023-11-14 22:13 +0000",
		"1700000000 +9999": "2023-11-14 22:13 +0000", // nonsense zones are UTC
		"1700000000 junk":  "2023-11-14 22:13 +0000",
		"1700000000":       "2023-11-14 22:13 +0000",
	} {
		got, err := parseRawDate(in)
		if err != nil || got.Format("2006-01-02 15:04 -0700") != want {
			t.Errorf("parseRawDate(%q) = %v, %v; want %s", in, got, err, want)
		}
	}
	if _, err := parseRawDate(""); err == nil {
		t.Error("empty: want error")
	}
}
