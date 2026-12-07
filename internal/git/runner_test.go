package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRepoRoot(t *testing.T) {
	tests := []struct {
		name, in, want string
		err            error
	}{
		{"normal", "true\nfalse\n/home/a/repo\n", "/home/a/repo", nil},
		{"path with spaces", "true\nfalse\n/home/a/my repo\n", "/home/a/my repo", nil},
		{"path with newline", "true\nfalse\n/home/a/foo\nbar\n", "/home/a/foo\nbar", nil},
		{"bare", "false\ntrue\n", "", ErrBareRepo},
		{"empty", "", "", ErrNotARepo},
		{"no toplevel", "false\nfalse\n", "", ErrNotARepo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseRepoRoot(tt.in)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestCleanEnv(t *testing.T) {
	env := cleanEnv([]string{"PATH=/bin", "GIT_DIR=/evil", "LC_ALL=de_DE", "GIT_WORK_TREE=/x", "GIT_OPTIONAL_LOCKS=1"})
	joined := strings.Join(env, "\n")
	for _, bad := range []string{"GIT_DIR=", "GIT_WORK_TREE=", "de_DE"} {
		if strings.Contains(joined, bad) {
			t.Errorf("env still contains %q: %v", bad, env)
		}
	}
	for _, want := range []string{"PATH=/bin", "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_LITERAL_PATHSPECS=1"} {
		if !strings.Contains(joined, want) {
			t.Errorf("env missing %q: %v", want, env)
		}
	}
}

func gitInit(t *testing.T, args ...string) string {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command("git", append([]string{"init", "-q"}, append(args, dir)...)...)
	cmd.Env = cleanEnv(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	return dir
}

func TestRepoRoot(t *testing.T) {
	ctx := context.Background()
	dir := gitInit(t)
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(dir)

	for _, d := range []string{dir, sub} {
		got, err := RepoRoot(ctx, d)
		if err != nil {
			t.Fatalf("RepoRoot(%s): %v", d, err)
		}
		if g, _ := filepath.EvalSymlinks(got); g != want {
			t.Errorf("RepoRoot(%s) = %q, want %q", d, g, want)
		}
	}
}

func TestRepoRootIgnoresGitDirEnv(t *testing.T) {
	other := gitInit(t)
	dir := gitInit(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	got, err := RepoRoot(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := filepath.EvalSymlinks(got)
	w, _ := filepath.EvalSymlinks(dir)
	if g != w {
		t.Errorf("got %q, want %q", g, w)
	}
}

func TestRepoRootErrors(t *testing.T) {
	ctx := context.Background()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
	if _, err := RepoRoot(ctx, t.TempDir()); !errors.Is(err, ErrNotARepo) {
		t.Errorf("non-repo: got %v, want ErrNotARepo", err)
	}
	if _, err := RepoRoot(ctx, gitInit(t, "--bare")); !errors.Is(err, ErrBareRepo) {
		t.Errorf("bare: got %v, want ErrBareRepo", err)
	}
	if _, err := RepoRoot(ctx, filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("missing dir: want error")
	}
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RepoRoot(ctx, f); err == nil {
		t.Error("file path: want error")
	}
}

func TestRepoRootInsideGitDir(t *testing.T) {
	dir := gitInit(t)
	if _, err := RepoRoot(context.Background(), filepath.Join(dir, ".git")); !errors.Is(err, ErrNotARepo) {
		t.Errorf("got %v, want ErrNotARepo", err)
	}
}

func TestRun(t *testing.T) {
	ctx := context.Background()
	r := Runner{Dir: gitInit(t)}

	if _, err := r.Run(ctx, nil); err == nil {
		t.Error("no args: want error, not panic")
	}
	res, err := r.Run(ctx, []byte("hello\n"), "hash-object", "--stdin")
	if err != nil || len(strings.TrimSpace(res.Stdout)) != 40 {
		t.Errorf("stdin: got (%q, %v)", res.Stdout, err)
	}
	_, err = r.Run(ctx, nil, "rev-parse", "--verify", "nope")
	if err == nil || !strings.Contains(err.Error(), "git rev-parse") {
		t.Errorf("stderr wrapping: got %v", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Run(cctx, nil, "status"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: got %v", err)
	}
}

func TestBatchSSH(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	t.Setenv("GIT_SSH_COMMAND", "")
	t.Setenv("GIT_SSH", "")
	if got := r.batchSSH(ctx); len(got) != 2 || !strings.Contains(got[1], "BatchMode=yes") {
		t.Errorf("default: %v", got)
	}
	g(t, r, "config", "core.sshCommand", "ssh -i mykey")
	if got := r.batchSSH(ctx); got != nil {
		t.Errorf("must respect core.sshCommand, got %v", got)
	}
	g(t, r, "config", "--unset", "core.sshCommand")
	t.Setenv("GIT_SSH_COMMAND", "ssh -i other")
	if got := r.batchSSH(ctx); got != nil {
		t.Errorf("must respect GIT_SSH_COMMAND, got %v", got)
	}
}

func TestCmdName(t *testing.T) {
	if got := cmdName([]string{"-c", "a=b", "fetch", "--all"}); got != "fetch" {
		t.Errorf("got %q", got)
	}
}

func TestRunAllow(t *testing.T) {
	ctx := context.Background()
	r := Runner{Dir: gitInit(t)}
	if _, err := r.Run(ctx, nil, "diff", "--no-index", "--quiet", "/dev/null", "/etc/hostname"); err == nil {
		t.Error("exit 1 should be an error with Run")
	}
	if _, err := r.RunAllow(ctx, nil, []int{1}, "diff", "--no-index", "--quiet", "/dev/null", "/etc/hostname"); err != nil {
		t.Errorf("exit 1 should be allowed: %v", err)
	}
}

func TestCapBuffer(t *testing.T) {
	var c capBuffer
	if _, err := c.Write(make([]byte, maxOutput)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("x")); !errors.Is(err, ErrOutputTooLarge) || !c.over {
		t.Errorf("got %v over=%v, want ErrOutputTooLarge", err, c.over)
	}
}

func TestLastLine(t *testing.T) {
	for in, want := range map[string]string{"": "", "a": "a", "a\nb\n": "b", "x\n\n  y  \n\n": "y"} {
		if got := lastLine(in); got != want {
			t.Errorf("lastLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunEnvOverridesCleanEnv(t *testing.T) {
	t.Setenv("GIT_SEQUENCE_EDITOR", "user-editor")
	r := newRepo(t)
	res, err := r.runEnv(context.Background(), nil, nil,
		[]string{"GIT_SEQUENCE_EDITOR=mine", "GIT_EDITOR=other"},
		[]string{"-c", "alias.show-env=!echo $GIT_SEQUENCE_EDITOR $GIT_EDITOR $LC_ALL", "show-env"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(res.Stdout); got != "mine other C" {
		t.Errorf("env = %q", got)
	}
}
