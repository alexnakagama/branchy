# Tasks: Tags (M32)
Status: not started

- [ ] 1. Add a tag parser and lister
  - edit: `internal/git/tags.go` (new), `internal/git/tags_test.go` (new) | read: `internal/git/branches.go:44-102`, `internal/git/stash.go:19-60`, `internal/git/stash_test.go:12-95`
  - contract: `type Tag struct{ Name, Ref, Object, Target, Short, Subject, Tagger string; Annotated, IsCommit bool; Date time.Time }`.
  - contract: `tagFormat` = refname, refname:strip=2, objectname, objecttype, *objectname, *objecttype, creatordate:unix, subject, taggername, each followed by `%00`.
  - contract: `parseTags(out string) ([]Tag, error)` and `(r Runner) ListTags(ctx) ([]Tag, error)` (`--sort=-creatordate refs/tags`).
  - contract: an empty `*objectname` means the tag is lightweight and `Target = Object`. A subject containing NUL-like or hostile text must not shift fields.
  - done: `go test ./internal/git -run 'TestParseTags|TestListTags'`

- [ ] 2. Add local tag actions
  - edit: `internal/git/tags.go`, `internal/git/tags_test.go` | read: `internal/git/stash.go:188-197`, `internal/git/helpers_test.go:12-60`
  - contract: `ValidateTagName(ctx, name string) error` uses `check-ref-format refs/tags/<name>` and rejects a name starting with `-`.
  - contract: `CreateTag(ctx, name, target, message string) error`. A non-empty message gives `tag -a -F - --end-of-options name target` with the message on stdin. An empty message gives a lightweight tag. An existing name returns an error, never `-f`.
  - contract: `DeleteTag(ctx, name string) error`.
  - contract: `LatestTag(ctx, ref string) (string, error)` returns `""` with a nil error when there's no tag (exit 128 is in RunAllow's OK codes).
  - done: `go test ./internal/git -run 'TestTag|TestLatestTag'`

- [ ] 3. Add remote tag ops
  - edit: `internal/git/tags.go`, `internal/git/tags_test.go` | read: `internal/git/remote.go:106-127,165-215`, `internal/git/push.go:111-170`
  - contract: `PushTag(ctx, name, remote string) (string, error)` uses `checkRemote`, `batchSSH`, `runPush` and `pushSummary` with refspec `refs/tags/<name>`.
  - contract: `PushAllTags(ctx, remote string) (string, error)` uses `--tags`.
  - contract: `DeleteRemoteTag(ctx, name, remote string) error` runs `push --delete remote refs/tags/<name>`.
  - done: `go test ./internal/git -run 'TestPushTag|TestDeleteRemoteTag'` (uses `addRemote` / `addNamedRemote`)

--- session cut: git -> ui ---

- [ ] 4. Add the Tags view skeleton (list, load, tab, key `7`)
  - edit: `internal/ui/tags.go` (new), `internal/ui/app.go`, `internal/ui/msgs.go`, plus one-line hooks in `load.go`, `render.go:133-171`, `keys.go`, `header.go:55`
  - read: `internal/ui/stash.go:14-90`, `internal/ui/worktrees.go:92-111`, `internal/ui/load.go:155-160,238-260`, `internal/ui/app.go:27-60,130,168,215-232`
  - contract: `viewTags` goes after `viewWorktrees`.
  - contract: `tagsView{list listModel; items []git.Tag; cols []col}` with `set` and `selected() (git.Tag, bool)`.
  - contract: `tagsMsg{seq int; tags []git.Tag; err error}`, with `onTags` added to the `a.auto.landed()` case.
  - contract: `kView7` uses key "7" and the tab label is `" 7 Tags "`.
  - contract: rows show the name, a dim `annotated` mark, the short target, the relative date and the subject.
  - done: `go test ./internal/ui -run 'TestTags|TestHeader|TestMouse'` (update the tab tables in `header_test.go:13` and `mouse_test.go:87`)

- [ ] 5. Add the Tags detail pane
  - edit: `internal/ui/tags.go`, `internal/ui/detail_load.go:62-85` | read: `internal/ui/worktrees.go:113-147`, `internal/ui/branches.go:189`
  - contract: `tagDetail() (string, string, detailLoader)` uses the key `"tag:%s@%s"` (name, object).
  - contract: the head is a `kvBlock` with target, tagger and date, followed by the full message and then `commitList` of the target commit. A non-commit target shows its type only.
  - done: `go test ./internal/ui -run TestTagDetail`

- [ ] 6. Add the Tags view keys `n`, `d`, `D`, `P`
  - edit: `internal/ui/tags.go`, `internal/ui/keys.go:270` | read: `internal/ui/modal.go:23-40`, `internal/ui/stash.go:122-140`, `internal/ui/remote.go:96-125`, `internal/ui/irebase_reword.go`
  - contract: `openTagCreate(target, label string) tea.Cmd` shows a name prompt validated by `ValidateTagName`, then `NewEditor`, then `mutate(CreateTag)`.
  - contract: `withRemote(title string, fn func(remote string) tea.Cmd) tea.Cmd` uses the only remote, prompts when there are several, and sets `a.err` when there are none.
  - contract: `d` confirms and then runs `DeleteTag`. `D` asks for a remote, confirms, then runs `DeleteRemoteTag` and then `DeleteTag`. Both confirms default to Cancel.
  - contract: `P` asks for a remote, then runs `mutateInfo(PushTag, remoteTimeout)`.
  - done: `go test ./internal/ui -run 'TestTagCreate|TestTagDelete|TestTagPush'`

- [ ] 7. Bind `t` in Log and Branches
  - edit: `internal/ui/keys.go` (`kTag`, key "t"), `internal/ui/log.go:310`, `internal/ui/branches.go:282`
  - contract: Log runs `openTagCreate(commit.Hash, short)` and Branches runs `openTagCreate(b.Ref, b.Name)`. Both refuse an empty selection.
  - done: `go test ./internal/ui -run 'TestTagFromLog|TestTagFromBranch'`

- [ ] 8. Make `enter` on a tag jump to its commit in Log
  - edit: `internal/ui/list.go`, `internal/ui/log.go`, `internal/ui/load.go:219-237`
  - contract: `(l *listModel) selectID(id string) bool`.
  - contract: `(a *App) jumpToCommit(hash string) tea.Cmd` selects the row when it's loaded. Otherwise it sets `a.lg.pending = hash`, sets `a.lg.all = true` and calls `loadLog`. `onLog` selects the pending row and then clears it. A non-commit tag sets `a.err`.
  - done: `go test ./internal/ui -run 'TestJumpToCommit|TestTagEnter'`

- [ ] 9. Show the latest tag in the Branches detail pane
  - edit: `internal/ui/branches.go:137-280` | read: `internal/ui/kv.go`
  - contract: `branchHead(b, base, merged, stat, latestTag string)` adds a `kv("latest tag", latestTag)` row only when the tag is non-empty.
  - contract: the loader calls `LatestTag(ctx, b.Ref)` and ignores errors other than `context.Canceled`.
  - done: `go test ./internal/ui -run 'TestBranchDetail'`

- [ ] 10. Add palette, footer and in-app help entries
  - edit: `internal/ui/palette_actions.go:154-235`, `internal/ui/footer.go:120-135`, `internal/ui/keys.go:43,120`
  - contract: the Tags section lists New, Push, Push all tags, Delete, Delete local + remote and Go to commit. Add "Go to Tags" (`kView7`). Log and Branches get "Tag this commit" / "Tag this branch". The help text changes from "1 - 6" to "1 - 7".
  - done: `go test ./internal/ui -run TestPalette`

## Fresh session
- [ ] 11. Update the docs
  - edit: `docs/keys.md` (line 35, the Branches/Log sections for `t` and the latest tag, a new `## Tags` before Compare at ~152), `docs/architecture.md` (git list ~15, ui list ~47), `docs/roadmap.md` (M32 before line 254, with M32's own out-of-scope list)
  - done: `gofmt -l . && go vet ./... && go test ./...`
- [ ] 12. Write `docs/decisions/0027-tags.md` from `git diff` + `PLAN.md`
  - done: the ADR records the shipped behavior and any deviations from `PLAN.md`
