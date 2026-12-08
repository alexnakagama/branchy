# Tasks: syntax highlighting in diff panes
Status: not started

- [ ] 1. Add chroma, the token palette and the off switch
  - edit: `go.mod`/`go.sum` (`go get github.com/alecthomas/chroma/v2`), `internal/ui/styles.go`, `internal/ui/render_test.go` | read: `internal/ui/styles.go:45-75`, `internal/ui/render_test.go:28-41`
  - contract: `type tokClass uint8` with `tokNone` (= 0) and the classes keyword, string, comment, number, type, function, operator, literal; `var syntaxFg [tokCount]color.Color`; `var syntaxOn = true`; `SetSyntax(name string)` sets it to false for "off", "0", "false" or "no" (trimmed, any case)
  - done: `go test ./internal/ui -run 'TestSetSyntax|TestSetIcons'`

- [ ] 2. Tokenise hunks into byte spans
  - edit: `internal/ui/syntax.go` (new), `internal/ui/syntax_test.go` (new) | read: `internal/ui/worddiff.go:21-23`, `internal/ui/diffview.go:145-160`
  - contract: `type tokSpan struct{ start, end int; class tokClass }`. The offsets are bytes in `body(l)`, sorted and non-overlapping, and only classes other than `tokNone` are kept.
  - contract: `lexerFor(path string) chroma.Lexer` returns nil when `!syntaxOn`, for no match, or for the plaintext lexer. It uses `lexers.Match(filepath.Base(path))`.
  - contract: `highlightHunk(lx chroma.Lexer, lines []string) [][]tokSpan` takes raw lines with their signs and returns results in the same order. `-` lines come from the old-side text, and `+` and ` ` lines from the new-side text. A `\` line gets nil. It returns nil for a nil lexer, more than 5000 lines, or a line over 2000 bytes. Map chroma token types to tokClass by category (`TokenType.Category()`/`SubCategory()`).
  - fixtures: a Go hunk (keyword, string, comment), a `/* */` comment that spans a `+` and a context line, an unknown extension (nil), the size guard (nil), and a CRLF line
  - done: `go test ./internal/ui -run TestHighlightHunk`

--- session cut: tokenizer -> renderer ---

- [ ] 3. Paint token spans in diff rows
  - edit: `internal/ui/diffview.go`, `internal/ui/diffrows.go`, `internal/ui/diffview_test.go` | read: `internal/ui/diffview.go:36-93`, `internal/ui/diffview.go:127-209`, `internal/ui/diffrows.go:52-117`
  - contract: `diffRenderer` gains `lexer chroma.Lexer`, set in `file()` from `h.file.Path` after `fileHeader` and reset at the end of the file. It also gains painters `ctxTok, addTok, delTok [tokCount]painter`, built in `renderDiff` as `styleAddLine`/`styleDelLine`/plain with `Foreground(syntaxFg[c])`. Index `tokNone` is the current `add`/`del` painter, or an empty painter for context lines.
  - contract: `hunk()` calls `highlightHunk(r.lexer, r.src[start:end])` next to `r.pairs`. `tinted` becomes `tinted(oldN, newN int, l string, marks []span, toks []tokSpan, line *[tokCount]painter, word painter) string`. It walks the merged boundaries of marks and toks, and word marks win over tokens. Every span is clamped to `kept`. The padding keeps the `tokNone` painter. Context lines use the same walk with `ctxTok` and no padding.
  - tests: `TestRenderDiffSyntax`: a Go diff where `func` on context and `+` lines is wrapped in the keyword painter, and the word span is still `styleAddWord`. Add an off case (`syntaxOn=false`), whose rows must equal today's output. The existing `TestRenderDiff*` tests and `ansi.Strip` output stay unchanged.
  - done: `go test ./internal/ui -run 'TestRenderDiff|TestWordDiff|TestHunkMarkMatchesRenderedHunk|TestDrawDetailKeepsHunkLineIndexes'`

- [ ] 4. Check performance on a large diff
  - edit: `internal/ui/diffview_test.go` (extend `BenchmarkRenderDiff` at :263 with a large Go-file diff, syntax on and off)
  - contract: a 5000-line diff with syntax on renders in under about 3× the off time. If not, tighten the guards in `highlightHunk`.
  - done: `go test ./internal/ui -run '^$' -bench BenchmarkRenderDiff -benchmem`

- [ ] 5. Wire the env var
  - edit: `cmd/branchy/main.go` (`ui.SetSyntax(os.Getenv("BRANCHY_SYNTAX"))` next to `SetIcons`, :46-47)
  - done: `go build ./... && gofmt -l . && go vet ./... && go test ./...`, then `/run` to check the colours on the green and red tints

## Fresh session
- [ ] 6. Write `docs/decisions/0018-syntax-highlighting.md` from `git diff` and `PLAN.md`
  - done: it records the shipped behaviour, the palette, the guards, and any changes from `PLAN.md`
- [ ] 7. Update the docs: add `BRANCHY_SYNTAX` wherever `BRANCHY_ICONS` is documented (`README.md`, `docs/keys.md`, `docs/conventions.md`). In `docs/roadmap.md`, add M24 and drop "syntax highlighting" from M20's out-of-scope list. Add the chroma dependency note to `docs/architecture.md`.
  - done: `grep -rn BRANCHY_SYNTAX README.md docs` hits each file
