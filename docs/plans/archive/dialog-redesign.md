Status: done 2026-12-10

# M39: Dialog redesign
**Goal:** Confirms, prompts, choices, checklists and the editor get the panes' look: title on a colored border by kind, structured bodies (cards, commit and file rows, pills), buttons named after the action, an in-box key footer. No change in behavior or keys.   **ADR:** to write, `docs/decisions/0034-dialog-redesign.md` (last task)

## Decisions
- `components` stays free of `ui` imports: bodies are rendered in `ui` and passed in as `Body func(w, h int) string`; the frame is injected like `Theme.Section`, as `Theme.Frame`.
- `Kind` (Normal / Warn / Danger) replaces the `destructive` bool in the view. Border and title take the kind color; Danger keeps Cancel focused by default, as today.
- `NewConfirm(text, destructive)` stays as a wrapper (plain text body, title "Confirm", `Yes`/`No`), so call sites move over one file at a time and the suite stays green between tasks.
- The yes button reads `<Yes label> y` (e.g. `Delete feat/x  y`), and the no button reads `Cancel  n`. The danger button is red even when it isn't focused.
- Lists in a body are cut to the height available, with a final `… N more` line. Nothing scrolls inside a confirm (no new keys).
- Width: `min(max(content, 40), 90, width-8)`. It was a fixed 64.
- The question sentence stays as the body's first line, worded as today, so the flow tests' `mustContain` on confirm text keeps passing. Only the `Yes (y)`/`No (n)` strings change.
- Shared row helpers (`commitLine`, `numstat`) live in `dialog.go`. Moving the panes to them is out of scope.

## Assumptions
- No test asserts `Yes (y)` / `No (n)` literally. ⚠ grep for them in task 1 and update any that do.
- `overlay` centers a box of any width (overlay.go:27). Wider boxes need no overlay change.
- NO_COLOR: the kind shows as a title prefix (`! ` warn, `✕ ` danger) because the border color is lost (conventions.md:105).

## Touches
- `internal/ui/components/{components,confirm,prompt,choice,checklist,editor}.go` (modify), `components_test.go` (modify)
- `internal/ui/dialog.go` (new), `dialog_test.go` (new), `theme.go`, `render.go`, `modal.go` (modify)
- 25 `a.confirm(` call sites in 17 files (see TASKS.md)
- `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md`, `docs/decisions/0034-dialog-redesign.md`

## Risks
- `forceText(p, width, height)` already sizes itself to the terminal (force.go:62). Moving it to `Body(w, h)` must keep its cut logic, or the force-push confirm loses the overwritten commits on small terminals.
- `logactions.go:148` builds its text inline and calls `FocusCancel` (logactions.go:155) for non-hard modes. Keep that through the spec's `focusCancel` field.
- Mid-migration, two looks coexist. That's acceptable because every task leaves the suite green.
