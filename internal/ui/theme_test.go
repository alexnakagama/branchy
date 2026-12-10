package ui

import (
	"bytes"
	"image/color"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// restoreTheme puts the default theme back after a test that changes it.
func restoreTheme(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { SetTheme("dark", true, false, false) })
}

func TestPaletteComplete(t *testing.T) {
	for name, p := range map[string]palette{"dark": darkPalette, "light": lightPalette, "basic": basicLightPalette} {
		v := reflect.ValueOf(p)
		for i := range v.NumField() {
			f := v.Field(i)
			if f.Kind() == reflect.Interface && f.IsNil() {
				t.Errorf("%s.%s has no color", name, v.Type().Field(i).Name)
			}
		}
		for c := tokNone + 1; c < tokCount; c++ {
			if p.syntax[c] == nil {
				t.Errorf("%s: token class %d has no color", name, c)
			}
		}
	}
}

// everyStyle renders each style the views and components draw with.
func everyStyle() map[string]string {
	styles := map[string]lipgloss.Style{
		"styleAddLine": styleAddLine, "styleDelLine": styleDelLine,
		"styleAddWord": styleAddWord, "styleDelWord": styleDelWord,
		"styleGutter": styleGutter, "styleRefHead": styleRefHead,
		"styleRefLocal": styleRefLocal, "styleRefRemote": styleRefRemote, "styleRefTag": styleRefTag,
		"laneStyle(0)": laneStyle(0), "laneStyle(4)": laneStyle(4),
		"styleHeader": styleHeader, "styleTab": styleTab, "styleTabOn": styleTabOn,
		"styleTabEdge": styleTabEdge, "styleKey": styleKey,
		"styleBadgeGone": styleBadgeGone, "styleBadgeMerged": styleBadgeMerged,
		"styleBadgeWT": styleBadgeWT, "styleDim": styleDim,
		"styleAgeNew": styleAgeNew, "styleAgeMid": styleAgeMid, "styleAgeOld": styleAgeOld,
		"styleChipGone": styleChipGone, "styleChipEdgeGone": styleChipEdgeGone,
		"styleChipMerged": styleChipMerged, "styleChipEdgeMerged": styleChipEdgeMerged,
		"styleChipWT": styleChipWT, "styleChipEdgeWT": styleChipEdgeWT,
		"styleChipAhead": styleChipAhead, "styleChipEdgeAhead": styleChipEdgeAhead,
		"styleChipBehind": styleChipBehind, "styleChipEdgeBehind": styleChipEdgeBehind,
		"styleSelected": styleSelected, "styleSelectedBlur": styleSelectedBlur,
		"styleRule": styleRule, "styleErr": styleErr, "styleInfo": styleInfo,
		"styleBanner": styleBanner, "styleGreen": styleGreen, "styleRed": styleRed,
		"styleYellow": styleYellow, "styleCyan": styleCyan, "styleBold": styleBold,
		"styleAccent": styleAccent, "styleSection": styleSection,
		"stylePane": stylePane, "stylePaneOn": stylePaneOn, "styleEdge": styleEdge,
		"styleEdgeOn": styleEdgeOn, "styleBorderTitle": styleBorderTitle,
		"theme.Box": theme.Box, "theme.Title": theme.Title, "theme.Text": theme.Text,
		"theme.Dim": theme.Dim, "theme.Error": theme.Error, "theme.Warn": theme.Warn,
		"theme.Button": theme.Button, "theme.ButtonActive": theme.ButtonActive,
		"theme.Danger": theme.Danger,
	}
	out := make(map[string]string, len(styles))
	for name, s := range styles {
		out[name] = s.Render("x")
	}
	for c := tokNone + 1; c < tokCount; c++ {
		out["syntaxFg"+string('0'+rune(c))] = lipgloss.NewStyle().Foreground(syntaxFg[c]).Render("x")
	}
	for name, c := range map[string]color.Color{
		"colAccent": colAccent, "colDim": colDim, "colGreen": colGreen, "colRed": colRed,
		"colYellow": colYellow, "colCyan": colCyan, "colAddBg": colAddBg, "colDelBg": colDelBg,
		"colAddWordBg": colAddWordBg, "colDelWordBg": colDelWordBg, "colWordFg": colWordFg,
		"colGutter": colGutter, "colSelBg": colSelBg, "colSelBgBlur": colSelBgBlur,
	} {
		out[name] = lipgloss.NewStyle().Foreground(c).Render("x")
	}
	return out
}

func TestApplyPaletteChangesEveryStyle(t *testing.T) {
	restoreTheme(t)
	colorFree := map[string]bool{
		"styleBold": true, "styleBorderTitle": true, "theme.Text": true,
		"styleAgeNew": true,
	}
	applyPalette(darkPalette)
	dark := everyStyle()
	applyPalette(lightPalette)
	for name, light := range everyStyle() {
		if same := light == dark[name]; same != colorFree[name] {
			t.Errorf("%s: same in both palettes = %v, want %v", name, same, colorFree[name])
		}
	}
}

// The dark theme is what branchy drew before it had two.
func TestDarkPaletteKeepsIndexedColors(t *testing.T) {
	for name, tc := range map[string]struct{ got, want string }{
		"tab":  {styleTabOn.Render("x"), "\x1b[1;30;48;5;39mx\x1b[m"},
		"add":  {styleAddLine.Render("x"), "\x1b[38;5;42;48;5;22mx\x1b[m"},
		"dim":  {styleDim.Render("x"), "\x1b[38;5;244mx\x1b[m"},
		"edge": {styleEdge.Render("x"), "\x1b[38;5;244mx\x1b[m"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", name, tc.got, tc.want)
		}
	}
}

// contrast is the WCAG contrast ratio of two colors.
func contrast(a, b color.Color) float64 {
	lum := func(c color.Color) float64 {
		r, g, bl, _ := c.RGBA()
		lin := func(v uint32) float64 {
			s := float64(v) / 0xffff
			if s <= 0.04045 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(bl)
	}
	x, y := lum(a), lum(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// Light text must stay readable on white and on the diff tints, both in
// truecolor and after the downsampling a 256-color terminal gets.
func TestLightPaletteContrast(t *testing.T) {
	p := lightPalette
	white := color.Color(color.White)
	for depth, conv := range map[string]func(color.Color) color.Color{
		"truecolor": func(c color.Color) color.Color { return c },
		"256":       func(c color.Color) color.Color { return ansi.Convert256(c) },
	} {
		check := func(what string, fg, bg color.Color, want float64) {
			t.Helper()
			if got := contrast(conv(fg), conv(bg)); got < want {
				t.Errorf("%s %s: contrast %.2f, want %.1f", depth, what, got, want)
			}
		}
		for name, fg := range map[string]color.Color{
			"accent": p.accent, "muted": p.muted, "green": p.green, "red": p.red,
			"yellow": p.yellow, "cyan": p.cyan,
		} {
			check(name+" on white", fg, white, 4.5)
		}
		check("faint border", p.faint, white, 3)
		check("gutter", p.gutter, white, 3)
		check("tab", p.onAccent, p.accent, 4.5)
		check("banner", p.onAccent, p.yellow, 4.5)
		check("chip on green", p.onAccent, p.green, 4.5)
		check("chip on red", p.onAccent, p.red, 4.5)
		check("chip on yellow", p.onAccent, p.yellow, 4.5)
		black := color.Color(color.Black)
		check("selected row", black, p.selBg, 4.5)
		check("selected row, blurred", black, p.selBgBlur, 4.5)
		check("added line", p.green, p.addBg, 4.5)
		check("removed line", p.red, p.delBg, 4.5)
		check("added word", p.wordFg, p.addWordBg, 4.5)
		check("removed word", p.wordFg, p.delWordBg, 4.5)
		for c := tokNone + 1; c < tokCount; c++ {
			for what, bg := range map[string]color.Color{"white": white, "added": p.addBg, "removed": p.delBg} {
				check("token "+string('0'+rune(c))+" on "+what, p.syntax[c], bg, 4.5)
			}
		}
		// The tints must not disappear into the background.
		for what, bg := range map[string]color.Color{"add": p.addBg, "del": p.delBg, "add word": p.addWordBg, "del word": p.delWordBg} {
			if conv(bg) == conv(white) {
				t.Errorf("%s: %s tint is white", depth, what)
			}
		}
	}
}

// With 16 colors nothing is tinted behind a whole line, and the colors that
// vanish on white are not used for text.
func TestBasicLightPalette(t *testing.T) {
	restoreTheme(t)
	SetTheme("light", false, false, true)
	for name, s := range map[string]lipgloss.Style{"added": styleAddLine, "removed": styleDelLine} {
		if got := s.Render("x"); strings.Contains(got, "48;") || strings.Contains(got, ";4") {
			t.Errorf("%s line has a background: %q", name, got)
		}
	}
	p := basicLightPalette
	pale := []color.Color{lipgloss.Color("3"), lipgloss.Color("6"), lipgloss.Color("7"), lipgloss.Color("11"), lipgloss.Color("15")}
	for _, fg := range []color.Color{p.accent, p.muted, p.green, p.red, p.yellow, p.cyan, p.gutter} {
		if slices.Contains(pale, fg) {
			t.Errorf("pale text color %v", fg)
		}
	}
	rows, rowOf := renderDiff("diff --git a/f.go b/f.go\n--- a/f.go\n+++ b/f.go\n@@ -0,0 +1 @@\n+func f() {}", 100, false)
	if got, want := rows[rowOf[4]], styleAddLine.Render("+func f() {}"); !strings.Contains(got, strings.TrimSuffix(want, "\x1b[m")) {
		t.Errorf("tokens colored over an untinted line: %q", got)
	}
	if theme.Input == nil || theme.Area == nil {
		t.Error("no light input styles")
	}
	SetTheme("dark", true, false, true)
	if colAccent != darkPalette.accent || plainDiffs {
		t.Error("the dark theme does not depend on the color count")
	}
}

func TestSetTheme(t *testing.T) {
	restoreTheme(t)
	for _, tc := range []struct {
		name      string
		dark      bool
		noColor   bool
		wantLight bool
	}{
		{"", true, false, false}, {"", false, false, true},
		{"auto", false, false, true}, {"junk", true, false, false},
		{"light", true, false, true}, {"dark", false, false, false},
		{" LIGHT ", true, false, true}, {"Dark", false, true, false},
	} {
		SetTheme(tc.name, tc.dark, tc.noColor, false)
		want := darkPalette
		if tc.wantLight {
			want = lightPalette
		}
		if colAccent != want.accent {
			t.Errorf("SetTheme(%q, %v): wrong palette", tc.name, tc.dark)
		}
		if monochrome != tc.noColor {
			t.Errorf("SetTheme(%q): monochrome = %v", tc.name, monochrome)
		}
		if light := theme.Input != nil && theme.Area != nil; light != tc.wantLight {
			t.Errorf("SetTheme(%q, %v): light input styles = %v", tc.name, tc.dark, light)
		}
	}
}

// A theme changes colors, never what the screen says; without color the only
// extra text is the mark on the focused pane.
func TestThemeChangesNoText(t *testing.T) {
	restoreTheme(t)
	// Old fixed dates keep hashes and ages the same for every run.
	t.Setenv("GIT_AUTHOR_DATE", "2020-01-02T03:04:05Z")
	t.Setenv("GIT_COMMITTER_DATE", "2020-01-02T03:04:05Z")
	dir := testRepo(t)
	if err := writeFile(dir, "a.txt", "b\n"); err != nil {
		t.Fatal(err)
	}
	// shots visits the branches, a diff, the commit editor and a prompt.
	shots := func() (text, raw []string) {
		t.Helper()
		a := New(dir)
		a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		drain(t, a, a.Init())
		shot := func() {
			text = append(text, screen(a))
			raw = append(raw, a.View().Content)
		}
		shot()
		press(t, a, "2")
		shot()
		press(t, a, "space", "c")
		shot()
		press(t, a, "esc", "1", "n")
		shot()
		press(t, a, "esc", "2", "space") // leave the repo as it was
		return text, raw
	}

	SetTheme("dark", true, false, false)
	dark, _ := shots()
	SetTheme("light", true, false, false)
	light, lightRaw := shots()
	SetTheme("dark", true, true, false)
	mono, raw := shots()

	sgr := regexp.MustCompile("\x1b\\[([0-9;:]*)m")
	// Bubbles' dark editor styles would put a black bar under the cursor line.
	black := regexp.MustCompile("[\\[;](40|48;5;0)[;m]")
	for i := range dark {
		if m := black.FindString(lightRaw[i]); m != "" {
			t.Errorf("screen %d: black background %q in the light theme", i, m)
		}
		if light[i] != dark[i] {
			t.Errorf("screen %d: light text differs:\n%s\n--- dark:\n%s", i, light[i], dark[i])
		}
		mono[i], dark[i] = maskShadow(mono[i], dark[i])
		unmarked := strings.Replace(mono[i], "─ "+icons.focus+" ", "─ ", 1)
		// The mark takes two cells of the border after the title.
		if squeeze(unmarked) != squeeze(dark[i]) {
			t.Errorf("screen %d: monochrome text differs:\n%s\n--- dark:\n%s", i, mono[i], dark[i])
		}

		var out bytes.Buffer
		w := colorprofile.Writer{Forward: &out, Profile: colorprofile.Ascii}
		if _, err := w.WriteString(raw[i]); err != nil {
			t.Fatal(err)
		}
		for _, m := range sgr.FindAllStringSubmatch(out.String(), -1) {
			for _, p := range strings.Split(m[1], ";") {
				if n, err := strconv.Atoi(p); err == nil && (n >= 30 && n < 50 || n >= 90 && n < 108) {
					t.Fatalf("screen %d: color %q survives monochrome", i, m[0])
				}
			}
		}
	}
	if !strings.Contains(mono[0], icons.focus+" Branches") {
		t.Errorf("no focus mark:\n%s", mono[0])
	}
}

// squeeze drops the runs of border line, whose length the focus mark changes.
// maskShadow blanks, in both screens, the cells that the dialog's drop shadow
// (block characters, only drawn without colors) covers.
func maskShadow(mono, dark string) (string, string) {
	ml, dl := strings.Split(mono, "\n"), strings.Split(dark, "\n")
	for i := range ml {
		if i >= len(dl) || !strings.ContainsAny(ml[i], "▐▄") {
			continue
		}
		mr, dr := []rune(ml[i]), []rune(dl[i])
		if len(mr) != len(dr) {
			continue
		}
		for j, r := range mr {
			if r == '▐' || r == '▄' {
				mr[j], dr[j] = ' ', ' '
			}
		}
		ml[i], dl[i] = string(mr), string(dr)
	}
	return strings.Join(ml, "\n"), strings.Join(dl, "\n")
}

func squeeze(s string) string {
	// The focused title is a pill without the padding spaces the mark leaves.
	// Without colors a pill is drawn as [text].
	s = strings.NewReplacer("─", "", icons.pillLeft, "", icons.pillRight, "", "[", "", "]", "").Replace(s)
	return strings.NewReplacer("╭ ", "╭", " ╮", "╮").Replace(s)
}

// Without colors the selection cannot be a tint: the focused list is reversed
// and the unfocused one only bold.
func TestSelectionStylesWithoutColor(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, true, false)
	if !styleSelected.GetReverse() || !styleSelected.GetBold() {
		t.Error("monochrome styleSelected is not reverse+bold")
	}
	if styleSelectedBlur.GetReverse() || !styleSelectedBlur.GetBold() {
		t.Error("monochrome styleSelectedBlur is not just bold")
	}
	SetTheme("dark", true, false, false)
	if styleSelected.GetReverse() || styleSelected.GetBackground() != colSelBg {
		t.Error("colored styleSelected is not a tint")
	}
}
