Status: done 2026-12-10
# M40: File history and blame
**Goal:** `L` on a file (Status, Compare, Log commit) opens a read-only sub-view: the commits that touched the file (renames followed) with each commit's diff of that file; `B` switches to a blame of the file at the selected commit.   **ADR:** `docs/decisions/0035-file-history.md` (written at the end)

## Decisions
- Sub-view like Compare (`viewFileLog`, no number key); `esc` returns to the view it was opened from (`back viewID`).
- History: `log --follow -M --name-status -z` with a `%x1e`-led `--format`, newest 500, from `HEAD`. Each row keeps the path *at that commit*, so diffs and blame of old commits use the old name.
- Per-commit diff: `show -m --first-parent --format= --patch -M` limited to `-- <oldPath> <path>`, same prefixes/flags as `FileDiff` (ADR 0005 rule 3). `-m --first-parent` rather than `--diff-merges`, which needs git 2.31 (minimum is 2.30).
- Blame: `blame --porcelain --end-of-options <rev> -- <path>`. Parsed into one `BlameLine` per line; commit headers are sent once by git, so the parser caches them by hash.
- Blame is a mode of the same view, full width with its own cursor list: `enter` jumps back to history with that line's commit selected; `,` re-blames from `<hash>^` with the line's original path (digging past a reformat); `B`/`esc` go back to history.
- Log entry point: `L` lists the commit's files (`diff-tree -r -z -M --name-status --root -m --first-parent`, parsed by the existing `parseNameStatus`) and asks with `openChoice`; one file skips the picker.
- Text from git goes through `sanitize`; blame code lines reuse the syntax highlighter.

## Assumptions
- `L`, `B`, `,` are free in every view (grep confirmed).
- History is of `HEAD` only; no "all refs" toggle in this milestone.
- Untracked or never-committed path: empty state "No commits touch <path>." rather than an error.
- ⚠ `--follow` with `-z --name-status` gives one rename record per commit; merges may have none. The parser must accept a commit with no file record (keeps the previous path).
- ⚠ `components.Choice` may not scroll; a Log commit with many files could overflow. Check `internal/ui/components/choice.go:55-` and cap/scroll if needed.
- Binary files: history works, blame is refused ("binary file; no blame"), detected by `-- numstat` `-\t-` or blame output.

## Touches
- `internal/git/filelog.go`, `internal/git/blame.go` (+ `_test.go`) (new)
- `internal/ui/filelog.go`, `internal/ui/blame.go`, `internal/ui/filelog_test.go` (new)
- `internal/ui/app.go`, `keys.go`, `msgs.go`, `detail_load.go`, `status.go`, `compare.go`, `log.go`, `palette_actions.go`, `help.go`/`footer.go`, `harness_test.go` (modify)
- `docs/keys.md`, `architecture.md`, `conventions.md`, `roadmap.md`, `decisions/0035-file-history.md`

## Risks
- `git log --follow` takes one pathspec and its heuristics can misattribute history on copies; accept git's answer, say so in the ADR.
- Blame on large files (thousands of lines) must stay fast in View: pre-render rows in the Cmd, as the diff loader does.
- Re-blaming the root commit's parent has no target: refuse with "no older version".
- A stale sub-view result after `esc` must be dropped by `seq`, as `compareMsg` is.
