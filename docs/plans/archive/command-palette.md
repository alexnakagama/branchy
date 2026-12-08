Status: done 2026-12-08

# Command palette (M27)
**Goal:** `ctrl+p` or `:` opens a fuzzy-searchable overlay listing the current view's actions plus the global ones, each shown with its key. Enter runs the action. Actions that can't run are dimmed and show why.   **ADR:** `docs/decisions/0022-command-palette.md`

## Decisions
- Dispatch by replaying the key: enter closes the palette and calls `a.handleKey(keyMsg(key))`. Every existing guard, confirm and mode keeps working, and no action logic is copied.
- Registry of `action{name, section, bind key.Binding, avail func(*App) string}`. The key label comes from `bind.Keys()[0]`, so it can't drift from the binding. `avail` returns "" when the action can run, otherwise the reason.
- Scope: the current view plus globals. In the rebase view this follows `rebaseKey`: plan keys are listed and the globals they shadow are left out. Fixup mode is handled the same way.
- Matching: an in-repo subsequence scorer (no new dependency). It rewards consecutive runs and word starts, and highlights matched runes with `styleAccent`.
- Sorting: available actions first, then by score, then registry order. With an empty query the list is grouped by section.
- Opening: `ctrl+p` works everywhere except while a modal is open (including while filtering or in help). `:` is a global key, so while filtering it is typed into the filter as usual.
- Rendering: one more case in the `render.go:76-80` switch, centred like help, about 60 columns wide. It shows the query line, a scrolling list and a dim footer.
- The registry doesn't replace `helpText` or the footer hints. A test checks that every registry key appears in `helpText`.

## Assumptions
- `tea.KeyPressMsg{Code, Text, Mod}` built in code is handled exactly like real input. `press()` in `harness_test.go:87-110` already relies on this.
- ⚠ The availability checks only cover cheap state already on `App`: `a.busy`, `a.op != git.OpNone`, the current branch's `Upstream`, an empty selection, and `rb.running`/`rb.fixup`. Anything else stays "available" and lets the real handler report the error.
- The `:` key is unbound today (checked).

## Touches
- `internal/ui/fuzzy.go` (new), `keymsg.go` (new), `palette_actions.go` (new), `palette.go` (new)
- `internal/ui/keys.go`, `render.go`, `app.go`, `footer.go`, `harness_test.go` (modify)
- Docs: `docs/keys.md`, `docs/architecture.md`, `docs/roadmap.md`, ADR 0022

## Risks
- The registry can drift from the per-view handlers (a key is renamed but its action isn't). This is covered by the helpText test and one dispatch test per view.
- Some keys mean different things depending on the selection or on `detailFocus` (for example the status hunk keys). Actions that only work in detail focus are left out of v1 and not faked.
