package git

// Interactive rebase (ADR 0014). This file holds the plan the user edits and
// the pure functions on it; irebase_scan.go reads the commits and
// irebase_run.go runs the rebase.

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// RebaseAction is what the rebase does with one commit.
type RebaseAction string

// The actions branchy offers. A reword is a pick with a Message.
const (
	ActionPick   RebaseAction = "pick"
	ActionSquash RebaseAction = "squash"
	ActionFixup  RebaseAction = "fixup"
	ActionDrop   RebaseAction = "drop"
)

// melds reports whether the commit is folded into the one before it.
func (a RebaseAction) melds() bool { return a == ActionSquash || a == ActionFixup }

// RebaseStep is one commit of the plan, in the order it is replayed.
type RebaseStep struct {
	Action RebaseAction
	Commit Commit
	// Message replaces the commit's message when set; only for ActionPick.
	Message string
}

// ErrNothingToChange is returned for a plan that would leave history as it is.
var ErrNothingToChange = errors.New("nothing to change")

// Validate says why steps can't be run on the scanned commits, or returns nil.
// steps must hold every scanned commit exactly once.
func (s RebaseScan) Validate(steps []RebaseStep) error {
	if len(steps) != len(s.Commits) {
		return fmt.Errorf("the plan has %d commits, the branch %d", len(steps), len(s.Commits))
	}
	left := make(map[string]bool, len(s.Commits))
	for _, c := range s.Commits {
		left[c.Hash] = true
	}
	kept := 0
	for _, st := range steps {
		h := st.Commit.Hash
		if !isFullHash(h) || !left[h] {
			return fmt.Errorf("the plan doesn't match the commits of the branch (%q)", h)
		}
		delete(left, h)
		switch st.Action {
		case ActionPick, ActionSquash, ActionFixup, ActionDrop:
		default:
			return fmt.Errorf("unknown action %q", st.Action)
		}
		if st.Message != "" {
			if st.Action != ActionPick {
				return fmt.Errorf("%s: only a picked commit can be reworded", short(h))
			}
			if strings.TrimSpace(st.Message) == "" || strings.ContainsRune(st.Message, 0) {
				return fmt.Errorf("%s: the new message is empty or invalid", short(h))
			}
		}
		if st.Action == ActionDrop {
			continue
		}
		if kept == 0 && st.Action.melds() {
			return fmt.Errorf("%s: nothing before it to %s into", short(h), st.Action)
		}
		kept++
	}
	if kept == 0 {
		return errors.New("every commit is dropped: reset the branch instead")
	}
	if s.FirstChanged(steps) < 0 {
		return ErrNothingToChange
	}
	return nil
}

// FirstChanged returns the index of the oldest commit the plan rewrites: it
// and everything after it get new ids. It returns -1 for an unchanged plan.
func (s RebaseScan) FirstChanged(steps []RebaseStep) int {
	for i, st := range steps {
		if i < len(s.Commits) && st.Action == ActionPick && st.Message == "" && st.Commit.Hash == s.Commits[i].Hash {
			continue
		}
		// Folding into the commit before rewrites that one too, even across
		// dropped commits. Everything before i is unchanged, so it is i-1.
		j := i
		for j < len(steps) && steps[j].Action == ActionDrop {
			j++
		}
		if j < len(steps) && steps[j].Action.melds() && i > 0 {
			return i - 1
		}
		return i
	}
	return -1
}

// short abbreviates a commit id for messages.
func short(h string) string { return h[:min(len(h), 7)] }

// shellQuote quotes s as one word for a POSIX shell.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// messagePath is the file holding the new message of step i.
func messagePath(dir string, i int) string { return filepath.Join(dir, "message-"+strconv.Itoa(i)) }

// todoText writes the rebase todo for steps on branch at head. dir holds the
// message files (messagePath) and, while the rebase runs, the recorded HEADs.
// The only text that reaches the shell is dir and the branch name, quoted;
// commit ids are validated hex.
//
// The guards, all of which stop the rebase rather than touch the wrong commit:
//   - the first line fails if git started from another commit or branch than
//     the scan's, since the todo would silently drop what it doesn't list;
//   - a commit can disappear after the todo is written (skipped, or empty), and
//     git then runs the following lines on the commit before it. So HEAD is
//     recorded before a pick that is reworded or folded into: the reword amends
//     only if HEAD moved, and a fold stops the rebase if it didn't;
//   - git forgets an exec line that is killed half-way, so the reword is listed
//     twice. The second is a no-op once the first has finished.
func todoText(dir, head, branch string, steps []RebaseStep) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `exec test "$(cat "$(git rev-parse --git-path rebase-merge/orig-head)")" = %s && `+
		`test "$(cat "$(git rev-parse --git-path rebase-merge/head-name)")" = %s || `+
		"{ echo 'branchy: the branch changed as the rebase started, abort it (X)' >&2; false; }\n",
		head, shellQuote("refs/heads/"+branch))
	for i, st := range steps {
		if st.Action != ActionPick {
			fmt.Fprintf(&sb, "%s %s\n", st.Action, st.Commit.Hash)
			continue
		}
		folded := foldedInto(steps, i)
		before := shellQuote(filepath.Join(dir, "head-"+strconv.Itoa(i)))
		if folded || st.Message != "" {
			fmt.Fprintf(&sb, "exec git rev-parse --verify HEAD >%s\n", before)
		}
		fmt.Fprintf(&sb, "pick %s\n", st.Commit.Hash)
		if st.Message != "" {
			done := shellQuote(filepath.Join(dir, "done-"+strconv.Itoa(i)))
			line := fmt.Sprintf(`exec test -e %s || { before=$(cat %s) && { test "$(git rev-parse HEAD)" = "$before" || `+
				"git commit --quiet --amend --only --allow-empty --cleanup=whitespace -F %s; } && : >%s; }\n",
				done, before, shellQuote(messagePath(dir, i)), done)
			sb.WriteString(line + line)
		}
		if folded {
			fmt.Fprintf(&sb, `exec before=$(cat %s) && test "$(git rev-parse HEAD)" != "$before" || `+
				"{ echo 'branchy: the commit to squash into was dropped, abort the rebase (X)' >&2; false; }\n", before)
		}
	}
	return sb.String()
}

// foldedInto reports whether a later step is squashed or fixed up into step i.
func foldedInto(steps []RebaseStep, i int) bool {
	for _, st := range steps[i+1:] {
		if st.Action != ActionDrop {
			return st.Action.melds()
		}
	}
	return false
}
