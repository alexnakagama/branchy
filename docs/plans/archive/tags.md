Status: done 2026-12-09

# Tags (M32)
**Goal:** A 7th view (`7`) that lists tags and lets you create, push and delete them and jump to the commit a tag points to. You can also tag a commit from Log or Branches (`t`), and the Branches detail pane shows the latest tag a branch contains.   **ADR:** to be written as `docs/decisions/0027-tags.md` (task 12)

## Decisions
- **Listing:** `for-each-ref refs/tags --sort=-creatordate`, with NUL-separated fields parsed by `splitFields`. The same pattern as `branches.go`, so there's no new parsing style.
- **Peeling:** `Tag.Target` is `%(*objectname)` for an annotated tag and `%(objectname)` for a lightweight one, so both point at the commit.
- **Creating:** first a name prompt (`openPrompt`, validated with `git check-ref-format`), then a message editor (`components.NewEditor`). The tag is written with `git tag -a -F - --end-of-options <name> <target>`. `commit.go:openEditor` is hard-wired to commits, so it isn't reused.
- **Where to create:** `t` in Log tags the selected commit, `t` in Branches tags the branch tip, and `n` in Tags tags HEAD. `t` is only bound in Compare (`kToggleBase`), so it's free in these views. The new binding is `kTag`.
- **Deleting:** `d` deletes the local tag and `D` deletes it locally and on a remote. Both go through `confirm(..., destructive=true)`.
- **Pushing:** `P` pushes the selected tag with `refs/tags/<name>`. "Push all tags" is available only from the palette.
- **Remote choice:** with one remote it's used directly. With several, a prompt asks which, like `pickRemote` (`ui/remote.go:106-125`).
- **Jump to commit:** `enter` switches to Log and selects the target. If the target isn't in the loaded scope, the Log switches to all-history, reloads and selects it then.
- **Latest tag:** `describe --tags --abbrev=0 <ref>` runs inside the existing `branchDetail` loader. As with the compare stat there, a failure just hides the row.
- **Push safety:** remote ops use `batchSSH` plus `remoteTimeout` through `mutateInfo`, so only one mutating op runs at a time and there's a spinner.

## Assumptions
- ⚠ An empty message in the editor creates a lightweight tag rather than cancelling. `esc` cancels.
- Signing (`-s`), moving a tag (`-f`), version sorting and pushing with `--follow-tags` are out of scope.
- A tag that points at a tree or blob is listed, but `enter`, `P` and the detail commit list treat it as "not a commit".
- The tags list reloads with `refresh`, like Worktrees, so auto-refresh covers it.

## Touches
- `internal/git/tags.go` (new) and `tags_test.go` (new).
- `internal/ui/tags.go` (new) and `tags_test.go` (new).
- `internal/ui/` (modify): `app.go`, `keys.go`, `header.go`, `render.go`, `detail_load.go`, `load.go`, `msgs.go`, `footer.go`, `palette_actions.go`, `log.go`, `list.go`, `branches.go`.
- Tests (modify): `header_test.go`, `mouse_test.go`.
- `docs/` (modify): `keys.md`, `architecture.md`, `roadmap.md`, and a new ADR 0027.

## Risks
- `viewTags` has to come right after `viewWorktrees` in the `app.go:27-37` const block, because tabs and `clickTab` rely on `viewID(i)` matching `int(v)+1`. `viewCompare` and `viewRebase` shift down by one, so grep for any place that hard-codes their values.
- The Log jump has no existing helper. It needs a pending-selection field that `onLog` consumes after a reload, and that adds a stale-`seq` race to test.
- Running `describe` on every branch-detail load adds latency on repos with many tags. It sits behind the existing detail cache key, which needs the tag state added.
