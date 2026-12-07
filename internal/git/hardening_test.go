package git

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCommitKeepsHashLines(t *testing.T) {
	r := newRepo(t)
	write(t, r, "a", "1")
	g(t, r, "add", "--", "a")
	if err := r.Commit(context.Background(), "#123 fix login\n\n# note", false); err != nil {
		t.Fatal(err)
	}
	got := g(t, r, "log", "-1", "--format=%B")
	if !strings.Contains(got, "#123 fix login") || !strings.Contains(got, "# note") {
		t.Fatalf("message lost lines: %q", got)
	}
}

func TestExistingBranchWithExoticSpace(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a", "1", "one")
	name := "odd name"
	g(t, r, "branch", "--", name)
	ctx := context.Background()
	if err := r.ValidateBranchName(ctx, name); err == nil {
		t.Fatal("new names with NBSP must stay rejected")
	}
	if err := r.Switch(ctx, name); err != nil {
		t.Fatalf("switch: %v", err)
	}
	g(t, r, "switch", "main")
	if _, err := r.DeleteBranch(ctx, name, true); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := r.Switch(ctx, "a b"); err == nil {
		t.Fatal("ASCII space must be rejected")
	}
}

func TestPushRefusesGoneUpstream(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a", "1", "one")
	bare := addRemote(t, r)
	g(t, r, "push", "-q", "-u", "origin", "main")
	g(t, bare, "update-ref", "-d", "refs/heads/main")
	g(t, r, "fetch", "--prune", "-q")
	if err := r.Push(context.Background(), false); err == nil {
		t.Fatal("push must not re-create a branch deleted on the remote")
	}
	if out := g(t, bare, "branch", "--list"); strings.TrimSpace(out) != "" {
		t.Fatalf("remote branch was re-created: %q", out)
	}
}

func TestCancelTerminatesGroup(t *testing.T) {
	r := newRepo(t)
	// A hook that sleeps: cancelling must return promptly, not after the sleep.
	write(t, r, ".git/hooks/pre-commit", "#!/bin/sh\nsleep 30\n")
	g(t, r, "update-index", "--refresh")
	if err := os.Chmod(r.Dir+"/.git/hooks/pre-commit", 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, r, "a", "1")
	g(t, r, "add", "--", "a")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := r.Commit(ctx, "msg", false)
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("cancel took %v", d)
	}
}

func TestCleanEnvAskpass(t *testing.T) {
	env := cleanEnv([]string{"GIT_ASKPASS=x", "SSH_ASKPASS=y", "SSH_ASKPASS_REQUIRE=force", "HOME=/h"})
	joined := strings.Join(env, "\n")
	for _, bad := range []string{"GIT_ASKPASS", "SSH_ASKPASS=y", "force"} {
		if strings.Contains(joined, bad) {
			t.Errorf("env still contains %q: %v", bad, env)
		}
	}
	if !strings.Contains(joined, "SSH_ASKPASS_REQUIRE=never") || !strings.Contains(joined, "HOME=/h") {
		t.Errorf("unexpected env: %v", env)
	}
}

func TestFsmonitorFromRepoConfigIsNotRun(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a", "1", "one")
	marker := r.Dir + "/../fsmonitor-ran"
	script := t.TempDir() + "/fsm.sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	g(t, r, "config", "core.fsmonitor", script)
	if _, err := r.Status(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("repo-configured fsmonitor command was executed")
	}
}
