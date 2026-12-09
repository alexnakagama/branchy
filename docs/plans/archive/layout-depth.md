Status: done 2026-12-09

# Layout & depth (M29, core slice)
**Goal:** calmer, roomier panes and dialogs that keep their context: inner padding, dimmed background behind overlays, tinted selection, a pill for the focused title, section rules, grouped footer, one pane when the list is empty.   **ADR:** `docs/decisions/0024-layout-depth.md` (written last)

## Decisions
- Padding lives in `pane()` only. Bodies get `paneInner(w) = w-4`. Views never pad themselves.
- Overlays use lipgloss v2 `Canvas`/`Compositor`/`Layer`: the base is the normal pane body, stripped of ANSI and drawn with `styleDim`, and the dialog is a layer on top. This replaces `lipgloss.Place` over an empty body.
- Under `NO_COLOR` the base stays readable (stripped only) and the dialog gets a `▄`/`▐` drop shadow, so the layering still shows.
- Selection is a background tint (`selBg`, and `selBgBlur` when the list has no focus) instead of `Reverse`. Monochrome keeps `Reverse` for the focused list and uses bold for the unfocused one.
- The focused pane title is drawn as a pill (`styleTabEdge` caps + `styleTabOn`). Monochrome keeps the existing `▸` from `focusTitle`.
- Footer has three groups: view keys, then a dim `│`, then shared keys (`/ f p P`) with dim keys, then the pinned keys. When space runs out, shared keys go first.
- An empty list gets the whole width (`geometry()` returns `rightW == 0`). That removes the blank, untitled detail box and the duplicated "Working tree clean".
- Rejected: drawing dividers inside the detail panes. `commitList` builds its text in the loader without knowing the width, so this waits for the follow-up plan.

## Assumptions
- ⚠ `Compositor` in v2.1.1 renders the layers to a string at the given size, and wide glyphs (Nerd Font, CJK) in the base stay aligned once ANSI is stripped. Check this in task 6 before building on it.
- 60×15 still fits. The left pane at 60 columns is 28, so its inner width is 24. Branch and status rows already shrink their columns through `columns()`.
- Mouse hit tests stay row-based, so padding moves no click targets. Only the solo-pane case changes `mouse.go`.

## Touches
- `internal/ui/theme.go`, `theme_test.go` (modify)
- `internal/ui/render.go`, `render_test.go` (modify)
- `internal/ui/list.go`, `list_test.go` (modify)
- `internal/ui/branch_rows.go`, `branch_rows_test.go` (modify)
- `internal/ui/overlay.go`, `overlay_test.go` (new)
- `internal/ui/footer.go`, `mouse.go`, `mouse_test.go` (modify)
- `docs/decisions/0024-layout-depth.md` (new), `docs/conventions.md`, `docs/architecture.md`, `docs/roadmap.md` (modify)

## Out of scope (follow-up plan: "Log rows & split")
Content-aware pane split, redesigned Log rows (box-drawing graph, whole ref chips, short author), dividers in the detail panes, section headings in Status.

## Risks
- Tests that assert exact widths or first-column text (`TestPaneHasTitleOnBorderAndExactSize`, `TestBranchRowColumns`, `TestLogNarrowPaneShowsSubject`, `TestListClickRow`) will move by the padding. Update the expectations; don't remove the padding to make them pass.
- If a row keeps its own SGR resets, the selection tint can break up partway along the row. `listModel.render` already strips ANSI from the selected row; keep that.
