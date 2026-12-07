package ui

import (
	"context"
	"strings"

	"github.com/alexnakagama/branchy/internal/git"
)

// The commit detail shared by Log, Reflog and Rebase: a header drawn by
// branchy, then git's diffstat and patch.

const (
	commitDateFormat = "2006-01-02 15:04 -0700"
	// maxMessageLines caps a commit message or note in the header.
	maxMessageLines = 500
)

// loadCommit fetches the commit with the given hash for the right pane.
func loadCommit(g git.Runner, hash string, patch bool) detailLoader {
	return func(ctx context.Context) (detailResult, error) {
		info, err := g.CommitInfo(ctx, hash)
		if err != nil {
			return detailResult{}, err
		}
		out, err := g.Show(ctx, hash, patch)
		if err != nil {
			return detailResult{}, err
		}
		return detailResult{text: out, diff: true, head: commitHead(info)}, nil
	}
}

// commitHead draws the header of a commit: who, when and where it is, then the
// message. The message is not diff text and is never colored as one.
func commitHead(c git.CommitInfo) func(width int) []string {
	return func(width int) []string {
		rows := []kvRow{{key: "commit", val: []piece{{c.Hash, styleYellow}}}}
		if len(c.Refs) > 0 {
			rows = append(rows, kvRow{key: "refs", val: refLabels(c.Refs)})
		}
		if len(c.Parents) > 1 {
			short := make([]string, len(c.Parents))
			for i, p := range c.Parents {
				short[i] = shortHash(p)
			}
			rows = append(rows, kv("merge", strings.Join(short, " ")))
		}
		person := func(name, email string) kvRow { return kv("", name+" <"+email+">") }
		author := person(c.Author, c.AuthorEmail)
		author.key = "author"
		date := kvRow{key: "date", val: []piece{
			{text: c.AuthorDate.Format(commitDateFormat)},
			{"(" + relTime(c.AuthorDate) + ")", styleDim},
		}}
		rows = append(rows, author, date)
		if c.Committer != c.Author || c.CommitterEmail != c.AuthorEmail {
			committer := person(c.Committer, c.CommitterEmail)
			committer.key = "committer"
			rows = append(rows, committer)
		}
		if !c.CommitDate.Equal(c.AuthorDate) {
			rows = append(rows, kv("committed", c.CommitDate.Format(commitDateFormat)))
		}

		out := append(kvBlock(rows, width), "")
		out = append(out, messageRows(c.Message, width, true)...)
		if c.Notes != "" {
			out = append(out, "", styleDim.Render("Notes:"))
			out = append(out, messageRows(c.Notes, width, false)...)
		}
		return append(out, "")
	}
}

// messageRows indents free text, sanitized, capped and cut to width. With
// subject the first line is bold.
func messageRows(msg string, width int, subject bool) []string {
	lines := splitLines(sanitizeBlock(capLines(msg, maxMessageLines)))
	for i, l := range lines {
		if subject && i == 0 {
			l = styleBold.Render(l)
		}
		l = "    " + l
		if width > 0 {
			l = fit(l, width)
		}
		lines[i] = l
	}
	return lines
}
