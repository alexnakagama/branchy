# Key map (draft)

Bindings are defined in `internal/ui/keys.go`. Update this file when they change.

## Global
| Key | Action |
|---|---|
| `1` `2` `3` | Branches / Status / Log view |
| `tab` | Move focus between list and detail pane |
| `?` | Toggle help |
| `r` | Refresh |
| `f` `p` `P` | Fetch / pull / push (`P` with force-with-lease needs confirm) |
| `q`, `ctrl+c` | Quit |

## Navigation (all lists)
`j`/`k` or arrows move, `g`/`G` jump to top/bottom, `ctrl+d`/`ctrl+u` page, `/` filter, `esc` clears the filter or closes a modal.

## Branches
| Key | Action |
|---|---|
| `enter` | Checkout selected branch. A remote branch with no local twin creates a tracking branch. |
| `n` | New branch from HEAD (prompt) |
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

## Log
`enter` toggles patch vs stat in the detail pane. `y` copies the hash (TODO(verify): clipboard in v2).

## Confirm modal
`y`/`enter` confirms, `n`/`esc` cancels. The text names the exact target ("Delete branch feature/x?"). Default focus is Cancel for destructive actions.
