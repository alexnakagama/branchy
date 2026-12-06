package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// newRepo creates a temp repo on branch "main" with local identity set.
func newRepo(t *testing.T) Runner {
	t.Helper()
	dir := gitInit(t, "--initial-branch=main")
	r := Runner{Dir: dir}
	g(t, r, "config", "user.name", "Test")
	g(t, r, "config", "user.email", "test@example.com")
	g(t, r, "config", "commit.gpgsign", "false")
	return r
}

// g runs git and fails the test on error.
func g(t *testing.T, r Runner, args ...string) string {
	t.Helper()
	res, err := r.Run(context.Background(), nil, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return res.Stdout
}

func write(t *testing.T, r Runner, name, content string) {
	t.Helper()
	p := filepath.Join(r.Dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commit writes a file and commits it.
func commit(t *testing.T, r Runner, name, content, msg string) {
	t.Helper()
	write(t, r, name, content)
	g(t, r, "add", "--", name)
	g(t, r, "commit", "-q", "-m", msg)
}

// cloneOf makes a bare "remote" from r and adds it as origin.
func addRemote(t *testing.T, r Runner) Runner {
	t.Helper()
	bare := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--bare", "--initial-branch=main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	g(t, r, "remote", "add", "origin", bare)
	return Runner{Dir: bare}
}
