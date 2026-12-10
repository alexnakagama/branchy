# 0036: Full-history search in Log (M41)

Status: accepted (2026-12-10), implemented.

## Decision
`ctrl+f` in Log searches the whole history; `/` stays the instant filter of the loaded rows.

1. **One prompt with a small syntax**: plain words → `--grep`, `@name` → `--author`, `+text` → `-S`, `~re` → `-G`, `path:p` → `-- p`, `"..."` for spaces, each prefix at most once. `parseLogQuery` (ui) parses it; `git.SearchLog` takes a `LogQuery` struct.
2. **Terms are ANDed**, ignoring case. Plain words join into one `--grep` value, so they match as a phrase and `--all-match` isn't needed.
3. **No option injection**: values are attached to their option (`--grep=v`, `-Sv`), and the path goes after `--` with literal pathspecs. `--no-textconv` keeps `-S`/`-G` from running a repo's textconv filters.
4. **A mode of the Log load, not a view**: `logView.query` goes through `loadLog`/`onLog` and reuses its generation number and cancel. `a`, `r` and auto-refresh re-run the search; the detail pane and Log actions work on the results.
5. **A flat list** without `--graph`, as filtered lanes look broken. The records are the same as `ListGraph`'s, so chips still show.
6. **Limits**: 500 results (`500+` in the title) and a 2 minute timeout, as pickaxe is slow in big repositories. `esc` (after clearing a `/` filter), a new search or `a` cancels a running one.
7. **A failed search** keeps what is on screen and restores its query, so refreshes don't retry the failing one.
8. **HEAD is read with each search**, since the results need not include it and `V`/`K`/`R` need it. It is read before the search, so they are refused if it moved meanwhile.

## Rejected
- Widening `/` to the whole history: it would make an instant filter wait on git.
- A separate search view: it would duplicate the Log's list, detail pane and actions.

## Cost and limits
- Message, author and regex terms are git patterns, so characters like `.` and `[` are not literal. Only `+text` is.
- A `"` can't be searched for.
- No graph, `--committer` or date ranges, and no search outside Log.

## Deviations from the plan
- `SearchLog` also passes `--no-textconv`.
- A search load reads HEAD (`Runner.HeadCommit`, `logMsg.head`); the plan had the Log actions work from the rows alone.
- `render.go` changed too, so the pane title doesn't get a second count.
