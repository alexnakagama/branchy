package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
)

// Interactive rebase of the current branch (ADR 0014). `i` scans its commits
// in a Cmd and opens a view where the user edits a plan. Nothing touches the
// repository until `enter` is confirmed (irebase_confirm.go).
//
// `M` in Status opens the same view in fixup mode, where the user only picks
// the commit to fold the staged changes into (fixup.go).

type rebaseView struct {
	list  listModel
	scan  git.RebaseScan
	steps []git.RebaseStep
	// originals are the messages loaded for rewording, as the editor shows
	// them, so submitting one unchanged is not a reword.
	originals map[string]string
	// seq changes when the view is opened or left; older loads are dropped.
	seq int
	// running is set while the confirmed plan is being run.
	running bool
	// fixup makes the view a commit picker: the plan is not edited.
	fixup bool
}

func (v *rebaseView) open(scan git.RebaseScan) {
	steps := make([]git.RebaseStep, len(scan.Commits))
	for i, c := range scan.Commits {
		steps[i] = git.RebaseStep{Action: git.ActionPick, Commit: c}
	}
	*v = rebaseView{
		list: listModel{height: v.list.height}, seq: v.seq + 1,
		scan: scan, steps: steps, originals: map[string]string{},
	}
	v.sync()
}

// sync rebuilds the list from the steps; the selection follows its commit.
func (v *rebaseView) sync() {
	ids := make([]string, len(v.steps))
	for i, s := range v.steps {
		ids[i] = s.Commit.Hash
	}
	v.list.set(ids, ids)
}

func (v *rebaseView) selected() (git.RebaseStep, bool) {
	if i := v.list.selected(); i >= 0 && i < len(v.steps) {
		return v.steps[i], true
	}
	return git.RebaseStep{}, false
}

// setAction changes the selected step; any new message is forgotten.
func (v *rebaseView) setAction(a git.RebaseAction) {
	if i := v.list.selected(); i >= 0 && i < len(v.steps) {
		v.steps[i].Action, v.steps[i].Message = a, ""
	}
}

// move swaps the selected commit with the one by places away.
func (v *rebaseView) move(by int) {
	i := v.list.selected()
	j := i + by
	if i < 0 || j < 0 || j >= len(v.steps) {
		return
	}
	v.steps[i], v.steps[j] = v.steps[j], v.steps[i]
	v.sync()
}

// reword sets the new message of a commit; the original one clears it.
func (v *rebaseView) reword(hash, message string) {
	i := slices.IndexFunc(v.steps, func(s git.RebaseStep) bool { return s.Commit.Hash == hash })
	if i < 0 {
		return
	}
	message = strings.TrimRight(message, "\n")
	if message == strings.TrimRight(v.originals[hash], "\n") {
		message = ""
	}
	v.steps[i].Action, v.steps[i].Message = git.ActionPick, message
}

// changed reports whether leaving the view would lose edits.
func (v *rebaseView) changed() bool { return v.scan.FirstChanged(v.steps) >= 0 }

// header is shown above the list, one string per line.
func (v *rebaseView) header() []string {
	return []string{styleBold.Render(sanitize(v.scan.Branch)) +
		styleDim.Render(" since "+refName(v.scan.Base)+", oldest first")}
}

// stepRow is the plain and styled text of one step.
func stepRow(s git.RebaseStep) (plain, styled string) {
	indent := ""
	if s.Action == git.ActionSquash || s.Action == git.ActionFixup {
		indent = "  "
	}
	action := fmt.Sprintf("%-6s", s.Action)
	subject, mark := s.Commit.Subject, " "
	if s.Message != "" {
		subject, _, _ = strings.Cut(s.Message, "\n")
		mark = "*"
	}
	hash, subject := sanitize(s.Commit.Short), clip(sanitize(subject), maxSubjectWidth)
	rest := mark + hash + "  " + subject
	plain = indent + action + " " + rest

	style := styleGreen
	switch s.Action {
	case git.ActionSquash:
		style = styleCyan
	case git.ActionFixup:
		style = styleYellow
	case git.ActionDrop:
		style, rest = styleRed, styleDim.Render(rest)
	}
	return plain, indent + style.Render(action) + " " + rest
}

// commitRow is stepRow without the action, for fixup mode.
func commitRow(s git.RebaseStep) (plain, styled string) {
	hash, subject := sanitize(s.Commit.Short), clip(sanitize(s.Commit.Subject), maxSubjectWidth)
	return hash + "  " + subject, styleYellow.Render(hash) + "  " + subject
}

func (v *rebaseView) render(w int) string {
	lines := make([]string, 0, 2)
	for _, h := range v.header() {
		lines = append(lines, fit(h, w))
	}
	row := stepRow
	if v.fixup {
		row = commitRow
	}
	lines = append(lines, v.list.render(w, func(i int) (string, string) { return row(v.steps[i]) }))
	return strings.Join(lines, "\n")
}

// rebaseDetail shows the selected commit.
func (a *App) rebaseDetail() (string, string, detailLoader) {
	s, ok := a.rb.selected()
	if !ok {
		return "", "", nil
	}
	g, hash := a.git, s.Commit.Hash
	return "rebase:" + hash, sanitize(s.Commit.Short), func(ctx context.Context) (detailResult, error) {
		out, err := g.Show(ctx, hash, true)
		return detailResult{text: out, diff: true}, err
	}
}

// startRebase handles `i`: preflight on the loaded state, then a Cmd that
// re-checks fresh state and scans the commits (answered by rebaseScanMsg).
func (a *App) startRebase(b git.Branch) tea.Cmd {
	if a.guardBusy() {
		return nil
	}
	if !b.Current {
		a.err = "interactive rebase works on the current branch: check it out first"
		return nil
	}
	if a.repoLoaded {
		if r := integrateRefusal(kindRebase, a.repo, a.op); r != "" {
			a.err = r
			return nil
		}
	}
	return a.scanCommits(false, func(st git.Status, op git.Operation) string {
		return integrateRefusal(kindRebase, st, op)
	})
}

// scanCommits starts the Cmd behind `i` and `M`. refuse is run on fresh state.
func (a *App) scanCommits(fixup bool, refuse func(git.Status, git.Operation) string) tea.Cmd {
	a.busy, a.err, a.info = "scanning commits", "", ""
	g, ctx := a.git, a.ctx
	scan := func() (msg tea.Msg) {
		m := rebaseScanMsg{fixup: fixup}
		defer func() {
			if r := recover(); r != nil {
				m.err = fmt.Errorf("internal error: %v", r)
				msg = m
			}
		}()
		c, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		st, err := g.Status(c)
		if err != nil {
			m.err = err
			return m
		}
		op, err := g.InProgress(c)
		if err != nil {
			m.err = err
			return m
		}
		if m.refusal = refuse(st, op); m.refusal != "" {
			return m
		}
		read := g.RebaseScan
		if fixup {
			read = g.FixupScan
		}
		m.scan, m.err = read(c)
		return m
	}
	return tea.Batch(a.spin.Tick, scan)
}

// onRebaseScan opens the view, or says why it can't.
func (a *App) onRebaseScan(m rebaseScanMsg) tea.Cmd {
	a.busy = ""
	from, again := viewBranches, "i"
	if m.fixup {
		from, again = viewStatus, "M"
	}
	switch {
	case m.err != nil:
		a.err = errLine(m.err)
		return a.refresh()
	case m.refusal != "":
		// The fresh state differs from what is on screen; show it.
		a.err = m.refusal
		return a.refresh()
	case a.view != from || a.modal != nil:
		a.info = "scan finished: press " + again + " again" // the user moved on meanwhile
		return nil
	}
	a.rb.open(m.scan)
	a.rb.fixup = m.fixup
	a.view, a.detailFocus = viewRebase, false
	return a.syncDetail(true)
}

// leaveRebase discards the plan and any load still running.
func (a *App) leaveRebase() {
	if a.rb.changed() {
		a.info = "rebase plan discarded"
	}
	a.rb = rebaseView{list: listModel{height: a.rb.list.height}, seq: a.rb.seq + 1}
}

// rebaseKey handles the keys of the view that must win over the global ones
// (`f`, `p` and `r` would otherwise fetch, pull and refresh). It reports
// whether the key was used; navigation and other globals are left alone.
func (a *App) rebaseKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if a.rb.running {
		// Nothing to edit, and leaving would lose the plan if the run refuses.
		return nil, !key.Matches(msg, kQuit, kHelp, kTab)
	}
	if a.rb.fixup {
		return a.fixupKey(msg)
	}
	var edit func() tea.Cmd
	set := func(action git.RebaseAction) func() tea.Cmd {
		return func() tea.Cmd { a.rb.setAction(action); return nil }
	}
	switch {
	case key.Matches(msg, kEsc):
		if a.detailFocus {
			a.detailFocus = false
			return nil, true
		}
		return a.setView(viewBranches), true
	case key.Matches(msg, kFilter): // a filtered list can't be reordered
		return nil, true
	case key.Matches(msg, kPush, kForce): // would outdate the plan's pushed marks
		a.err, a.info = "", "leave the plan (esc) before pushing"
		return nil, true
	case key.Matches(msg, kStepPick):
		edit = set(git.ActionPick)
	case key.Matches(msg, kStepSquash):
		edit = set(git.ActionSquash)
	case key.Matches(msg, kStepFixup):
		edit = set(git.ActionFixup)
	case key.Matches(msg, kStepDrop):
		edit = set(git.ActionDrop)
	case key.Matches(msg, kStepReword):
		edit = a.startReword
	case key.Matches(msg, kStepDown):
		edit = func() tea.Cmd { a.rb.move(1); return nil }
	case key.Matches(msg, kStepUp):
		edit = func() tea.Cmd { a.rb.move(-1); return nil }
	case key.Matches(msg, kEnter):
		edit = a.confirmRebase
	default:
		return nil, false
	}
	// Never act on a row while the other pane has the focus.
	if a.detailFocus {
		return nil, true
	}
	a.err, a.info = "", ""
	return edit(), true
}
