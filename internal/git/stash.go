package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Stash is one entry of the stash list. Stashes are identified by Hash, never
// by their position: positions shift after every push or drop.
type Stash struct {
	Hash  string
	Short string
	// Branch is the branch the stash was made on ("(no branch)" when detached),
	// or "" when the subject has an unknown form.
	Branch string
	// Message is the user message, or "<sha> <subject>" for a WIP stash. For an
	// unknown subject form it is the whole subject.
	Message string
	Date    time.Time
}

const (
	stashFields = 4
	stashFormat = "--format=%H%x00%h%x00%at%x00%gs%x00"

	// MaxStashMessage is the longest accepted stash message, in characters.
	MaxStashMessage = 200
)

// ListStashes lists stashes, newest first.
func (r Runner) ListStashes(ctx context.Context) ([]Stash, error) {
	res, err := r.Run(ctx, nil, "stash", "list", stashFormat)
	if err != nil {
		return nil, err
	}
	return parseStashes(res.Stdout)
}

func parseStashes(out string) ([]Stash, error) {
	recs, err := splitFields(out, stashFields, "stash list")
	if err != nil {
		return nil, err
	}
	var stashes []Stash
	for _, f := range recs {
		ts, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse stash list: bad date %q", f[2])
		}
		branch, msg := splitStashSubject(f[3])
		stashes = append(stashes, Stash{Hash: f[0], Short: f[1], Branch: branch, Message: msg, Date: time.Unix(ts, 0)})
	}
	return stashes, nil
}

// splitStashSubject splits "On <branch>: <msg>" and "WIP on <branch>: <rest>".
// A branch name can't contain ':' or a space, so the first ": " ends it.
func splitStashSubject(s string) (branch, msg string) {
	for _, prefix := range []string{"WIP on ", "On "} {
		if rest, ok := strings.CutPrefix(s, prefix); ok {
			if b, m, found := strings.Cut(rest, ": "); found {
				return b, m
			}
		}
	}
	return "", s
}

// ValidateStashMessage checks an optional stash message: one line, no control
// characters, at most MaxStashMessage characters. An empty message is fine.
func ValidateStashMessage(msg string) error {
	if utf8.RuneCountInString(msg) > MaxStashMessage {
		return fmt.Errorf("stash message is longer than %d characters", MaxStashMessage)
	}
	for _, c := range msg {
		if unicode.IsControl(c) {
			return errors.New("stash message must be a single line without control characters")
		}
	}
	return nil
}

// stashHashes returns the full hashes of all stashes, newest first.
func (r Runner) stashHashes(ctx context.Context) ([]string, error) {
	res, err := r.Run(ctx, nil, "stash", "list", "--format=%H")
	if err != nil {
		return nil, err
	}
	return strings.Fields(res.Stdout), nil
}

// ErrStashChanged is returned when a stash is no longer in the list.
var ErrStashChanged = errors.New("stash changed, refresh")

// resolveStash returns the current position of the stash with this hash. The
// hash must be a full stash hash as listed; it is matched exactly, so a
// prefix or a revision expression can never select another stash.
func (r Runner) resolveStash(ctx context.Context, hash string) (int, error) {
	if !hashRe.MatchString(hash) {
		return -1, fmt.Errorf("stash: invalid hash %q", hash)
	}
	hashes, err := r.stashHashes(ctx)
	if err != nil {
		return -1, err
	}
	for i, h := range hashes {
		if h == hash {
			return i, nil
		}
	}
	return -1, ErrStashChanged
}

// StashPush stashes tracked changes and untracked files (never ignored ones),
// with an optional message. It never reads git's English output to decide
// whether anything was stashed: it compares the stash list before and after.
func (r Runner) StashPush(ctx context.Context, message string) error {
	if err := ValidateStashMessage(message); err != nil {
		return err
	}
	has, err := r.HasCommits(ctx)
	if err != nil {
		return err
	}
	if !has {
		return errors.New("stash needs at least one commit")
	}
	before, err := r.stashHashes(ctx)
	if err != nil {
		return err
	}
	args := []string{"stash", "push", "--include-untracked", "--quiet"}
	if message != "" {
		// The message is the value of -m, so a leading '-' is not an option.
		args = append(args, "-m", message)
	}
	// No pathspec comes from us (the message is the value of -m), so literal
	// pathspecs can be off; with them on, git stashes the untracked files but
	// forgets to remove them from the work tree.
	plain := r
	plain.plainPathspecs = true
	if _, err := plain.Run(ctx, nil, args...); err != nil {
		return err
	}
	after, err := r.stashHashes(ctx)
	if err != nil {
		return err
	}
	// The count is compared too: re-stashing identical state within one second
	// produces the same commit hash.
	if len(after) == len(before) && (len(after) == 0 || after[0] == before[0]) {
		return errors.New("nothing to stash")
	}
	return nil
}

// StashApply applies a stash and keeps it, restoring staged state (--index).
// A refusal from git is returned as is.
func (r Runner) StashApply(ctx context.Context, hash string) error {
	if _, err := r.resolveStash(ctx, hash); err != nil {
		return err
	}
	// hash is validated hex, so it cannot be read as an option. Applying the
	// commit itself (not stash@{N}) can't hit a shifted position.
	_, err := r.Run(ctx, nil, "stash", "apply", "--index", hash)
	return err
}

// StashPop applies a stash and drops it only if it applied cleanly. When the
// apply fails or conflicts, the stash is kept.
func (r Runner) StashPop(ctx context.Context, hash string) error {
	if err := r.StashApply(ctx, hash); err != nil {
		return err
	}
	if err := r.StashDrop(ctx, hash); err != nil {
		return fmt.Errorf("applied, but the stash was not dropped: %w", err)
	}
	return nil
}

// StashDrop deletes a stash. The caller must confirm first.
func (r Runner) StashDrop(ctx context.Context, hash string) error {
	i, err := r.resolveStash(ctx, hash)
	if err != nil {
		return err
	}
	_, err = r.Run(ctx, nil, "stash", "drop", "--quiet", "stash@{"+strconv.Itoa(i)+"}")
	return err
}

// StashShow describes a stash: the tracked changes (a diff against the commit
// it was made on) followed by the untracked files it holds. It avoids
// `git stash show`, whose untracked support needs git 2.32.
func (r Runner) StashShow(ctx context.Context, hash string) (string, error) {
	if !hashRe.MatchString(hash) {
		return "", fmt.Errorf("stash show: invalid hash %q", hash)
	}
	res, err := r.Run(ctx, nil, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "-M",
		"--src-prefix=a/", "--dst-prefix=b/", "--end-of-options", hash+"^1", hash, "--")
	if err != nil {
		return "", err
	}
	out := res.Stdout
	// ^3 exists only when the stash holds untracked files (exit 1 = absent).
	rp, err := r.RunAllow(ctx, nil, []int{1}, "rev-parse", "--verify", "--quiet", "--end-of-options", hash+"^3")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(rp.Stdout) == "" {
		return out, nil
	}
	ls, err := r.Run(ctx, nil, "ls-tree", "-r", "--name-only", "-z", "--end-of-options", hash+"^3")
	if err != nil {
		return "", err
	}
	if ls.Stdout == "" {
		return out, nil
	}
	names := strings.Split(strings.TrimSuffix(ls.Stdout, "\x00"), "\x00")
	var sb strings.Builder
	sb.WriteString(out)
	if out != "" && !strings.HasSuffix(out, "\n") {
		sb.WriteByte('\n')
	}
	fmt.Fprintf(&sb, "\nUntracked files (%d):\n", len(names))
	for _, n := range names {
		// A name may contain a newline; it must not be able to fake a diff line.
		sb.WriteString("  " + strings.NewReplacer("\n", "?", "\r", "?").Replace(n) + "\n")
	}
	out = sb.String()
	return out, nil
}
