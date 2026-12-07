Status: done 2026-12-07

# Reflog view and recovery (M12)
**Goal:** a fifth view (key `5`) that lists HEAD's reflog and branches deleted this session, so lost work can be rescued as a branch or the current branch reset back to it.   **ADR:** `docs/decisions/0009-reflog-recovery.md` (written in task 1)

## Decisions
- HEAD's reflog only; a branch's own reflog is out of scope (user choice).
- Deleted branches are kept in memory only (`App.deleted`, capped at 50, newest first) and lost on quit; branchy writes nothing to `.git/` (user choice).
- Read with `reflog show --format=<NUL-separated fields> -n 500 HEAD` and parsed with `splitFields` (`internal/git/branches.go:47`), like `parseStashes`. The action is the text of `%gs` before the first `: `.
- `n` creates a branch at the entry **without switching**. Rescuing changes nothing that already exists, so there is no confirm.
- `R` runs `reset --keep`, never `--hard`: uncommitted work is either kept or git refuses. The confirm is destructive and defaults to Cancel. The guard copies `prepareIntegration`: re-resolve HEAD and refuse with `ErrPreviewStale` if it moved since the confirm opened.
- `R` is refused on a detached HEAD, on an unborn HEAD, and while an operation is in progress (`InProgress`, `internal/git/status.go:156`).
- A deleted entry's `n` opens the prompt prefilled with the old name, at the recorded full hash.
- The view is modelled on the Stash view (`internal/ui/stash.go`). The detail pane uses `Show(ctx, hash, patch)`, and `enter` toggles patch/stat as in the Log view.

## Assumptions
- ⚠ `Branch.Hash` is short (`%(objectname:short)`, `internal/git/branches.go:40`), so recording a deleted branch needs the full hash resolved inside the delete call. `DeleteBranch` therefore returns it.
- ⚠ `Candidate.Hash` (`internal/git/cleanup.go:35`) is a full hash. Check this in task 3.
- Commits from deleted branches stay in the object store until `gc` prunes them. Recreating one that has already been pruned fails with git's error, which is shown on the error line.

## Touches
- `internal/git/reflog.go`, `internal/git/reflog_test.go` (new)
- `internal/git/actions.go`, `internal/git/cleanup.go` (modify: delete functions return what was deleted)
- `internal/ui/reflog.go`, `internal/ui/reflog_test.go` (new)
- `internal/ui/app.go`, `internal/ui/msgs.go`, `internal/ui/keys.go`, `internal/ui/branches.go`, `internal/ui/cleanup.go` (modify)
- `docs/decisions/0009-reflog-recovery.md` (new); `docs/keys.md`, `docs/architecture.md`, `docs/conventions.md`, `docs/roadmap.md` (modify)

## Risks
- If `DeleteBranches` fails partway, only the branches it actually deleted may be recorded. Its signature change must carry that list even when it returns an error.
- `reset --keep` error text varies by git version. Show it as is and never match on it (conventions).
- Reflog subjects are user-controlled (commit messages), so every string goes through `sanitize`.
