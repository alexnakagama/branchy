Status: done 2026-12-09

# Log redesign (M30)
**Goal:** Make the Log view look modern: box-drawing graph with commit dots, pill ref chips, dimmed short author and relative date, and `── Today ──` day separators.
**ADR:** amends [0020](../../decisions/0020-log-graph.md) (git still does the layout; branchy only swaps glyphs). The new ADR is 0025.

## Decisions
- **Glyph mapping, not a second layout.** `boxGraph` rewrites git's ASCII graph one character at a time, using the rows above and below for context. Width is unchanged, so lane colors (`column/2`) and column widths stay correct.
  - `|`→`│`, `-`/`_`→`─`, `*`→`●` (`◉` for HEAD, `○` for a merge).
  - A fork `|\␠` above a lane at c+1 becomes `├─╮`; a merge-in `|/␠` below a lane at c+1 becomes `├─╯`.
  - Any other `\` or `/` falls back to `╲` or `╱`. Mapping by neighbors keeps ADR 0020's reason for rejecting box glyphs (no second layout).
- **Merge detection from `%P`:** a new field `GraphRow.Parents int`. Guessing from the graph's `\` would be unreliable.
- **Ref chips as pills:** `icons.pillLeft`/`pillRight` around a chip drawn with a colored background, using the ref kind's color as the background and `onAccent` as the text color. Monochrome keeps the `[icon name]` brackets.
- **Short author:** the first word of the name, cut to 10 cells with `…`, dimmed and right-aligned. When space runs out it's dropped before the date (swap the `drop` values).
- **Day separators:** list rows that can't be selected, with a `dayMark` id prefix. The existing skip logic hides them while filtering (`list.go:64`).
  - One is emitted only when a commit's local day is earlier than the last separator's day, so out-of-order `--all` history can't make them flicker.
  - Labels: Today, Yesterday, the weekday for dates within the last 7 days, `Jan 2` for this year, `Jan 2, 2006` for older dates.
  - On a separator row, the graph cell shows only the lanes of the next commit row (`*`/`|` → `│`, everything else → space).
- **UI row type:** `logView.rows` becomes `[]logRow{git.GraphRow; glyphs string; day string}`, so ids and rows stay index-aligned.

## Assumptions
- git's graph is ASCII only (`--graph` output), so mapping by byte index is safe. ⚠ Check that `sanitize` doesn't change the column count first.
- `fit` cuts ANSI-styled text safely (it already cuts the styled chips in `log.go:179`).
- ⚠ The commit date is `%at` (author date), not the committer date. Rebased commits therefore sort under their original day. This is acceptable; say so in the ADR.

## Touches
- `internal/git/graph.go`, `graph_test.go` (modify)
- `internal/ui/graphglyph.go`, `graphglyph_test.go` (new)
- `internal/ui/log.go`, `log_test.go`, `render.go`, `theme.go` (modify)
- `docs/keys.md`, `docs/roadmap.md`, `docs/architecture.md`, `docs/decisions/0025-log-redesign.md`

## Risks
- Complex graphs (octopus merges, `|/|`, lanes shifting several columns) only get the diagonal fallback, which mixes styles. Cover them with fixtures so nothing breaks the column layout.
- A separator's graph is a guess; lanes that cross over at the day boundary can look cut off for one row.
- Filled pills in 16-color terminals with a light background: check contrast against `TestLightPaletteContrast`.
