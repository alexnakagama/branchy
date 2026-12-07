Status: done 2026-12-07

# Branch compare (M13)
**Goal:** From the Branches view, `v` opens a read-only view that lists the files the selected branch changes against a base (merge-base semantics, like a PR) and shows each file's diff on the right.   **ADR:** `docs/decisions/0010-branch-compare.md` (written in task 1)

## Decisions
- New `viewCompare` reached only by `v` on a branch, left with `esc` back to Branches; no number key. It shows one branch's diff, so a global `6` with nothing selected would be empty.
- Base: `DefaultBase` (`internal/git/cleanup.go:83`); `t` toggles between it and `HEAD`. No default base means falling back to `HEAD`, and the header says so.
- Resolve the base, tip and merge-base to full hashes once, in `Compare`. The file list and every per-file diff use those hashes (`git diff <mb> <tip> -- <path>`), so the view can't drift if refs move. `r` recomputes from the refs.
- Two machine-format calls, joined by path: `diff --name-status -z -M` (status, plus the old path for R/C) and `diff --numstat -z -M` (+/-; `-` means binary). Both use `--no-color --no-ext-diff --no-textconv`, and `--end-of-options` before the revisions.
- Ahead/behind come from `rev-list --left-right --count base...tip`, reusing `parseLeftRight` (`integrate.go:130`).
- File diff goes through `detailResult{diff: true}`, so `prepareDetail`/`colorizeDiff` color it and apply the existing 5000-line display cap. No hunk mode.
- Refs pass `checkIntegrationRef` (`integrate.go:34`); `HEAD` is the one literal allowed besides those.
- Rejected: three-dot `git diff base...tip` for each file. It re-resolves refs on every call, which brings back the drift the pinned hashes avoid.

## Assumptions
- ⚠ `-M` with default rename limits is enough. Very large branches may report add+delete instead of a rename; that is acceptable.
- Unrelated histories (no merge-base; `merge-base` exits 1) produce the error "no common history with <base>", not a two-dot diff.
- Comparing the base with itself, or a branch at the merge-base, shows "No changes." and is not an error.
- `t` and `v` are unbound in every view and in the global keys (checked in `internal/ui/keys.go`).

## Touches
- `internal/git/compare.go`, `internal/git/compare_test.go` (new)
- `internal/ui/compare.go`, `internal/ui/compare_test.go` (new)
- `internal/ui/app.go` (viewID, App field, `refresh`, `detailRequest`, `leftTitle`/`hintLine`, esc), `internal/ui/msgs.go` (`compareMsg`), `internal/ui/branches.go` (`v` in `branchesKey`), `internal/ui/keys.go` (`kCompare`, `kToggleBase`, `helpText`)
- `docs/decisions/0010-branch-compare.md` (new), `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md`

## Risks
- With `-z`, the numstat format for a rename puts an empty path field followed by two NUL-terminated paths. Getting this wrong misaligns every later record, so it needs a fixture with a rename in the middle of the list.
- `diff.renames=false` or `diff.noprefix` in user config could change the output. Pass `-M` and `--src-prefix=a/ --dst-prefix=b/` explicitly, and add a temp-repo test with both configs set.
- A compare result that arrives after the user pressed `t` or `esc` must be dropped, using the `seq` guard plus the base/target in the msg.
