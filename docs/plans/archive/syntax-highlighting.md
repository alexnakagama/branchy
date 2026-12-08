Status: done 2026-12-08
# Syntax highlighting in diff panes
**Goal:** Colour code tokens in every diff pane (status, hunks, log, reflog, rebase, compare, stash). All of them go through `renderDiff`. Keep the line tints and word highlights.   **ADR:** to write, `docs/decisions/0018-syntax-highlighting.md`

## Decisions
- Use `github.com/alecthomas/chroma/v2` for lexing only. It is pure Go, so no exec and ADR 0001 still holds. Chroma's styles and formatters are not used.
- Use our own palette of about 8 token classes (keyword, string, comment, number, type, function, operator, literal) in the 256-colour set, in `styles.go`. Chosen by the user.
- Highlight all hunk lines (chosen by the user). The syntax colour sets only the foreground. Added and removed lines keep `colAddBg`/`colDelBg`. Plain text on them stays green or red as now.
- Word-diff spans keep `styleAddWord`/`styleDelWord` unchanged (bold white on the strong tint). Changed words still stand out.
- Lex each hunk as two texts: the old side (context and `-` lines) and the new side (context and `+` lines). Multi-line strings and comments then come out right on both sides. Context lines take their tokens from the new side.
- Pick the lexer by file name only (`lexers.Match(path)`), with no content sniffing, which is slow. An unknown type renders as it does today.
- On by default. `BRANCHY_SYNTAX=off` turns it off through `ui.SetSyntax`, copying `SetIcons` and `BRANCHY_ICONS` (chosen by the user).
- Lex inside `renderDiff`, which already runs in a Cmd (`drawDetail`, detail.go:82). No token cache: a resize re-lexes, just as it already recomputes word diffs.

## Assumptions
- Lip Gloss v2 and Bubble Tea downsample colours and honour `NO_COLOR` at output, so painters can always emit 256-colour codes.
- ⚠ Chroma tokens map cleanly to byte offsets in `body(l)`. Check against CRLF lines and lexers that emit `\n` inside tokens.
- ⚠ Lexing is fast enough. The guard is: skip a file whose hunks exceed 5000 lines or any line longer than 2000 bytes. Check with `BenchmarkRenderDiff` (diffview_test.go:263).
- `diff --cc` (combined) output is not highlighted (`combined`, diffview.go:115).

## Touches
- `go.mod`, `go.sum` (add chroma)
- `internal/ui/styles.go` (token colours, `SetSyntax`)
- `internal/ui/syntax.go` (new: lexer pick and hunk tokenising), `internal/ui/syntax_test.go` (new)
- `internal/ui/diffview.go`, `internal/ui/diffrows.go` (painter set, span merging)
- `internal/ui/diffview_test.go`, `internal/ui/render_test.go`
- `cmd/branchy/main.go` (env wiring)
- Docs: `README.md`, `docs/keys.md`, `docs/conventions.md`, `docs/roadmap.md`, new ADR

## Risks
- Painter count grows to 3 line kinds × about 9 classes. They are built once per `renderDiff` with `newPainter`, so the cost should be small, but check the benchmark.
- Truncation: token spans must be clamped to `kept`, as the word marks already are (diffrows.go:58-66). Otherwise a cut line could carry a broken escape sequence.
- Colour contrast of the palette on bg 22 and 52 needs an eye check in a real terminal (`/run`).
