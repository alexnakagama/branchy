Status: done 2026-12-09

# Branches home redesign (M31)
**Goal:** Make the Branches view (home) read at a glance: colored pills for branch state, freshness-colored ages, a list pane sized to its rows, and a detail pane with a header card, a diffstat vs base, and a styled commit list.   **ADR:** to write, `docs/decisions/0026-branches-redesign.md`

## Decisions
- Badges (`gone`, `merged`, `wt`) and ahead/behind become pills built by one `pill()` helper extracted from `refChip` (log.go:193-209). In `monochrome` they fall back to `[text]`, the same as Log pills.
- Age color in 3 buckets: under 24 h uses the normal fg, 30 days or less uses `styleDim`, older uses the faint color. The text always states the age, so meaning never depends on color alone (conventions.md UI rules).
- Pane split adapts to content for Branches only. `geometry()` asks `branchesView.prefWidth()` and clamps it to [28, width/2], and to at most `width-20`. Other views keep the 2/5 split. Mouse hit-testing reads `geometry()`, so it follows automatically.
- Recent commits are drawn as dots plus day separators from `ListCommits` data (no graph lanes and no new git call). Authors use `shortName` (log.go:284), dates use `dayLabel` (graphglyph.go:87).
- The detail adds "Changed vs base" totals from the existing `git.Compare` (compare.go:63), run in the detail loader and cached under the same key. If Compare fails, the stat row is hidden and the detail still loads.
- Styled branch detail is drawn entirely through `detailResult.head` (width-aware, runs in the render Cmd) with `text: ""`. The reason: `prepareDetail` sanitizes `text`, which would strip the styles. `detailResult` stays unchanged.
- Rejected: a new `ListGraph(rev)` for lanes in the detail. It needs a new git function and parser for little gain on a mostly linear branch log.

## Assumptions
- `groupRows` already skips an empty Local or Remote section (branch_rows.go:27-48 `continue`), so no heading work is needed.
- ⚠ The faint color (`palette.faint`, theme.go:21) keeps enough contrast for text in the light palettes. If `TestLightPaletteContrast` disagrees, use `styleDim` for the old bucket and plain fg for both newer buckets.
- ⚠ `Compare` on every selection is cheap enough: it runs once per branch@hash and is cached by the detail key (branches.go:156). If it is slow on big repos, keep only `--shortstat` in a follow-up.
- The branch at the base's commit, and the base itself, show no stat row.

## Touches
- `internal/ui/theme.go`, `theme_test.go` (modify): age styles, badge/track pill styles
- `internal/ui/log.go` (modify): extract `pill()`
- `internal/ui/branch_rows.go`, `branch_rows_test.go` (modify): pills, age color, `prefWidth`
- `internal/ui/render.go`, `render_test.go` (modify): `geometry()`
- `internal/ui/branches.go`, `kv_test.go` (modify): header card, `branchCommits`, `branchDetail` with Compare
- docs: `architecture.md`, `conventions.md`, `keys.md`, `roadmap.md`, ADR 0026

## Risks
- Pill edges add 2 cells per badge. `measure()` (branch_rows.go:73-83) must measure the rendered width, or names get truncated or overflow at 60x15.
- Tests that assert exact stripped rows (`TestBranchRowColumns` :60, `TestBranchDetailFitsSmallestTerminal` kv_test.go:109) will change. Update the expectations on purpose, don't loosen them.
- Changing `geometry()` can shift click targets. Run `go test ./internal/ui -run Mouse` after task 5.
