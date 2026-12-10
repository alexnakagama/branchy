package git

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseBlame(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	headers := func(author, summary, extra, file string) string {
		return "author " + author + "\nauthor-mail <x@y>\nauthor-time 100\nauthor-tz +0000\n" +
			"committer C\ncommitter-time 200\nsummary " + summary + "\n" + extra + "filename " + file + "\n"
	}
	lineA := func(orig, final int, text string) BlameLine {
		return BlameLine{Hash: a, Author: "Ann", Summary: "first", OrigPath: "old name", Date: time.Unix(100, 0),
			Boundary: true, OrigLine: orig, Line: final, Text: text}
	}
	lineB := BlameLine{Hash: b, Author: "Bob", Summary: "second", OrigPath: "ñ\t\"q\"", Date: time.Unix(100, 0),
		PrevHash: a, PrevPath: "old name", OrigLine: 7, Line: 2, Text: "\tindented"}

	tests := []struct {
		name, in string
		want     []BlameLine
	}{
		{"empty file", "", nil},
		{
			"repeated hash, boundary, previous and quoted filename",
			a + " 1 1 1\n" + headers("Ann", "first", "boundary\n", "old name") + "\tone\n" +
				b + " 7 2 1\n" + headers("Bob", "second", "previous "+a+" old name\n", `"ñ\t\"q\""`) + "\t\tindented\n" +
				a + " 2 3 2\n\ttwo\n" +
				a + " 3 4\n\t\n",
			[]BlameLine{lineA(1, 1, "one"), lineB, lineA(2, 3, "two"), lineA(3, 4, "")},
		},
		{
			"CRLF",
			a + " 1 1 1\n" + headers("Ann", "first", "boundary\n", "old name") + "\tone\r\n",
			[]BlameLine{lineA(1, 1, "one")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseBlame(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}

	head := a + " 1 1 1\n" + headers("Ann", "first", "", "f")
	if _, err := parseBlame(head + "\ta\x00b\n"); !errors.Is(err, ErrBinaryBlame) {
		t.Errorf("binary: got %v", err)
	}
	for _, bad := range []string{"junk\n", head, head + "\tx", a + " 1 1 1\n\tx\n"} {
		if _, err := parseBlame(bad); err == nil {
			t.Errorf("parseBlame(%q): want error", bad)
		}
	}
}

func TestBlame(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "old.txt", "a\nb\nc\nd\ne\n", "add")
	first := revHash(t, r, "HEAD")
	g(t, r, "mv", "old.txt", "new.txt")
	g(t, r, "commit", "-q", "-m", "rename")
	commit(t, r, "new.txt", "a\nB\nc\nd\ne\n", "edit")
	second := revHash(t, r, "HEAD")

	got, err := r.Blame(ctx, "HEAD", "new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 || got[1].Hash != second || got[1].Text != "B" || got[1].Summary != "edit" || got[1].OrigPath != "new.txt" {
		t.Fatalf("HEAD: %+v", got)
	}
	if got[0].Hash != first || got[0].OrigPath != "old.txt" || !got[0].Boundary || got[0].Author != "Test" {
		t.Errorf("line from before the rename: %+v", got[0])
	}
	if got[0].PrevHash != "" || got[1].PrevPath != "new.txt" || got[1].PrevHash != revHash(t, r, second+"^") {
		t.Errorf("previous: %+v", got[:2])
	}

	got, err = r.Blame(ctx, first, "old.txt")
	if err != nil || len(got) != 5 || got[1].Text != "b" {
		t.Errorf("old rev: %+v, %v", got, err)
	}
	got, err = r.Blame(ctx, second+"^", "new.txt")
	if err != nil || len(got) != 5 || got[1].Text != "b" || got[1].Hash != first {
		t.Errorf("parent: %+v, %v", got, err)
	}

	commit(t, r, "bin", "a\x00b\n", "binary")
	if _, err := r.Blame(ctx, "HEAD", "bin"); !errors.Is(err, ErrBinaryBlame) {
		t.Errorf("binary: got %v", err)
	}
	commit(t, r, "empty", "", "empty")
	if got, err := r.Blame(ctx, "HEAD", "empty"); err != nil || len(got) != 0 {
		t.Errorf("empty: %+v, %v", got, err)
	}
	if _, err := r.Blame(ctx, "--output=x", "new.txt"); err == nil {
		t.Error("option as rev: want error")
	}
}
