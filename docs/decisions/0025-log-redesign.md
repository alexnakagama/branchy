# 0025: Log redesign (M30)

Status: accepted (2026-12-09), implemented. Amends [0020](0020-log-graph.md).

## Decision
Log gets a modern look without a second layout: git still draws the graph, branchy only swaps glyphs.

1. **Glyph mapping.** `boxGraph` (`internal/ui/graphglyph.go`) rewrites git's ASCII graph one rune at a time, using the rows above and below: `|`→`│`, `-`/`_`→`─`, `*`→`●`. A fork `|\` above a lane at c+1 becomes `├─╮`, a merge-in `|/` below a lane at c+1 becomes `├─╯`. Any other `\` or `/` falls back to `╲` / `╱`. Width and lane colors (`column/2`) are unchanged, except that git trims trailing spaces, so a fork at the end of a row takes one more cell (the row below has a lane there, so the widest row doesn't grow).
2. **Commit dots from `%P`.** `GraphRow.Parents` counts the parents: `○` for a merge, `◉` for a row with the HEAD ref, `●` otherwise. Guessing merges from `\` would be unreliable.
3. **Pill chips.** Refs are drawn as `icons.pillLeft` + a body filled with the kind's color (text `onAccent`) + `icons.pillRight`. Without colors they stay `[icon name]`. `refChipsFit` cuts a chip's name when the room runs out, so a pill always closes.
4. **Short author and date.** The author is the first word of the name, cut to 16 cells, dimmed, right-aligned. It is dropped before the date on a narrow pane.
5. **Day separators.** Unselectable rows (`dayMark` id prefix, skipped like graph-only rows, hidden by a filter) drawn as the lanes of the next commit plus `── Today ──`. One is emitted only when a commit's local day is strictly earlier than the last separator's, so out-of-order history can't make them flicker. Labels: Today, Yesterday, the weekday within 7 days, `Jan 2`, `Jan 2, 2006`.

## Rejected
Drawing our own lanes: still a second layout of what git draws. Only the glyphs changed, so the reason 0020 gave for rejecting box-drawing glyphs (a second layout) no longer applies: the mapping uses git's own layout.

## Cost and limits
- Date comes from `%at` (author date), so a rebased commit sits under its original day.
- Octopus merges and lanes shifting several columns only get the `╲`/`╱` fallback, which mixes styles; fixtures keep the column layout intact.
- A separator's graph is a guess: lanes that cross at a day boundary can look cut for one row.
- Filled pills need contrast: `TestLightPaletteContrast` checks `onAccent` on green, red and yellow.

## Deviations from the plan
Author cut at 16 cells, not 10. A fork at the end of a row takes one extra cell. `refChipsFit` cuts chip names to fit. A wider gap follows the HEAD pill. The list keeps the colors of its rows (`keepColors`).
