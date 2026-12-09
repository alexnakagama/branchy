# Tasks: commit editor redesign
Status: not started

- [ ] 1. Add the card, right cells and section rule to the editor
  - edit: `internal/ui/components/editor.go`, `components.go`, `components_test.go` | read: `editor.go:16-130`, `components.go:13-21`, `components_test.go:210-270`
  - contract: `Editor.Header []string` is drawn after the title, before the area, and counted in `fixed`. `Editor.FooterRight []string` is right-aligned to `w`, and the left part is truncated to `w-width(right)-1`. `Footer` rows are no longer wrapped in `t.Dim`. `Theme.Section func(title string, n, w int) string`, used for `FooterTitle` with `n=-1` when it is non-nil.
  - test: a header shows and the box stays ≤ height at heights 13/18/28/60. At w=30 with a 200-char path the right cell is still visible. A stub `Section` is called with `w`.
  - done: `go test ./internal/ui/components -run Editor`

--- session cut: components -> ui ---

- [ ] 2. Move the branch line out of the Status card
  - edit: `internal/ui/status.go` | read: `status.go:190-240`
  - contract: `branchLine(h git.Status) string` returns line 1 of `header()` unchanged, and `header()` calls it
  - done: `go test ./internal/ui -run Status`

- [ ] 3. Style the editor from `ui` (after: 1, 2)
  - edit: `internal/ui/commit.go`, `internal/ui/theme.go` | read: `commit.go:26-109`, `theme.go:300-310`, `compare.go:127-140`, `styles.go:62`
  - contract: `theme.Section = sectionRule`. `openEditor` sets `e.Header = []string{branchLine(a.repo)}` for both commit and amend. `onStaged` appends `N files +X −Y` to the header (totals from `m.files`, binary counts as 0), sets `FooterTitle = "Staged"` and `Footer, FooterRight = stagedRows(files)`. `stagedRows(files []git.ChangedFile) (left, right []string)`: green code + `fileIcon` + sanitized path, and `fileCounts(f)`, capped at `maxStagedRows`.
  - done: `go build ./... && go test ./internal/ui -run Commit`

- [ ] 4. Update the UI tests to the new text
  - edit: `internal/ui/commit_test.go` | read: `commit_test.go:13-70`
  - contract: assert `1 file`, `+2`, `b.txt`, `Staged` and the branch name in the editor, and that amend shows the branch line. Keep the draft assertions as they are.
  - done: `gofmt -l . && go vet ./... && go test ./...`

## Fresh session
- [ ] 5. Write `docs/decisions/0029-commit-redesign.md` from `git diff` + `PLAN.md`, and update `docs/architecture.md`, `docs/conventions.md` (editor takes pre-styled rows; `Theme.Section`) and `docs/roadmap.md` (M34)
  - done: records the shipped behavior and any deviations from `PLAN.md`; then move the plan to `docs/plans/archive/commit-redesign.md`
