<p align="center">
  <img src="assets/branchy-logo.jpg" alt="branchy logo" width="360">
</p>

<p align="center">
  A branch-centric git TUI. Branches are the home screen; everything else is one key away.
</p>

<p align="center">
  <img src="assets/branchy-demo.gif" alt="branchy demo: browsing branches, staging and committing, the log graph, comparing a branch and the command palette" width="100%">
</p>

## Features

- **Branches first:** local and remote branches with ahead/behind, last commit and a `merged` tag. Switch, create, rename, delete and set upstreams.
- **Staging and commits:** stage files, single hunks or single lines, discard, commit and amend.
- **Merge, rebase and cherry-pick:** preview what will happen before confirming, then continue, skip or abort from inside the app.
- **History editing:** interactive rebase (reorder, squash, fixup, reword, drop) and fixing staged changes into an earlier commit.
- **Conflicts:** take ours or theirs, or open the file in your editor.
- **Cleanup:** find merged, squash-merged and gone branches and delete them together.
- **Compare:** see what a branch changes against its base, like a pull request.
- **Recovery:** browse the reflog, restore deleted branches and reset safely.
- **Stashes, worktrees and remotes:** manage stashes and worktrees, fetch, pull and push.

Destructive actions, such as deleting a branch, discarding changes or force pushing, ask for confirmation first.

## Requirements

- git 2.30 or newer (so far tested only on 2.56)
- Go 1.27 to build
- A [Nerd Font](https://www.nerdfonts.com) for the icons, or set `BRANCHY_ICONS=unicode`
- A dark or light terminal, detected at startup (or no color, with `NO_COLOR`); diffs are syntax highlighted unless `BRANCHY_SYNTAX=off`

## Install

```sh
go install github.com/alexnakagama/branchy/cmd/branchy@latest
```

Or download a Linux or macOS binary from the [releases page](https://github.com/alexnakagama/branchy/releases).

Or build from source:

```sh
git clone https://github.com/alexnakagama/branchy.git
cd branchy
go build ./cmd/branchy
```

## Usage

```sh
branchy                          # in the current repository
branchy -C path/to/repo          # in another one
BRANCHY_ICONS=unicode branchy    # without a Nerd Font
BRANCHY_SYNTAX=off branchy       # diffs without syntax highlighting
BRANCHY_THEME=light branchy      # or dark, when the guess is wrong
BRANCHY_MOUSE=off branchy        # leave the mouse to the terminal (ctrl+o toggles it)
branchy --version                # print the version (or -v)
branchy --help                   # list the flags (or -h)
```

branchy needs a repository with a work tree (bare repositories are not supported) and a terminal of at least 60x15.

Remote operations never prompt for a password or passphrase, so set up an SSH agent or a git credential helper first.

## Keys

Press `?` inside the app for help. The most common keys:

| Key | Action |
|---|---|
| `1`–`7` | Branches / Status / Log / Stash / Reflog / Worktrees / Tags |
| `j` `k` | Move |
| `/` | Filter the list |
| `tab` | Switch between list and detail pane |
| `enter` | Checkout the selected branch |
| `n` | New branch (Branches view) |
| `space` | Stage or unstage (Status view) |
| `c` | Commit (Status view), clean up (Branches view) |
| `f` `p` `P` | Fetch / pull (fast-forward only) / push |
| `q` | Quit |

The full key map is in [docs/keys.md](docs/keys.md).

## Development

```sh
go run ./cmd/branchy -C <repo-dir>
gofmt -l . && go vet ./... && go test ./...
```

Built with [Bubble Tea](https://charm.land), Bubbles and Lip Gloss. branchy runs the `git` CLI directly.

- [Architecture](docs/architecture.md)
- [Conventions](docs/conventions.md)
- [Roadmap](docs/roadmap.md)
- [Decision records](docs/decisions/)

## License

[MIT](LICENSE)
