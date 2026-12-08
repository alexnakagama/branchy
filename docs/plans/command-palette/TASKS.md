# Tasks: command palette
Status: not started

- [ ] 1. Add the subsequence fuzzy matcher
  - edit: `internal/ui/fuzzy.go` (new), `internal/ui/fuzzy_test.go` (new)
  - contract: `fuzzyMatch(query, s string) (score int, pos []int, ok bool)`. Case-insensitive and rune-based. An empty query matches everything with score 0. Consecutive and word-start matches score higher.
  - done: `go test ./internal/ui -run TestFuzzy`

- [ ] 2. Move key synthesis out of the tests
  - edit: `internal/ui/keymsg.go` (new), `internal/ui/harness_test.go`, `internal/ui/keymsg_test.go` (new) | read: `internal/ui/harness_test.go:87-110`
  - contract: `keyMsg(s string) tea.KeyPressMsg` handles enter, esc, space, tab, `ctrl+<r>` and a single rune. `press()` calls it. Round trip: `keyMsg(b.Keys()[0])` matches `b`.
  - done: `go test ./internal/ui -run 'TestKeyMsg|TestFilter|TestTabAndHelp'`

- [ ] 3. Build the action registry
  - edit: `internal/ui/palette_actions.go` (new), `internal/ui/palette_actions_test.go` (new) | read: `internal/ui/keys.go:9-37`, `internal/ui/keys.go:40-118`, `internal/ui/keys.go:120-163`, `internal/ui/irebase.go:255-275`, `internal/ui/fixup.go:63-80`, `internal/ui/ops.go:62-69`
  - contract: `type action struct{ name, section string; bind key.Binding; avail func(*App) string }` and `func (a *App) actions() []action`, which returns globals plus `a.view`'s actions. The rebase and fixup lists follow `rebaseKey`/`fixupKey`.
  - Reasons: busy gives "busy: <op> is running". Continue, abort and skip need `a.op != git.OpNone`. Push and pull need an upstream. An action on the selection needs a selection.
  - done: `go test ./internal/ui -run TestActions`. It checks that every action key appears in `helpText`, that no view has a duplicate key, and that a busy state gives reasons.

--- session cut: helpers -> palette UI ---

- [ ] 4. Add the palette model and view
  - edit: `internal/ui/palette.go` (new) | read: `internal/ui/help.go:22-55`, `internal/ui/list.go:145-220`, `internal/ui/theme.go:221-250`
  - contract: `type paletteModel struct{ query string; items []paletteItem; cursor, offset int }`, where `paletteItem{act action; reason string; pos []int; score int}`.
  - Functions: `(a *App) openPalette()`, `(a *App) paletteKey(msg) tea.Cmd` and `(a *App) paletteView(bodyH int) string`.
  - Keys: text extends the query, backspace, up/down/ctrl+n/ctrl+p move, esc closes, and enter on an available item does `a.pal = nil; return a.handleKey(keyMsg(...))`. Enter on a dimmed item does nothing.
  - Rows: name with matched runes in `styleAccent`, the key on the right in `styleKey`, unavailable rows in `styleDim` with "· reason", and the cursor row in `styleSelected`.
  - done: `go build ./... && go vet ./internal/ui`

- [ ] 5. Wire the palette into App, keys, render and footer (after: 4)
  - edit: `internal/ui/app.go` (`pal *paletteModel` near :70), `internal/ui/keys.go`, `internal/ui/render.go:76-80` | read: `internal/ui/keys.go:165-260`
  - contract: add `kPalette = key.NewBinding(key.WithKeys("ctrl+p", ":"))`. In `handleKey`, after the modal check: `if a.pal != nil { return a.paletteKey(msg) }`. Then `ctrl+p` opens it (before the help and filter checks), and `:` opens it in the global switch.
  - Rendering: add a `case a.pal != nil:` after the modal case. Add a "Global" line for the palette to `helpText`. In `footer.go:67-89`, add `{":", "commands"}` to the pinned hints, and show the palette's own hints while it is open.
  - done: `go test ./internal/ui -run TestTabAndHelp`

- [ ] 6. Add flow tests for the palette (after: 5)
  - edit: `internal/ui/palette_test.go` (new) | read: `internal/ui/flow_test.go:210-242`, `internal/ui/harness_test.go:112-150`
  - Cases: `:` then "stash" then enter switches to the Stash view. `ctrl+p` while filtering opens the palette. With no operation in progress, "Continue" is dimmed with a reason and enter leaves the palette open. Esc closes it. Running "New branch" opens the prompt modal.
  - done: `go test ./internal/ui -run TestPalette`

## Fresh session
- [ ] 7. Update the docs: `docs/keys.md` (the `ctrl+p`/`:` row and a short palette section), `docs/architecture.md` (the registry, plus dispatch by replaying the key), and `docs/roadmap.md` (M27)
  - done: `gofmt -l . && go vet ./... && go test ./...`
- [ ] 8. Write `docs/decisions/0022-command-palette.md` from `git diff` and `PLAN.md`
  - done: it records the shipped behaviour and any deviations from `PLAN.md`
