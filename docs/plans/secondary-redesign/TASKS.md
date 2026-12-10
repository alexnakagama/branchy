# Tasks: secondary views redesign
Status: not started

- [ ] 1. Add a shared day-break helper
  - edit: `internal/ui/render.go`, `internal/ui/render_test.go` | read: `internal/ui/log.go:79-96`, `internal/ui/graphglyph.go:87-104`
  - contract: `dayBreaks(dates []time.Time, now time.Time) []string`: label at index i when a new, strictly earlier day starts there, else "". Zero dates get "" and don't reset the day.
  - done: `go test ./internal/ui -run TestDayBreaks`

- [ ] 2. Reflog rows: action pill, colored age, day separators, deleted pill
  - edit: `internal/ui/reflog.go`, `internal/ui/reflog_test.go` | read: `internal/ui/reflog.go:42-139`, `internal/ui/list.go:20-46`, `internal/ui/log.go:255-280`, `internal/ui/branch_rows.go:52-75`
  - contract: `reflogRow` gains `day string`; `set` inserts heading rows from `dayBreaks` and sets `v.list.skip`. `actionPill(action string) string` uses the mapping in PLAN.md. Headings render with `sectionRule(day, -1, w)`. `selected()`, `rowLabel` and `reflogDetail` never see a heading row.
  - done: `go test ./internal/ui -run 'TestReflog'`

- [ ] 3. Stash rows and detail card
  - edit: `internal/ui/stash.go`, `internal/ui/stash_test.go` | read: `internal/ui/stash.go:27-120`, `internal/ui/branches.go:137-190`
  - contract: Rows: icon, branch as a pill (Local pair), message, `ageStyle` age, day separators via `dayBreaks` and `skip`. Selection stays keyed by hash. `stashHead` shows the branch pill on the "on" row and adds a "date" row.
  - done: `go test ./internal/ui -run 'TestStash'`

- [ ] 4. Worktree rows and detail card
  - edit: `internal/ui/worktrees.go`, `internal/ui/worktrees_test.go` | read: `internal/ui/worktrees.go:22-147`
  - contract: `worktreeTags` returns pills (mapping in PLAN.md) instead of text. `worktreeSummary` becomes a `kvBlock` card with the branch as a pill. "Recent commits" uses `branchCommits(heading, commits, now, width)`. Update the `"main main current"` assertion in `TestWorktreeViewList`.
  - done: `go test ./internal/ui -run 'TestWorktree'`

- [ ] 5. Tag rows and detail card
  - edit: `internal/ui/tags.go`, `internal/ui/tags_test.go` | read: `internal/ui/tags.go:27-83`, `internal/ui/tags.go:205-253`
  - contract: Drop the `tagMark` column. Add an `annotated` pill (Tag pair) after the name and a colored age (`ageStyle`, empty for a zero date). `tagHead` shows the name as a pill. The detail "Commits" list uses `branchCommits`.
  - done: `go test ./internal/ui -run 'TestTag'`

- [ ] 6. Monochrome and narrow-width checks for all four views
  - edit: `internal/ui/render_test.go` | read: `internal/ui/branch_rows_test.go:137-160`, `internal/ui/harness_test.go:96-136`
  - contract: With NO_COLOR, pills render as `[label]` and no ANSI color codes appear. At width 60, every view still shows the hash/name and no row wraps.
  - done: `go test ./internal/ui -run 'TestSecondaryMonochrome|TestSecondaryNarrow'`

Session end: `gofmt -l . && go vet ./... && go test ./...`

## Fresh session
- [ ] 7. Write `docs/decisions/0031-secondary-redesign.md` from `git diff` + `PLAN.md`; add an "M36: Secondary views redesign" section to `docs/roadmap.md` (out of scope: worktree dirty pill, separators in Tags); update `docs/architecture.md`/`docs/conventions.md` for `dayBreaks` and the chip mapping; move this folder to `docs/plans/archive/`
  - done: docs match the shipped behavior and list deviations from `PLAN.md`
- [ ] 8. Run the code reviewer and fix its findings
  - done: `gofmt -l . && go vet ./... && go test ./...` green
