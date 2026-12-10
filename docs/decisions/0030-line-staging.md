# 0030: Line-level staging (M35)

Status: accepted (2026-12-09), implemented. Extends [0005](0005-hunk-staging.md).

## Decision
In Status hunk mode, `v` selects changed lines of the selected hunk, and `space`/`x` stage, unstage or discard only those.

1. **One hunk at a time.** A selection never crosses hunks, so each action applies one hunk's patch, as in 0005.
2. **branchy now trims hunks.** This replaces "branchy never edits hunk lines" in 0005 rule 1, for line selections only. The patch is still cut from git's own diff. `Patch.Lines` keeps the selected changes and neutralizes the rest, depending on how the patch will be applied:

   | Unselected line | Forward (stage) | Reverse (unstage, discard, stage's precheck) |
   |---|---|---|
   | `-` | becomes context | dropped |
   | `+` | dropped | becomes context |

   The `@@` counts are recomputed; the start lines and the section text are kept.
3. **No newline at end of file.** The `\` marker follows its line: dropped with it, kept with it. A line that is no longer last on a side gains its newline, since git would otherwise glue the next line onto it.
4. **Staleness is still git's job.** No `--recount`, `--3way` or fuzz. A stale diff is refused as a whole (`ErrHunkRejected`). `StageLines` keeps the `apply --reverse --check` precheck against the work tree.
5. **Keys.** `j`/`k` move over the changed lines, `J`/`K` extend the selection, `v` or `esc` go back to the hunk. `n`/`N`, `tab` and a change of file or hunk end line mode too.
6. **Same safety rules as hunks.** Discard needs a confirm (default Cancel) and works on unstaged changes only. The refusals of 0005 rule 4 apply. A selection with no changed line is refused before git runs.
7. **Drawing.** The selected lines get a second gutter mark (`┃`, yellow) over the hunk's `▌`, and the pane title adds `lines a–b`, counted from the first line under the `@@`.

## Why
`git apply` has no option to apply part of a hunk, so the patch has to be rewritten. Writing the counts ourselves keeps `--recount` out, and apply stays atomic.

## Cost and limits
- Patch arithmetic is now branchy's own, so it is covered by fixture and temp-repo tests.
- Turning lines into context can leave a start line stale, which `git apply` takes as an offset.
- No ranges across hunks, mouse selection, lines of untracked files or patch editing.

## Deviations from the plan
- Beyond the marker rule, a line that is no longer last on a side gains its newline (rule 3).
- Leaving the diff pane ends line mode.
- The plan kept line mode after an action if the hunk still matched. An action that works always changes the hunk, so branchy always returns to hunk mode. A refused one leaves line mode on if the hunk is unchanged.
