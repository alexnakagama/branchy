package git

import (
	"context"
	"strings"
	"testing"
)

func TestValidateBranchName(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	for _, ok := range []string{"main", "feature/x", "fix-123", "v1.0", "ünï"} {
		if err := r.ValidateBranchName(ctx, ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "-x", "--force", "a b", "a\nb", "a..b", "a~b", "a:b", "@{-1}", "@", "x.lock", "/x", "x/", "a\x1bb", "HEAD^"} {
		if err := r.ValidateBranchName(ctx, bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestBranchActions(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")

	if err := r.CreateBranch(ctx, "feature/x"); err != nil {
		t.Fatal(err)
	}
	if name, _, _ := r.CurrentBranch(ctx); name != "feature/x" {
		t.Fatalf("current = %q", name)
	}
	if err := r.CreateBranch(ctx, "feature/x"); err == nil {
		t.Error("duplicate create: want error")
	}
	if err := r.Switch(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	if err := r.Switch(ctx, "nope"); err == nil {
		t.Error("switch to missing: want error")
	}

	if err := r.RenameBranch(ctx, "feature/x", "feature/y"); err != nil {
		t.Fatal(err)
	}
	if err := r.RenameBranch(ctx, "feature/y", "main"); err == nil {
		t.Error("rename over existing branch must fail")
	}
	if err := r.RenameBranch(ctx, "feature/y", "--force"); err == nil {
		t.Error("flag-like name must be rejected")
	}

	// Delete: unmerged needs force.
	g(t, r, "switch", "-q", "feature/y")
	commit(t, r, "b.txt", "2", "unmerged work")
	g(t, r, "switch", "-q", "main")
	tip := strings.TrimSpace(g(t, r, "rev-parse", "refs/heads/feature/y"))
	if h, err := r.DeleteBranch(ctx, "feature/y", false); err == nil || h != "" {
		t.Errorf("unmerged delete without force: want error and no hash, got %q, %v", h, err)
	}
	if h, err := r.DeleteBranch(ctx, "feature/y", true); err != nil || h != tip {
		t.Errorf("forced delete = %q, %v; want %q", h, err, tip)
	}
	if _, err := r.DeleteBranch(ctx, "main", true); err == nil {
		t.Error("deleting the current branch must fail")
	}
}

func TestCheckoutDetached(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "1", "first")
	first := head(t, r)
	commit(t, r, "a.txt", "2", "second")
	second := head(t, r)

	for _, h := range []string{"", "main", first[:7], "--orphan", strings.Repeat("1", 40)} {
		if err := r.CheckoutDetached(ctx, h); err == nil {
			t.Errorf("CheckoutDetached(%q): want an error", h)
		}
	}
	write(t, r, "a.txt", "dirty")
	if err := r.CheckoutDetached(ctx, first); err == nil {
		t.Error("overwriting a local change: want git's refusal")
	}
	if head(t, r) != second || readTest(t, r, "a.txt") != "dirty" {
		t.Fatal("a refused checkout changed something")
	}
	g(t, r, "checkout", "--", "a.txt")

	if err := r.CheckoutDetached(ctx, first); err != nil {
		t.Fatal(err)
	}
	st, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Detached || head(t, r) != first {
		t.Errorf("detached=%v HEAD=%s, want %s", st.Detached, head(t, r), first)
	}
	if got := revParse(t, r, "main"); got != second {
		t.Errorf("main moved to %s", got)
	}
}

func TestCheckoutDetachedDuringOperation(t *testing.T) {
	r, before := revertConflict(t)
	err := r.CheckoutDetached(context.Background(), before)
	if err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Errorf("err = %v", err)
	}
}
