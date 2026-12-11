# 0031: Secondary views redesign (M36)

Status: accepted (2026-12-09), implemented. Builds on [0025](0025-log-redesign.md) and [0026](0026-branches-redesign.md).

## Decision
Stash, Reflog, Worktrees and Tags get the look of Log, Branches, Status and Commit. The change is visual only: no new git calls, keys or behavior.

1. **Pills** from `pill()`, on the existing chip pairs, so there are no new theme colors and monochrome shows `[text]`.

| What | Chip pair |
|---|---|
| Stash branch | Local |

Tag `annotated` and the tag name in the detail pane are not pills, only text in the tag color.

Worktree markers and the branch in the worktree card are not pills either, only colored text: `main` accent, `current` green, `locked` yellow, `prunable` red; the card's branch is accent for the current worktree, else green.

Reflog actions (and `deleted` on deleted-branch rows) are not pills: they were too loud, so only the text is colored, followed by a colon. `commit`/`amend` green, `checkout` accent, `merge`/`pull`/`cherry-pick` dim, `rebase` cyan, `reset`/`deleted` red, anything else dim.

2. **Ages** in the Stash, Reflog and Tags lists use `ageStyle`.
3. **Day separators** in Stash and Reflog, whose rows are in time order. `dayBreaks` picks the labels; the separators are `listModel.skip` rows with a `dayMark` id, so each view keeps its own `rows` and never indexes the git slice by list position.
4. **Detail panes.** The worktree and tag cards are followed by `branchCommits` (dots, day labels, colored ages), all drawn in `detailResult.head`. The tag message sits between the card and the commits. The stash card has a `date` row of its own.

## Rejected
- A `dirty` pill for worktrees: it needs one `status` call per worktree.
- Day separators in Tags and Worktrees: tags stay a flat list, and worktrees have no date.

## Cost and limits
- In the Tags list the badge shares the name column and is dropped when it doesn't fit whole beside the name.
- Reflog separators are placed separately for the deleted branches and for the entries below them, which can be newer.
- A lightweight tag has no mark.

## Deviations from the plan
- The Stash list keeps its `{n}` column.
- `kvLine` (`render.go`) was added for card rows whose value is already styled, since `kvBlock` sanitizes colors away.
- `commitList` had no callers left and was removed.
- The plan says tags are sorted by name; `ListTags` sorts newest first. They still get no separators.
