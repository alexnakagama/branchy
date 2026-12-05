# 0003: Use Bubble Tea, Bubbles and Lip Gloss v2

Status: accepted (2026-12-05)

## Decision
Use the v2 line of all three, imported from the `charm.land` vanity domain:
- `charm.land/bubbletea/v2` (v2.2.x)
- `charm.land/bubbles/v2` (v2.2.x)
- `charm.land/lipgloss/v2` (v2.1.x)

Never mix with the v1 `github.com/charmbracelet/...` paths.

## Why
v2 is stable and is where development continues. Starting on v1 would mean a migration later.

## Cost
v2 changed the API: `View()` returns a `tea.View` rather than a string, and key messages differ (`tea.KeyPressMsg`). Most online examples are v1, so check the v2 docs before copying.
