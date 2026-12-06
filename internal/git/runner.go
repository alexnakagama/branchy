// Package git is the only place that runs the git CLI.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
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

	// plainPathspecs turns GIT_LITERAL_PATHSPECS off. Only for commands that
	// take no user pathspec but use pathspec magic internally (`stash -u`
	// leaves untracked files behind with literal pathspecs on).
	plainPathspecs bool
}

// ErrOutputTooLarge is returned when a command prints more than maxOutput bytes.
var ErrOutputTooLarge = errors.New("git output too large")

// maxOutput caps captured stdout and stderr so a huge diff or log can't
// exhaust memory.
const maxOutput = 64 << 20

// capBuffer is a bytes.Buffer that refuses writes past maxOutput.
type capBuffer struct {
	bytes.Buffer
	over bool
}

func (c *capBuffer) Write(p []byte) (int, error) {
	if c.Len()+len(p) > maxOutput {
		c.over = true
		return 0, ErrOutputTooLarge
	}
	return c.Buffer.Write(p)
}

// Result is the raw outcome of a git invocation.
type Result struct {
	Stdout string
	Stderr string
}

// Run executes `git -C <Dir> args...` and returns its output. On failure the
// error wraps git's trimmed stderr. stdin may be nil.
func (r Runner) Run(ctx context.Context, stdin []byte, args ...string) (Result, error) {
	return r.run(ctx, stdin, nil, args)
}

// RunAllow is like Run but also treats the given non-zero exit codes as
// success (for example `git diff --no-index` exits 1 when files differ).
func (r Runner) RunAllow(ctx context.Context, stdin []byte, okCodes []int, args ...string) (Result, error) {
	return r.run(ctx, stdin, okCodes, args)
}

func (r Runner) run(ctx context.Context, stdin []byte, okCodes []int, args []string) (Result, error) {
	if len(args) == 0 {
		return Result{}, errors.New("git: no arguments")
	}
	// fsmonitor is a command the repo's own config could name; never run it.
	full := append([]string{"-C", r.Dir, "-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Env = cleanEnv(os.Environ())
	if r.plainPathspecs {
		cmd.Env = append(cmd.Env, "GIT_LITERAL_PATHSPECS=0")
	}
	isolate(cmd)
	cmd.WaitDelay = 3 * time.Second
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr capBuffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	res := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	if err != nil {
		// git is killed by SIGPIPE when the copy fails, so the exit error would
		// otherwise hide the real cause.
		if stdout.over || stderr.over {
			return Result{}, fmt.Errorf("git %s: %w", cmdName(args), ErrOutputTooLarge)
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && slices.Contains(okCodes, exitErr.ExitCode()) {
			return res, nil
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return res, fmt.Errorf("git %s: %w", cmdName(args), ctxErr)
		}
		if msg := strings.TrimSpace(res.Stderr); msg != "" {
			return res, fmt.Errorf("git %s: %w", cmdName(args), errors.New(msg))
		}
		// Some failures (merge conflicts) only report on stdout.
		if msg := lastLine(res.Stdout); msg != "" {
			return res, fmt.Errorf("git %s: %w", cmdName(args), errors.New(msg))
		}
		return res, fmt.Errorf("git %s: %w", cmdName(args), err)
	}
	return res, nil
}

// cmdName returns the git subcommand, skipping leading `-c key=value` pairs.
func cmdName(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" {
			i++
			continue
		}
		return args[i]
	}
	return ""
}

// lastLine returns the last non-empty line of s.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// cleanEnv forces a stable, non-interactive environment and drops variables
// that would redirect git away from the directory given with -C. Literal
// pathspecs make file names with glob or magic characters safe to pass.
func cleanEnv(env []string) []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
		"GIT_OBJECT_DIRECTORY": true, "GIT_COMMON_DIR": true, "GIT_NAMESPACE": true,
		"LC_ALL": true, "GIT_TERMINAL_PROMPT": true, "GIT_PAGER": true,
		"GIT_EDITOR": true, "GIT_OPTIONAL_LOCKS": true, "GIT_LITERAL_PATHSPECS": true,
		"GIT_EXTERNAL_DIFF": true,
		"GIT_ASKPASS":       true, "SSH_ASKPASS": true, "SSH_ASKPASS_REQUIRE": true,
	}
	out := make([]string, 0, len(env)+4)
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if !drop[k] {
			out = append(out, kv)
		}
	}
	return append(out, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "GIT_EDITOR=true",
		"GIT_OPTIONAL_LOCKS=0", "GIT_LITERAL_PATHSPECS=1", "SSH_ASKPASS_REQUIRE=never")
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

// batchSSH returns `-c core.sshCommand=ssh -o BatchMode=yes` so ssh can't
// prompt on the controlling tty and corrupt the TUI. It returns nothing when
// the user already chose an ssh command (env var or core.sshCommand), which
// must keep working.
func (r Runner) batchSSH(ctx context.Context) []string {
	if os.Getenv("GIT_SSH_COMMAND") != "" || os.Getenv("GIT_SSH") != "" {
		return nil
	}
	res, err := r.RunAllow(ctx, nil, []int{1}, "config", "--get", "core.sshCommand")
	if err != nil || strings.TrimSpace(res.Stdout) != "" {
		return nil
	}
	return []string{"-c", "core.sshCommand=ssh -o BatchMode=yes"}
}
