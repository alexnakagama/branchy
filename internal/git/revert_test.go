package git

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// revertRepo: main has "base" and "change", both touching a.txt. It returns the
// hash of "change".
func revertRepo(t *testing.T) (Runner, string) {
	t.Helper()
	r := newRepo(t)
	commit(t, r, "a.txt", "base\n", "base")
	commit(t, r, "a.txt", "change\n", "change")
	return r, head(t, r)
}

func TestRevertClean(t *testing.T) {
	r, change := revertRepo(t)
	if err := r.Revert(context.Background(), change, change); err != nil {
		t.Fatal(err)
	}
	if got := readTest(t, r, "a.txt"); got != "base\n" {
		t.Errorf("a.txt = %q", got)
	}
	if got := g(t, r, "log", "-1", "--format=%s"); got != "Revert \"change\"\n" {
		t.Errorf("subject = %q", got)
	}
}

// revertConflict starts a revert of "change" that conflicts with a later commit.
func revertConflict(t *testing.T) (r Runner, before string) {
	t.Helper()
	r, change := revertRepo(t)
	commit(t, r, "a.txt", "later\n", "later")
	before = head(t, r)
	if err := r.Revert(context.Background(), before, change); err == nil {
		t.Fatal("want conflict")
	}
	if op := inProgress(t, r); op != OpRevert {
		t.Fatalf("in progress = %q", op)
	}
	return r, before
}

func TestRevertConflictContinue(t *testing.T) {
	ctx := context.Background()
	r, before := revertConflict(t)
	if err := r.Continue(ctx, OpRevert); err == nil {
		t.Error("continue with unresolved conflicts: want error")
	}
	write(t, r, "a.txt", "resolved\n")
	g(t, r, "add", "--", "a.txt")
	if err := r.Continue(ctx, OpRevert); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || revParse(t, r, "HEAD^") != before {
		t.Error("continue did not finish the revert")
	}
}

func TestRevertConflictSkip(t *testing.T) {
	r, before := revertConflict(t)
	if err := r.Skip(context.Background(), OpRevert); err != nil {
		t.Fatal(err)
	}
	if inProgress(t, r) != OpNone || head(t, r) != before {
		t.Error("skip did not drop the revert")
	}
}

func TestRevertRefusals(t *testing.T) {
	ctx := context.Background()
	r, change := revertRepo(t)
	base := revParse(t, r, "HEAD^")

	t.Run("stale head", func(t *testing.T) {
		if err := r.Revert(ctx, base, change); !errors.Is(err, ErrPreviewStale) {
			t.Errorf("err = %v, want ErrPreviewStale", err)
		}
	})
	t.Run("bad ids", func(t *testing.T) {
		for _, h := range []string{"", "HEAD", change[:7], "--abort", strings.Repeat("1", 40)} {
			if err := r.Revert(ctx, change, h); err == nil {
				t.Errorf("Revert(%q): want an error", h)
			}
		}
	})
	t.Run("tracked changes", func(t *testing.T) {
		write(t, r, "a.txt", "dirty\n")
		defer g(t, r, "checkout", "--", "a.txt")
		if err := r.Revert(ctx, change, change); !errors.Is(err, ErrTrackedChanges) {
			t.Errorf("err = %v, want ErrTrackedChanges", err)
		}
	})
	if head(t, r) != change {
		t.Fatal("a refused revert moved HEAD")
	}
	t.Run("merge", func(t *testing.T) {
		g(t, r, "switch", "-q", "-c", "side", base)
		commit(t, r, "b.txt", "side\n", "side")
		g(t, r, "switch", "-q", "main")
		g(t, r, "merge", "-q", "--no-edit", "side")
		merge := head(t, r)
		if err := r.Revert(ctx, merge, merge); err == nil || !strings.Contains(err.Error(), "merge commit") {
			t.Errorf("err = %v", err)
		}
		if head(t, r) != merge || inProgress(t, r) != OpNone {
			t.Error("a refused revert changed something")
		}
	})
}
