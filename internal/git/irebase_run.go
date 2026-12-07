package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// rebaseDirName is the directory, inside the work tree's git directory, that
// holds the todo and message files of an interactive rebase.
const rebaseDirName = "branchy-rebase"

// Files in it that `--continue` reads back.
const (
	origHeadFile = "orig-head"
	commentFile  = "comment-char"
)

// RebaseStoppedError is a failure that left the rebase in progress, as opposed
// to one that changed nothing.
type RebaseStoppedError struct{ Err error }

func (e *RebaseStoppedError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying failure.
func (e *RebaseStoppedError) Unwrap() error { return e.Err }

// InteractiveRebase rewrites the current branch as steps says. want is the
// scan the user edited; it is refused with ErrPreviewStale if the branch, HEAD
// or the merge-base moved since. The caller must confirm first. On a conflict
// or a failed reword git leaves the rebase in progress and returns a
// *RebaseStoppedError.
func (r Runner) InteractiveRebase(ctx context.Context, want RebaseScan, steps []RebaseStep) error {
	if !isFullHash(want.Head) || !isFullHash(want.MergeBase) {
		return errors.New("no valid scan to check against")
	}
	if err := want.Validate(steps); err != nil {
		return err
	}
	cur, err := r.rebaseRange(ctx)
	if err != nil {
		return err
	}
	if cur.Branch != want.Branch || cur.Head != want.Head || cur.MergeBase != want.MergeBase {
		return fmt.Errorf("HEAD or the base %w", ErrPreviewStale)
	}
	if err := r.preflight(ctx); err != nil {
		return err
	}
	if err := r.checkPlanRange(ctx, want, steps); err != nil {
		return err
	}
	if err := r.checkClobber(ctx, want.MergeBase+".."+want.Head, nil); err != nil {
		return err
	}
	return r.runRebase(ctx, want, steps)
}

// runRebase writes the files and runs git. The caller has done the checks; the
// todo itself still refuses a start that doesn't match want.
func (r Runner) runRebase(ctx context.Context, want RebaseScan, steps []RebaseStep) error {
	char, err := r.commentChar(ctx, want.MergeBase+".."+want.Head, steps)
	if err != nil {
		return err
	}
	todo, err := r.writeRebaseFiles(ctx, want, steps, char)
	if err != nil {
		return err
	}
	args := append(rebaseConfig(char),
		"rebase", "--quiet", "-i", "--no-autostash", "--no-autosquash", "--reschedule-failed-exec",
		"--end-of-options", want.MergeBase)
	// git runs the editor through the shell, with the todo's path appended.
	_, err = r.runEnv(ctx, nil, nil, []string{"GIT_SEQUENCE_EDITOR=cp " + shellQuote(todo)}, args)

	// ctx may be the reason git failed; the state still has to be read.
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if op, opErr := r.InProgress(after); err != nil && opErr == nil && op == OpRebase {
		return &RebaseStoppedError{err}
	}
	r.tidyRebaseFiles(after)
	return err
}

// rebaseConfig pins what decides how git cleans up messages. strip keeps git's
// templates out of them; char (when set) keeps it off the user's own lines.
func rebaseConfig(char string) []string {
	cfg := []string{"-c", "commit.cleanup=strip"}
	if char != "" {
		cfg = append(cfg, "-c", "core.commentChar="+char)
	}
	return cfg
}

// checkPlanRange makes git, not the caller, say which commits may be listed:
// the steps must be exactly MergeBase..Head.
func (r Runner) checkPlanRange(ctx context.Context, want RebaseScan, steps []RebaseStep) error {
	res, err := r.Run(ctx, nil, "rev-list", "--end-of-options", want.MergeBase+".."+want.Head, "--")
	if err != nil {
		return err
	}
	in := make(map[string]bool)
	for _, h := range strings.Fields(res.Stdout) {
		in[h] = true
	}
	if len(in) != len(steps) {
		return fmt.Errorf("the commits %w", ErrPreviewStale)
	}
	for _, s := range steps {
		if !in[s.Commit.Hash] {
			return fmt.Errorf("commit %s is not on the branch", short(s.Commit.Hash))
		}
	}
	return nil
}

// rebaseDir is the absolute path of the rebase files.
func (r Runner) rebaseDir(ctx context.Context) (string, error) {
	p, err := r.gitPath(ctx, "--git-path", rebaseDirName)
	if err != nil {
		return "", err
	}
	if p, err = filepath.Abs(p); err != nil {
		return "", err
	}
	// A line break would split an exec line of the todo.
	if strings.ContainsAny(p, "\r\n") {
		return "", errors.New("the repository path has a line break: rebase it with git")
	}
	return p, nil
}

// writeRebaseFiles creates a fresh private directory with the todo, the new
// messages and what `--continue` needs to know, and returns the todo's path.
func (r Runner) writeRebaseFiles(ctx context.Context, want RebaseScan, steps []RebaseStep, char string) (string, error) {
	dir, err := r.rebaseDir(ctx)
	if err != nil {
		return "", err
	}
	// Start empty: Mkdir fails rather than follow anything left in place.
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	todo := filepath.Join(dir, "todo")
	files := map[string]string{
		todo:                             todoText(dir, want.Head, want.Branch, steps),
		filepath.Join(dir, origHeadFile): want.Head,
		filepath.Join(dir, commentFile):  char,
	}
	for i, s := range steps {
		if s.Message != "" {
			files[messagePath(dir, i)] = s.Message + "\n"
		}
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return "", err
		}
	}
	return todo, nil
}

// cleanRebaseFiles removes the rebase files once no rebase is in progress.
func (r Runner) cleanRebaseFiles(ctx context.Context) error {
	op, err := r.InProgress(ctx)
	if err != nil || op == OpRebase {
		return err
	}
	dir, err := r.rebaseDir(ctx)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// tidyRebaseFiles is cleanRebaseFiles where a failure doesn't matter: the next
// scan tries again.
func (r Runner) tidyRebaseFiles(ctx context.Context) { _ = r.cleanRebaseFiles(ctx) }

// resumeState reports whether the rebase in progress was started by
// InteractiveRebase (and not one that merely found old files), and the config
// `--continue` and `--skip` need so it goes on the way it started.
func (r Runner) resumeState(ctx context.Context, op Operation) (cfg []string, ours bool) {
	if op != OpRebase {
		return nil, false
	}
	dir, err := r.rebaseDir(ctx)
	if err != nil {
		return nil, false
	}
	mine, err := os.ReadFile(filepath.Join(dir, origHeadFile))
	if err != nil {
		return nil, false
	}
	theirs, err := r.readGitFile(ctx, "rebase-merge/orig-head")
	if err != nil || strings.TrimSpace(theirs) != string(mine) {
		return nil, false
	}
	char, err := os.ReadFile(filepath.Join(dir, commentFile))
	if err != nil || !slices.Contains(commentChars, string(char)) {
		char = nil
	}
	return rebaseConfig(string(char)), true
}

// stoppedOnExec reports whether the rebase stopped on one of its exec lines
// rather than on a commit.
func (r Runner) stoppedOnExec(ctx context.Context) bool {
	done, err := r.readGitFile(ctx, "rebase-merge/done")
	if err != nil {
		return false
	}
	return strings.HasPrefix(lastLine(done), "exec ")
}

// readGitFile reads a file inside the git directory.
func (r Runner) readGitFile(ctx context.Context, name string) (string, error) {
	p, err := r.gitPath(ctx, "--git-path", name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	return string(b), err
}
