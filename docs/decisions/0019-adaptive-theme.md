# 0019: Adaptive theme (M25)

Status: accepted (2026-12-08), implemented

## Decision
branchy picks a dark or light palette to match the terminal, and works without color.

1. **Detection** happens once, before the program starts (`cmd/branchy/theme.go`): `lipgloss.HasDarkBackground` sends OSC 11 and DA1 and reads the reply. It is skipped without a terminal on stdin and stdout, and an unanswered query means dark.
2. **Override:** `BRANCHY_THEME=dark` or `light` picks a palette and skips the query. `auto`, empty and unknown values detect.
3. **Palettes** (`internal/ui/theme.go`) name colors by what they are for. `applyPalette` rebuilds every color and style; call sites did not change. `darkPalette` is the colors branchy already had, as 256-color indexes, so dark output is unchanged. `lightPalette` is truecolor, which Bubble Tea downsamples to 256 colors. On a 16-color terminal that would put green text on a green tint, so `cmd/branchy` detects the color profile and the light theme becomes `basicLightPalette`: terminal colors, no line tints, no syntax colors.
4. **Input widgets:** the prompt and commit editor get Bubbles' light styles through `components.Theme` (`Input`, `Area`), with a darker prompt and cursor. Left alone they draw a black cursor line on a light terminal.
5. **`NO_COLOR`:** any non-empty value forces the `Ascii` color profile, since Bubble Tea only honours values that parse as true. The query is skipped, as no color is drawn. Bold, reverse and glyphs remain.
6. **Cues without color:** the focused pane's title starts with `▸`. The footer prefixes `error:` to an error, and a risky row of a checklist starts with `! ` (in color too, since the cursor row hides its color). Other states have a second cue: diff lines keep their `+`/`-` sign (no change was needed), the selection is reversed, changed words are bold, the hunk has its `▌` gutter, the active tab has its caps file states are words, and remote branches carry their remote's name.

A signal that arrives during the query makes branchy exit before the program starts. Keys typed while the query is pending are discarded.

## Rejected
Following `tea.BackgroundColorMsg` while running: replacing the styles would race with `drawDetail`, which reads them in a Cmd, and cached rows would need drawing again.

## Cost and limits
- A terminal that answers neither query delays startup by about 4s (Lip Gloss tries stdin, then stdout, 2s each). `BRANCHY_THEME` avoids it.
- Under tmux and similar, the answer depends on the multiplexer. `BRANCHY_THEME` corrects a wrong guess.
- A background change while branchy runs is not noticed.
- The light colors are checked for contrast against white (`TestLightPaletteContrast`), in truecolor and 256 colors. Off-white backgrounds such as Solarized light have a little less contrast. How the 16 colors look depends on the terminal's own palette; stock xterm's green on white is faint, as it is in `git diff`.
