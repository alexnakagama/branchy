package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// PushResult is one ref line of `git push --porcelain`.
type PushResult struct {
	// Flag is git's status character: ' ' fast-forward, '+' forced, '-'
	// deleted, '*' new ref, '!' rejected, '=' up to date.
	Flag byte
	// Src and Dst are the local and remote ref; Src is empty for a delete.
	Src, Dst string
	// Summary is "old..new", "old...new" or a bracketed word such as
	// "[rejected]"; Reason is the text in parentheses after it, if any. Both
	// can hold text chosen by the remote.
	Summary, Reason string
}

// behind reports a ref refused only because the remote has commits it lacks.
func (p PushResult) behind() bool {
	return p.Flag == '!' && p.Summary == "[rejected]" &&
		(p.Reason == "fetch first" || p.Reason == "non-fast-forward")
}

// PushRejectedError reports the refs a push did not update.
type PushRejectedError struct {
	// Refs are the rejected lines; there is at least one.
	Refs []PushResult
	// Upstream is set ("refs/remotes/…") when the current branch was refused
	// because its upstream moved ahead, so rebasing onto it would help.
	Upstream string
	// Detail is what the remote said, if anything.
	Detail string
	// Branch is the branch that was pushed, set along with Upstream.
	Branch string
	// Partial is set when the same push did update something: another ref,
	// or another of the remote's push URLs.
	Partial bool
}

func (e *PushRejectedError) Error() string {
	if e.Partial {
		ref := e.Refs[0]
		return "push only partly succeeded: something was updated, but " + shortRef(ref.Dst) + " " +
			ref.Summary + " (" + ref.Reason + ")"
	}
	if e.Upstream != "" {
		return "push rejected: the remote has commits you don't have"
	}
	ref := e.Refs[0]
	if ref.Reason == "stale info" {
		return "push rejected: the remote branch changed since your last fetch; fetch (f) and look again"
	}
	msg := "push rejected: " + shortRef(ref.Dst) + " " + ref.Summary
	if ref.Reason != "" {
		msg += " (" + ref.Reason + ")"
	}
	if e.Detail != "" {
		msg += "\n" + e.Detail
	}
	return msg
}

// parsePushPorcelain parses `git push --porcelain` stdout: after a "To <url>"
// line, one "<flag>\t<src>:<dst>\t<summary>[ (<reason>)]" line per ref. Other
// lines (hook output, "Done", upstream notices) are skipped.
func parsePushPorcelain(out string) ([]PushResult, error) {
	var results []PushResult
	started := false
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "To ") {
			started = true
			continue
		}
		if !started || len(line) < 2 || line[1] != '\t' || !strings.ContainsRune(" +-*!=", rune(line[0])) {
			continue
		}
		refs, status, ok := strings.Cut(line[2:], "\t")
		src, dst, ok2 := strings.Cut(refs, ":")
		if !ok || !ok2 || dst == "" || status == "" {
			return nil, fmt.Errorf("parse push: malformed line %q", line)
		}
		p := PushResult{Flag: line[0], Src: src, Dst: dst}
		// A bracketed summary holds spaces, a hash range does not.
		end := strings.IndexByte(status, ' ')
		if strings.HasPrefix(status, "[") {
			if i := strings.IndexByte(status, ']'); i >= 0 {
				end = i + 1
			}
		}
		if end < 0 || end >= len(status) {
			p.Summary = status
		} else {
			p.Summary = status[:end]
			reason := strings.TrimPrefix(status[end:], " ")
			p.Reason = strings.TrimSuffix(strings.TrimPrefix(reason, "("), ")")
		}
		results = append(results, p)
	}
	return results, nil
}

// runPush runs a `push --porcelain` command. Exit 1 covers both a rejected ref,
// returned as a *PushRejectedError, and failures such as a pre-push hook, which
// have no rejected line and stay plain errors.
func (r Runner) runPush(ctx context.Context, args []string) ([]PushResult, error) {
	res, err := r.RunAllow(ctx, nil, []int{1}, args...)
	if err != nil {
		return nil, err
	}
	results, err := parsePushPorcelain(res.Stdout)
	if err != nil {
		return nil, err
	}
	var rejected []PushResult
	updated := false
	for _, p := range results {
		switch p.Flag {
		case '!':
			rejected = append(rejected, p)
		case '=':
		default:
			updated = true
		}
	}
	if len(rejected) > 0 {
		return results, &PushRejectedError{Refs: rejected, Partial: updated, Detail: remoteMessages(res.Stderr)}
	}
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(res.Stderr)
		if msg == "" {
			msg = "failed with exit code " + strconv.Itoa(res.ExitCode)
		}
		return nil, fmt.Errorf("git push: %w", errors.New(msg))
	}
	return results, nil
}

// remoteMessages returns the first lines the remote sent on stderr.
func remoteMessages(stderr string) string {
	var lines []string
	for _, l := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(l, "remote:") && len(lines) < 2 {
			lines = append(lines, strings.TrimSpace(l))
		}
	}
	return strings.Join(lines, "\n")
}

// pushSummary says what a successful push to remote did. Tags sent along
// (push.followTags) are counted apart from the branch.
func (r Runner) pushSummary(ctx context.Context, remote string, results []PushResult) string {
	var changed []PushResult
	tags := 0
	for _, p := range results {
		switch {
		case p.Flag == '=':
		case strings.HasPrefix(p.Dst, "refs/tags/"):
			tags++
		default:
			changed = append(changed, p)
		}
	}
	tagText := strconv.Itoa(tags) + " tags"
	if tags == 1 {
		tagText = "1 tag"
	}
	switch {
	case len(changed) == 0 && tags == 0:
		return "already up to date"
	case len(changed) == 0:
		return "pushed " + tagText + " to " + remote
	}
	msg := fmt.Sprintf("pushed %d refs to %s", len(changed), remote)
	if len(changed) == 1 {
		msg = r.refSummary(ctx, remote, changed[0])
	}
	if tags > 0 {
		msg += " and " + tagText
	}
	return msg
}

// refSummary says what happened to one ref.
func (r Runner) refSummary(ctx context.Context, remote string, p PushResult) string {
	dst := remote + "/" + shortRef(p.Dst)
	switch p.Flag {
	case '*':
		if strings.HasPrefix(p.Dst, "refs/heads/") {
			return "new branch " + dst
		}
	case '+':
		return "force pushed to " + dst
	case '-':
		return "deleted " + dst
	case ' ':
		if n, ok := r.countRange(ctx, p.Summary); ok {
			if n == 1 {
				return "pushed 1 commit to " + dst
			}
			return fmt.Sprintf("pushed %d commits to %s", n, dst)
		}
	}
	return "pushed to " + dst
}

// countRange counts the commits of an "old..new" push summary. A failure only
// costs the number in the message, so it is not an error.
func (r Runner) countRange(ctx context.Context, summary string) (int, bool) {
	old, tip, ok := strings.Cut(summary, "..")
	if !ok || !hashRe.MatchString(old) || !hashRe.MatchString(tip) {
		return 0, false
	}
	res, err := r.Run(ctx, nil, "rev-list", "--count", "--end-of-options", old+".."+tip, "--")
	if err != nil {
		return 0, false
	}
	n, err := parseCount(strings.TrimSuffix(res.Stdout, "\n"))
	return n, err == nil
}
