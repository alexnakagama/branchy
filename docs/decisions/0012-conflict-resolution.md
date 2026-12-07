# 0012: Conflict resolution (M15)

Status: accepted (2026-12-07)

## Decision
Conflicted files are resolved from the Status view: `O` takes ours, `T` takes theirs, `e` opens the file in the user's editor, and `space` (already there) marks it resolved. This covers merge, rebase, cherry-pick and stash pop. See M15 in [roadmap.md](../roadmap.md).

Rules:
1. **Per file only.** No picking conflict hunks, no `git mergetool`. Per-hunk resolution is the natural follow-up.
2. **Taking a side** is `checkout --ours|--theirs -- <path>` then `add`. When that side has no stage (it deleted the file, or only the other side added it) it is `rm`. Which stages exist comes from `ls-files -u -z`, not from the status letters.
3. **Destructive**, since it overwrites the work-tree file: the confirm defaults to Cancel. Right before acting it re-checks that the path is still unmerged (`checkout --ours` on a resolved path would silently overwrite your edits) and that the same operation is still in progress.
4. **Refused:** symlink and submodule conflicts, and a work tree where the path is now a directory or sits below a symlink or a file (git would delete it to write the side).
5. **Sides are named by what they are**, not by git's word. In a rebase "ours" is the new base plus the commits replayed so far and "theirs" is your commit being replayed; after a stash pop "theirs" is the stash. When a side has no version of the file the confirm says DELETE.
6. **Editor.** `internal/git` builds the `*exec.Cmd` (`Runner.EditorCmd`) and the UI only hands it to `tea.ExecProcess`. The editor comes from `git var GIT_EDITOR`, run with the user's own `GIT_EDITOR` because every other git call forces it to `true`. Only a regular file inside the work tree is opened. Coming back refreshes; it does not mark the file resolved.
7. **`a` (stage all) confirms while conflicts are left**, since it marks every one resolved, markers included.
8. **Nothing continues on its own.** When no conflicts are left the banner says so and points at `C`. If resolving left nothing of a cherry-picked commit, `C` says to skip it with `S`.

## Why
Merge, rebase and cherry-pick already stop on conflicts, and until now the user had to leave branchy to get past them. Whole-file sides and an editor cover most conflicts without branchy having to parse conflict markers.

## Cost
- Mixing both sides of a file needs the editor.
- The editor setting may come from the repository's own config (`core.editor`); pressing `e` runs it, exactly as `git commit` would there.
- The checks before taking a side are not atomic with the write.
- A stash applied while a rebase is paused is described as part of the rebase; the confirm still shows git's own word for the side.
