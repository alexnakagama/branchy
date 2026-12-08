# 0018: Syntax highlighting in diff panes (M24)

Status: accepted (2026-12-08), implemented

## Decision
Every diff pane colors code tokens. All of them go through `renderDiff`, so there is one implementation.

1. **Lexing** is `github.com/alecthomas/chroma/v2`, pure Go and used for lexing only; its styles and formatters are not used. Nothing is executed, so ADR 0001 holds.
2. **Lexer** is picked by file name (`lexerFor`), never by sniffing content. Unknown and plain-text files, and combined diffs, look as before.
3. **Hunks** are lexed as two texts, old (context and `-`) and new (context and `+`), so strings and comments over several lines come out right on both sides. Context lines take the new side.
4. **Colors** are eight classes of our own (`styles.go`): keyword 176, string 186, comment 249, number 215, type 79, function 111, operator 152, literal 209. They set only the foreground: added and removed lines keep their tint, plain text on them stays green or red, and changed words keep `styleAddWord`/`styleDelWord`.
5. **Off switch:** on by default; `BRANCHY_SYNTAX=off` (or `0`, `false`, `no`) turns it off.

## Untrusted content
The text being lexed is whatever the repository holds, and chroma's lexers are backtracking regexps.

- A hunk with more than 5000 lines or a line over 2000 bytes is not lexed, and only its first 64 KiB are.
- The Raku lexer is replaced in chroma's registry by one that colors nothing: a crafted hunk made it allocate quadratic memory (55 MiB for 16 KiB), and it rewrites its shared rules while lexing. Review this when upgrading chroma.
- Lexing stops after 250ms per render (`syntaxBudget`); what is left then is drawn without token colors. It is checked between tokens, and lexers for embedded languages (PHP, templates) lex a whole hunk in one step (ERB took 5.5s on 16 KiB of `<%`), so the render also stops waiting 50ms after the budget (`highlightWithin`). The abandoned lexer finishes in the background; at most 4 run at once. Chroma also limits each regexp match to 250ms.
- A lexer panic is recovered.
- Every token must equal the source bytes at its offset, or the hunk gets no colors. Chroma's CRLF rewriting is turned off.
- Colors are only escape sequences around slices of already sanitized text, and spans stop where a line is cut.

## Differences from the plan
- The time budget, the byte limit, the Raku replacement, the recover and the token check are additions.
- The plan wanted a 5000-line diff within about 3x of the time without highlighting. Chroma lexes Go at about 10 lines a millisecond, so that is not reachable: `BenchmarkRenderDiff/go` goes from 11ms to about 260ms, which is the budget. The render runs in a Cmd, so the UI does not block.
- The comment color is 249, one step lighter than first tried, for contrast on the add tint.

## Cost
- About 8ms more at startup (chroma loads its lexer list) and a larger binary.
- A very large diff is only partly colored, and `.raku` files not at all.
- A hunk that starts inside a comment or string is lexed as code, and chroma's Go lexer does not color a block comment whose end is outside the hunk.
- The palette was meant for dark terminals; [ADR 0019](0019-adaptive-theme.md) added a light one.
- A resize lexes again; there is no token cache.
