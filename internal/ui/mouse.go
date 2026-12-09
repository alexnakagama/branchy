package ui

import (
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Mouse support. A click or the wheel does what a key already does, behind the
// same guards. Modals and the palette take no mouse input, so a confirm can
// only be answered from the keyboard.

const (
	// wheelLines is what one notch scrolls a viewport; a list moves one row.
	wheelLines = 3
	// doubleClickTime is the longest pause inside a double click.
	doubleClickTime = 400 * time.Millisecond
)

// mouseDefault is set once, before the program starts.
var mouseDefault = true

// SetMouse turns mouse support off for "off"; any other value leaves it on.
func SetMouse(v string) { mouseDefault = v != "off" }

// click is a left click on a list item, kept to recognize a double click. The
// view and the item are part of it: a refresh can put another item under the
// pointer, and the second click must not run on that one.
type click struct {
	x, y int
	view viewID
	id   string
	at   time.Time
}

// toggleMouse handles ctrl+o. With the mouse off, the terminal selects text.
func (a *App) toggleMouse() {
	a.mouse = !a.mouse
	a.lastClick = click{}
	state := "off"
	if a.mouse {
		state = "on"
	}
	a.err, a.info = "", "mouse "+state
}

// handleMouse handles a click or a wheel notch.
func (a *App) handleMouse(msg tea.MouseMsg) tea.Cmd {
	prev := a.lastClick
	a.lastClick = click{}
	// Events can still arrive just after the mode was turned off.
	if !a.mouse || a.modal != nil || a.pal != nil || a.width == 0 || a.tooSmall() {
		return nil
	}
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		return a.wheel(msg.Mouse())
	case tea.MouseClickMsg:
		if m := msg.Mouse(); m.Button == tea.MouseLeft && !a.help {
			return a.leftClick(m, prev)
		}
	}
	return nil
}

// bodyRow is the row of the panes at screen row y, 0 being their top border.
func (a *App) bodyRow(y int) (row int, ok bool) {
	_, _, bodyH := a.geometry()
	row = y - 1 // the header
	if a.bannerText() != "" {
		row--
	}
	return row, row >= 0 && row < bodyH
}

// planRunning reports that the rebase view takes no moving around: its list
// must stay as it is until the run answers.
func (a *App) planRunning() bool { return a.view == viewRebase && a.rb.running }

func (a *App) wheel(m tea.Mouse) tea.Cmd {
	var dir int
	switch m.Button {
	case tea.MouseWheelUp:
		dir = -1
	case tea.MouseWheelDown:
		dir = 1
	default:
		return nil
	}
	if a.help {
		if dir < 0 {
			a.helpVP.ScrollUp(wheelLines)
		} else {
			a.helpVP.ScrollDown(wheelLines)
		}
		return nil
	}
	if _, ok := a.bodyRow(m.Y); !ok || m.X < 0 || m.X >= a.width {
		return nil
	}
	if leftW, _, _ := a.geometry(); m.X >= leftW {
		if dir < 0 {
			a.dt.vp.ScrollUp(wheelLines)
		} else {
			a.dt.vp.ScrollDown(wheelLines)
		}
		return nil
	}
	if a.planRunning() || !a.list().step(dir) {
		return nil
	}
	// The hunk selection belongs to the file that was shown: leave hunk mode.
	a.detailFocus = false
	return a.syncDetail(false)
}

func (a *App) leftClick(m tea.Mouse, prev click) tea.Cmd {
	if m.Y == 0 {
		return a.clickTab(m.X)
	}
	leftW, _, bodyH := a.geometry()
	row, ok := a.bodyRow(m.Y)
	// The first and last rows and columns of a pane are its border.
	if !ok || row == 0 || row == bodyH-1 {
		return nil
	}
	switch {
	case m.X > leftW && m.X < a.width-1:
		// Entering again would jump back to the selected hunk.
		if !a.detailFocus {
			// A filter still being typed would take the pane's keys.
			a.list().filtering = false
			a.enterDetail()
		}
		return nil
	case m.X > 0 && m.X < leftW-1:
		return a.clickList(m, row-1, prev)
	}
	return nil
}

// clickTab presses the number key of the tab at column x.
func (a *App) clickTab(x int) tea.Cmd {
	v, ok := a.tabAt(x)
	if !ok {
		return nil
	}
	// While filtering a digit is filter text: accept the filter first.
	a.list().filtering = false
	return a.handleKey(keyMsg(strconv.Itoa(int(v) + 1)))
}

// clickList selects the item on content row row of the left pane. A second
// click on it is `enter`.
func (a *App) clickList(m tea.Mouse, row int, prev click) tea.Cmd {
	if a.planRunning() {
		return nil
	}
	// These views draw a heading above their list.
	switch a.view {
	case viewStatus:
		row -= len(a.st.header())
	case viewCompare:
		row -= len(a.cv.header())
	case viewRebase:
		row -= len(a.rb.header())
	}
	a.detailFocus = false
	l := a.list()
	l.clickRow(row)
	// Headings and empty rows select nothing, so they can't be double-clicked.
	if row < 0 || l.offset+row != l.cursor || l.selected() < 0 {
		return nil
	}
	cmd := a.syncDetail(false)
	now := click{x: m.X, y: m.Y, view: a.view, id: l.selectedID(), at: time.Now()}
	if prev.x == now.x && prev.y == now.y && prev.view == now.view && prev.id == now.id &&
		now.at.Sub(prev.at) <= doubleClickTime {
		return tea.Batch(cmd, a.handleKey(keyMsg("enter")))
	}
	a.lastClick = now
	return cmd
}
