package git

import (
	"context"
	"strings"
	"testing"
)

func TestParseTags(t *testing.T) {
	c := strings.Repeat("c", 40)
	o := strings.Repeat("a", 40)
	out := "refs/tags/v2\x00v2\x00" + o + "\x00tag\x00" + c + "\x00commit\x001700000100\x00release \x1b[2J\x00Ann\x00\n" +
		"refs/tags/v1\x00v1\x00" + c + "\x00commit\x00\x00\x001700000000\x00first\x00\x00\n" +
		"refs/tags/blob\x00blob\x00" + o + "\x00blob\x00\x00\x001700000000\x00\x00\x00"
	got, err := parseTags(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d tags", len(got))
	}
	v2, v1, b := got[0], got[1], got[2]
	if v2.Name != "v2" || v2.Ref != "refs/tags/v2" || !v2.Annotated || v2.Target != c || v2.Object != o || !v2.IsCommit || v2.Tagger != "Ann" || v2.Short != "ccccccc" {
		t.Errorf("v2 = %+v", v2)
	}
	if !strings.Contains(v2.Subject, "\x1b") {
		t.Error("control characters must reach the UI unchanged")
	}
	if v1.Annotated || v1.Target != c || v1.Object != c || !v1.IsCommit || v1.Tagger != "" || v1.Date.Unix() != 1700000000 {
		t.Errorf("v1 = %+v", v1)
	}
	if b.IsCommit || b.Annotated {
		t.Errorf("blob = %+v", b)
	}
	if got, err := parseTags(""); err != nil || got != nil {
		t.Errorf("empty = %v, %v", got, err)
	}
	for name, bad := range map[string]string{
		"truncated": "refs/tags/x\x00x",
		"fields":    "a\x00b\x00",
		"bad date":  "refs/tags/x\x00x\x00" + c + "\x00commit\x00\x00\x00nope\x00s\x00\x00",
	} {
		if _, err := parseTags(bad); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestListTags(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	if got, err := r.ListTags(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty repo: %v, %v", got, err)
	}
	commit(t, r, "a.txt", "1\n", "first")
	g(t, r, "tag", "light")
	g(t, r, "tag", "-a", "-m", "annotated msg", "ann")
	got, err := r.ListTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d tags: %+v", len(got), got)
	}
	by := map[string]Tag{got[0].Name: got[0], got[1].Name: got[1]}
	head := strings.TrimSpace(g(t, r, "rev-parse", "HEAD"))
	l, a := by["light"], by["ann"]
	if l.Annotated || l.Target != head || !l.IsCommit {
		t.Errorf("light = %+v", l)
	}
	if !a.Annotated || a.Target != head || a.Object == head || a.Subject != "annotated msg" || a.Tagger != "Test" || !a.IsCommit {
		t.Errorf("ann = %+v", a)
	}
}

func TestTagCreateDeleteValidate(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "1\n", "first")
	for _, bad := range []string{"", "-x", "a b", "a..b", "x.lock", "a~1", "a:b"} {
		if err := r.ValidateTagName(ctx, bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if err := r.ValidateTagName(ctx, "v1.0/rc"); err != nil {
		t.Error(err)
	}
	if err := r.CreateTag(ctx, "light", "HEAD", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.CreateTag(ctx, "ann", "HEAD", "line one\n\nbody"); err != nil {
		t.Fatal(err)
	}
	if got := g(t, r, "cat-file", "-t", "ann"); strings.TrimSpace(got) != "tag" {
		t.Errorf("ann is a %q", got)
	}
	if got := g(t, r, "cat-file", "-t", "light"); strings.TrimSpace(got) != "commit" {
		t.Errorf("light is a %q", got)
	}
	if err := r.CreateTag(ctx, "light", "HEAD", "x"); err == nil {
		t.Error("an existing name must fail")
	}
	if err := r.DeleteTag(ctx, "light"); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteTag(ctx, "light"); err == nil {
		t.Error("deleting a missing tag must fail")
	}
}

func TestLatestTag(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "1\n", "first")
	if got, err := r.LatestTag(ctx, "HEAD"); err != nil || got != "" {
		t.Fatalf("no tags: %q, %v", got, err)
	}
	g(t, r, "tag", "v1")
	commit(t, r, "a.txt", "2\n", "second")
	if got, err := r.LatestTag(ctx, "HEAD"); err != nil || got != "v1" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := r.LatestTag(ctx, "-x"); err == nil {
		t.Error("option-like ref must be refused")
	}
}

func TestPushTagAndDeleteRemoteTag(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "1\n", "first")
	bare := addRemote(t, r)
	g(t, r, "tag", "v1")
	g(t, r, "tag", "v2")
	if _, err := r.PushTag(ctx, "v1", "origin"); err != nil {
		t.Fatal(err)
	}
	remoteTags := func() string { return g(t, bare, "tag", "--list") }
	if got := strings.Fields(remoteTags()); len(got) != 1 || got[0] != "v1" {
		t.Fatalf("remote tags = %v", got)
	}
	if _, err := r.PushTag(ctx, "nope", "origin"); err == nil {
		t.Error("a missing tag must fail")
	}
	if _, err := r.PushTag(ctx, "v1", "--evil"); err == nil {
		t.Error("a non-remote must fail")
	}
	if _, err := r.PushAllTags(ctx, "origin"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(remoteTags()); len(got) != 2 {
		t.Fatalf("remote tags = %v", got)
	}
	if err := r.DeleteRemoteTag(ctx, "v1", "origin"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(remoteTags()); len(got) != 1 || got[0] != "v2" {
		t.Fatalf("remote tags = %v", got)
	}
	if err := r.DeleteRemoteTag(ctx, "v2", "nowhere"); err == nil {
		t.Error("an unknown remote must fail")
	}
}

func TestTagMessage(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "1\n", "first")
	g(t, r, "tag", "-a", "-m", "line one\n\nline three", "ann")
	got, err := r.TagMessage(ctx, "ann")
	if err != nil || got != "line one\n\nline three" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := r.TagMessage(ctx, "-bad"); err == nil {
		t.Error("a name starting with - must be rejected")
	}
}
