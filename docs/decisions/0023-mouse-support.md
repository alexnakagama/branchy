# 0023: Mouse support (M28)

Status: accepted (2026-12-09), implemented

## Decision
Click to select a row or focus a pane, double-click for `enter`, wheel to scroll, click a header tab to switch views. On by default; `ctrl+o` or `BRANCHY_MOUSE=off` turns it off.

1. **Cell-motion mode:** `tea.MouseModeCellMotion` reports clicks, releases, wheel and drags, not mere movement.
2. **Existing actions:** a tab click replays its number key and a double click replays `enter`, so refusals, confirms and modes apply unchanged.
3. **Hit-testing on demand:** computed from `geometry()` and the rendered tabs at each event, not cached from the last frame.
4. **Dialogs are keyboard-only:** modals and the palette ignore the mouse, so a stray click can't answer a destructive confirm. The help takes the wheel only.
5. **A double click names its item:** it is two left clicks on the same cell within 400ms that select the same item in the same view, with no key or wheel between. If a refresh puts another item under the pointer, nothing runs. Headings, borders and empty rows never count.
6. **Moving the list leaves hunk mode:** a wheel that moves the selection focuses the list, so a hunk key can't act on a file other than the one chosen.
7. **A running rebase stays put:** the list ignores the mouse, and tabs are refused by the same guard as the number keys.

## Rejected
- Answering confirms by click: the gain is small and the mistake is destructive.
- Zone markers in the rendered output: another dependency for a layout of two panes and one tab row.

## Limits
- Selecting text needs `Shift` (or the terminal's equivalent) while the mouse is on; tmux needs `set -g mouse on`.
- A first click that scrolls a heading into view moves the row under the pointer, so that double click has to be repeated.
- Hunks can't be selected by clicking.
- Clicking an unfocused diff scrolls to the selected hunk, like `tab`, even if the wheel had moved away from it. This keeps the hunk that `space` and `x` act on in sight.
- A click on a tab discards an edited rebase plan, as its number key does.

## Deviations from the plan
- A tab click replays the number key instead of calling `setView`, which would have skipped the running-rebase guard.
- `lastClick` also records the view and item (point 5).
- A wheel that moves the list focuses it (point 6); a click in an already focused right pane does nothing, so it doesn't jump back to the selected hunk.
- `ctrl+o` is handled beside `ctrl+p`, so it also works over the help and while typing a filter.
- A click on the right pane accepts a filter being typed.
