Status: done 2026-12-10
# Full-history search in Log (M41)
**Goal:** Search the whole history (message, author, pickaxe, regex, path) from Log instead of filtering only the 500 loaded rows. Results replace the list; detail pane and Log actions keep working.   **ADR:** `docs/decisions/0036-log-search.md`

## Decisions
- `ctrl+f` opens a one-line prompt (`openPrompt`); `/` stays the instant local filter. `ctrl+f` is unbound everywhere today.
- Query syntax, space-separated terms: plain words → `--grep`; `@name` → `--author`; `+text` → `-S` (literal); `~re` → `-G`; `path:p` → `-- p`. One of each prefix at most; quoting via `"..."` for values with spaces. Parsed in ui (`parseLogQuery`); git takes a struct.
- Terms are ANDed (plain words join into one `--grep` value, so no `--all-match`), case-insensitive (`--regexp-ignore-case`). Values passed as attached single args (`--grep=v`, `--author=v`, `-Sv`, `-Gv`) so they can't be read as options; path goes after `--` (`GIT_LITERAL_PATHSPECS=1` already set).
- Results are a flat list (no `--graph`): filtered graphs show broken lanes. Same `graphFormat` + `parseGraph`, so refs/chips still show.
- Search is a mode of the existing Log load, not a new view: `logView.query` rides through `loadLog`/`logMsg`/`onLog`, reusing `seq` + `cancel`. `a` toggles HEAD/all within the search; `r` and auto-refresh re-run it.
- `esc` order in Log: clear local filter → cancel a running search / clear the search (reload normal log).
- Search gets its own `searchTimeout = 2*time.Minute` (pickaxe is slow on big repos); cap stays `logLimit` (500), title says `500+` when capped.

## Assumptions
- An empty `GraphRow.Graph` renders as no gutter in `logView.set`/`render` (`internal/ui/log.go:61`, `:272`) ⚠ check in task 4.
- Jumping to a tag (`internal/ui/tags.go:295`) must clear the search first, else the commit may be missing.
- `--author` + `--grep` + `-S` combine as AND in git ⚠ pin with a test (task 2); add `--all-match` if not.

## Touches
- `internal/git/graph.go` (modify), `internal/git/logsearch.go` (new), `internal/git/logsearch_test.go` (new)
- `internal/ui/logsearch.go` (new), `internal/ui/logsearch_test.go` (new), `internal/ui/load.go`, `internal/ui/msgs.go`, `internal/ui/log.go`, `internal/ui/keys.go`, `internal/ui/palette_actions.go`, `internal/ui/tags.go`
- `docs/keys.md`, `docs/roadmap.md`, `docs/architecture.md`, `docs/decisions/0036-log-search.md`

## Risks
- `-S`/`-G` with `--all` on a large repo can take minutes; must stay cancellable (esc, new search, view switch) and never block auto-refresh's `inflight` counter forever.
- `onLog` error path restores `all = shownAll`; it must also restore `query = shownQuery`, or a failing search retries on every refresh.
