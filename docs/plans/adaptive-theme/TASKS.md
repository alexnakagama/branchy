# Tasks: adaptive theme (M25)
Status: not started

- [ ] 1. Add the `palette` type with `darkPalette` (today's colors as hex) and `lightPalette`
  - edit: `internal/ui/styles.go` | read: `internal/ui/styles.go:56-161`
  - contract: `type palette struct{ accent, muted, faint, onAccent, green, red, yellow, cyan, addBg, delBg, addWordBg, delWordBg, wordFg, gutter color.Color; syntax [tokCount]color.Color }`. Every field is non-nil in both palettes.
  - done: `go build ./... && go test ./internal/ui -run TestSyntaxPaletteIsComplete`

- [ ] 2. Build every style from a palette
  - edit: `internal/ui/styles.go`, `internal/ui/render_test.go` | read: `internal/ui/render_test.go:16-70`
  - contract: `func applyPalette(p palette)` reassigns all `col*`, `style*`, `theme` and `syntaxFg`. The var block keeps only declarations, and `init` calls `applyPalette(darkPalette)`. Literal `"0"` → `p.onAccent`. Dark output stays byte-identical to today.
  - test: `TestPaletteComplete` (reflect: no nil fields in either palette); `TestApplyPaletteChangesEveryStyle` (render each style under dark and light, assert they differ except the color-free ones, listed explicitly); restore with `t.Cleanup(func(){ applyPalette(darkPalette) })`
  - done: `go test ./internal/ui -run 'TestPalette|TestApplyPalette'`

- [ ] 3. Add `SetTheme`
  - edit: `internal/ui/styles.go`, `internal/ui/theme_test.go` (new)
  - contract: `func SetTheme(name string, dark, noColor bool)`. `"light"` → light, `"dark"` → dark, anything else → `dark` picks. It stores `noColor` in a package var `monochrome`. It must be called before the program starts, like `SetIcons` (styles.go:48-53).
  - done: `go test ./internal/ui -run TestSetTheme`

- [ ] 4. Wire it up in `main.go`
  - edit: `cmd/branchy/main.go`, `cmd/branchy/theme_test.go` (new), `go.mod` | read: `cmd/branchy/main.go:27-51`
  - contract: pure `func themeEnv(theme, noColor string) (name string, query bool, mono bool)`: query is false for `dark`/`light`, and mono is `noColor != ""`. Query only if it is true and both stdin and stdout are TTYs (`term.IsTerminal`). `dark` = `lipgloss.HasDarkBackground(os.Stdin, os.Stdout)` (query.go:86, true on error). Mono → `tea.WithColorProfile(colorprofile.Ascii)`. Run `go mod tidy` so colorprofile becomes direct.
  - test: table test of `themeEnv` (empty, auto, dark, light, LIGHT, junk; NO_COLOR "", "1", "yes")
  - done: `go test ./cmd/branchy -run TestThemeEnv && go vet ./cmd/...`

--- session cut: plumbing -> monochrome cues ---

- [ ] 5. Focus cue for the focused pane under `monochrome`
  - edit: `internal/ui/render.go`, `internal/ui/styles.go` (add `icons.focus`, one cell wide in both sets), `internal/ui/render_test.go` | read: `internal/ui/render.go:151-171`, `internal/ui/styles.go:17-53`
  - contract: `pane(..., focused=true)` with `monochrome` → title is `icons.focus+" "+title`, bold. No change when `monochrome` is false. Update `TestIconSetsAreComplete`.
  - done: `go test ./internal/ui -run 'TestPane|TestIconSets'`

- [ ] 6. Diff signs under `monochrome`
  - edit: `internal/ui/diffrows.go` / `internal/ui/diffview.go`, `internal/ui/diffview_test.go` | read: `internal/ui/diffview.go:91-233`, `internal/ui/diffrows.go:15-79`
  - contract: with `monochrome`, every added or removed row, stripped of ANSI, carries a visible `+`/`-` after the gutter. Skip this task if it already does (record that in the ADR). Row count and width are unchanged (conventions.md:101).
  - done: `go test ./internal/ui -run TestRenderDiff`

- [ ] 7. UI flow check in both palettes
  - edit: `internal/ui/theme_test.go` | read: `internal/ui/harness_test.go:54-140`
  - contract: start the app with the light palette, then with `monochrome`. `screen()` text is identical to dark (themes change no text except the focus prefix). Under monochrome the raw `View().Content` rendered through `colorprofile.Ascii` has no `38;`/`48;` SGR.
  - done: `go test ./internal/ui -run TestTheme`

- [ ] 8. Full verify and manual check
  - done: `gofmt -l . && go vet ./... && go test ./...`, then `go run ./cmd/branchy -C .` in a light terminal, a dark one, with `BRANCHY_THEME=light`, and with `NO_COLOR=1`. Note anything that is hard to read in the ADR.

## Fresh session
- [ ] 9. Write `docs/decisions/0019-adaptive-theme.md` from `git diff` + `PLAN.md`. Update `docs/conventions.md` ## UI (palette roles, `applyPalette`, `SetTheme`, the monochrome cue rule), `docs/keys.md` (BRANCHY_THEME / NO_COLOR note next to the icons note), `docs/architecture.md` (startup sequence), `docs/roadmap.md` (M25 entry, implemented). Move this plan to `docs/plans/archive/adaptive-theme.md`.
  - done: the docs describe shipped behavior; `gofmt -l . && go vet ./... && go test ./...` is green
