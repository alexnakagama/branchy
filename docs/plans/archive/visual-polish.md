Status: done 2026-12-07

# Visual polish (M19, phases 1+2)
**Goal:** Make every view look finished: titles on the pane borders, a footer with readable key hints, a help overlay that scrolls, real empty states, and list rows laid out in columns with Nerd Font icons. Detail panes and theming (phases 3+4) get their own plan later.   **ADR:** none. This is a styling change only; no git behavior changes.

## Decisions
- Nerd Font icons by default (the user chose this), plus a plain-Unicode set chosen with `BRANCHY_ICONS=unicode`. `cmd/branchy/main.go` reads the variable and passes it to a new `ui.SetIcons`; UI code never reads the environment.
- Icons go through one `icons` table in `internal/ui/styles.go`, the same rule as for colors: views never hardcode a glyph.
- Pane titles are drawn on the top border by `pane()` (`render.go:245`). This frees one row per pane: `layout()` uses `listH = bodyH-2`.
- One footer line instead of status line plus hint line: the busy, error or info message sits on the left and the key hints fill the rest, right-aligned. When the message is longer than half the width, the hints are dropped. `geometry()` gets `bodyH = height-2`.
- Hints become `[]hint{key, label}` pairs drawn with `styleKey` and `styleDim`, using full words ("rename", not "ren").
- Help overlay: a `viewport` in `App`. `j`/`k`/`ctrl+d`/`ctrl+u`/`g`/`G` scroll it and any other key closes it, as now. It uses two columns when the width allows.
- Branches are grouped under "Local" and "Remote" header rows. `listModel` gets a `skip(i)` predicate so the cursor jumps over headers; headers are hidden while a filter is active.
- Columns come from one `columns()` helper in `text.go` (widths are measured with `ansi`, low-priority columns are dropped first), which every row renderer reuses.
- No `--graph` gutter in Log. It needs a parser change, so it moves to phase 3.

## Assumptions
- ⚠ Users without a Nerd Font set `BRANCHY_ICONS=unicode`. The README/keys docs must say this prominently, or the first run shows broken boxes.
- Text assertions in UI tests (`flow_test.go:14` `"* main"`, the `"Branches (2)"`-style titles) keep working as long as titles keep their name and count. Only the `*` marker test changes.
- `minWidth`/`minHeight` (`app.go:15`) stay at 60x15. At 60 columns, branch rows drop the subject and date columns.

## Touches
- `internal/ui/styles.go`, `render.go`, `keys.go`, `list.go`, `text.go`, `app.go` (modify)
- `internal/ui/branches.go`, `status.go`, `log.go`, `stash.go`, `reflog.go`, `worktrees.go`, `compare.go` (row renderers, empty states)
- `cmd/branchy/main.go` (`BRANCHY_ICONS`)
- Tests: `list_test.go`, `text_test.go`, `flow_test.go`, new `render_test.go`
- Docs: `docs/conventions.md` (## UI), `docs/keys.md`, `docs/architecture.md`, `docs/roadmap.md`

## Risks
- Nerd Font codepoints are double-width in some fonts and single-width in others, which can misalign columns. Measure with `ansi.StringWidth` and leave one space of slack after each icon.
- `skip(i)` in `listModel` touches navigation, scrolling and filtering in every view. Branches is the only user for now, and `list_test.go` must cover the jumps across headers.
- Merging the footer changes `bodyH` for every view, including the Compare and Rebase headers (`render.go:43-44`). Check both at 60x15.
