# 0002: Branches are the home view

Status: accepted (2026-12-05)

## Decision
The app opens on the branches view. Its detail pane shows what the selected branch has that HEAD doesn't (`HEAD..branch`). Status and log are secondary views (`2`, `3`).

## Why
This is the main difference from lazygit, which gives many panels equal weight. branchy optimizes the "which branch, how far ahead/behind, switch/merge/rebase" loop.
