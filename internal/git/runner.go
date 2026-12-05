// Package git is the only place that runs the git CLI.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrNotARepo is returned when a directory is not inside a git work tree.
var ErrNotARepo = errors.New("not a git repository")

// ErrBareRepo is returned when the repository has no work tree.
var ErrBareRepo = errors.New("bare repositories are not supported")

// Runner runs git commands inside a fixed directory.
type Runner struct {
	// Dir is passed to git as `-C <Dir>`.
	Dir string
}

// Result is the raw outcome of a git invocation.
type Result struct {
	Stdout string
	Stderr string
}

// Run executes `git -C <Dir> args...` and returns its output. On failure the
// error wraps git's trimmed stderr. stdin may be nil.
func (r Runner) Run(ctx context.Context, stdin []byte, args ...string) (Result, error) {
	if len(args) == 0 {
		return Result{}, errors.New("git: no arguments")
	}
	full := append([]string{"-C", r.Dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Env = cleanEnv(os.Environ())
	cmd.WaitDelay = 3 * time.Second
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return res, fmt.Errorf("git %s: %w", args[0], ctxErr)
		}
		if msg := strings.TrimSpace(res.Stderr); msg != "" {
			return res, fmt.Errorf("git %s: %w", args[0], errors.New(msg))
		}
		return res, fmt.Errorf("git %s: %w", args[0], err)
	}
	return res, nil
}

// cleanEnv forces a stable, non-interactive environment and drops variables
// that would redirect git away from the directory given with -C.
func cleanEnv(env []string) []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"GIT_OBJECT_DIRECTORY": true, "GIT_COMMON_DIR": true, "GIT_NAMESPACE": true,
		"LC_ALL": true, "GIT_TERMINAL_PROMPT": true, "GIT_PAGER": true,
		"GIT_EDITOR": true, "GIT_OPTIONAL_LOCKS": true,
	}
	out := make([]string, 0, len(env)+4)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			out = append(out, kv)
		}
	}
	return append(out, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "GIT_EDITOR=true", "GIT_OPTIONAL_LOCKS=0")
}

// RepoRoot resolves the work-tree root containing dir. It returns ErrNotARepo
// outside a repository and ErrBareRepo for bare repositories.
func RepoRoot(ctx context.Context, dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("open %q: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%q is not a directory", dir)
	}
	r := Runner{Dir: dir}
	res, err := r.Run(ctx, nil, "rev-parse", "--is-inside-work-tree", "--is-bare-repository", "--show-toplevel")
	if err != nil {
		if bare, bErr := r.Run(ctx, nil, "rev-parse", "--is-bare-repository"); bErr == nil && strings.TrimSpace(bare.Stdout) == "true" {
			return "", ErrBareRepo
		}
		if msg := err.Error(); strings.Contains(msg, "not a git repository") || strings.Contains(msg, "must be run in a work tree") {
			return "", ErrNotARepo
		}
		return "", err
	}
	return parseRepoRoot(res.Stdout)
}

// parseRepoRoot parses the output of
// `rev-parse --is-inside-work-tree --is-bare-repository --show-toplevel`.
func parseRepoRoot(out string) (string, error) {
	// The path is last and may itself contain newlines, so split at most 3 ways.
	lines := strings.SplitN(out, "\n", 3)
	if len(lines) >= 2 && lines[1] == "true" {
		return "", ErrBareRepo
	}
	if len(lines) < 3 || lines[0] != "true" {
		return "", ErrNotARepo
	}
	root := strings.TrimSuffix(lines[2], "\n")
	if root == "" {
		return "", ErrNotARepo
	}
	return root, nil
}
