# 0035: File history and blame (M40)

Status: accepted (2026-12-10), implemented.

## Decision
`L` on a file opens a read-only view of the commits that touched it; `B` blames it.

1. **A sub-view** like Compare (`viewFileLog`, no number key). It is opened from Status, Compare or a Log commit, and `esc` returns there.
2. **History** is `log --follow -M --name-status` of `HEAD`, newest 500. Each row keeps the path the file had in that commit, so diffs and blames of old commits use the old name.
3. **Diffs and file lists** compare a commit with its first parent (`show -m --first-parent --root`), which works on git 2.30.
4. **From Log**, `L` lists the commit's files and asks which one with `components.Choice`; a commit with one file skips the dialog. The history opens on that commit if it is listed.
5. **Blame is a mode** of the same view, full width, with its own list. `enter` goes to the line's commit in the history; `,` blames the commit and path that git's `previous` header names for the line, so renames are followed. `B` and `esc` go back.
6. **Rows are drawn in the load Cmd**, highlighted like diffs, so `View` stays cheap on big files.
7. **Late answers** are dropped by a generation number per load.

## Rejected
- Blame in the right pane: code and the commit gutter don't fit in half a screen.
- `--diff-merges=first-parent`: needs git 2.31.

## Cost and limits
- `--follow` takes one path and guesses renames and copies; branchy shows git's answer.
- Only `HEAD`'s history. A file opened from Compare or an all-refs Log may lack the other branch's commits, and a path that doesn't exist on `HEAD` may list nothing.
- Binary files have history but no blame.
- A refresh reloads the history, not the blame on screen.

## Deviations from the plan
- `CommitFiles` uses `show --name-status`: `diff-tree` ignores `--first-parent` on merges.
- `blame` rejects `--end-of-options`, so a revision starting with `-` is refused.
- `,` doesn't blame `<hash>^`: finding the old name of a renamed file from the history list failed for commits not in it.
- The new help text is in `keys.go`, not `help.go`.
- The palette has an extra "Show commit in history" in blame mode, and "Back" there is "Back to history".
