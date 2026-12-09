# Tasks: Status view redesign
Status: not started

- [ ] 1. Add `LineCounts` to the git layer
  - edit: `internal/git/stage.go`, `internal/git/stage_test.go` | read: `internal/git/stage.go:85-100`, `internal/git/compare.go:19-33,218-270`
  - contract: `type LineCounts struct{ Staged, Unstaged map[string]ChangedFile }`; `func (r Runner) LineCounts(ctx context.Context) (LineCounts, error)`, two `diff [--cached] --numstat -z --no-renames --ignore-submodules=none --no-color --no-ext-diff --no-textconv --no-relative --` calls parsed by `parseNumstat`. Binary keeps `Binary: true`.
  - tests: temp repo with a staged edit, an unstaged edit on the same file, a binary file, a staged rename (expect D+A keys), and an unborn branch with a staged file.
  - done: `go test ./internal/git -run 'TestLineCounts'`

--- session cut: git -> ui ---

- [ ] 2. Load counts with status
  - edit: `internal/ui/msgs.go`, `internal/ui/load.go` | read: `internal/ui/msgs.go:28-45`, `internal/ui/load.go:57-88,189-225`
  - contract: `statusMsg.counts git.LineCounts`; filled in `loadStatus` after `InProgress` when `len(m.status.Files) > 0`, with errors ignored. `onStatus` calls `a.st.set(m.status, m.unpushed, m.counts)`.
  - done: `go build ./... && go vet ./internal/ui`

- [ ] 3. Add the `fileIcon` helper
  - edit: `internal/ui/styles.go`, `internal/ui/render_test.go` | read: `internal/ui/styles.go:11-50`
  - contract: `func fileIcon(path string) string`, which looks up the lowercased extension (go, md, json, yaml/yml, toml, js/ts, py, rs, sh, html, css, lock, plus `Makefile`/`Dockerfile` by base name) and falls back to a generic file glyph. It returns `""` when `icons` is the unicode set. Add an `iconSet.files bool` flag; don't compare pointers.
  - done: `go test ./internal/ui -run TestFileIcon`

- [ ] 4. Headings and new row layout in Status (after: 2, 3)
  - edit: `internal/ui/status.go`, `internal/ui/status_test.go` (new) | read: `internal/ui/status.go:58-192`, `internal/ui/branches.go:42-65`, `internal/ui/render.go:250-262`, `internal/ui/columns.go:14-20,110-120`, `internal/ui/compare.go:127-131`
  - contract: `set(st git.Status, up git.Unpushed, lc git.LineCounts)` interleaves one heading per non-empty section (`headingMark+"Conflicts"|"Staged"|"Changes"|"Untracked"|"Not pushed"`), and `v.list.skip` uses the same check as Branches. Entry ids are unchanged; `v.entries` is indexed per list row, with heading rows holding a `heading string, n int`. `render` draws headings with `sectionRule(title, n, w)` and entries as code · `fileIcon`+`fitPath` · counts. `counts()` looks up `lc.Staged`/`lc.Unstaged` by path and shows `bin` for binary files. Drop `tag()` if nothing else uses it.
  - tests: headings show counts; `j` skips headings; the filter hides headings; counts appear on staged and unstaged rows and not on untracked ones.
  - done: `go test ./internal/ui -run 'TestStatus|TestUnpushed|TestHunk'`

- [ ] 5. Fix the UI tests that matched the old tags (after: 4)
  - edit: only the failing `internal/ui/*_test.go` files
  - contract: assert the new heading or row text instead; never delete an assertion without replacing it
  - done: `go test ./internal/ui`

- [ ] 6. Summary card above the Status list
  - edit: `internal/ui/status.go`, `internal/ui/render.go`, `internal/ui/mouse.go` | read: `internal/ui/compare.go:97-115`, `internal/ui/render.go:50-60,163-169`, `internal/ui/mouse.go:156-172`, `internal/ui/branch_rows.go:52-62`, `internal/ui/kv.go:27-40`
  - contract: `func (v *statusView) header() []string` returns nil when there are no entries; otherwise at most 3 lines (branch + `trackPills` + upstream; `ready to commit: N files +X −Y`; `N changed · N untracked`, with zero parts omitted), sanitized and fitted to the width. `render.go` subtracts `len(a.st.header())` from the list height and draws the card before `a.st.render(w)`. `clickList` gets `case viewStatus: row -= len(a.st.header())`.
  - tests: the card shows staged totals; a click on the first file row selects it with the card present (model on `TestMouseSelectsRow`).
  - done: `go test ./internal/ui -run 'TestStatus|TestMouse'`

- [ ] 7. Full verify and a visual check
  - done: `gofmt -l . && go vet ./... && go test ./...`, then `go run ./cmd/branchy -C <dirty repo>` with both `BRANCHY_ICONS` settings and `NO_COLOR=1`

## Fresh session
- [ ] 8. Write `docs/decisions/0028-status-redesign.md` from `git diff` + `PLAN.md`; update `architecture.md` (statusMsg.counts, LineCounts), `conventions.md` (headings via skip, fileIcon), and add M33 to `roadmap.md` with what is out of scope (tree mode, untracked counts)
  - done: the docs record the shipped behavior and any deviations from `PLAN.md`; run the code reviewer and fix its findings
