# Tasks: side-by-side diffs
Status: not started

- [ ] 1. Make `detail.rowsOf` take min/max row over the range
  - edit: `internal/ui/detail.go` | read: `internal/ui/detail.go:127-185`
  - contract: `rowsOf(r hunkRange) (first, last int)` = min/max of `rowOf[r.start:r.end]`. It is identical for monotonic rowOf.
  - done: `go test ./internal/ui -run 'TestHunkMark|TestHunkLineModePaint|TestRowsOf'` (add `TestRowsOf` with a non-monotonic rowOf)

- [ ] 2. Split-row renderer
  - edit: `internal/ui/diffsplit.go` (new), `internal/ui/diffrows.go` | read: `internal/ui/diffview.go:39-122,187-296`, `internal/ui/diffrows.go:15-153`
  - contract: `func (r *diffRenderer) hunkSplit(start, end, oldN, newN int, h *fileHead, marks [][]span, toks [][]tokSpan)`. It walks context lines and change blocks. `emitAt(row string, lines ...int)` sets `rowOf` for every source line on the row. `side(n int, l string, marks, toks, line, word, width int) string` is a per-side variant of `tinted`/`context` with one number column. Divider is `styleDim "│"`. Filler is dim `╱` repeated. `\` rows span the full width.
  - Each side must be exactly `(r.width-1)/2` cells, whatever runes or tabs it holds.
  - done: `go test ./internal/ui -run TestSplitRows`

- [ ] 3. Wire `split` through `renderDiff` and `drawDetail` (after: 2)
  - edit: `internal/ui/diffview.go`, `internal/ui/detail.go`, `internal/ui/diffsplit_test.go` (new) | read: `internal/ui/diffview.go:91-116`, `internal/ui/detail.go:87-111`
  - contract: `renderDiff(text string, width int, split bool) (rows []string, rowOf []int)`, `drawDetail(res detailResult, width int, split bool)`. `hunk()` delegates to `hunkSplit` when `r.split`. The file bar and `@@` rows are unchanged.
  - Update the existing `TestRenderDiff*` callers to pass `false`.
  - Tests:
    - every row is `width` cells
    - a 3-del/1-add block makes 3 rows, with the add on the first
    - word marks are on both sides
    - context is on both sides
    - a pair shares its rowOf
  - done: `go test ./internal/ui -run 'TestRenderDiff|TestRenderSplit|TestDrawDetail'`

--- session cut: renderer -> app state ---

- [ ] 4. Diff mode state, env setter and effective-split rule
  - edit: `internal/ui/styles.go`, `internal/ui/app.go`, `cmd/branchy/main.go` | read: `internal/ui/styles.go:100-112`, `cmd/branchy/main.go:45-55`
  - contract: `type diffMode int` (`diffAuto`, `diffUnified`, `diffSplit`). `func SetDiff(name string)` sets `diffDefault`; unknown values mean auto. `App.diff diffMode` is initialised from `diffDefault`. `func (a *App) splitAt(width int) bool` returns `diffSplit && width>=70 || diffAuto && width>=120`. `main.go` calls `ui.SetDiff(os.Getenv("BRANCHY_DIFF"))`.
  - done: `go test ./internal/ui -run TestSplitAt`

- [ ] 5. Render in the chosen mode, drop stale-mode renders (after: 4)
  - edit: `internal/ui/detail_load.go`, `internal/ui/msgs.go`, `internal/ui/detail.go` | read: `internal/ui/detail_load.go:135-194`, `internal/ui/msgs.go:120-130`
  - contract: `renderDetail` computes `split := a.splitAt(width)` and passes it on. `renderedMsg.split bool`. `onRendered` drops the msg when `split != a.splitAt(m.width)`. `detail.split bool` records what is on screen, set in `show`.
  - done: `go test ./internal/ui -run 'TestResizeRedraws|TestStaleRender|TestSplitStaleDropped'`

- [ ] 6. `|` toggle key, palette entry, help (after: 5)
  - edit: `internal/ui/keys.go`, `internal/ui/palette_actions.go`, `internal/ui/app.go` | read: `internal/ui/keys.go:21,45-50,205-210`, `internal/ui/mouse.go:38-46`, `internal/ui/palette_actions.go:245-250`
  - contract: `kDiffSplit = key.WithKeys("|")`, handled globally next to `kMouse`. `toggleDiff()` sets `a.diff` to the explicit opposite of `a.dt.split`. Below 70 cells it is refused via `a.err = "too narrow for split diff"`. Otherwise it sets `a.info` ("split diff" or "unified diff") and returns `a.renderDetail()`. Palette: `add("Toggle split diff", kDiffSplit)`. Help line next to ctrl+o.
  - done: `go test ./internal/ui -run 'TestToggleDiff|TestPalette'`

- [ ] 7. Refuse line mode while split (after: 5)
  - edit: `internal/ui/hunks.go`, `internal/ui/hunks_lines_test.go` | read: `internal/ui/hunks.go:231-250`
  - contract: when `a.dt.split`, `enterLines` sets `a.err = "line mode needs the unified diff (|)"` and stays in hunk mode. `n`/`space`/`x` are unaffected.
  - done: `go test ./internal/ui -run 'TestHunkLine|TestHunkModeSplit'` (add a split hunk-mode test: `n` mark rows cover the whole hunk, `space` stages)

- [ ] 8. Full verify
  - done: `gofmt -l . && go vet ./... && go test ./...`

## Fresh session
- [ ] 9. Write `docs/decisions/0032-side-by-side-diff.md` from `git diff` + `PLAN.md`. Add M37 to `docs/roadmap.md`, `|` and `BRANCHY_DIFF` to `docs/keys.md`, the split flag in the render flow to `docs/architecture.md`, and the env var to `docs/conventions.md`. Then move this plan to `docs/plans/archive/side-by-side-diff.md`.
  - done: ADR records shipped behavior and deviations from `PLAN.md`. `grep -n BRANCHY_DIFF docs/keys.md` hits.
