# 0022: Command palette (M27)

Status: accepted (2026-12-08), implemented

## Decision
`:` or `ctrl+p` opens an overlay that fuzzy-searches the actions of the current view and the global ones.

1. **Replay the key:** `enter` closes the palette and passes the action's key to `handleKey`. Guards, confirms and modes keep working and no action logic is copied. Before replaying, a filter being typed is ended and, for a view action, the list takes the focus, so the key reaches the handler it is listed for.
2. **Registry:** `action{name, section, bind, avail}`. The key shown and replayed is the binding's first. It does not generate the help or the footer; tests check each key against `helpText`, that no state lists a key twice, and that the rebase view lists no global it takes.
3. **Availability:** only cheap state already on `App` (busy, operation in progress, upstream, selection and its section). The rest stays available and the handler reports the refusal. It is checked again on `enter`.
4. **Search:** an in-repo subsequence scorer rewarding runs and word starts. Available actions sort first, then score, then registry order. An empty query shows sections.
5. **Late dialogs are dropped:** a confirm or prompt that finishes loading under the palette would take the typed keys (`y` accepts), so it is discarded with a message to run the action again. A finished commit scan does not open its view either.
6. **Nothing moves or runs unseen:** auto-refresh waits while it is open, and a terminal below the minimum size closes it.

## Rejected
- Calling the handlers directly: copies the guards of every key handler.
- A fuzzy-matching dependency: about 80 lines do it.

## Limits
- The registry can drift from the handlers when a key's meaning changes without its binding changing.
- The hunk keys of the Status diff pane and the movement keys are not listed.
- A dialog dropped this way must be reached again. A rejected push or a remote choice says in the footer that nothing was pushed and what to press; a failed switch keeps its error.

## Deviations from the plan
- Push does not need an upstream: pushing a new branch is how one is set. It is dimmed only when HEAD is detached or the upstream is gone. Pull and force push need one.
- Cursor and scroll reuse `listModel` instead of `cursor`/`offset` fields.
- `:` had to be let through `rebaseKey` (while a plan runs) and `fixupKey`.
- Added: late dialogs are dropped, auto-refresh pauses, a small terminal closes the palette, `O`/`T`/`e` and committed rows have their own reasons.
