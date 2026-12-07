Status: done 2026-12-07

# Conflict resolution
**Goal:** Resolve conflicted files from the status view: take ours (`O`), take theirs (`T`), open in `$EDITOR` (`e`); `space` (mark resolved) already exists. Works for merge, rebase, cherry-pick and stash pop.   **ADR:** `docs/decisions/0012-conflict-resolution.md` (written in task 1)

## Decisions
- Per-file only: no per-hunk marker picking, no `git mergetool`. Per-hunk is the natural follow-up.
- Take ours/theirs = `checkout --ours|--theirs -- <path>` + `add`; if that side has no stage (deleted, or added only by the other side) it is `rm -- <path>`. Which stages exist comes from `ls-files -u -z`, not the X/Y letters.
- Take ours/theirs is destructive (it overwrites the work-tree file): confirm defaults to Cancel. Right before acting it re-checks that the path is still unmerged, because `checkout --ours` on a resolved path would quietly overwrite your edits.
- The confirm names the side by what it is, not by git's word: in a rebase "ours" is the base being rebased onto and "theirs" is your commit being replayed; in a stash pop "theirs" is the stash.
- Editor: `internal/git` builds the `*exec.Cmd` (`Runner.EditorCmd`); the UI only hands it to `tea.ExecProcess` (keeps the "no exec in UI" rule). The editor is resolved with `git var GIT_EDITOR` run under the user's real `GIT_EDITOR`, because `cleanEnv` forces `GIT_EDITOR=true`. Coming back from the editor refreshes; it does not mark the file resolved.
- When no conflicts are left the banner says so and points at `C`. Nothing runs on its own.

## Assumptions
- `O`, `T`, `e` are unbound in the status view (checked in `internal/ui/keys.go`).
- ⚠ `tea.ExecProcess` in charm v2 suspends and restores the TUI cleanly. Check it on the first run.
- ⚠ The `ls-files -u` stage numbers (1 base, 2 ours, 3 theirs) are enough to tell all seven unmerged kinds apart (DD, AU, UD, UA, DU, AA, UU).

## Touches
- `internal/git/resolve.go`, `internal/git/resolve_test.go` (new)
- `internal/git/runner.go` (modify: run `git var` with the user's real editor env)
- `internal/ui/keys.go`, `internal/ui/status.go`, `internal/ui/integrate.go` (`bannerFor`), `internal/ui/app.go` (exec return msg) (modify)
- `internal/ui/resolve_flow_test.go` (new), `internal/ui/integrate_test.go` (modify)
- `docs/decisions/0012-conflict-resolution.md` (new), `docs/roadmap.md`, `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md` (modify)

## Risks
- Flow tests can't drive a real editor: use `GIT_EDITOR` set to a script that writes a file, and run the returned cmd directly in the test instead of going through `tea.ExecProcess`.
- Conflicts with a symlink or submodule entry: refuse with a message rather than guess.
