# 0032: Side-by-side diffs (M37)

Status: accepted (2026-12-10), implemented. Extends [0030](0030-line-staging.md): line mode needs the unified diff.

## Decision
Every diff pane (Status, Compare, the commits of Log, Reflog and Rebase, Stash) can draw old and new side by side.

1. **Draw only.** `renderDiff` takes a `split` flag. Loaders, `git.Patch` and `detailCache` are unchanged, so a toggle or a resize redraws from the cache with no git call.
2. **Mode** is `diffAuto`, `diffUnified` or `diffSplit` on `App`. Auto splits when the diff pane is at least 120 cells inside; split is never drawn below 70. `BRANCHY_DIFF=split|unified` sets the start mode (anything else is auto).
3. **`|`** switches to the opposite of what is on screen, for the rest of the session. Asking for split in a pane under 70 cells says "too narrow for split diff". It is also in the palette.
4. **Rows** are `old │ new`, each side `(width-1)/2` cells with its own line-number column; an even width leaves one spare cell at the right. The file bar, the `@@` row and `\ No newline` rows span the full width.
5. **Pairing** is that of `pairs()`: the i-th `-` of a change block beside the i-th `+`, so word highlights line up. Context shows on both sides; a missing side is a dim `╱` filler.
6. **`rowOf`** maps both lines of a pair to one row, so it no longer rises with the line index. `detail.rowsOf` takes the min and max over the whole range.
7. **Hunk mode** (`n`, `N`, `space`, `x`) works as before. Line mode (`v`) is refused with "line mode needs the unified diff (|)".
8. **Stale renders.** `renderedMsg` carries the mode it was drawn in and is dropped if it no longer matches.

## Rejected
- Switching to unified by itself on `v`: the layout jumps, and the redraw is asynchronous.

## Cost and limits
- Each side has under half the room, so long lines are cut sooner.
- The 120-cell threshold is a first guess (about 59 cells per side).
- `BRANCHY_DIFF=split` still draws unified in panes under 70 cells.

## Deviations from the plan
- `|` is handled after help and filter input, where it is text, and not globally like `ctrl+o`.
- A split render, from `|` or a resize, also ends an active line mode.
- A `\ No newline` row inside a change block is drawn after the whole block.
