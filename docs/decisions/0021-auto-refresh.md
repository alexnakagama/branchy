# 0021: Auto-refresh (M26)

Status: accepted (2026-12-08), implemented

## Decision
branchy notices changes made outside it (editor saves, git in another terminal) without `r`.

1. **Focus:** regaining terminal focus runs the ordinary `refresh()` (`View.ReportFocus`).
2. **Stamps:** every 2s a Cmd stats the files git writes (`git.WatchPaths`, `git.Fingerprint`) and the files Status lists, and compares them with the latest load's. A change under `.git` runs the whole `refresh()`; one only in listed files re-reads just the status, so a file being appended to doesn't re-read the history every tick. No git process, nothing opened. It runs while blurred too.
3. **Status poll:** while the Status view is focused, `git status` also runs every 5s and is compared with what is shown. This is what finds new files and first edits of clean ones.
4. **Baselines:** the `.git` stamp is taken before any load of a refresh reads (they all wait for it), so a change during a refresh causes one more refresh rather than being lost. Listed files are stamped right after `git status`, since only then is the list known. A status-only reload leaves the `.git` stamp alone.
5. **Gate:** nothing refreshes under a dialog, `?` help, the interactive rebase view or a running operation, nor while a refresh is still loading (otherwise a refresh slower than the tick would be superseded forever). Stamps stay as they were, so a later tick catches up.
6. **One tick at a time:** the next is scheduled when the poll answers.
7. **Reads don't write:** `GIT_OPTIONAL_LOCKS=0` (already in `cleanEnv`) for `status`, and `diff.autoRefreshIndex=false` for the work-tree diff of `FileDiff`, which rewrote the index regardless.
8. **`BRANCHY_AUTOREFRESH=off`** turns it all off, focus reporting included.

## Rejected
fsnotify: a new dependency, per-OS quirks, and floods of events from recursive working-tree watches.

## Cost and limits
- Outside the focused Status view, edits to files Status doesn't list yet are seen on focus, on `r`, or when git writes something.
- At most 2000 directories under `refs/` and 2000 listed files are stamped; changes past that wait for focus or `r`.
- A write between `git status` and the stat of a listed file, or two same-size writes within a coarse mtime, go unseen until the next change.
- When the selected row disappears outside, the selection moves to a neighbour, as with `r`, but now unasked. Destructive actions still confirm by name; `enter` (switch, stash apply) and `o` (pop) don't confirm, and all three can be undone.
- The selected hunk is followed by its content, since a confirm only names its position. If it changed or went, hunk mode is left.
- Terminals without focus reporting (tmux needs `focus-events on`) never send focus or blur: they count as focused and rely on the tick.

## Deviations from the plan
- `Status` needed no change: `cleanEnv` already set `GIT_OPTIONAL_LOCKS=0`. `FileDiff` needed `diff.autoRefreshIndex=false`.
- Two stamps (`.git` state, listed files) instead of one over the previous file list, which refreshed twice whenever the list changed.
- Also watched: `config` (upstreams), `logs/refs/stash` (dropping an older stash), `worktrees`, `reftable/tables.list`.
- Polling also waits for loads in flight; the next tick follows the poll's answer.
- A hunk diff that reloads unchanged keeps its scroll position.
- From review: the hunk selection follows content, the stamp precedes every load, other worktrees' HEADs are watched, and a file edit re-reads only the status.
- Stash list ids no longer include the position.
