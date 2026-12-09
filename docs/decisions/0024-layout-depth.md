# 0024: Layout and depth (M29, core slice)

Status: accepted (2026-12-09), implemented

## Decision
Calmer, roomier panes and dialogs that keep their context.

1. **Padding in `pane()` only:** `Padding(0,1)`; bodies are sized to `paneInner(w) = max(w-4, 1)`. Views never pad themselves. Panes stay exactly w×h.
2. **Dialogs over the dimmed view:** the modal, palette and help are a lipgloss `Compositor` layer over the normal panes, which are stripped of ANSI and drawn with `styleDim` (`overlay.go`: `dimmed`, `overlay`). With `NO_COLOR` the base is only stripped, and the dialog gets a `▄`/`▐` drop shadow so the layering still shows.
3. **Tinted selection:** `styleSelected` (bg `selBg`, bold), and `styleSelectedBlur` (bg `selBgBlur`) when the detail pane has focus (`listModel.blurred`). Monochrome keeps `Reverse`+bold for the focused list and bold for the unfocused one. The selected row is still stripped of ANSI so the tint doesn't break.
4. **Focused title in bold:** `paneTop(title, w, edge, focused)` draws the focused title bold. It was a pill (`styleTabEdge` caps and `styleTabOn`) until that was dropped as too loud. Monochrome keeps the `▸` from `focusTitle`.
5. **Section rules:** Branches headings are `Local · 3 ───…` (`sectionRule`): title, dim count, faint rule. `branchRow` carries `count`. Heading rows are still skipped by the list.
6. **Grouped footer:** `hints()` returns view, shared (`/ f p P`) and pinned keys. A dim `│` separates non-empty groups; shared keys have dim keys. When space runs out, shared hints are dropped first, then view hints. Help, palette and rebase have no shared group.
7. **Empty list = one pane:** `geometry()` returns `rightW == 0`, so only the left pane is drawn, `detailFocus` is cleared and the empty state appears once.

## Rejected
- Dividers inside the detail panes: `commitList` builds its text in the loader without knowing the width. Left for the follow-up plan ("Log rows & split").
- Removing padding to make old width tests pass: the tests were updated instead.

## Limits
- At 60 columns the left pane's inner width is 24; branch and status rows already shrink through `columns()`.
- Wide glyphs in the base are aligned only because ANSI is stripped before compositing.

## Deviations from the plan
- `mouse.go` and `mouse_test.go` needed no change: the existing guards already clear `detailFocus` and ignore detail clicks and wheel when the right pane is absent.
