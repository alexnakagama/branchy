# 0001: Run the git CLI instead of using go-git

Status: accepted (2026-12-05)

## Decision
branchy runs the `git` binary and parses its porcelain output. It doesn't use go-git.

## Why
- Behaves exactly like the user's git: hooks, config, credential helpers, signing, worktrees.
- go-git lacks or only partly supports rebase, some merge cases and several config features.

## Cost
- Requires git on PATH and a process spawn per call (fine for a TUI).
- Parsing must stick to stable machine formats (see conventions.md).
