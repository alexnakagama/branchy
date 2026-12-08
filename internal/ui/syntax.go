package ui

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Syntax highlighting: which bytes of a diff line are which kind of code
// token. Chroma only lexes; the colors are ours (styles.go).
//
// The content is whatever a repository holds, and chroma's lexers are
// backtracking regexps, so every input is bounded in size and in time, and any
// surprise leaves the hunk in its plain diff colors.

// Chroma's Raku lexer recurses once per escaped delimiter and copies the rest
// of the text each time: a crafted hunk would take gigabytes, which no recover
// catches. It also rewrites its shared rules while lexing, a data race. Other
// lexers reach it by name (a Markdown fence), so it is replaced in the registry
// by one that colors nothing.
func init() {
	lexers.Register(chroma.MustNewLexer(
		&chroma.Config{Name: "Raku", Aliases: []string{"perl6", "pl6", "raku"}},
		lexers.PlaintextRules))
}

const (
	maxSyntaxLines = maxDetailLines
	maxSyntaxLine  = 2000 // bytes; longer lines are minified or data
	// maxSyntaxHunk is how many bytes of a hunk are lexed; the lines after are
	// not colored. It also bounds what a lexer with quadratic memory can take.
	maxSyntaxHunk = 64 << 10
	// syntaxBudget is how long one render may spend lexing; whatever is left
	// then is drawn without token colors. Chroma lexes Go at about 10 lines a
	// millisecond, so ordinary diffs are far inside it.
	syntaxBudget = 250 * time.Millisecond
	// syntaxGrace is how far past the budget a render waits for a lexer that is
	// inside one long step, before giving up on it.
	syntaxGrace = 50 * time.Millisecond
	// maxLexing bounds the lexers running at once, abandoned ones included, so
	// that they cannot pile up as the selection moves.
	maxLexing = 4
)

// lexSlots holds one value for every lexer running.
var lexSlots = make(chan struct{}, maxLexing)

// tokSpan is a half-open byte range of a line's body holding one kind of token.
type tokSpan struct {
	start, end int
	class      tokClass
}

// lexerFor picks a lexer by file name only (sniffing the content is slow). It
// is nil when there is nothing to highlight.
func lexerFor(path string) chroma.Lexer {
	if !syntaxOn || path == "" {
		return nil
	}
	lx := lexers.Match(filepath.Base(path))
	if lx == nil || lx.Config().Name == "plaintext" {
		return nil
	}
	return lx
}

// highlightWithin is highlightHunk that returns by the deadline even when the
// lexer does not: the lexers of embedded languages work through a whole hunk
// before the first token. An abandoned lexer finishes on its own (the input is
// bounded) and keeps its slot until then. lines must not be changed.
func highlightWithin(lx chroma.Lexer, lines []string, deadline time.Time) [][]tokSpan {
	timeout := time.NewTimer(time.Until(deadline) + syntaxGrace)
	defer timeout.Stop()
	select {
	case lexSlots <- struct{}{}:
	case <-timeout.C:
		return nil
	}
	done := make(chan [][]tokSpan, 1) // never blocks an abandoned lexer
	go func() {
		defer func() { <-lexSlots }()
		done <- highlightHunk(lx, lines, deadline)
	}()
	select {
	case out := <-done:
		return out
	case <-timeout.C:
		return nil
	}
}

// highlightHunk lexes the lines of a hunk, signs included, and returns the
// token spans of each, sorted and not overlapping. The old and the new side
// are lexed as two texts so that strings and comments running over several
// lines come out right; context lines take the new side's tokens.
//
// Only the lines within maxSyntaxHunk bytes are lexed. It returns nil for a
// nil lexer, too many lines or too long a one, a deadline that
// has already passed (the zero time is none) or a lexer that fails. A deadline
// reached while lexing keeps the spans found so far.
func highlightHunk(lx chroma.Lexer, lines []string, deadline time.Time) (out [][]tokSpan) {
	if lx == nil || len(lines) == 0 || len(lines) > maxSyntaxLines || late(deadline) {
		return nil
	}
	size, lexed, deleted := 0, 0, false
	for _, l := range lines {
		if len(body(l)) > maxSyntaxLine {
			return nil
		}
		if size += len(l); size <= maxSyntaxHunk {
			lexed++
			deleted = deleted || sign(l) == '-'
		}
	}
	// Chroma panics on a broken lexer definition; that must not end the program.
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	out = make([][]tokSpan, len(lines))
	side := func(own byte) bool {
		var idx []int // the lines that make up this side
		var text strings.Builder
		for i, l := range lines[:lexed] {
			if c := sign(l); c == own || c == ' ' {
				idx = append(idx, i)
				text.WriteString(body(l))
				text.WriteByte('\n')
			}
		}
		spans, ok := lexLines(lx, text.String(), len(idx), deadline)
		if !ok {
			return false
		}
		for k, i := range idx {
			// The old side only supplies the removed lines.
			if own == '+' || sign(lines[i]) == own {
				out[i] = spans[k]
			}
		}
		return true
	}
	if deleted && !side('-') {
		return nil
	}
	if !side('+') {
		return nil
	}
	return out
}

func late(deadline time.Time) bool {
	return !deadline.IsZero() && time.Now().After(deadline)
}

// lexLines lexes text, which is n lines each ending in "\n", into the spans of
// every line, stopping at the deadline. The deadline is checked between tokens
// only: a lexer that does its work in one step can overrun it. ok is false when the lexer fails or
// emits tokens that are not the text, which would misplace the colors.
func lexLines(lx chroma.Lexer, text string, n int, deadline time.Time) (spans [][]tokSpan, ok bool) {
	spans = make([][]tokSpan, n)
	if late(deadline) {
		return spans, true
	}
	// EnsureLF would turn "\r\n" into "\n" and shift every offset after it.
	next, err := lx.Tokenise(&chroma.TokeniseOptions{State: "root"}, text)
	if err != nil {
		return nil, false
	}
	line, col, done := 0, 0, 0
	for t := next(); t != chroma.EOF && done < len(text); t = next() {
		if late(deadline) {
			break
		}
		// A lexer may add a final newline of its own.
		v := t.Value[:min(len(t.Value), len(text)-done)]
		if text[done:done+len(v)] != v {
			return nil, false
		}
		done += len(v)
		class := classOf(t.Type)
		for v != "" {
			part, rest, newline := strings.Cut(v, "\n")
			if class != tokNone && part != "" {
				spans[line] = addSpan(spans[line], tokSpan{col, col + len(part), class})
			}
			col += len(part)
			if newline {
				line, col = line+1, 0
			}
			v = rest
		}
	}
	return spans, true
}

// addSpan appends s, joining it to a neighbour of the same class.
func addSpan(spans []tokSpan, s tokSpan) []tokSpan {
	if n := len(spans); n > 0 && spans[n-1].end == s.start && spans[n-1].class == s.class {
		spans[n-1].end = s.end
		return spans
	}
	return append(spans, s)
}

// classOf maps chroma's token types onto our few colors.
func classOf(t chroma.TokenType) tokClass {
	switch t {
	case chroma.KeywordType, chroma.NameClass, chroma.NameException:
		return tokType
	case chroma.KeywordConstant, chroma.NameConstant:
		return tokLiteral
	case chroma.NameFunction, chroma.NameFunctionMagic, chroma.NameBuiltin, chroma.NameDecorator:
		return tokFunction
	case chroma.NameTag, chroma.OperatorWord: // markup tags, YAML keys, "and"
		return tokKeyword
	}
	switch {
	case t.Category() == chroma.Keyword:
		return tokKeyword
	case t.Category() == chroma.Comment:
		return tokComment
	case t.Category() == chroma.Operator:
		return tokOperator
	case t.SubCategory() == chroma.LiteralString:
		return tokString
	case t.SubCategory() == chroma.LiteralNumber:
		return tokNumber
	case t.Category() == chroma.Literal:
		return tokLiteral
	}
	return tokNone
}
