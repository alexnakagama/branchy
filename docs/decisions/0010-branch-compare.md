# 0010: Branch compare (M13)

Status: accepted (2026-12-07)

## Decision
`v` on a branch in the Branches view opens a read-only compare view. It lists the files the branch changes against a base, with merge-base semantics like a pull request, and shows the selected file's diff on the right. `esc` returns to Branches. The plan is [plans/archive/branch-compare.md](../plans/archive/branch-compare.md).

Rules:
1. **Merge-base semantics.** The diff is `merge-base(base, tip)` to `tip`. Commits that landed on the base after the branch forked are not shown as changes; the header reports how far behind the base the branch is.
2. **Hashes are pinned once.** `Compare` resolves the base, the tip and the merge-base to full hashes. The file list and every per-file diff use those hashes (`git diff <merge-base> <tip> -- <path>`), so the view cannot drift if a ref moves. `r` recomputes from the refs. Three-dot `git diff base...tip` per file was rejected: it re-resolves refs on every call.
3. **Base.** `DefaultBase`; `t` toggles between it and `HEAD`. With no default base the view falls back to `HEAD` and says so.
4. **Refs are validated.** Only full `refs/heads/` or `refs/remotes/` refs pass `checkIntegrationRef`; `HEAD` is the one literal allowed besides those. Revisions follow `--end-of-options`, paths follow `--`. `CompareDiff` re-checks the pinned hashes against `hashRe`.
5. **Machine formats only.** `diff --name-status -z -M` and `diff --numstat -z -M`, joined by path, all with `--no-color --no-ext-diff --no-textconv` and explicit `--src-prefix=a/ --dst-prefix=b/`, so user config (`diff.renames`, `diff.noprefix`, external diff drivers, textconv) cannot change the output.
6. **No common history is an error**, not a two-dot diff. Comparing a branch with itself shows "No changes.".
7. **Read-only.** Nothing is written to the repository, so there is no confirm.
8. **Every path and ref is sanitized** before display.

## Why
Reviewing what a branch would bring in is the question asked before merging, deleting or opening a PR. Pinned hashes make the list and the diffs consistent with each other.

## Cost
- `-M` with default rename limits may report add plus delete on very large branches.
- A diff is capped at the existing 5000-line display limit; there is no hunk mode.
