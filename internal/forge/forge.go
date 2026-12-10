// Package forge is the only place that talks to the code forge (GitHub, through
// the gh CLI).
package forge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/alexnakagama/branchy/internal/git"
)

// ErrUnavailable means the forge can't be used here: gh is not installed or not
// logged in, or the repository has no GitHub remote.
var ErrUnavailable = errors.New("forge unavailable")

// exitAuth is gh's exit code for "authentication required".
const exitAuth = 4

// unavailableStderr are the gh messages that mean there is no GitHub remote.
var unavailableStderr = []string{"no git remotes", "none of the git remotes"}

// Client runs gh commands inside a fixed directory.
type Client struct {
	// Dir is the repository root; gh picks the repository from its remotes.
	Dir string
	// Bin is the gh executable. Empty means "gh".
	Bin string
}

// run executes `gh args...` and returns its stdout.
func (c Client) run(ctx context.Context, args ...string) ([]byte, error) {
	if len(args) == 0 {
		return nil, errors.New("gh: no arguments")
	}
	bin := c.Bin
	if bin == "" {
		bin = "gh"
	}
	// Looked up first: a failed start can't tell a missing gh from a missing Dir.
	path, err := exec.LookPath(bin)
	if err != nil {
		return nil, fmt.Errorf("gh %s: %w: %w", args[0], ErrUnavailable, err)
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = c.Dir
	cmd.Env = append(git.CleanEnv(os.Environ()),
		"GH_PROMPT_DISABLED=1", "NO_COLOR=1", "GH_NO_UPDATE_NOTIFIER=1")
	git.Isolate(cmd)
	cmd.WaitDelay = 3 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("gh %s: %w", args[0], ctxErr)
	}
	msg := strings.TrimSpace(stderr.String())
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == exitAuth {
		return nil, fmt.Errorf("gh %s: %w: %s", args[0], ErrUnavailable, msg)
	}
	for _, s := range unavailableStderr {
		if strings.Contains(msg, s) {
			return nil, fmt.Errorf("gh %s: %w: %s", args[0], ErrUnavailable, msg)
		}
	}
	if msg != "" {
		return nil, fmt.Errorf("gh %s: %w", args[0], errors.New(msg))
	}
	return nil, fmt.Errorf("gh %s: %w", args[0], err)
}
