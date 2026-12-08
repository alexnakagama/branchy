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

// addRemote makes an empty bare "remote" and adds it as origin.
func addRemote(t *testing.T, r Runner) Runner {
	t.Helper()
	return addNamedRemote(t, r, "origin")
}

// addNamedRemote is addRemote under another name.
func addNamedRemote(t *testing.T, r Runner, name string) Runner {
	t.Helper()
	bare := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", "--bare", "--initial-branch=main", bare).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	g(t, r, "remote", "add", name, bare)
	return Runner{Dir: bare}
}

// findBranch returns the listed branch called name.
func findBranch(t *testing.T, r Runner, name string) Branch {
	t.Helper()
	bs, err := r.ListBranches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("branch %s not listed: %+v", name, bs)
	return Branch{}
}

// chmodX makes a file in the repo executable, for hooks.
func chmodX(t *testing.T, r Runner, name string) {
	t.Helper()
	if err := os.Chmod(filepath.Join(r.Dir, name), 0o755); err != nil {
		t.Fatal(err)
	}
}
