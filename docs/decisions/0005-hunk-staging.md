# 0005: Hunk-level staging (M8)

Status: accepted (2026-12-06), implemented

## Decision
In the Status view's diff pane, the user selects a single hunk and stages it, unstages it or discards it. The full spec is in the M8 section of [roadmap.md](../roadmap.md).

Four rules shape the design:
1. **Patches come only from git's own diff output, unchanged.** branchy never edits hunk lines. A patch is the file header plus exactly one hunk, applied with `git apply` reading from stdin:
   - stage: `apply --cached` of the work-tree diff, after an `apply --reverse --check` against the work tree (`--cached` alone only checks the index, so a hunk the user edited away since would still be staged)
   - unstage: `apply --cached --reverse` of the staged diff
   - discard: `apply --reverse` of the work-tree diff (confirm, default focus Cancel)
2. **Staleness is git's job.** `git apply` is atomic: if the file changed since the diff was read, the patch does not apply and nothing changes. branchy shows "file changed, refresh" and reloads. It never retries with `--3way`, `--recount` or fuzz.
3. **The diff is pinned against user config.** `FileDiff` adds `-U3 --src-prefix=a/ --dst-prefix=b/ --no-relative` to `--no-color --no-ext-diff --no-textconv`, so `diff.noprefix`, `diff.mnemonicPrefix`, `diff.context` and `diff.relative` cannot produce a patch that `git apply` rejects or misreads.
4. **Hunk actions apply only to plain modifications.** These are refused, with a message pointing at the whole-file keys:
   - untracked files and conflicts
   - binary diffs and staged renames or copies
   - `new file`, `deleted file` and mode-only headers
   - hunks past the display cap (`maxDetailLines`)

## Why
Patches that git produced and git applies leave no room for branchy's own patch arithmetic to be wrong. Because apply is atomic, a stale diff can only be refused; it can never be half-applied.

## Cost
- No hunk splitting, no line-level selection and no editable patch. (Line-level selection came later: [0030](0030-line-staging.md).)
- Untracked files are still staged whole: hunks for them would need `add -N`.
- Detail loads in the Status view also parse the diff, which costs a little CPU inside the loader Cmd.
