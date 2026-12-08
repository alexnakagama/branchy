package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The command palette (ADR 0022): a fuzzy search over actions(). Enter replays
// the key of the action, so no action logic lives here.

const (
	paletteWidth    = 60
	paletteMaxRows  = 16
	paletteMaxQuery = 64
	// paletteChrome are the rows around the list: the query and the footer,
	// each with a blank line.
	paletteChrome = 4
	paletteFooter = "enter run · esc close"
	// paletteDropped says why a dialog that was loading did not open.
	paletteDropped = "a dialog was ready while the palette was open: run the action again"
)

type paletteModel struct {
	query string
	// items are the matching actions in display order. A heading has only a
	// section.
	items []paletteItem
	// list holds the cursor and the scroll position over items.
	list listModel
}

type paletteItem struct {
	act    action
	reason string
	pos    []int // matched runes of the name
	score  int
}

func (it paletteItem) heading() bool { return it.act.name == "" }

func (a *App) openPalette() {
	// Nothing may run from an overlay that can't be seen.
	if a.width == 0 || a.tooSmall() {
		return
	}
	a.help = false
	p := &paletteModel{}
	// Read from the ids the list holds: set() asks about the old rows after
	// items has been replaced. A heading has no name after the slash.
	p.list.skip = func(i int) bool { return strings.HasSuffix(p.list.ids[i], "/") }
	a.pal = p
	a.fillPalette()
	a.sizePalette()
}

// fillPalette rebuilds the items from the query and the state of the app. The
// selection stays on its action.
func (a *App) fillPalette() {
	p := a.pal
	var items []paletteItem
	for _, act := range a.actions() {
		score, pos, ok := fuzzyMatch(p.query, act.name)
		if ok {
			items = append(items, paletteItem{act: act, reason: act.reason(a), pos: pos, score: score})
		}
	}
	if p.query == "" {
		items = withHeadings(items)
	} else {
		// Stable: registry order breaks ties.
		slices.SortStableFunc(items, func(x, y paletteItem) int {
			if (x.reason == "") != (y.reason == "") {
				if x.reason == "" {
					return -1
				}
				return 1
			}
			return y.score - x.score
		})
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.act.section + "/" + it.act.name
	}
	p.items = items
	p.list.set(ids, ids)
}

// withHeadings puts a heading before each section.
func withHeadings(items []paletteItem) []paletteItem {
	var out []paletteItem
	section := ""
	for _, it := range items {
		if it.act.section != section {
			section = it.act.section
			out = append(out, paletteItem{act: action{section: section}})
		}
		out = append(out, it)
	}
	return out
}

// settlePalette keeps an open palette true to the state after a message. A
// dialog that finished loading underneath is dropped: keys typed as a search
// must not answer it.
func (a *App) settlePalette() {
	if a.pal == nil {
		return
	}
	if a.tooSmall() {
		a.pal = nil
		return
	}
	if a.modal != nil {
		a.modal = nil
		a.info = paletteDropped // an error already shown stays over it
	}
	a.fillPalette()
}

// sizePalette fits the list to the window.
func (a *App) sizePalette() {
	_, _, bodyH := a.geometry()
	h := bodyH - theme.Box.GetVerticalFrameSize() - paletteChrome
	a.pal.list.setHeight(min(h, paletteMaxRows))
}

func (a *App) paletteKey(msg tea.KeyPressMsg) tea.Cmd {
	p := a.pal
	switch msg.String() {
	case "esc":
		a.pal = nil
	case "enter":
		return a.runPaletteItem()
	case "up", "ctrl+p":
		p.list.move(keyMsg("up"))
	case "down", "ctrl+n":
		p.list.move(keyMsg("down"))
	case "backspace":
		if r := []rune(p.query); len(r) > 0 {
			a.search(string(r[:len(r)-1]))
		}
	default:
		if msg.Text != "" {
			if r := []rune(p.query + sanitize(msg.Text)); len(r) <= paletteMaxQuery {
				a.search(string(r))
			}
		}
	}
	return nil
}

// search sets the query and selects the best match.
func (a *App) search(query string) {
	a.pal.query = query
	a.pal.list = listModel{height: a.pal.list.height, skip: a.pal.list.skip}
	a.fillPalette()
}

// runPaletteItem closes the palette and presses the key of the selected
// action. An unavailable one does nothing.
func (a *App) runPaletteItem() tea.Cmd {
	i := a.pal.list.selected()
	if i < 0 {
		return nil
	}
	act := a.pal.items[i].act
	if act.reason(a) != "" {
		return nil
	}
	a.pal = nil
	// The key must reach its handler, not a filter being typed or the detail
	// pane, where it means something else.
	a.list().filtering = false
	if act.section != sectionGlobal {
		a.detailFocus = false
	}
	return a.handleKey(keyMsg(act.key()))
}

func (a *App) paletteView() string {
	p := a.pal
	w := max(min(paletteWidth, a.width-theme.Box.GetHorizontalFrameSize()), 1)

	// Keep the end of a long query, where the typing is, beside "> " and "▏".
	typed := []rune(p.query)
	for len(typed) > 0 && lipgloss.Width(string(typed)) > w-3 {
		typed = typed[1:]
	}
	query := styleAccent.Render("> ") + string(typed) + "▏"
	if p.query == "" {
		query += styleDim.Render("type to search")
	}
	rows := p.list.render(w, func(i int) string { return paletteRow(p.items[i], w) })
	if len(p.items) == 0 {
		rows = styleDim.Render("No matching command.")
	}
	// A fixed height, so the box does not move while typing.
	rows += strings.Repeat("\n", max(p.list.height-lipgloss.Height(rows), 0))

	// The first line gives the box its width.
	lines := []string{padTo(fit(query, w), w), "", rows, "", styleDim.Render(fit(paletteFooter, w))}
	return theme.Box.Render(strings.Join(lines, "\n"))
}

// paletteRow is "  name · reason        key", w cells wide.
func paletteRow(it paletteItem, w int) string {
	if it.heading() {
		return styleSection.Render(it.act.section)
	}
	keys := it.act.key()
	var left string
	if it.reason == "" {
		left = "  " + highlight(it.act.name, it.pos)
		keys = styleKey.Render(keys)
	} else {
		left = styleDim.Render("  " + it.act.name + " · " + sanitize(it.reason))
		keys = styleDim.Render(keys)
	}
	left = fit(left, w-lipgloss.Width(keys)-1)
	return left + strings.Repeat(" ", max(w-lipgloss.Width(left)-lipgloss.Width(keys), 1)) + keys
}

// highlight accents the runes of s at the ascending indices pos.
func highlight(s string, pos []int) string {
	if len(pos) == 0 {
		return s
	}
	r := []rune(s)
	var b strings.Builder
	for i := 0; i < len(r); {
		on := slices.Contains(pos, i)
		j := i + 1
		for j < len(r) && slices.Contains(pos, j) == on {
			j++
		}
		run := string(r[i:j])
		if on {
			run = styleAccent.Render(run)
		}
		b.WriteString(run)
		i = j
	}
	return b.String()
}
