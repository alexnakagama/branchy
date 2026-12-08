# 0017: Committed, not pushed, in Status (M23)

Status: accepted (2026-12-08), implemented

## Decision
Status lists, below the working-tree sections, the files that local commits change and the remote doesn't have yet. The section is read-only.

1. **Range** is `merge-base(base, HEAD)..HEAD`, as in Compare (ADR 0010), so commits only on the remote never show. One row per file with net counts, not grouped by commit.
2. **Base** is HEAD's upstream. With none, a gone one or a detached HEAD, it is the default branch (`DefaultBase`), and the diff title says so. With neither, or an unborn HEAD, the section is empty.
3. **Loading** is part of the status refresh, and skipped when git counted the upstream and HEAD isn't ahead of it. While neither hash moves, the previous file list is reused without diffing again. A failure leaves the section empty and never fails Status.
4. **Pinned hashes:** the list and every diff use the hashes read at load time (`CompareDiff`).
5. **Read-only:** a committed row carries no work-tree file (`entry.file` is zero), and the file and hunk keys refuse it before any git call.
6. **Selection:** when a work-tree row goes, the cursor stays among the work-tree rows while there are any, and the diff pane loses focus if the selection lands on a committed row.

## Differences from the plan
- The footer for a committed row also lists `M fixup`, which works there, and `P push` is shown once.
- `P` is offered on these rows only when it can work: not on a detached HEAD or with a gone upstream.
- When the 5000-file cap cuts the list, the diff title says "first 5000 of N files".

## Cost
- About five more git calls per refresh when ahead or without an upstream, and about five more again when HEAD or the base moved.
- Status waits for them, so the first load after a very large commit is slower.
- A failed load looks like nothing to push.
- Without an upstream, "unpushed" means "not in the default branch", even if the commits were pushed under another name.
- A change that later commits undo has no net diff and no row.
