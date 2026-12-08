# Tasks: Mouse support
Status: not started

- [ ] 1. Add list mouse primitives
  - edit: `internal/ui/list.go`, `internal/ui/list_test.go` | read: `internal/ui/list.go:13-25,93-143,178-221`
  - contract: `(l *listModel) clickRow(row int) bool`: cursor = offset+row. Returns false when out of range, the row is skipped, or the cursor didn't change. `(l *listModel) step(n int) bool`: moves the cursor n positions (negative goes up), honoring `skip` via `settle`, then `clamp`. Returns whether the cursor changed.
  - done: `go test ./internal/ui -run TestList -count=1`

- [ ] 2. Expose the header tab spans
  - edit: `internal/ui/header.go` | read: `internal/ui/header.go:12-51`
  - contract: `(a *App) tabAt(x int) (viewID, bool)`: maps column x on row 0 to a tab's view, using the same compact decision as `header()`. Build the spans by splitting tab rendering out of `headerLine` so both use one slice of rendered tabs.
  - done: `go test ./internal/ui -run TestHeader -count=1`

- [ ] 3. Add mouse state, the env switch and the view mode
  - edit: `internal/ui/mouse.go` (new), `internal/ui/render.go`, `cmd/branchy/main.go` | read: `internal/ui/autorefresh.go:23-28`, `internal/ui/render.go:55-69`, `internal/ui/app.go:40-110`, `cmd/branchy/main.go:46-52`
  - contract: `var mouseDefault = true`, `func SetMouse(v string) { mouseDefault = v != "off" }`. Add App fields `mouse bool` (set from `mouseDefault` in `NewWithContext`) and `lastClick struct{ x, y int; at time.Time }`. `View()` sets `v.MouseMode = tea.MouseModeCellMotion` when `a.mouse`. `main.go` calls `ui.SetMouse(os.Getenv("BRANCHY_MOUSE"))` next to `SetAutoRefresh`.
  - done: `go build ./... && go test ./internal/ui -run TestQuitKeys -count=1`

- [ ] 4. Hit-test and dispatch mouse messages (after: 1, 2, 3)
  - edit: `internal/ui/mouse.go`, `internal/ui/app.go` | read: `internal/ui/app.go:124-140,204-231`, `internal/ui/render.go:20-30,71-93,135-153`, `internal/ui/detail.go:160-180`, `internal/ui/keys.go:167-220`, `internal/ui/help.go:24-60`
  - contract: `case tea.MouseClickMsg, tea.MouseWheelMsg: return a.handleMouse(msg.(tea.MouseMsg))` in `update` before the modalUpdate fallthrough. `handleMouse` returns nil when `!a.mouse || a.modal != nil || a.pal != nil || a.tooSmall()`. In help, the wheel scrolls `a.helpVP` by 3 and clicks are ignored. A left click on row 0 goes to `tabAt`, then `setView`. A left-pane row sets `detailFocus=false`, `list().clickRow(...)`, then `syncDetail(false)`. A same-cell click within 400ms replays `a.handleKey(keyMsg("enter"))`. A right-pane click calls `enterDetail()`. In the left pane the wheel does `list().step(±1)` plus `syncDetail(false)`. In the right pane it does `a.dt.vp.ScrollUp/ScrollDown(3)`. Clicks on borders, the banner or the footer do nothing.
  - done: `go vet ./internal/ui && go build ./...`

- [ ] 5. Add the `ctrl+o` toggle and palette action
  - edit: `internal/ui/keys.go`, `internal/ui/palette_actions.go` | read: `internal/ui/keys.go:9-60,195-216`, `internal/ui/palette_actions.go:217-240`
  - contract: `kMouse = key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", "toggle mouse"))`. The global switch flips `a.mouse` and sets `a.info` to `mouse on`/`mouse off`. Add a `helpText` Global line and `add("Toggle mouse", kMouse)` in `globalActions`.
  - done: `go test ./internal/ui -run 'Palette|Help' -count=1`

- [ ] 6. Write integration tests for mouse flows (after: 4, 5)
  - edit: `internal/ui/mouse_test.go` (new) | read: `internal/ui/harness_test.go:61-137`, `internal/ui/app_test.go:11-30`
  - contract: Use `startApp` (100x30) and send `tea.MouseClickMsg{X:, Y:, Button: tea.MouseLeft}` / `tea.MouseWheelMsg{Button: tea.MouseWheelDown}` through `a.Update`, then `drain`. Cases:
    - Clicking tab "3 Log" switches the view.
    - Clicking the 2nd branch row selects it (assert with `selectedID`).
    - A double-click on a branch checks it out.
    - The wheel in the list moves the cursor. The wheel in the right pane changes `a.dt.vp.YOffset()`.
    - A click in compare view selects the right row (header offset).
    - With a modal or the palette open, a click does nothing.
    - With help open, the wheel scrolls.
    - After `ctrl+o` the mouse is ignored and `View().MouseMode == tea.MouseModeNone`.
    - A click while filtering hits the right row.
  - done: `go test ./internal/ui -run TestMouse -count=1`

## Fresh session
- [ ] 7. Update the docs, then run `gofmt -l . && go vet ./... && go test ./...`
  - edit: `docs/keys.md` (mouse section: what works, `ctrl+o`, `BRANCHY_MOUSE=off`, Shift to select text, tmux `mouse on`), `docs/roadmap.md` (M28 entry), `docs/architecture.md` (mouse message flow)
- [ ] 8. Write `docs/decisions/0023-mouse-support.md` from `git diff` + `PLAN.md`
  - done: records shipped behavior and deviations from `PLAN.md`
