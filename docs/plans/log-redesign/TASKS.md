# Tasks: Log redesign
Status: in progress — tasks 1-6 done; task 7 automated checks pass, manual TUI check pending; then task 8 (fresh session)

- [x] 1. Parse the parent count into `GraphRow`
  - edit: `internal/git/graph.go`, `internal/git/graph_test.go` | read: `internal/git/graph.go:25-116`, `internal/git/graph_test.go:10-20`
  - contract: add `%P` to `graphFormat` (now `graphFields = 7`) and `GraphRow.Parents int` (number of space-separated hashes; empty → 0). Update `graphLine` to take a parents argument, and add a merge-commit case to `TestParseGraph`.
  - done: `go test ./internal/git -run 'TestParseGraph|TestParseDecor|TestListGraph' -count=1`

--- session cut: git -> ui ---

- [x] 2. Add the glyph mapper
  - edit: `internal/ui/graphglyph.go` (new), `internal/ui/graphglyph_test.go` (new)
  - contract: `boxGraph(graphs []string, dot []rune) []string`, where `dot[i]` is the commit glyph for row i (0 for a join row). It returns one string per row with exactly the same rune count as `sanitize(graphs[i])`.
    - Rules as in PLAN.md: `├─╮` and `├─╯` only when c+1 is a space on that row and there is a lane at c+1 on the row below (fork) or above (merge-in); otherwise `╲`/`╱`.
    - Also `lanesOnly(graph string) string` for separator rows.
  - Fixtures, as tables of raw input and expected output: linear; fork; merge; two merges side by side; `|/|` shift; octopus `|\-.`; HEAD and merge dots. Plus a property test that the rune count is unchanged.
  - done: `go test ./internal/ui -run 'TestBoxGraph|TestLanesOnly' -count=1`

- [x] 3. Add day labels and a count-less section rule
  - edit: `internal/ui/graphglyph.go`, `internal/ui/render.go` | read: `internal/ui/render.go:244-254`, `internal/ui/util.go:25-47`
  - contract: `dayLabel(t, now time.Time) string` (Today / Yesterday / weekday for the last 7 days / `Jan 2` / `Jan 2, 2006`, in local time). `sectionRule(title, n, w)` leaves out ` · n` when `n < 0`.
  - done: `go test ./internal/ui -run 'TestDayLabel|TestSectionRule' -count=1`

- [x] 4. Add pill chip styles
  - edit: `internal/ui/theme.go` | read: `internal/ui/theme.go:136-154`, `internal/ui/theme.go:196-240`, `internal/ui/styles.go:11-40`
  - contract: `styleChipHead/Local/Remote/Tag` (background = kind color, foreground = `colOnAccent`) and `styleChipEdge*` (foreground = kind color), built in `applyPalette`. In monochrome mode they are plain styles. Extend `TestLightPaletteContrast` to check that `onAccent` is readable on green, red and yellow.
  - done: `go test ./internal/ui -run 'TestLightPaletteContrast|TestTheme' -count=1`

- [x] 5. Build `logRow`s with glyphs and separators in `set` (after: 2, 3)
  - edit: `internal/ui/log.go`, `internal/ui/log_test.go` | read: `internal/ui/log.go:17-76`, `internal/ui/log.go:134-140`, `internal/ui/list.go:21-66`
  - contract:
    - `type logRow struct{ git.GraphRow; glyphs, day string }`, with `v.rows []logRow`.
    - `set` computes the dots (`◉` if the row has a `RefHead` ref, `○` if `Parents > 1`, else `●`), calls `boxGraph`, and inserts a separator row before the first commit of each strictly earlier day (id `dayMark+i`).
    - `skip` covers `graphMark` and `dayMark`; `selected()` is unchanged in behavior.
    - The author column is `shortName` (drop 2) and the date column gets drop 1.
    - Remove `initials` once it has no callers.
  - done: `go test ./internal/ui -run 'TestLog' -count=1`

- [x] 6. Render pills, separators and the new columns (after: 4, 5)
  - edit: `internal/ui/log.go`, `internal/ui/log_test.go` | read: `internal/ui/log.go:94-132`, `internal/ui/log.go:149-184`
  - contract:
    - `graphCell` draws `glyphs` (lane colors unchanged).
    - `refChips` draws pills, or brackets in monochrome.
    - A separator row is `graphCell(lanesOnly)` + gap + `sectionRule(day, -1, rest)`.
    - The author is `styleDim`.
    - New tests: separators are hidden while filtering; the cursor never lands on a separator; rows stay within `w` (extend `TestLogRowsAreSafeAndBounded`); `NO_COLOR` output keeps the glyphs and brackets.
  - done: `go test ./internal/ui -run 'TestLog|TestRender' -count=1`

- [ ] 7. Run the full verification and look at it by hand
  - done: `gofmt -l . && go vet ./... && go test ./...`, then `go run ./cmd/branchy -C .` → Log, `a`, `/`, a narrow terminal (60 cols), `NO_COLOR=1`, `BRANCHY_ICONS=unicode`

## Fresh session
- [ ] 8. Write `docs/decisions/0025-log-redesign.md` from `git diff` + `PLAN.md`, amend 0020 (its "Rejected: box-drawing glyphs" now points to 0025), add M30 to `docs/roadmap.md`, and update the Log section of `docs/keys.md` (around line 123) and `docs/architecture.md`
  - done: the docs describe what shipped and any deviations from `PLAN.md`
