# 0034: Dialog redesign (M39)

Status: accepted (2026-12-10), implemented. Extends [0024](0024-ui-redesign.md) (panes and overlays).

## Context
Confirms, prompts, choices, checklists and the editor were plain boxes. A confirm was one block of text with `Yes`/`No` buttons, so deleting a branch looked like checking out a commit, and long lists were cut by constants written separately in each caller.

## Decision
Dialogs get the look of the panes. Keys and behavior don't change.

1. **One frame** for all five dialogs: the title on a rounded border, the key footer inside. `components` can't import `ui`, so `ui` injects it as `Theme.Frame` (`dialogFrame`, `dialog.go`); without it they fall back to `Theme.Box`.
2. **Kinds** are `KindNormal` (accent), `KindWarn` (yellow) and `KindDanger` (red). The title is prefixed `! ` or `✕ ` so the kind doesn't depend on color. Prompts, choices, checklists and the editor are always normal.
3. **Buttons** name the action (`Delete feat/x  y`, `Cancel  n`). A danger confirm starts on Cancel and its action button is red even when not focused. `focusCancel` does the first for other kinds; only the soft, mixed and keep resets use it, and they are the only warn dialogs.
4. **Bodies** are lists of blocks (`dialogBody`): text, key/value card, pills, and lists of commits, files or names. The question is the first block, worded as before.
5. **Height.** Text and pills are always drawn. Cards, which only add detail to the text, are dropped when the confirm is too short, so the buttons stay on screen. Lists share the rows left, two each first, and end in `… N more`. Nothing scrolls. When even one row per list doesn't fit, the blank lines between blocks go.
6. **Force push** keeps its order of loss: after two rows for the outgoing commits (`later`), every overwritten one gets a row before the outgoing list gets more, and the overwritten list shows at least one commit on any screen. Each line names the author.
7. **Width** follows the content, from 40 to 90 columns and at most the screen less 8. It was a fixed 64.
8. **Long names.** List names are cut in the middle, since branches and paths often differ only at one end. A prompt or editor title too long for the border is repeated, wrapped, inside the box: some carry the list of remotes to type.

## Rejected
- Scrolling inside a confirm: it needs new keys, and a confirm that must be scrolled is easy to accept unread.
- Rendering bodies in `components`: it would need git types and `ui` styles.

## Cost and limits
- Text blocks are never cut, so on a very short terminal a long confirm can be taller than the screen.
- The panes still draw their own commit and file rows; `commitLine` and `numstat` are used only by dialogs.

## Deviations from the plan
- The `! `/`✕ ` marker is always shown, not only under `NO_COLOR`.
- List headings have no full-width rule: it would have made every dialog as wide as the maximum.
- Blocks gained `total`, `counted` and `later` (for the force push), `dList` was added, and `dialogFile` gained `Conflict`, since conflicted files have no line counts.
- The per-caller limits `maxConfirmNames` and `maxConfirmCommits` are gone; lists are cut by height.
- `a.confirm`, `NewConfirm`, `Confirm.Text` and `Confirm.FocusCancel()` were removed rather than kept as wrappers.
