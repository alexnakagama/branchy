Status: done 2026-12-09
# Secondary views redesign (M36)
**Goal:** Give Stash (4), Reflog (5), Worktrees (6) and Tags (7) the look that Log/Branches/Status/Commit got in M30–M34: pills, freshness-colored ages, day separators, header cards, dotted commit lists. Rendering only.   **ADR:** to write, `docs/decisions/0031-secondary-redesign.md`

## Decisions
- Rendering only: no new git calls, no new keys, no behavior change. Everything comes from fields already loaded.
- Reuse, don't invent: `pill` (log.go:211), `ageStyle` (branch_rows.go:154), `dayLabel` (graphglyph.go:87), `sectionRule` (render.go:254), `branchCommits` (branches.go:206), `kvBlock` (kv.go:31). Map new pills onto the existing chip pairs (theme.go:153-160), so no new theme colors and NO_COLOR works through `pill`'s plain fallback.
- Day separators use `listModel.skip` (list.go:22-24), as Log does. The row slice gets heading rows, so each view indexes its own `rows`, not the git slice.
- Day separators only where rows are in time order: Stash and Reflog. Tags (sorted by name) and Worktrees (no date) get none.
- Reflog action → chip: commit/amend → Local, checkout → Head, merge/pull/cherry-pick → Merged, rebase → WT, reset → Gone, anything else → plain dim text. Deleted-branch rows get a `deleted` pill on the Gone pair.
- Worktree markers → pills: main → Head, current → Local, locked → Behind, prunable → Gone, detached → plain dim.
- Tags: `annotated` pill on the Tag pair; lightweight shows nothing (replaces `tagMark`'s literal glyph).
- Tag and Worktree detail commit lists switch from `commitList` (plain) to `branchCommits` (dots, colored ages).

## Assumptions
- ⚠ No `dirty` pill for worktrees: it would need one `status` call per worktree. Left out; revisit separately.
- List counts in headers (`Reflog (2)`) already come from `listModel.count()`, which ignores skipped rows (list.go:36-46).
- Filter (`/`) hides separators: `refilter` already drops skipped rows (list.go:68).

## Touches
- `internal/ui/render.go` (add `dayBreaks`), `internal/ui/reflog.go`, `internal/ui/stash.go`, `internal/ui/worktrees.go`, `internal/ui/tags.go` (modify)
- Tests: `render_test.go`, `reflog_test.go`, `stash_test.go`, `worktrees_test.go`, `tags_test.go`
- Docs: `docs/roadmap.md`, `docs/architecture.md`, `docs/conventions.md`, new ADR

## Risks
- Separator rows shift list indices: anything mapping list index → git slice (`selected()`, mouse `clickRow`, `selectID` after refresh) must go through the new `rows`. Stash keeps selection by hash id; keep that.
- `TestWorktreeViewList` asserts `"main main current"` and `TestTagsViewLists` asserts `"annotated"` as plain text; both change with pills and must be updated, not deleted.
- Column widths: pills are wider than the old text; check that `columns()` drop rules still keep hash and subject at 60 columns.
