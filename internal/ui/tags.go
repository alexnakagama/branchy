package ui

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui/components"
)

type tagsView struct {
	list   listModel
	items  []git.Tag
	cols   []col     // measured by set
	loaded time.Time // ages are relative to it
}

func (v *tagsView) set(tags []git.Tag) {
	v.items = tags
	ids := make([]string, len(tags))
	labels := make([]string, len(tags))
	for i, t := range tags {
		ids[i], labels[i] = t.Ref, t.Name+" "+t.Subject
	}
	v.list.set(ids, labels)
	v.loaded = time.Now()
	n := len(tags)
	v.cols = []col{
		{width: widest(n, func(i int) string { return sanitize(tags[i].Name) }), min: 8},
		{width: widest(n, func(i int) string { return tagMark(tags[i]) }), drop: 3},
		{width: widest(n, func(i int) string { return tags[i].Short }), drop: 2},
		{width: widest(n, func(i int) string { return relSince(tags[i].Date, v.loaded) }), right: true, drop: 1},
		{width: widest(n, func(i int) string { return sanitize(tags[i].Subject) }), min: 10, flex: true},
	}
}

// tagMark is the marker column: annotated tags carry a message and a tagger.
func tagMark(t git.Tag) string {
	if t.Annotated {
		return "annotated"
	}
	return ""
}

// stamp identifies the tag set for caches that depend on it.
func (v *tagsView) stamp() string {
	h := fnv.New64a()
	for _, t := range v.items {
		h.Write([]byte(t.Ref + "@" + t.Object + "\n"))
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

func (v *tagsView) selected() (git.Tag, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.items) {
		return v.items[i], true
	}
	return git.Tag{}, false
}

func (v *tagsView) render(w int) string {
	if len(v.items) == 0 {
		return emptyState("#", "No tags.", "t tags a commit", w, v.list.height)
	}
	if len(v.list.idx) == 0 {
		return noMatch(w, v.list.height)
	}
	widths := columns(w, v.cols)
	return v.list.render(w, func(i int) string {
		t := v.items[i]
		return joinCells(widths, v.cols, styleGreen.Render(sanitize(t.Name)), styleDim.Render(tagMark(t)),
			styleDim.Render(t.Short), styleDim.Render(relSince(t.Date, v.loaded)), sanitize(t.Subject))
	})
}

func (a *App) onTags(m tagsMsg) tea.Cmd {
	if m.seq != a.seq {
		return nil
	}
	if m.err != nil {
		a.err = errLine(m.err)
		return nil
	}
	a.tg.set(m.tags)
	if a.view == viewTags {
		return a.syncDetail(true)
	}
	return nil
}

func (a *App) tagsKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, kNew) {
		return a.openTagCreate("HEAD", "HEAD")
	}
	if key.Matches(msg, kPushTags) {
		return a.pushAllTags()
	}
	t, ok := a.tg.selected()
	if !ok {
		return a.navigate(msg)
	}
	switch {
	case key.Matches(msg, kEnter):
		if !t.IsCommit {
			a.err = "tag " + tagLabel(t) + " does not point at a commit"
			return nil
		}
		return a.jumpToCommit(t.Target)
	case key.Matches(msg, kDelete):
		return a.deleteTag(t)
	case key.Matches(msg, kForceDel):
		return a.deleteTagEverywhere(t)
	case key.Matches(msg, kPush):
		return a.pushTag(t)
	}
	return a.navigate(msg)
}

// tagLabel names a tag in prompts and confirmations.
func tagLabel(t git.Tag) string { return sanitize(t.Name) }

// openTagCreate asks for a name, then for a message, then tags target. label
// says what is being tagged. The prompt only runs the cheap check; git
// validates the name again before it creates anything.
func (a *App) openTagCreate(target, label string) tea.Cmd {
	label = sanitize(label)
	return a.openPrompt("Tag "+label+" as", "", validateName, func(name string) tea.Cmd {
		e, cmd := components.NewEditor(theme, "Message for tag "+sanitize(name)+" ("+label+")", "")
		e.Submit = "create tag"
		a.modal = &modal{editor: &e, accept: func(msg string) tea.Cmd {
			return a.mutate("tag "+sanitize(name), localTimeout, func(ctx context.Context) error {
				return a.git.CreateTag(ctx, name, target, unixLines(msg))
			})
		}}
		return cmd
	})
}

// withRemote runs fn with the remote to use: the only one, or the one the user
// types when there are several. With none it says so.
func (a *App) withRemote(title string, fn func(remote string) tea.Cmd) tea.Cmd {
	remotes := a.br.remotes
	switch len(remotes) {
	case 0:
		a.err = "no remote is configured"
		return nil
	case 1:
		return fn(remotes[0])
	}
	validate := func(s string) error {
		if slices.Contains(remotes, s) {
			return nil
		}
		return errors.New("type one of the remotes listed above")
	}
	return a.openPrompt(fmt.Sprintf("%s to which remote? (%s)", title, sanitize(strings.Join(remotes, ", "))), "", validate, fn)
}

func (a *App) deleteTag(t git.Tag) tea.Cmd {
	name := t.Name
	return a.confirm("Delete tag "+tagLabel(t)+"?\nOnly the local tag goes; a remote keeps its copy.", true, func() tea.Cmd {
		return a.mutate("delete tag "+sanitize(name), localTimeout, func(ctx context.Context) error {
			return a.git.DeleteTag(ctx, name)
		})
	})
}

// deleteTagEverywhere removes the tag on a remote first, then locally, so a
// refused remote delete leaves the local tag in place.
func (a *App) deleteTagEverywhere(t git.Tag) tea.Cmd {
	name := t.Name
	return a.withRemote("Delete tag "+tagLabel(t), func(remote string) tea.Cmd {
		return a.confirm("Delete tag "+tagLabel(t)+" locally and on "+sanitize(remote)+"?\nOthers who fetched it keep their copy.", true, func() tea.Cmd {
			return a.mutate("delete tag "+sanitize(name)+" on "+sanitize(remote), remoteTimeout, func(ctx context.Context) error {
				if err := a.git.DeleteRemoteTag(ctx, name, remote); err != nil {
					return err
				}
				return a.git.DeleteTag(ctx, name)
			})
		})
	})
}

func (a *App) pushTag(t git.Tag) tea.Cmd {
	name := t.Name
	return a.withRemote("Push tag "+tagLabel(t), func(remote string) tea.Cmd {
		return a.mutateInfo("push tag "+sanitize(name), remoteTimeout, func(ctx context.Context) (string, error) {
			return a.git.PushTag(ctx, name, remote)
		})
	})
}

// tagDetail is the right pane of the Tags view: what the tag says and the
// commits it points at. The key holds the object, so a tag moved to another
// commit under the same name loads again.
func (a *App) tagDetail() (string, string, detailLoader) {
	t, ok := a.tg.selected()
	if !ok {
		return "", "", nil
	}
	g := a.git
	key := fmt.Sprintf("tag:%s@%s", t.Name, t.Object)
	return key, "tag " + sanitize(t.Name), func(ctx context.Context) (detailResult, error) {
		res := detailResult{head: tagHead(t)}
		var sb strings.Builder
		if t.Annotated {
			msg, err := g.TagMessage(ctx, t.Name)
			if err != nil {
				return detailResult{}, err
			}
			if msg != "" {
				sb.WriteString(sanitizeBlock(msg) + "\n\n")
			}
		}
		if !t.IsCommit {
			res.text = sb.String()
			return res, nil
		}
		commits, err := g.ListCommits(ctx, t.Target, 20)
		if err != nil {
			return detailResult{}, err
		}
		res.text = sb.String() + commitList("Commits", commits)
		return res, nil
	}
}

// tagHead draws what a tag points at and who made it.
func tagHead(t git.Tag) func(width int) []string {
	return func(width int) []string {
		target := t.Short
		if !t.IsCommit {
			target += " (not a commit)"
		}
		rows := []kvRow{kv("target", target)}
		if t.Tagger != "" {
			rows = append(rows, kv("tagger", t.Tagger))
		}
		rows = append(rows, kv("date", relTime(t.Date)))
		return append(kvBlock(rows, width), "")
	}
}

// jumpToCommit shows hash in the Log. When the loaded scope doesn't hold it,
// the Log switches to all history and selects it once that has loaded.
func (a *App) jumpToCommit(hash string) tea.Cmd {
	a.err, a.info = "", ""
	found := a.lg.list.selectID(hash)
	if !found && a.lg.shownAll {
		a.err = "commit " + sanitize(shortHash(hash)) + " is not in the loaded history"
		return nil
	}
	if found {
		return a.setView(viewLog)
	}
	a.lg.pending, a.lg.all = hash, true
	return tea.Batch(a.setView(viewLog), a.loadLog())
}

func (a *App) pushAllTags() tea.Cmd {
	return a.withRemote("Push all tags", func(remote string) tea.Cmd {
		return a.mutateInfo("push all tags", remoteTimeout, func(ctx context.Context) (string, error) {
			return a.git.PushAllTags(ctx, remote)
		})
	})
}
