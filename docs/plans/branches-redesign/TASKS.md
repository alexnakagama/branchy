# Tasks: Branches home redesign
Status: not started

- [ ] 1. Add theme styles for age buckets and badge/track pills
  - edit: `internal/ui/theme.go`, `internal/ui/theme_test.go` | read: `internal/ui/theme.go:135-160`, `:214-260` (`chip` at :237, badges :254-256)
  - contract: new vars `styleAgeNew, styleAgeMid, styleAgeOld` (fg, muted, faint) and pill pairs `styleChipGone/EdgeGone` (red), `styleChipMerged/EdgeMerged` (muted), `styleChipWT/EdgeWT` (cyan), `styleChipAhead/EdgeAhead` (green), `styleChipBehind/EdgeBehind` (yellow), all set in `applyPalette`. Add them to the palette-complete and changes-every-style lists.
  - done: `go test ./internal/ui -run 'TestPaletteComplete|TestApplyPaletteChangesEveryStyle|TestLightPaletteContrast|TestSelectionStylesWithoutColor'`

- [ ] 2. Extract the pill renderer and add the age bucket helper
  - edit: `internal/ui/log.go`, `internal/ui/branch_rows.go`, `internal/ui/branch_rows_test.go` | read: `internal/ui/log.go:193-209`
  - contract: `pill(label string, plain, body, edge lipgloss.Style) string` returns `[label]` in plain style when `monochrome`, otherwise edge+body+edge. `refChip` calls it with no change in output. `ageStyle(t, now time.Time) lipgloss.Style`: <24h New, ≤30d Mid, otherwise Old; a zero time gets Mid.
  - done: `go test ./internal/ui -run 'TestRefChips|TestLogMonochromeKeepsBrackets|TestAgeStyle'`

- [ ] 3. Draw list rows with pills and colored ages
  - edit: `internal/ui/branch_rows.go`, `internal/ui/branch_rows_test.go` | read: `internal/ui/branch_rows.go:50-112`, `internal/ui/header.go:93-110`
  - contract: `badges(b)` returns pills (` gone`, ` merged`, ` wt`). New `trackPills(ahead, behind int) string` replaces `trackCell` in rows only (the header keeps `trackCell`). Merged branch names are drawn in `styleDim`. The age cell uses `ageStyle(b.Date, v.loaded)`. `measure()` measures the rendered widths with `ansi.StringWidth`.
  - done: `go test ./internal/ui -run 'TestBranchRow|TestBranchGroups|TestBranchHeadings|TestBranchRowPillsMonochrome'`

- [ ] 4. Size the list pane to its rows on Branches
  - edit: `internal/ui/branch_rows.go`, `internal/ui/render.go`, `internal/ui/render_test.go` | read: `internal/ui/render.go:22-34`, `internal/ui/columns.go:14-40`
  - contract: `(v *branchesView) prefWidth() int` is the sum of the non-flex column widths, plus 24 for the subject, plus gaps, plus `paneInner` padding (4). In `geometry()`, when `a.view == viewBranches`: `leftW = min(max(pref, 28), a.width/2, a.width-20)`. An empty list still takes the whole width.
  - done: `go test ./internal/ui -run 'TestBranchesSplitFitsRows|TestEmptyListTakesWholeWidth|TestPane|Mouse'`

--- session cut: list pane -> detail pane ---

- [ ] 5. Turn the branch header into a card with a track bar and a stat row
  - edit: `internal/ui/branches.go`, `internal/ui/kv_test.go` | read: `internal/ui/branches.go:94-133`, `internal/ui/kv.go:13-60`, `internal/git/compare.go:23-60`
  - contract: `branchHead(b git.Branch, base string, merged bool, stat *git.Comparison) func(width int) []string`. The branch name is a pill (head style when `b.Current`, local otherwise). The `upstream` row adds `trackBar(ahead, behind, w int) string` (`████░░ 4 ahead · 2 behind`, hidden when both are 0, text-only when monochrome). A `changed` row shows `+A −D across N files` when `stat != nil && stat.TotalFiles > 0`.
  - done: `go test ./internal/ui -run 'TestBranchDetailFitsSmallestTerminal|TestBranchHeadCard|TestTrackBar'`

- [ ] 6. Draw recent commits with dots and day separators
  - edit: `internal/ui/branches.go`, `internal/ui/kv_test.go` | read: `internal/ui/branches.go:135-144`, `internal/ui/graphglyph.go:87-110`, `internal/ui/log.go:284-300`
  - contract: `branchCommits(heading string, commits []git.Commit, now time.Time, width int) []string` returns a `sectionRule` heading, then a dim `dayLabel` separator whenever the day changes, then per commit `● short(yellow) subject … shortName(author)(dim) age(ageStyle)`, fitted to `width`, with every field sanitized. `commitList` stays for worktrees.
  - done: `go test ./internal/ui -run 'TestBranchCommits'`

- [ ] 7. Wire `branchDetail` to the card, the stat and the styled commits (after: 5, 6)
  - edit: `internal/ui/branches.go`, `internal/ui/flow_test.go` | read: `internal/ui/branches.go:146-183`, `internal/ui/harness_test.go` (temp-repo helpers)
  - contract: the loader runs `g.Compare(ctx, a.br.base, b.Ref)` only when `base != ""`, `!merged` and `b.Ref` is not the base. An error leaves `stat == nil`, except `context.Canceled`, which is returned. It returns `detailResult{head: func(w) { branchHead(...)(w) + branchCommits(heading, commits, time.Now(), w) }}` with `text` empty. The cache key is unchanged.
  - done: `go test ./internal/ui -run 'TestBranchDetail'`

## Fresh session
- [ ] 8. Write `docs/decisions/0026-branches-redesign.md` from `git diff` and `PLAN.md`. Add M31 to `docs/roadmap.md` (out of scope: graph lanes in the detail, a content-aware split for other views, a smooth age gradient). Update `docs/architecture.md` (Screen layout :53, Detail pane :134), `docs/conventions.md` UI :92-110 (`pill()`, age buckets), and `docs/keys.md` (Branches: "dim `merged` tag" becomes pills).
  - done: `gofmt -l . && go vet ./... && go test ./...` green; the docs describe the shipped behavior and any deviations from `PLAN.md`
