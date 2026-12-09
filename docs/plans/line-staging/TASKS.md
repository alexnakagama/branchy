# Tasks: line-level staging
Status: not started

- [ ] 1. Build a patch for a subset of a hunk's lines
  - edit: `internal/git/hunks.go`, `internal/git/hunks_test.go` | read: `internal/git/hunks.go:13-41`, `:132-195`; `hunks_test.go:12-160`
  - contract: `func (p *Patch) Lines(i, lo, hi int, reverse bool) (string, error)`. `lo`/`hi` are inclusive indexes into `Hunks[i].Lines`, where 0 is the `@@` line, so a valid range is 1..len-1. It returns header + trimmed hunk, newline-terminated. Errors: not Plain, i or range out of bounds, no `+`/`-` line in the range (`ErrNoLinesSelected`). Recompute the `@@ -a,b +c,d @@` counts and keep the section text after `@@`.
  - done: `go test ./internal/git -run 'TestPatchLines|TestParsePatch'` (table-driven: forward/reverse; first, middle and last line; mixed range; the no-newline marker kept or dropped; CRLF; an empty selection)

- [ ] 2. Add the line actions on the runner (after: 1)
  - edit: `internal/git/hunks.go`, `internal/git/hunks_test.go` | read: `internal/git/hunks.go:197-242`; `hunks_test.go:170-300`
  - contract: generalize `applyHunk` to take the patch text: `apply(ctx, patch string, mode ...string) error`. Add `StageLines`, `UnstageLines` and `DiscardLines(ctx, p *Patch, i, lo, hi int) error`. Each uses the same modes as its `*Hunk` twin, and `StageLines` keeps the `--reverse --check` precheck (built with `reverse=true`). A failure wraps `ErrHunkRejected`.
  - done: `go test ./internal/git -run 'TestStageLines|TestUnstageLines|TestDiscardLines|TestStageMiddleHunk|TestStaleHunk'` (temp repo using `threeHunks`/`fileDiffOf`: stage one `+` of a replace pair, unstage part of a staged hunk, discard keeps the staged side, a stale diff leaves the index unchanged, a file with no trailing newline)

--- session cut: internal/git -> internal/ui ---

- [ ] 3. Add line-mode state and keys
  - edit: `internal/ui/hunks.go`, `internal/ui/keys.go` | read: `internal/ui/hunks.go:18-130`, `:189-237`; `keys.go:160-176`, `:240-290`
  - contract: `hunkState` gets `lines bool; cur, anchor int` (indexes into `Hunks[sel].Lines`, always on a `+`/`-` line). Add `kLineMode` (`v`), `kExtendDown`/`kExtendUp` (`J`/`K`, or the fallback from PLAN), and `kLeaveLines` (`esc`). In line mode, `hunkKey` takes `j`/`k`/`up`/`down` before `dt.handleKey`. `v` with no changed lines → `a.err`. `n`/`N`, a file change, or a failed `find` in `onPatch` clear `lines`. Add help lines next to `keys.go:91-94`.
  - done: `go test ./internal/ui -run 'TestHunkLineMode'`

- [ ] 4. Draw the line selection and update the pane title (after: 3)
  - edit: `internal/ui/detail.go`, `internal/ui/styles.go`, `internal/ui/theme.go` | read: `detail.go:17-50`, `:125-170`; `hunks.go:132-154`
  - contract: `paint(sel, lines hunkRange)`. `painted` holds both ranges, and rows in `lines` get the line mark (glyph in the `icons` table, both icon sets). `paintHunks` passes the range `h.Start+min(cur,anchor)`..`h.Start+max(cur,anchor)+1`. Moving the cursor scrolls the cursor row into view. `hunkTitle` reads ` · hunk i/n · lines a–b` in line mode.
  - done: `go test ./internal/ui -run 'TestHunkLineModePaint|TestDetail'`

- [ ] 5. Wire the line actions (after: 2, 4)
  - edit: `internal/ui/hunks.go`, `internal/ui/hunks_lines_test.go` (new) | read: `hunks.go:215-237`; `hunks_test.go:19-39`, `:174-210`, `:257-272`; `harness_test.go:87-135`
  - contract: in line mode, `space` calls `StageLines`/`UnstageLines` with a mutate label of `lines a–b of hunk i/n`, and `x` calls `DiscardLines` behind `a.confirm("Discard lines a–b of hunk i/n of <path>?\nThis cannot be undone.", true, …)`, unstaged only. Other refusals reuse `hunkTarget` plus `visibleHunks`. After an action that works, stay in line mode if `find` matches, and clamp `cur`/`anchor` to a changed line.
  - done: `go test ./internal/ui -run 'TestHunkLine'` (stage one line, unstage, discard confirm defaulting to Cancel, discard refused in the staged section, refused while busy, stale diff refused and reloaded, `esc`/`n` leave line mode)

## Fresh session
- [ ] 6. Write `docs/decisions/0030-line-staging.md` from `git diff` + `PLAN.md`. Add M35 to `docs/roadmap.md` with what is out of scope (ranges across hunks, mouse selection, untracked files, editing a patch). Add the line-mode table to `docs/keys.md:99-110`, and a line in ADR 0005's Cost section pointing to 0030.
  - done: the docs match the shipped behavior and list any deviation from `PLAN.md`; `gofmt -l . && go vet ./... && go test ./...` is green
