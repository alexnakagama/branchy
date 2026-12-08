package ui

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// tokensOf lists the spans of a hunk line as "class:text".
func tokensOf(line string, spans []tokSpan) []string {
	names := [tokCount]string{"none", "keyword", "string", "comment", "number", "type", "function", "operator", "literal"}
	var out []string
	for _, s := range spans {
		out = append(out, names[s.class]+":"+body(line)[s.start:s.end])
	}
	return out
}

func TestHighlightHunk(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		lines      []string
		want       [][]string // tokens each line must have, among others
	}{
		{"go", "a/b/app.go",
			[]string{` func f() string { // why`, `-	return "old"`, `+	return "new", 42, nil`},
			[][]string{
				{"keyword:func", "function:f", "type:string", "comment:// why"},
				{"keyword:return", `string:"old"`},
				{"keyword:return", `string:"new"`, "number:42", "literal:nil"},
			}},
		{"comment over a + and a context line", "app.go",
			[]string{`+/* start`, ` still a comment */`, ` var x int`},
			[][]string{{"comment:/* start"}, {"comment:still a comment */"}, {"keyword:var", "type:int"}}},
		{"each side lexed on its own", "app.go",
			[]string{`-/* gone`, `+var y = 1`, ` var z = 2 // */`},
			[][]string{{"comment:/* gone"}, {"keyword:var", "number:1"}, {"keyword:var", "number:2", "comment:// */"}}},
		{"no newline marker", "app.go",
			[]string{`-var a = 1`, `\ No newline at end of file`, `+var a = 2`},
			[][]string{{"number:1"}, nil, {"number:2"}}},
		{"crlf", "app.go",
			[]string{"+var s = \"a\"\r", "+var n = 7\r", ""},
			[][]string{{`string:"a"`}, {"keyword:var", "number:7"}, nil}},
		{"multibyte", "app.go",
			[]string{`+x := "世界 olá" // ção`},
			[][]string{{`string:"世界 olá"`, "comment:// ção"}}},
	} {
		got := highlightHunk(lexerFor(tc.path), tc.lines, time.Time{})
		if len(got) != len(tc.lines) {
			t.Errorf("%s: %d results for %d lines", tc.name, len(got), len(tc.lines))
			continue
		}
		for i, want := range tc.want {
			have := tokensOf(tc.lines[i], got[i])
			if want == nil && len(have) != 0 {
				t.Errorf("%s: line %d: want no tokens, got %q", tc.name, i, have)
			}
			for _, w := range want {
				if !slices.Contains(have, w) {
					t.Errorf("%s: line %d: missing %q in %q", tc.name, i, w, have)
				}
			}
		}
	}
}

func TestHighlightHunkSkips(t *testing.T) {
	for _, path := range []string{"", "notes.unknownext", "readme.txt", "noextension"} {
		if lexerFor(path) != nil {
			t.Errorf("lexerFor(%q) must be nil", path)
		}
	}
	lx := lexerFor("app.go")
	many := slices.Repeat([]string{"+x"}, maxSyntaxLines+1)
	long := []string{"+var a = 1", "+" + strings.Repeat("a", maxSyntaxLine+1)}
	for name, got := range map[string][][]tokSpan{
		"nil lexer":     highlightHunk(nil, []string{"+var a"}, time.Time{}),
		"no lines":      highlightHunk(lx, nil, time.Time{}),
		"too many":      highlightHunk(lx, many, time.Time{}),
		"line too long": highlightHunk(lx, long, time.Time{}),
		"out of time":   highlightHunk(lx, []string{"+var a"}, time.Now().Add(-time.Second)),
		"panic":         highlightHunk(brokenLexer{lx, nil}, []string{"+var a"}, time.Time{}),
		"altered text":  highlightHunk(brokenLexer{lx, []chroma.Token{{Type: chroma.Keyword, Value: "other"}}}, []string{"+var a"}, time.Time{}),
	} {
		if got != nil {
			t.Errorf("%s: want nil, got %v", name, got)
		}
	}

	prev := syntaxOn
	t.Cleanup(func() { syntaxOn = prev })
	syntaxOn = false
	if lexerFor("app.go") != nil {
		t.Error("lexerFor with highlighting off must be nil")
	}
}

func TestHighlightHunkKeepsWhatItLexedInTime(t *testing.T) {
	lines := slices.Repeat([]string{"+var a = 1"}, 3)
	deadline := time.Now().Add(500 * time.Millisecond)
	got := highlightHunk(slowLexer{lexerFor("a.go"), deadline}, lines, deadline)
	if len(got) != len(lines) || len(got[0]) == 0 || got[2] != nil {
		t.Errorf("want the first line only, got %v", got)
	}
}

func TestHighlightHunkLexesUpToTheByteLimit(t *testing.T) {
	line := "+var a = 1 //" + strings.Repeat("x", 1000)
	lines := slices.Repeat([]string{line}, 2*maxSyntaxHunk/len(line))
	got := highlightHunk(lexerFor("a.go"), lines, time.Time{})
	if len(got) != len(lines) {
		t.Fatalf("%d results for %d lines", len(got), len(lines))
	}
	last := maxSyntaxHunk/len(line) - 1
	if len(got[0]) == 0 || len(got[last]) == 0 || got[last+1] != nil || got[len(got)-1] != nil {
		t.Errorf("want the lines up to %d colored and no further", last)
	}
}

func TestRakuLexerIsDisabled(t *testing.T) {
	for _, path := range []string{"a.raku", "a.p6", "a.rakumod"} {
		if lx := lexerFor(path); lx != nil {
			t.Errorf("lexerFor(%q) = %s", path, lx.Config().Name)
		}
	}
	if lx := lexerFor("a.pl"); lx == nil || lx.Config().Name == "Raku" {
		t.Errorf("a.pl must still be highlighted as Perl, got %v", lx)
	}
	// Markdown fences and other embedded code look a lexer up by name.
	for _, name := range []string{"raku", "Raku", "perl6", "pl6"} {
		lx := lexers.Get(name)
		if lx == nil {
			continue
		}
		it, err := lx.Tokenise(nil, `q/a\/b/`)
		if err != nil {
			t.Fatal(err)
		}
		for tok := it(); tok != chroma.EOF; tok = it() {
			if tok.Type != chroma.Text {
				t.Errorf("lexer %q still lexes: %v", name, tok)
			}
		}
	}
}

func TestHighlightWithinAbandonsAStuckLexer(t *testing.T) {
	release := make(chan struct{})
	stuck := stuckLexer{lexerFor("a.go"), release}
	t.Cleanup(func() {
		close(release)
		// Every slot comes free once the abandoned lexers finish.
		for range maxLexing {
			lexSlots <- struct{}{}
		}
		for range maxLexing {
			<-lexSlots
		}
	})
	// One more than there are slots: the last cannot even start.
	for range maxLexing + 1 {
		start := time.Now()
		if got := highlightWithin(stuck, []string{"+var a"}, start.Add(10*time.Millisecond)); got != nil {
			t.Fatalf("got %v", got)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("waited %v", d)
		}
	}
}

// stuckLexer does not return until released.
type stuckLexer struct {
	chroma.Lexer
	release chan struct{}
}

func (s stuckLexer) Tokenise(*chroma.TokeniseOptions, string) (chroma.Iterator, error) {
	<-s.release
	return chroma.Literator(), nil
}

// slowLexer emits one token in time and the next after the deadline.
type slowLexer struct {
	chroma.Lexer
	deadline time.Time
}

func (s slowLexer) Tokenise(*chroma.TokeniseOptions, string) (chroma.Iterator, error) {
	n := 0
	return func() chroma.Token {
		n++
		if n == 1 {
			return chroma.Token{Type: chroma.Keyword, Value: "var"}
		}
		time.Sleep(time.Until(s.deadline) + time.Millisecond)
		return chroma.Token{Type: chroma.Text, Value: " a = 1\n"}
	}, nil
}

// brokenLexer emits the given tokens, or panics when it has none.
type brokenLexer struct {
	chroma.Lexer
	tokens []chroma.Token
}

func (b brokenLexer) Tokenise(*chroma.TokeniseOptions, string) (chroma.Iterator, error) {
	if b.tokens == nil {
		panic("broken lexer")
	}
	return chroma.Literator(b.tokens...), nil
}

// Whatever the content, spans are ordered, inside the line and on rune
// boundaries, so painting them never breaks a line.
func FuzzHighlightHunk(f *testing.F) {
	f.Add("a.go", "+/* x\n-\"y\n z := `")
	f.Add("a.py", "+'''\n x\r\n-def f(:")
	f.Add("a.html", "+<script>let a='</\n <style>")
	f.Add("a.md", "+```go\n func\n-**")
	f.Add("a.php", "+<?php $a = <<<EOT\n x")
	f.Add("a.sh", "+cat <<EOF\n $( ${\n-`")
	f.Fuzz(func(t *testing.T, path, text string) {
		lines := splitLines(sanitizeBlock(text))
		got := highlightHunk(lexerFor(path), lines, time.Now().Add(syntaxBudget))
		if got == nil {
			return
		}
		if len(got) != len(lines) {
			t.Fatalf("%d results for %d lines", len(got), len(lines))
		}
		for i, spans := range got {
			b, at := body(lines[i]), 0
			for _, s := range spans {
				if s.start < at || s.end <= s.start || s.end > len(b) || s.class == tokNone || s.class >= tokCount {
					t.Fatalf("line %q: bad span %+v", b, s)
				}
				if !utf8.ValidString(b[s.start:s.end]) {
					t.Fatalf("line %q: span %+v splits a rune", b, s)
				}
				at = s.end
			}
		}
	})
}
