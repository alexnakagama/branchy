Status: done 2026-12-08

Deviations: the dark palette keeps 256-color indexes (not hex), so its output is unchanged; colors moved to `internal/ui/theme.go`; the prompt and editor needed light styles; review added a 16-color light palette and `SetTheme`'s `basic` argument. Task 6 needed only a test. **Not done:** the by-eye check in real light and dark terminals (task 8); a pseudo-terminal run stood in for it.

# Adaptive theme (M25)
**Goal:** Readable, good-looking colors on both dark and light terminals, picked automatically; `BRANCHY_THEME` overrides it; `NO_COLOR` gives a usable monochrome UI.   **ADR:** to write, `docs/decisions/0019-adaptive-theme.md` (task 9)

## Decisions
- Detect the background **once, before the program starts**, in `cmd/branchy/main.go` with `lipgloss.HasDarkBackground(os.Stdin, os.Stdout)` (query.go:86). It sends OSC 11 + DA1 and stops at the DA1 reply, so it is instant on real terminals. Rejected: `tea.BackgroundColorMsg` at runtime. Swapping the package-level styles in `Update` would race with `drawDetail` Cmds that read them (detail_load.go:133-146), and the cached rows would need a re-render.
- One `palette` struct of semantic roles (accent, muted, faint, onAccent, green, red, yellow, cyan, addBg, delBg, addWordBg, delWordBg, wordFg, gutter, plus `syntax [tokCount]color.Color`). Two values: `darkPalette` (today's colors as hex, so dark looks the same) and `lightPalette`.
- `applyPalette(p palette)` reassigns every existing `col*`/`style*` var and `theme` (styles.go:97-161) and `syntaxFg` (styles.go:73-82). The names stay, so no call site changes. The package init calls `applyPalette(darkPalette)`.
- Colors are truecolor hex. Bubble Tea downsamples them to 256/16 through `colorprofile.Detect` (bubbletea tea.go:1175), so there's no hand-written 256 fallback.
- `ui.SetTheme(name string, dark, noColor bool)`, called in `main.go` next to `SetIcons`/`SetSyntax` (main.go:47-48): name `dark`/`light` force a palette, and `auto`/empty/unknown use `dark`. UI code never reads the environment (conventions.md:91).
- `NO_COLOR` = any non-empty value (no-color.org). `main.go` passes `tea.WithColorProfile(colorprofile.Ascii)` (options.go:160) itself, because colorprofile only honours `ParseBool` values (env.go:116). Then `colorprofile` becomes a direct dependency.
- Under `noColor` the cues that are only color get a second cue: the focused pane's title is bold with a `▸` prefix (from `icons`), and diff lines keep their `+`/`-` sign. Selection (`Reverse`), changed words (bold) and the hunk gutter `▌` already work without color.
- `styleTabOn`/`styleBanner` use `onAccent` instead of the literal `"0"` (styles.go:124,134).

## Assumptions
- ⚠ The light palette values are chosen by eye. Check them in at least one light theme (e.g. GNOME/kitty light, Solarized light) before calling the work done.
- The query is skipped when `BRANCHY_THEME` is `dark`/`light`, or when stdin/stdout is not a TTY. It defaults to dark on error (same as `HasDarkBackground`).
- ⚠ Under tmux, OSC 11 replies depend on the tmux version. A wrong guess is fixed with `BRANCHY_THEME`; keys.md says so.
- Whether diff rows show the `+`/`-` sign today is unverified (`sign()` diffview.go:178). Task 6 checks it and adds the sign only in noColor mode if it is missing.

## Touches
- `internal/ui/styles.go` (modify: palette, applyPalette, SetTheme), `internal/ui/render.go` (pane focus cue), `internal/ui/diffview.go` / `diffrows.go` (sign under noColor, if needed)
- `cmd/branchy/main.go` (env, query, program option), `go.mod`
- Tests: `internal/ui/render_test.go`, new `internal/ui/theme_test.go`, `cmd/branchy` (new `theme_test.go`)
- Docs: `docs/conventions.md` (## UI, 89-102), `docs/keys.md` (top note), `docs/architecture.md`, `docs/roadmap.md`, ADR 0019

## Risks
- `applyPalette` must cover every style var. A forgotten one keeps its dark color on light terminals. The test in task 2 renders each style per palette and compares.
- The startup query writes to the terminal before the alt screen. If a terminal neither answers nor ignores it, startup waits up to 2s (terminal.go:49). The `BRANCHY_THEME` override avoids it.
- `render.go:178` and `diffview.go:98` build `lipgloss.NewStyle()` outside styles.go. They have no colors today; keep it that way.
