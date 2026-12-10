# Tasks: Dialog redesign (M39)
Status: not started

- [ ] 1. Add the dialog frame and kinds to `components`
  - edit: `internal/ui/components/components.go`, `confirm.go`, `components_test.go` | read: `components.go:13-35`, `confirm.go:11-61`
  - contract: `type Kind int` (`KindNormal`, `KindWarn`, `KindDanger`); `Theme.Frame func(title string, k Kind, body, footer string, w int) string` (nil falls back to `Box.Render(title+body+footer)`); `Theme.Warn`/`Danger` reused for the kind colors.
  - contract: `type Dialog struct{ Title, Yes string; Kind Kind; Body func(w, h int) string; FocusCancel bool }`; `NewDialog(d Dialog) Confirm`; `NewConfirm(text, destructive)` wraps it (`Title "Confirm"`, `Yes "Yes"`, plain wrapped text). `View(t Theme, width, height int) string`. Buttons: `<Yes>  y` / `Cancel  n`; the danger button is red even when not focused. Footer: `y confirm · n/esc cancel · tab switch`.
  - first: `grep -rn 'Yes (y)\|No (n)' internal/` and fix any test hits
  - done: `go test ./internal/ui/components -run 'TestConfirm|TestDialog'` (new `TestDialogView`: title, kind marker under NO_COLOR, width cap 90, labels)

- [ ] 2. Move Prompt, Choice, Checklist and Editor onto `Theme.Frame` (title on the border, key footer inside, prompt error under the input in `Error`)
  - edit: `components/prompt.go`, `choice.go`, `checklist.go` (and `editor.go:79` View only; 4 files, but each is a View-only change) | read: `prompt.go:61-70`, `choice.go:55-76`, `checklist.go:91-127`
  - contract: Update/keys unchanged; Checklist danger rows still red (TestChecklistMarksDangerInText)
  - done: `go test ./internal/ui/components`

--- session cut: components -> ui ---

- [ ] 3. Implement `Theme.Frame` and the dialog body builders in `ui`
  - edit: `internal/ui/dialog.go` (new), `dialog_test.go` (new), `theme.go` | read: `render.go:197-233` (pane/paneTop), `render.go:255`, `kv.go:27-40`, `branches.go:195-215` (commit dot row), `log.go:211` (pill), `theme.go:224`, `theme.go:325-336`
  - contract: `dialogFrame(title string, k components.Kind, body, footer string, w int) string`, which draws the title on a rounded border colored accent/yellow/red and is set in `theme` at theme.go:325
  - contract: `type dialogBody []dialogBlock` with constructors `dText(s)` (sanitized, wrapped), `dCard(rows ...kvRow)`, `dPills(...string)`, `dCommits(heading string, cs []git.Commit)`, `dFiles(heading string, fs []dialogFile)`, `dialogFile{Path string; Add, Del int; Binary bool}`. `(b dialogBody) render(w, h int) string` cuts lists to fit h with `… N more`, and the text blocks always show
  - contract: `commitLine(c git.Commit, w int) string` (`● short subject`), `numstat(add, del int) string` (`+N −N`)
  - done: `go test ./internal/ui -run TestDialog`

- [ ] 4. Wire `a.confirmDialog` into the modal
  - edit: `internal/ui/modal.go` | read: `modal.go:10-50`, `modal.go:117-131`
  - contract: `type confirmSpec struct{ title, yes string; kind components.Kind; body dialogBody; focusCancel bool }`; `func (a *App) confirmDialog(s confirmSpec, onYes func() tea.Cmd) tea.Cmd`; `a.confirm(...)` stays (wraps NewConfirm); `modalView` passes `bodyH` to `confirm.View`
  - done: `go test ./internal/ui -run 'TestDialog|TestModal'`

--- session cut: plumbing -> call sites (each task: build a `confirmSpec`; the question line stays first and worded as today) ---

- [ ] 5. List-heavy confirms: force push, cleanup, cherry-pick
  - edit: `force.go` (51, `forceText` 62), `cleanup.go` (147, `cleanupConfirmText` 62), `cherrypick.go` (162, `pickConfirmText` 62)
  - contract: the `*Text` funcs return `dialogBody`; force keeps its overwritten-first cut; danger for force and cleanup
  - done: `go test ./internal/ui -run 'Force|Cleanup|Pick'`

- [ ] 6. Rewrite confirms: merge/rebase preview, interactive rebase, fixup
  - edit: `integrate.go` (190, 276; `previewText` 71), `irebase_confirm.go` (72; `rebaseConfirmText` 16), `fixup.go` (134; `fixupConfirmText` 90)
  - contract: `previewText` returns `(dialogBody, components.Kind)`; pills `fast-forward`/`merge commit`/`force push needed`; reflog undo line kept
  - done: `go test ./internal/ui -run 'Integrate|Irebase|Rebase|Fixup'`

- [ ] 7. Commit and ref confirms: Log actions, reflog reset, abort
  - edit: `logactions.go` (71, 148 with `FocusCancel` at 155 → `focusCancel`, 178), `reflog.go` (299), `ops.go` (80)
  - contract: the reset card shows the mode with its index/work-tree effects; Danger only for `git.ResetHard`
  - done: `go test ./internal/ui -run 'LogAction|Reflog|Abort'`

- [ ] 8. Branch, remote and tag deletes
  - edit: `branch_actions.go` (99), `remote.go` (26), `tags.go` (184, 196)
  - contract: yes labels `Delete <name>` / `Delete on <remote>`; card with hash and remote
  - done: `go test ./internal/ui -run 'Delete|Remote|Tag'`

- [ ] 9. Working-tree confirms: Status, hunks, conflict sides
  - edit: `status.go` (391, 413 file list → `dFiles`, 426), `hunks.go` (362), `resolve.go` (79; `takeText` 63)
  - contract: the DELETE wording in `takeText` stays visible in the body
  - done: `go test ./internal/ui -run 'Status|Hunk|Line|Resolve'`

- [ ] 10. Stash and worktree confirms; then `a.confirm` has no callers: delete it and `NewConfirm`
  - edit: `stash.go` (187, 216), `worktrees.go` (225, 255), `modal.go`
  - done: `gofmt -l . && go vet ./... && go test ./...`; `grep -rn 'a.confirm(' internal/ui` returns nothing

## Fresh session
- [ ] 11. Docs: `architecture.md:36,54,58`, `conventions.md:71,105` (dialog kinds, `confirmSpec`, body blocks, NO_COLOR marker), M39 entry in `roadmap.md`; write `docs/decisions/0034-dialog-redesign.md` from `git diff` + `PLAN.md`; run the code reviewer and fix its findings
  - done: the ADR records shipped behavior and deviations from `PLAN.md`
