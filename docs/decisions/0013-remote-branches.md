# 0013: Remote branch management (M16)

Status: accepted (2026-12-07)

## Decision
From the Branches view: `u` sets or unsets a local branch's upstream, `P` asks for a remote when a branch has no upstream and there are several, and `d` on a remote-tracking branch deletes the branch on its remote. See M16 in [roadmap.md](../roadmap.md).

Rules:
1. **Every remote delete carries a lease** on the commit shown (`--force-with-lease=refs/heads/<name>:<full hash>`). If the branch moved on the remote, the push is refused. A lease-less delete is not offered, so `D` is refused on remote branches.
2. **Only what the tracking ref stands for is deleted.** The remote must be configured, and its fetch refspecs must map `refs/heads/<name>`, and nothing else, to the selected ref. No other remote may write that ref.
3. **The confirm is destructive** (defaults to Cancel) and names the remote, the branch and the hash; the done message repeats the hash so the branch can be recreated by hand.
4. **An empty upstream means unset.** Otherwise the input must be an existing remote-tracking branch.
5. **Several remotes is a typed error** (`git.ErrAmbiguousRemote`, carrying the branch and the remotes), so the UI never matches error text. The push that follows names the branch it was asked about, not `HEAD`, and never forces.
6. **The local twin is left alone.** It shows `gone` after the refresh and `c` handles it.

## Why
These are the three things that still meant leaving branchy to manage a branch. A separate Remotes view was rejected: out of proportion for three actions on branches the list already shows.

## Cost
- A remote delete can't be undone from branchy; the Reflog view only records local branches.
- The delete goes where `git push <remote>` goes, so with a `pushurl` that is not the repository fetched from. The lease still applies.
- A remote whose refspecs map branches in unusual ways may be refused; delete with git.
