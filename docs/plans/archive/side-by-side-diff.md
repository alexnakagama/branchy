Status: done 2026-12-10
# Side-by-side diffs (M37)
**Goal:** Every diff pane (Status, Compare, Log/Reflog/Rebase commits, Stash) can draw old and new side by side, automatically when the pane is wide and on demand with `|`.   **ADR:** `docs/decisions/0032-side-by-side-diff.md` (written at the end)

## Decisions
- Draw-only change: `renderDiff` gains a `split bool`; loaders, `git.Patch` and the `detailCache` don't change. Resize and toggle re-draw from the cache, with no git call.
- Mode is `diffAuto | diffUnified | diffSplit` on `App`. Auto means split when the diff pane's inner width is ≥ 120. `|` flips the *effective* mode to the explicit opposite for the session. `BRANCHY_DIFF=auto|split|unified` sets the start mode, read in `cmd/branchy/main.go` like `BRANCHY_SYNTAX` (UI never reads env).
- Split below 70 cells is refused ("too narrow for split diff"). Auto never picks it there.
- Layout per row: `old side │ new side`. Each side is `(w-1)/2` cells with one number column (old on the left, new on the right). The file bar, hunk `@@` row and `\ No newline` row span the full width.
- Pairing reuses `pairs()` (i-th `-` with i-th `+` in a change block), so word highlights line up. Context lines show on both sides. A missing side is a dim `╱` filler.
- `rowOf`: both lines of a pair map to the same row, so `rowOf` stops being monotonic. `detail.rowsOf` takes min/max over the range instead of using the endpoints.
- Hunk mode (`n`/`N`/`space`/`x`) works unchanged in split view. Line mode `v` is refused while split, with "line mode needs the unified diff (|)" (user choice).
- Rejected: auto-switching to unified on `v`. It adds a layout jump and an async redraw race.

## Assumptions
- Commit editor has no diff pane (confirmed: `commit.go` renders none).
- ⚠ 120 cells is the right auto threshold (~59 per side). Tune after trying it.
- ⚠ Syntax spans come from `highlightHunk` over the hunk's source lines in order. Indexing them by source line works the same way in split mode.

## Touches
- `internal/ui/diffview.go`, `internal/ui/diffrows.go` (modify), `internal/ui/diffsplit.go` (new)
- `internal/ui/detail.go`, `detail_load.go`, `msgs.go`, `app.go`, `styles.go`, `keys.go`, `palette_actions.go`, `hunks.go` (modify)
- `cmd/branchy/main.go` (modify)
- tests: `internal/ui/diffsplit_test.go` (new), `detail_test.go`, `hunks_lines_test.go`
- docs: `keys.md`, `architecture.md`, `conventions.md`, `roadmap.md`, ADR 0032

## Risks
- Non-monotonic `rowOf` could break `reveal`/`scrollTo` on a split pair. They use `row(i)` of a single line, which is fine, but the tests have to cover it.
- Wide runes / tabs at the side boundary: `cutCells` must cut each side exactly or the divider drifts.
- A stale render landing after a `|` toggle: `onRendered` must drop rows drawn in the other mode.
