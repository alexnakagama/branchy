package git

// Git strips comment lines from the message it commits after a squash or a
// resolved conflict. A message line that happens to start with the comment
// prefix ("#123 fix") would be lost, so the rebase then uses another one.

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// commentChars are the stand-ins, tried in order.
var commentChars = []string{";", "%", "|", "~", "^", "\x01"}

// commentChar returns the comment character the rebase of rng with steps must
// use, or "" when the configured one starts no line of any message involved.
func (r Runner) commentChar(ctx context.Context, rng string, steps []RebaseStep) (string, error) {
	// Exit 1 means neither key is set.
	cfg, err := r.RunAllow(ctx, nil, []int{1}, "config", "--null", "--get-regexp", `^core\.comment(char|string)$`)
	if err != nil {
		return "", err
	}
	res, err := r.Run(ctx, nil, "log", "--format=%B%x00", "--no-show-signature", "--end-of-options", rng, "--")
	if err != nil {
		return "", err
	}
	messages := strings.Split(res.Stdout, "\x00")
	for _, s := range steps {
		messages = append(messages, s.Message)
	}
	return chooseCommentChar(parseCommentPrefix(cfg.Stdout), messages)
}

// chooseCommentChar returns "" if prefix is safe for messages, else the first
// stand-in that is. An empty prefix (core.commentChar=auto) is never kept.
func chooseCommentChar(prefix string, messages []string) (string, error) {
	used := func(p string) bool {
		return slices.ContainsFunc(messages, func(m string) bool {
			// splitFields-style records start with the newline between them.
			for line := range strings.Lines(strings.TrimLeft(m, "\n")) {
				if strings.HasPrefix(line, p) {
					return true
				}
			}
			return false
		})
	}
	if prefix != "" && !used(prefix) {
		return "", nil
	}
	for _, c := range commentChars {
		if !used(c) {
			return c, nil
		}
	}
	return "", errors.New("no unused comment character for these messages: rebase them with git")
}

// parseCommentPrefix reads `config --null --get-regexp` output
// ("<key>\n<value>\0" per entry, the last one wins) into the comment prefix,
// "" for auto.
func parseCommentPrefix(out string) string {
	prefix := "#"
	for _, entry := range strings.Split(out, "\x00") {
		if _, v, ok := strings.Cut(entry, "\n"); ok && v != "" {
			prefix = v
		}
	}
	if prefix == "auto" {
		return ""
	}
	return prefix
}
