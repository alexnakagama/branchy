# 0009: Reflog view and recovery (M12)

Status: accepted (2026-12-06)

## Decision
A fifth view (`5`) lists HEAD's reflog, with the branches deleted during this session above it. From an entry, `n` creates a branch there and `R` resets the current branch to it. The plan is [plans/archive/reflog.md](../plans/archive/reflog.md).

Rules:
1. **HEAD's reflog only.** A branch's own reflog is out of scope. The list is read with `reflog show --format=<NUL-separated fields> -n 500 HEAD`, parsed with `splitFields`. An empty or unborn reflog gives an empty list.
2. **Deleted branches are remembered in memory only** (`App.deleted`, newest first, capped at 50). branchy writes nothing to `.git/`. The list is lost on quit; the commits stay in the reflog and the object store until `gc`.
3. **`n` creates a branch at the entry without switching.** It changes nothing that exists, so there is no confirm. The hash must be a full commit id (`isFullHash`), is verified with `rev-parse --verify <hash>^{commit}`, and the name goes through `ValidateBranchName`. A deleted entry opens the prompt prefilled with its old name.
4. **`R` runs `reset --keep`, never `--hard`.** Uncommitted work is kept, or git refuses. The confirm is destructive and defaults to Cancel.
5. **Guarded by HEAD** (ADR 0006 rule 1). `ResetKeep(ctx, wantBranch, wantHead, target)` re-resolves HEAD and the checked-out branch and refuses with `ErrPreviewStale` if it moved since the confirm opened.
6. **`R` is refused** on a detached HEAD, on an unborn HEAD, and while an operation is in progress. The refusals run in the UI on loaded state and again in `internal/git`.
7. **Every reflog string is sanitized** before display: subjects are user-controlled.

## Why
Lost work is the main thing people reach for the reflog for, and branchy already deletes branches. Keeping the deleted list in memory avoids a file format and any write outside the commands the user asked for. `reset --keep` is the one reset mode that can't silently destroy uncommitted work.

## Cost
- A branch deleted before this session is only reachable through its reflog entry, not the "deleted" group.
- A pruned commit can't be recreated; git's error is shown as is. branchy never matches on git's error text.
- The HEAD guard is check-then-run, not atomic.
