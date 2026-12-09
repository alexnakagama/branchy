Status: done 2026-12-09
# Mouse support
**Goal:** Click to select list rows and focus panes, wheel to scroll lists, diffs and help, click header tabs to switch views, double-click = Enter. On by default; `BRANCHY_MOUSE=off` or `ctrl+o` turns it off.   **ADR:** `docs/decisions/0023-mouse-support.md` (written last)
## Decisions
- `tea.MouseModeCellMotion` set in `View()` while `a.mouse` is on: clicks, releases and wheel only, no motion flood.
- Mouse events become the existing actions (`setView`, `syncDetail`, `enterDetail`, replayed `enter` via `keyMsg`), so no new behavior paths.
- Hit-testing is computed from `geometry()` and the header tab widths on each event, not cached from the last frame. Both are pure functions of state, so they can't drift from `render()`.
- Modals and the palette ignore the mouse, so destructive confirms stay keyboard-only. The help overlay takes the wheel only.
- The wheel moves the list cursor by 1 row per notch (like `j`/`k`), so the detail pane follows. The wheel scrolls the detail viewport by 3 lines.
- Double-click means a second left click on the same cell within 400ms. Bubble Tea v2 has no double-click event.
- `ctrl+o` toggles mouse mode at runtime (it's unused today). It's also a palette action "Toggle mouse", and it shows `mouse on`/`mouse off` in the info line.
- `BRANCHY_MOUSE=off` follows the `SetAutoRefresh` pattern. `cmd/branchy` reads the env and UI code doesn't.
## Assumptions
- Screen rows: 0 is the header, then a banner row if `bannerText()` is non-empty, then the body (`bodyH` from `geometry()`). Pane content starts 1 row below the body top, because the top border holds the title.
- ⚠ List row 0 is the first content row, except in compare and rebase, which render `len(header())` lines first. Filter mode may add an input row: check `leftBody`/`render` and test it.
- Left pane x is in `[0,leftW)` and the right pane is in `[leftW,width)`.
- Tab x spans are `lipgloss.Width("branchy ")` plus the cumulative rendered tab widths. The active tab's pill caps keep the same width (comment at header.go:37).
## Touches
- `internal/ui/mouse.go` (new), `internal/ui/mouse_test.go` (new), `internal/ui/list.go`, `internal/ui/header.go`, `internal/ui/app.go`, `internal/ui/render.go`, `internal/ui/keys.go`, `internal/ui/palette_actions.go`, `cmd/branchy/main.go`, `docs/keys.md`, `docs/roadmap.md`, `docs/architecture.md`
## Risks
- Terminal text selection needs Shift while mouse mode is on. Document this in `docs/keys.md` next to the env vars.
- An off-by-one between hit-test rows and rendered rows. Mitigation: tests click a row and assert the selection by its rendered name.
- tmux needs `set -g mouse on` to pass events through. Docs only.
