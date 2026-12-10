# Tasks: Full-history search in Log
Status: not started

- [ ] 1. Extract the shared log args from `ListGraph`
  - edit: `internal/git/graph.go` | read: `internal/git/graph.go:45-81`
  - contract: `func logArgs(graph, all, born bool, limit int, extra ...string) []string` — builds everything up to and including `--`; `extra` goes before `--end-of-options`. `ListGraph` unchanged in behavior.
  - done: `go test ./internal/git -run TestListGraph`

- [ ] 2. Add `SearchLog`
  - edit: `internal/git/logsearch.go` (new), `internal/git/logsearch_test.go` (new) | read: `internal/git/filelog.go:32-62`, `internal/git/helpers_test.go:12-60`
  - contract: `type LogQuery struct{ Text, Author, Pickaxe, Regex, Path string }`; `func (q LogQuery) Empty() bool`; `func (r Runner) SearchLog(ctx context.Context, q LogQuery, all bool, limit int) ([]GraphRow, error)` — no `--graph`; `--regexp-ignore-case`, `--grep=`, `--author=`, `-S`, `-G` attached; `Path` after `--`; unborn HEAD with `!all` → nil, nil; empty query → error.
  - tests: each field alone; author+text is AND; value starting with `-` (e.g. `-S--all`) matches literally; path with spaces; `all` finds a commit only on another branch; `Graph == ""` on every row.
  - done: `go test ./internal/git -run TestSearchLog`

--- session cut: git -> ui ---

- [ ] 3. Parse the query syntax
  - edit: `internal/ui/logsearch.go` (new), `internal/ui/logsearch_test.go` (new)
  - contract: `func parseLogQuery(s string) (git.LogQuery, error)` — words → Text (joined by space); `@`, `+`, `~`, `path:` prefixes; `"..."` quoting; repeated prefix, empty value, unclosed quote → error. The title shows the raw query string.
  - done: `go test ./internal/ui -run TestParseLogQuery`

- [ ] 4. Route Log loads through the query
  - edit: `internal/ui/log.go`, `internal/ui/load.go`, `internal/ui/msgs.go` | read: `internal/ui/load.go:12-35`, `internal/ui/load.go:237-258`, `internal/ui/msgs.go:61-67`, `internal/ui/log.go:43-70`, `:265-272`
  - contract: `logView` gains `query, shownQuery string`, `searching bool`; `logMsg` gains `query string`. `loadLog` calls `SearchLog` (with `searchTimeout = 2*time.Minute`) when `query != ""`, else `ListGraph`. `onLog`: on error restore `query = shownQuery`; on success set `shownQuery`. `title()` → `Log · HEAD · search "<q>" · N` (`500+` at `logLimit`, "no matches" at 0). Confirm empty `Graph` renders without a gutter.
  - done: `go test ./internal/ui -run TestLog`

- [ ] 5. Keys: `ctrl+f` prompt and `esc` (after: 3, 4)
  - edit: `internal/ui/keys.go`, `internal/ui/log.go`, `internal/ui/palette_actions.go` | read: `internal/ui/modal.go:48-55`, `internal/ui/log.go:335-367`, `internal/ui/list.go:194-198`, `internal/ui/palette_actions.go:156-166`
  - contract: `kSearch = key.NewBinding(key.WithKeys("ctrl+f"), ...)`. In `logKey` before the selection check: `kSearch` → `openPrompt("Search history", a.lg.shownQuery, validate=parseLogQuery err, onOK: set query, clear err/info, loadLog())`; empty submit clears the search. `esc` with no active filter and `shownQuery != ""` (or a search loading) → cancel, `query = ""`, `loadLog()`. Palette: `add("Search history", kSearch)` and `add("Clear search", …)` only while searching.
  - done: `go test ./internal/ui -run 'TestLogSearch|TestPalette'`

- [ ] 6. Clear the search when jumping into Log and flow-test it
  - edit: `internal/ui/tags.go`, `internal/ui/logsearch_test.go` | read: `internal/ui/tags.go:285-296`, `internal/ui/log_test.go:20-52`, `:109-157`, `internal/ui/harness_test.go:25-135`
  - contract: tag jump sets `a.lg.query = ""` before `loadLog()`.
  - tests: search via `ctrl+f` shows only matching rows and the title chip; `a` keeps the query; esc clears filter first, then search; bad query shows the prompt error; stale search result dropped after esc; superseded search's context is cancelled; `K`/`V` work on a result row.
  - done: `go test ./internal/ui -run TestLogSearch`

## Fresh session
- [ ] 7. Docs: Log section of `docs/keys.md` (133-161), M41 in `docs/roadmap.md` after line 316 with "Out of scope" (graph lanes for results, `--committer`, date ranges, saved searches, searching from other views), `docs/architecture.md:9` and `:55` mention `logsearch.go`
  - done: `gofmt -l . && go vet ./... && go test ./...`
- [ ] 8. Write `docs/decisions/0036-log-search.md` from `git diff` + `PLAN.md`; move `PLAN.md` to `docs/plans/archive/log-search.md`
  - done: records shipped behavior and deviations from `PLAN.md`
