# 0028: Status redesign (M33)

Status: accepted (2026-12-09), implemented. Builds on [0024](0024-layout-depth.md) and [0026](0026-branches-redesign.md).

## Decision
Status gets the look of Branches and Log.

1. **Headings.** One heading per non-empty section (`Conflicts`, `Staged`, `Changes`, `Untracked`, `Not pushed`) is a row of the list, drawn with `sectionRule(title, n, w)`. Its id starts with `headingMark`, and `list.skip` makes the cursor pass it, the filter hide it and a click do nothing, as in Branches. Entry ids (`sec digit + name`) are unchanged, so hunk staging still restores the selection. The per-row tag column is gone; the section says what a row is.
2. **Rows.** Code, file icon, path, counts. Conflicted codes keep `styleErr`; staged are green, unstaged yellow, the rest dim.
3. **Counts.** `Runner.LineCounts` runs `diff --cached --numstat -z` and `diff --numstat -z` with `--no-renames --ignore-submodules=none`, keyed by path (`git.LineCounts{Staged, Unstaged}`). `--no-renames` matches `Status`, so a rename is D+A in both. Binary files show `bin`. Untracked and conflicted rows show no count. The call is skipped when there are no files, and an error only drops the counts (like the unpushed section). `statusMsg.counts` carries them.
4. **File icons.** `fileIcon(path)` maps the extension (or the base name for `Makefile`, `Dockerfile`) in the Nerd set and returns `""` in the unicode set, decided by `iconSet.files`. Under `BRANCHY_ICONS=unicode` the icon column has width 0.
5. **Summary card.** `statusView.header()` returns at most three lines above the list: branch, `trackPills` and upstream; `ready to commit: N files +X −Y` (staged only); `N conflicted · N changed · N untracked` (zero parts omitted). None when the list is empty. `render.go` takes its height off the list, and `clickList` subtracts it from the row, like Compare's header.

## Rejected
- A folder tree mode: not needed for the look, and it changes ids and selection.
- Counting untracked files' lines: needs reading file contents or `--no-index`, for little value.

## Cost and limits
- Two more git calls per status refresh when the tree is dirty.
- The card's "ready to commit" totals come only from staged counts, so they are `+0 −0` if `LineCounts` failed.

## Deviations from the plan
None.
