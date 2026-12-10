package components

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func k(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

// textConfirm is a confirm whose body is one line of text.
func textConfirm(text string, destructive bool) Confirm {
	kind := KindNormal
	if destructive {
		kind = KindDanger
	}
	return NewDialog(Dialog{Title: "Confirm", Yes: "Yes", Kind: kind, Body: func(int, int) string { return text }})
}

func TestConfirmKeys(t *testing.T) {
	tests := []struct {
		destructive bool
		keys        []string
		want        Result
	}{
		{false, []string{"enter"}, Accepted},
		{true, []string{"enter"}, Cancelled}, // default focus is Cancel
		{true, []string{"tab", "enter"}, Accepted},
		{true, []string{"y"}, Accepted},
		{true, []string{"n"}, Cancelled},
		{true, []string{"esc"}, Cancelled},
		{false, []string{"x", "q"}, Pending},
	}
	for _, tt := range tests {
		c := textConfirm("sure?", tt.destructive)
		got := Pending
		for _, key := range tt.keys {
			c, got = c.Update(k(key))
		}
		if got != tt.want {
			t.Errorf("destructive=%v keys=%v: got %v want %v", tt.destructive, tt.keys, got, tt.want)
		}
	}
}

func TestPromptValidateAndSubmit(t *testing.T) {
	p, _ := NewPrompt(Theme{}, "name", "", func(s string) error {
		if s == "" {
			return errEmpty
		}
		return nil
	})
	p, _, res := p.Update(k("enter"))
	if res != Pending || p.err == "" {
		t.Fatalf("empty must be rejected: %v %q", res, p.err)
	}
	p, _, _ = p.Update(k("a"))
	if p.err != "" {
		t.Error("typing clears the error")
	}
	p, _, res = p.Update(k("enter"))
	if res != Accepted || p.Value() != "a" {
		t.Errorf("res=%v value=%q", res, p.Value())
	}
	if _, _, res := p.Update(k("esc")); res != Cancelled {
		t.Error("esc cancels")
	}
}

type constErr string

func (e constErr) Error() string { return string(e) }

const errEmpty = constErr("empty")

func TestEditorRejectsEmpty(t *testing.T) {
	e, _ := NewEditor(Theme{}, "msg", "")
	e, _, res := e.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if res != Pending || e.err == "" {
		t.Fatalf("empty message must not submit: %v", res)
	}
	e, _, _ = e.Update(k("h"))
	if _, _, res = e.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); res != Accepted {
		t.Error("non-empty message should submit")
	}
}

func TestEditorNewLine(t *testing.T) {
	for _, newline := range []tea.KeyPressMsg{
		{Code: tea.KeyEnter, Mod: tea.ModShift},
		{Code: tea.KeyEnter, Mod: tea.ModAlt},
		{Code: 'j', Mod: tea.ModCtrl},
	} {
		e, _ := NewEditor(Theme{}, "msg", "a")
		e, _, res := e.Update(newline)
		e, _, _ = e.Update(k("b"))
		if res != Pending || e.Value() != "a\nb" {
			t.Errorf("%s: res=%v value=%q", newline.String(), res, e.Value())
		}
	}
}

func items(n int) []ChecklistItem {
	out := make([]ChecklistItem, n)
	for i := range out {
		out[i].Label = string(rune('a' + i))
	}
	return out
}

func press(c Checklist, keys ...string) (Checklist, Result) {
	res := Pending
	for _, key := range keys {
		c, res = c.Update(k(key))
	}
	return c, res
}

func TestChecklistToggleAndSelected(t *testing.T) {
	orig := items(3)
	c := NewChecklist("t", orig)
	c, _ = press(c, " ", "j", "j", " ")
	if got := c.Selected(); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("selected %v", got)
	}
	c, _ = press(c, " ") // untick the one under the cursor
	if got := c.Selected(); len(got) != 1 || got[0] != 0 {
		t.Errorf("selected %v", got)
	}
	if orig[0].Checked {
		t.Error("NewChecklist must copy its items")
	}
}

func TestChecklistToggleAll(t *testing.T) {
	c := NewChecklist("t", items(3))
	c, _ = press(c, "a")
	if len(c.Selected()) != 3 {
		t.Errorf("a ticks everything: %v", c.Selected())
	}
	c, _ = press(c, "a")
	if len(c.Selected()) != 0 {
		t.Errorf("a on a full list clears it: %v", c.Selected())
	}
	c, _ = press(c, " ", "a") // partly ticked: tick all
	if len(c.Selected()) != 3 {
		t.Errorf("a on a partly ticked list ticks all: %v", c.Selected())
	}
}

func TestChecklistToggleAllSkipsRiskyRows(t *testing.T) {
	its := items(3)
	its[1].Danger = true
	c := NewChecklist("t", its)
	c, _ = press(c, "a")
	if got := c.Selected(); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Errorf("a must not tick the risky row: %v", got)
	}
	c, _ = press(c, "j", " ", "a") // the risky row ticked by hand stays ticked by a, then all non-risky clear
	if got := c.Selected(); len(got) != 0 && len(got) != 1 {
		t.Errorf("selected %v", got)
	}
}

func TestChecklistAcceptNeedsATick(t *testing.T) {
	c := NewChecklist("t", items(2))
	c, res := press(c, "enter")
	if res != Pending || c.hint == "" {
		t.Fatalf("enter with nothing ticked must be refused with a hint: %v %q", res, c.hint)
	}
	c, res = press(c, "j") // any key clears the hint
	if c.hint != "" || res != Pending {
		t.Errorf("hint should clear: %q", c.hint)
	}
	_, res = press(c, " ", "enter")
	if res != Accepted {
		t.Errorf("enter with a tick: %v", res)
	}
}

func TestChecklistCancelAndBounds(t *testing.T) {
	for _, key := range []string{"esc", "ctrl+c"} {
		c := NewChecklist("t", items(2))
		if _, res := press(c, "a", key); res != Cancelled {
			t.Errorf("%s: %v", key, res)
		}
	}
	c := NewChecklist("t", items(2))
	c, _ = press(c, "k", "k", "j", "j", "j", "j")
	if c.cursor != 1 {
		t.Errorf("cursor must stay in range: %d", c.cursor)
	}
	c, _ = press(c, "g")
	if c.cursor != 0 {
		t.Errorf("g goes to the top: %d", c.cursor)
	}
	empty := NewChecklist("t", nil)
	empty, _ = press(empty, "j", " ", "a", "G")
	if _, res := press(empty, "enter"); res != Pending {
		t.Errorf("an empty list can't be accepted: %v", res)
	}
	_ = empty.View(testTheme, 80, 20) // must not panic
}

func TestChecklistViewScrolls(t *testing.T) {
	c := NewChecklist("clean", items(26))
	c, _ = press(c, "G")
	out := c.View(testTheme, 80, 16)
	if !strings.Contains(out, "z") || strings.Contains(out, "[ ] a") {
		t.Errorf("the cursor row must be visible and the top scrolled away:\n%s", out)
	}
	if !strings.Contains(out, "0 of 26 ticked") {
		t.Errorf("title should count ticks:\n%s", out)
	}
}

// testTheme is the zero theme: unstyled, which is enough to check the text.
var testTheme = Theme{}

func TestEditorSubjectAndFooter(t *testing.T) {
	view := func(value string, footer []string, height int) string {
		e, _ := NewEditor(Theme{}, "Commit message", value)
		e.Footer = footer
		return ansi.Strip(e.View(Theme{Box: lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2)}, 100, height))
	}
	for value, want := range map[string]string{
		"":                        "subject 0/72",
		strings.Repeat("é", 50):   "subject 50/72",
		strings.Repeat("a", 73):   "subject 73/72",
		"short\n\nlong body here": "subject 5/72",
	} {
		out := view(value, nil, 30)
		if !strings.Contains(out, want) || strings.Contains(out, "leave line 2 blank") {
			t.Errorf("%q:\n%s", value, out)
		}
	}
	if out := view("subject\nbody", nil, 30); !strings.Contains(out, "leave line 2 blank") {
		t.Errorf("no hint:\n%s", out)
	}

	var footer []string
	for i := range 100 {
		footer = append(footer, fmt.Sprintf("+1 -0 file%03d %s", i, strings.Repeat("x", 200)))
	}
	for _, height := range []int{13, 18, 28, 60} {
		out := view("s\nb", footer, height)
		if !strings.Contains(out, "file000") || !strings.Contains(out, "more") || !strings.Contains(out, "esc: cancel") {
			t.Errorf("height %d:\n%s", height, out)
		}
		if h := lipgloss.Height(out); h > height {
			t.Errorf("height %d: box is %d rows:\n%s", height, h, out)
		}
		if w := lipgloss.Width(out); w > 100 {
			t.Errorf("height %d: box is %d wide", height, w)
		}
	}
	if out := view("s", footer[:2], 30); strings.Contains(out, "more") || !strings.Contains(out, "file001") {
		t.Errorf("short footer:\n%s", out)
	}
}

func TestEditorHeaderRightCellsAndSection(t *testing.T) {
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2)
	var sectionW, sectionN int
	theme := Theme{Box: box, Section: func(title string, n, w int) string {
		sectionN, sectionW = n, w
		return "== " + title
	}}
	e, _ := NewEditor(theme, "Commit message", "s\nb")
	e.Header = []string{"main-branch", "3 files"}
	e.FooterTitle = "Staged"
	for range 100 {
		e.Footer = append(e.Footer, "M "+strings.Repeat("p", 200))
		e.FooterRight = append(e.FooterRight, "+12 −3")
	}
	for _, height := range []int{13, 18, 28, 60} {
		out := ansi.Strip(e.View(theme, 100, height))
		if !strings.Contains(out, "main-branch") || !strings.Contains(out, "3 files") {
			t.Errorf("height %d: no header:\n%s", height, out)
		}
		if h := lipgloss.Height(out); h > height {
			t.Errorf("height %d: box is %d rows:\n%s", height, h, out)
		}
	}

	// A width of 40 leaves the editor its minimum of 30 cells.
	out := ansi.Strip(e.View(theme, 40, 30))
	if !strings.Contains(out, "…  +12 −3") && !strings.Contains(out, "… +12 −3") {
		t.Errorf("right cell cut:\n%s", out)
	}
	if !strings.Contains(out, "== Staged") || sectionW != 30 || sectionN != -1 {
		t.Errorf("section n=%d w=%d:\n%s", sectionN, sectionW, out)
	}
	if w := lipgloss.Width(out); w != 30+box.GetHorizontalFrameSize() {
		t.Errorf("box is %d wide:\n%s", w, out)
	}
}

// The "more" line counts the items hidden, not the rows.
func TestEditorFooterCount(t *testing.T) {
	e := Editor{FooterTitle: "1000 files staged", FooterTotal: 1000}
	for range 200 {
		e.Footer = append(e.Footer, "f")
	}
	for n, want := range map[int]string{3: "…and 999 more", 2: "…and 1000 more", 500: "…and 800 more"} {
		rows := e.footerRows(n, lipgloss.NewStyle())
		if got := rows[len(rows)-1]; got != want {
			t.Errorf("%d rows: %q, want %q", n, got, want)
		}
	}
	one := Editor{FooterTitle: "1 file staged", Footer: []string{"f"}}
	if got := one.footerRows(1, lipgloss.NewStyle()); len(got) != 1 || got[0] != "1 file staged" {
		t.Errorf("one row: %q", got)
	}
	if got := one.footerRows(2, lipgloss.NewStyle()); len(got) != 2 || got[1] != "f" {
		t.Errorf("two rows: %q", got)
	}
}

// The mark must survive the cursor and the cut of a long label.
func TestChecklistMarksDangerInText(t *testing.T) {
	c := NewChecklist("t", []ChecklistItem{
		{Label: strings.Repeat("x", 200), Danger: true},
		{Label: "safe"},
	})
	got := ansi.Strip(c.View(Theme{}, 60, 20))
	if !strings.Contains(got, "[ ] ! xxx") || !strings.Contains(got, "[ ] safe") {
		t.Errorf("view:\n%s", got)
	}
}

func TestChoice(t *testing.T) {
	its := []ChoiceItem{{Label: "soft", Hint: "keep all"}, {Label: "hard", Hint: "discard all"}}
	run := func(keys ...string) (Choice, Result) {
		c, res := NewChoice("Reset", its), Pending
		for _, key := range keys {
			c, res = c.Update(k(key))
		}
		return c, res
	}
	if c, res := run("enter"); res != Accepted || c.Selected() != 0 {
		t.Errorf("enter takes the first row: %v %d", res, c.Selected())
	}
	if c, res := run("j", "j", "j", "enter"); res != Accepted || c.Selected() != 1 {
		t.Errorf("j stops at the last row: %v %d", res, c.Selected())
	}
	if c, _ := run("j", "k", "k"); c.Selected() != 0 {
		t.Errorf("k stops at the first row: %d", c.Selected())
	}
	for _, key := range []string{"esc", "ctrl+c"} {
		if _, res := run(key); res != Cancelled {
			t.Errorf("%s: %v", key, res)
		}
	}
	c, _ := run("j")
	out := c.View(testTheme, 80, 20)
	for _, w := range []string{"Reset", "soft", "> hard", "discard all"} {
		if !strings.Contains(out, w) {
			t.Errorf("view is missing %q:\n%s", w, out)
		}
	}
	empty := NewChoice("t", nil)
	if _, res := empty.Update(k("enter")); res != Pending {
		t.Errorf("an empty list can't be accepted: %v", res)
	}
	_ = empty.View(testTheme, 80, 20) // must not panic
}

func TestDialogView(t *testing.T) {
	var title string
	var kind Kind
	var width int
	theme := Theme{Frame: func(ti string, k Kind, body, footer string, w int) string {
		title, kind, width = ti, k, w
		return body + "\n" + footer
	}}
	c := NewDialog(Dialog{Title: "Delete branch", Yes: "Delete feat/x", Kind: KindDanger,
		Body: func(w, h int) string { return strings.Repeat("x", min(w, 200)) }})
	out := ansi.Strip(c.View(theme, 200, 30))
	if title != "✕ Delete branch" || kind != KindDanger || width != 90 {
		t.Errorf("title=%q kind=%v width=%d", title, kind, width)
	}
	for _, want := range []string{"Delete feat/x  y", "Cancel  n", "y confirm · n/esc cancel · tab switch"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if !c.Destructive {
		t.Error("a danger dialog is destructive")
	}

	textConfirm("sure?", false).View(theme, 200, 30)
	if title != "Confirm" || kind != KindNormal || width != 40 {
		t.Errorf("short text: title=%q kind=%v width=%d", title, kind, width)
	}
	textConfirm("sure?", false).View(theme, 40, 30)
	if width != 32 {
		t.Errorf("narrow screen: width=%d", width)
	}
	NewDialog(Dialog{Title: "Rebase", Kind: KindWarn}).View(theme, 80, 30)
	if title != "! Rebase" {
		t.Errorf("warn marker: %q", title)
	}
	// Without a Frame the title and labels still show.
	out = ansi.Strip(textConfirm("sure?", false).View(Theme{}, 80, 30))
	for _, want := range []string{"Confirm", "sure?", "Yes  y", "Cancel  n"} {
		if !strings.Contains(out, want) {
			t.Errorf("fallback missing %q:\n%s", want, out)
		}
	}
}
