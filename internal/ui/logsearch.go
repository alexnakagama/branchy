package ui

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// inSearch reports whether a search is on screen or running.
func (v *logView) inSearch() bool { return v.shownQuery != "" || v.searching }

// openLogSearch asks what to search the history for. An empty answer clears the
// search.
func (a *App) openLogSearch() tea.Cmd {
	validate := func(s string) error {
		_, err := parseLogQuery(s)
		return err
	}
	return a.openPrompt("Search history", a.lg.shownQuery, validate, a.searchLog)
}

// searchLog reloads the Log with the search query, or without one when it is
// empty. A search still running is cancelled.
func (a *App) searchLog(query string) tea.Cmd {
	a.lg.query = query
	a.err, a.info = "", ""
	return a.loadLog()
}

// parseLogQuery reads the text of the history search. Terms are separated by
// spaces: `@author`, `+text` (added or removed), `~regex` (in changed lines),
// `path:p`, and plain words, which search the message. "..." keeps spaces
// within a term; a term that starts with a quote is a plain word. A blank s
// gives an empty query.
func parseLogQuery(s string) (git.LogQuery, error) {
	var q git.LogQuery
	terms, err := splitTerms(s)
	if err != nil {
		return q, err
	}
	var words []string
	for _, t := range terms {
		prefix, field := "", (*string)(nil)
		switch {
		case strings.HasPrefix(t, "@"):
			prefix, field = "@", &q.Author
		case strings.HasPrefix(t, "+"):
			prefix, field = "+", &q.Pickaxe
		case strings.HasPrefix(t, "~"):
			prefix, field = "~", &q.Regex
		case strings.HasPrefix(t, "path:"):
			prefix, field = "path:", &q.Path
		}
		value := unquote(t[len(prefix):])
		switch {
		case value == "" && prefix == "":
			return git.LogQuery{}, errors.New("empty quotes")
		case value == "":
			return git.LogQuery{}, fmt.Errorf("%s needs a value", prefix)
		case field == nil:
			words = append(words, value)
		case *field != "":
			return git.LogQuery{}, fmt.Errorf("only one %s term is allowed", prefix)
		default:
			*field = value
		}
	}
	q.Text = strings.Join(words, " ")
	return q, nil
}

// splitTerms cuts s at the spaces outside quotes. The quotes are kept, so that
// a quoted "@x" is not read as a prefix.
func splitTerms(s string) ([]string, error) {
	var terms []string
	var b strings.Builder
	quoted := false
	for _, r := range s {
		if r == '"' {
			quoted = !quoted
		}
		if !quoted && unicode.IsSpace(r) {
			if b.Len() > 0 {
				terms = append(terms, b.String())
				b.Reset()
			}
			continue
		}
		b.WriteRune(r)
	}
	if quoted {
		return nil, errors.New("unclosed quote")
	}
	if b.Len() > 0 {
		terms = append(terms, b.String())
	}
	return terms, nil
}

func unquote(s string) string { return strings.ReplaceAll(s, `"`, "") }
