# 0016: Commit and push UX (M22)

Status: accepted (2026-12-08), implemented

## Decision
Pushes say what they did and handle a rejection; a force push shows what it destroys; the commit editor helps with the message and keeps it.

1. **`P`** stays confirm-free, so it can never force or delete: it always names the remote and one refspec without `+`. The destination follows git's own rules (`remote.*.push`, `push.default`) for the current branch only, and a mirror remote is refused. Config that would push submodules is downgraded to `--recurse-submodules=check`. It runs `push --porcelain`. The info line says "pushed N commits to origin/x", "new branch origin/x" or "already up to date". Rejections are read from the `!` ref lines, never from git's English stderr. Exit 1 with no such line (a `pre-push` hook) is a plain error.
2. **Rejected because the remote is ahead:** fetch, then open the `b` rebase preview and confirm against the upstream. Nothing is pushed afterwards. A push that updated something anyway (several push URLs, a followed tag) is reported as partial instead. The offer is dropped, with a message, if the fetch fails or shows nothing new, another branch is checked out, or the user is typing a filter. Offered only when the current branch pushes to what it tracks; other rejections (a server hook, another ref, a fork as push remote) are only reported.
3. **`F`** previews first (`ForcePreview`): the commits the remote loses, then the ones sent, as of the last fetch. The destructive confirm runs `ForcePush` with that plan, which sends the previewed hash, leased on the previewed remote hash (`--force-with-lease=<ref>:<hash>`), and refuses if the branch, upstream or tracking ref changed.
4. **`F` only where a plain push goes.** It is refused unless `%(push)` equals the upstream. Without this, a `topic` branch tracking `origin/main` would force-push over `main`. Branches with no upstream are refused too: use `P`.
5. **Commit editor:** subject length (warns past 72), a hint when line 2 is not blank, and the staged files with their line counts.
6. **Draft:** a message that did not become a commit (cancelled, or a failed hook) is restored by the next `c`. It is kept in memory only. Amend neither uses nor changes it.
7. **Amend** says "already pushed; needs a force push" when the upstream is live and nothing is ahead of it.

## Not used
`--force-if-includes` is a no-op when the lease names an expected hash, so it is not passed. The protection is the pinned hash plus the confirm that lists what is overwritten.

## Cost
- `P` sends only the current branch: `push.default=matching` and wildcard push refspecs no longer send others.
- `F` no longer does a first push, and refuses setups where push and upstream differ; those need `git`.
- The preview is only as fresh as the last fetch. A remote that moved since is caught by the lease, and the user has to fetch and look again.
- The rejection fetch is `fetch --all`, so one unreachable remote stops the rebase offer.
