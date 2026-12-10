package git

import (
	"context"
	"strings"
	"testing"
)

func TestResetModes(t *testing.T) {
	// a.txt has a staged change and b.txt an unstaged one; the reset drops
	// the commit that added c.txt.
	for _, c := range []struct {
		mode   ResetMode
		status string
		a      string
	}{
		{ResetSoft, "M  a.txt\n M b.txt\nA  c.txt\n", "staged\n"},
		{ResetMixed, " M a.txt\n M b.txt\n?? c.txt\n", "staged\n"},
		{ResetHard, "", "a\n"},
	} {
		t.Run(string(c.mode), func(t *testing.T) {
			r := newRepo(t)
			commit(t, r, "a.txt", "a\n", "a")
			commit(t, r, "b.txt", "b\n", "b")
			target := head(t, r)
			commit(t, r, "c.txt", "c\n", "c")
			from := head(t, r)
			write(t, r, "a.txt", "staged\n")
			g(t, r, "add", "--", "a.txt")
			write(t, r, "b.txt", "unstaged\n")

			if err := r.Reset(context.Background(), c.mode, "main", from, target); err != nil {
				t.Fatal(err)
			}
			if head(t, r) != target {
				t.Errorf("HEAD = %s, want %s", head(t, r), target)
			}
			if got := g(t, r, "status", "--porcelain"); got != c.status {
				t.Errorf("status = %q, want %q", got, c.status)
			}
			if got := readTest(t, r, "a.txt"); got != c.a {
				t.Errorf("a.txt = %q, want %q", got, c.a)
			}
		})
	}
}

func TestResetBadMode(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	h := head(t, r)
	for _, m := range []ResetMode{"", "merge", "hard --"} {
		err := r.Reset(context.Background(), m, "main", h, h)
		if err == nil || !strings.Contains(err.Error(), "reset mode") {
			t.Errorf("mode %q: err = %v", m, err)
		}
	}
}
