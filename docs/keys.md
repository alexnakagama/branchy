# Key map

Bindings are defined in `internal/ui/keys.go`. Update this file when they change.

## Global
| Key | Action |
|---|---|
| `1` `2` `3` `4` | Branches / Status / Log / Stash view |
| `tab` | Move focus between list and detail pane |
| `?` | Toggle help |
| `r` | Refresh |
| `f` `p` `P` | Fetch / pull (fast-forward only) / push. A branch with no upstream is pushed to the only remote, if there is exactly one. |
| `F` | Force push with `--force-with-lease` (confirm) |
| `X` | Abort an in-progress merge or rebase (confirm) |
| `q`, `ctrl+c` | Quit |

## Navigation (all lists)
`j`/`k` or arrows move, `g`/`G` jump to top/bottom, `ctrl+d`/`ctrl+u` page, `/` filter, `esc` clears the filter or closes a modal.

## Branches
| Key | Action |
|---|---|
| `enter` | Checkout selected branch. A remote branch with no local twin creates a tracking branch. |
| `n` | New branch from HEAD and switch to it (prompt) |
| `R` | Rename (prompt) |
| `d` | Delete (confirm; `D` force, also confirm) |
| `m` | Merge selected into HEAD (confirm) |
| `b` | Rebase HEAD onto selected (confirm) |

## Status
| Key | Action |
|---|---|
| `space` | Stage / unstage selected file |
| `a` | Stage all |
| `x` | Discard changes to selected file (confirm) |
| `c` | Commit (message modal) |
| `A` | Amend last commit (message modal prefilled) |
| `s` | Stash all changes incl. untracked, optional message (prompt) |

## Log
`enter` toggles patch vs stat in the detail pane. (copying the hash is not implemented.)

## Stash
| Key | Action |
|---|---|
| `s` | Stash all changes incl. untracked, optional message (also in Status) |
| `enter` | Apply selected stash (keeps it) |
| `o` | Pop selected stash (applies, then drops only if it applied cleanly) |
| `d` | Drop selected stash (confirm, default Cancel) |

When a checkout from the Branches view fails and the loaded status is dirty, a confirm offers "Stash changes and switch?". The stash is kept and never popped automatically.

## Confirm modal
`y` confirms, `n`/`esc` cancels; `tab`/arrows move focus and `enter` activates the focused button. The text names the exact target ("Delete branch feature/x?"). Default focus is Cancel for destructive actions, so a stray `enter` does nothing.

Commit modal: `ctrl+s` commits, `esc` cancels.
