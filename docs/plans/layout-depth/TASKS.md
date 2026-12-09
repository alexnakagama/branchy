# Tasks: Layout & depth (M29, core slice)
Status: not started

- [ ] 1. Add the selection, blur and rule colors to every palette
  - edit: `internal/ui/theme.go`, `internal/ui/theme_test.go` | read: `internal/ui/theme.go:18-40,198-260`
  - contract: `palette.selBg, selBgBlur color.Color`. New styles `styleSelected` (bg selBg, bold), `styleSelectedBlur` (bg selBgBlur) and `styleRule` (fg faint). In basicLight, selBg = "8" and selBgBlur = none. In monochrome, `styleSelected` = Reverse+Bold and `styleSelectedBlur` = Bold.
  - done: `go test ./internal/ui -run 'TestPalette|TestApplyPalette|TestLightPaletteContrast|TestBasicLight' -count=1`

- [ ] 2. Add inner padding in `pane()` and size every body to `paneInner`
  - edit: `internal/ui/render.go`, `internal/ui/render_test.go` | read: `internal/ui/render.go:20-53,75-97,161-170`
  - contract: `func paneInner(w int) int` returns `max(w-4, 1)`. `pane` applies `Padding(0,1)`. `leftBody(paneInner(leftW))`, `detailBody(paneInner(rightW), …)` and `a.dt.resize(paneInner(rightW), listH)`. Panes stay exactly w×h.
  - done: `go test ./internal/ui -run 'TestPane|TestComparisonAndRebaseFit|TestHeaderFits|TestBranchDetailFits|TestLogNarrow' -count=1`

- [ ] 3. Draw the focused pane's title as a pill
  - edit: `internal/ui/render.go`, `internal/ui/render_test.go` | read: `internal/ui/render.go:173-193`, `internal/ui/header.go:64-70`
  - contract: `paneTop(title string, w int, edge lipgloss.Style, focused bool)`. The pill counts toward the width budget (`inner-3`). An empty title stays a plain edge. Monochrome keeps `focusTitle`.
  - done: `go test ./internal/ui -run 'TestPane' -count=1`

--- session cut: primitives -> list, overlay, footer ---

- [ ] 4. Tint the selected row, fainter when the detail pane has focus
  - edit: `internal/ui/list.go`, `internal/ui/render.go`, `internal/ui/list_test.go` | read: `internal/ui/list.go:229-252`, `internal/ui/app.go:213-232`
  - contract: new field `listModel.blurred bool`. `render` picks `styleSelectedBlur` when it is true. `App.render` sets `a.list().blurred = a.detailFocus` before calling `leftBody`. The selected row stays padded to the full width.
  - done: `go test ./internal/ui -run 'TestList|TestPaneFocusCueWithoutColor' -count=1`

- [ ] 5. Draw Branches section headings as a title, count and faint rule
  - edit: `internal/ui/render.go`, `internal/ui/branch_rows.go`, `internal/ui/branch_rows_test.go` | read: `internal/ui/branch_rows.go:16-61,82-96`
  - contract: `func sectionRule(title string, n, w int) string` draws `Local · 3 ───…`, exactly w cells, with the title in `styleSection`, the count dim and the rule in `styleRule`. `branchRow` gains `count int`, set in `groupRows`. Heading rows stay skipped by `listModel.skip`.
  - done: `go test ./internal/ui -run 'TestBranchRow|TestBranchHeadings' -count=1`

- [ ] 6. Show dialogs over the dimmed view instead of a blank screen
  - edit: `internal/ui/overlay.go` (new), `internal/ui/overlay_test.go` (new), `internal/ui/render.go` | read: `internal/ui/render.go:75-97`, `go doc charm.land/lipgloss/v2 Compositor`
  - contract: `func overlay(base, box string, w, h int) string` takes base = `dimmed(panes)`, puts box centered on top, and returns exactly w×h. `func dimmed(s string) string` = `styleDim.Render(ansi.Strip(s))` per line, stripped only in monochrome. Monochrome adds a shadow one cell right and one cell down. `render()` builds the panes first, then overlays the modal, palette or help on them.
  - done: `go test ./internal/ui -run 'TestOverlay|TestHelp|TestMouseIgnoredByOverlays' -count=1`

- [ ] 7. Group the footer into view keys, then shared keys, then pinned keys
  - edit: `internal/ui/footer.go`, `internal/ui/render_test.go` | read: `internal/ui/footer.go:17-92`
  - contract: `hints() (view, shared, pinned []hint)`, where shared = `/ f p P`. `fitHints(view, shared, pinned []hint, w int)` drops shared hints from the end first, then view hints. A dim `│` goes between non-empty groups. Help, palette and rebase return an empty shared group.
  - done: `go test ./internal/ui -run 'TestFooter' -count=1`

- [ ] 8. Give an empty list the whole width
  - edit: `internal/ui/render.go`, `internal/ui/mouse.go`, `internal/ui/mouse_test.go` | read: `internal/ui/render.go:20-29,99-104,214-240`, `internal/ui/mouse.go:96-141`
  - contract: `geometry()` returns `leftW = width`, `rightW = 0` when `len(a.list().idx) == 0`. `render` then draws only the left pane, and `layout` skips `dt.resize`. `detailFocus` is cleared, and a detail click or wheel does nothing. The empty state appears once.
  - done: `go test ./internal/ui -run 'TestEmptyState|TestMouseClickFocusesDetail|TestMouseWheel' -count=1`

- [ ] 9. Run the full verify and do a visual pass
  - edit: none (fix whatever this turns up)
  - done: `gofmt -l . && go vet ./... && go test ./...`, then `go run ./cmd/branchy -C .` at 60×15, 140×38 and with `NO_COLOR=1`

## Fresh session
- [ ] 10. Write `docs/decisions/0024-layout-depth.md` from `git diff` + `PLAN.md`
  - done: records the shipped behavior and any differences from `PLAN.md`
- [ ] 11. Update `docs/conventions.md` (padding, selection, overlay and footer groups), `docs/architecture.md` (render flow) and `docs/roadmap.md` (M29, implemented). Move this plan to `docs/plans/archive/layout-depth.md`
  - done: `grep -n "M29" docs/roadmap.md` shows the milestone; the docs match the code
