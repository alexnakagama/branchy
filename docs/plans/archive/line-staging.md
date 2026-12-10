Status: done 2026-12-09
# Line-level staging
**Goal:** In Status hunk mode, select one or more changed lines of the selected hunk and stage, unstage or discard only those.   **ADR:** extends [0005](../../decisions/0005-hunk-staging.md); new ADR 0030 at the end

## Decisions
- A line selection stays inside one hunk. Ranges across hunks are out of scope, so each action applies one hunk's patch, as in ADR 0005.
- The patch is still built only from git's own diff (ADR 0005 rule 1). `Patch.Lines` trims one hunk. Forward (stage): an unselected `-` line becomes context and an unselected `+` line is dropped. Reverse (unstage, discard): an unselected `+` line becomes context and an unselected `-` line is dropped. The `@@` counts are recomputed.
- No `--recount`, `--3way` or fuzz (ADR 0005 rule 2). We write the counts ourselves, and a stale diff still fails atomically with `ErrHunkRejected`.
- Keys: `v` toggles line mode on the selected hunk. In line mode, `j`/`k` move a cursor over the hunk's changed lines (context lines are skipped), `J`/`K` extend the range from an anchor, `space`/`x` act on the range, and `esc` leaves line mode. `n`/`N` leave line mode and move between hunks as before.
- Discarding lines keeps the existing confirm (destructive, default Cancel) and the rule that only unstaged changes can be discarded.
- Line selections are drawn with a second gutter range in `detail.paint` (a different style from the hunk mark), with the glyph in `styles.go` and the color in `theme.go`.

## Assumptions
- ⚠ `J`/`K` are free in the Status diff pane. The global switch at `internal/ui/keys.go:240-272` runs before `hunkKey`, so check every binding there (`K` is cherry-pick in Branches) before choosing these keys. If either is taken, fall back to `shift+down`/`shift+up`.
- `v` is free in the diff pane. `kCompare` is matched only in `branches.go:328` and the palette.
- After an action that works, line mode stays on the same hunk if `hunkState.find` still matches it. Otherwise it falls back to hunk mode on the hunk that `onPatch` selects, and the cursor is clamped.
- The hunk keys are still left out of the palette (keys.md:30).

## Touches
- `internal/git/hunks.go` and `hunks_test.go` (modify)
- `internal/ui/hunks.go`, `keys.go`, `detail.go`, `styles.go`, `theme.go` (modify), `hunks_lines_test.go` (new)
- `docs/keys.md`, `docs/roadmap.md` (M35), `docs/decisions/0030-line-staging.md` (new), plus a pointer in 0005's Cost section

## Risks
- A `\ No newline at end of file` marker belongs to the line before it. Drop the marker when that line is dropped, and keep it when that line becomes context. This needs fixture coverage on both sides.
- When `-` lines are turned into context, the `@@` start lines go stale, which `git apply` tolerates only as an offset. Test a selection in the middle of a hunk and one at its end.
- A selection with no changed lines must be refused before git runs ("no changed lines selected").
- The cursor maps through `d.row`. A wrapped or capped diff (`maxDetailLines`) must not leave the cursor on a row that isn't shown.
