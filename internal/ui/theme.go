package ui

import (
	"image/color"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/ui/components"
)

// The color palettes and the styles built from them. Like the glyphs in
// styles.go, no color is chosen anywhere else (see docs/conventions.md).

// palette is every color the UI draws with, by what it is for.
type palette struct {
	accent color.Color // titles, keys, the focused pane
	muted  color.Color // secondary text
	faint  color.Color // borders of the panes without focus
	// onAccent is text on an accent or yellow background.
	onAccent color.Color

	green, red, yellow, cyan, purple color.Color

	// selBg tints the selected row of a list; selBgBlur is the fainter tint
	// when the list does not have focus.
	selBg, selBgBlur color.Color

	// Diff panes: a subtle background on added and removed lines, a stronger
	// one on the words that changed, and the line numbers.
	addBg, delBg, addWordBg, delWordBg, wordFg, gutter color.Color

	// syntax is the foreground of every token class, readable on the add and
	// delete tints. tokNone has none.
	syntax [tokCount]color.Color
	// plainDiffs turns syntax colors off, for a palette with too few colors
	// to tell tokens from added and removed lines.
	plainDiffs bool
}

// darkPalette uses 256-color indexes, so terminals draw it with their own
// idea of those colors.
var darkPalette = palette{
	accent:   lipgloss.Color("39"),
	muted:    lipgloss.Color("244"),
	faint:    lipgloss.Color("244"),
	onAccent: lipgloss.Color("0"),

	green:  lipgloss.Color("42"),
	red:    lipgloss.Color("203"),
	yellow: lipgloss.Color("220"),
	cyan:   lipgloss.Color("81"),
	purple: lipgloss.Color("141"),

	selBg:     lipgloss.Color("238"),
	selBgBlur: lipgloss.Color("236"),

	addBg:     lipgloss.Color("22"),
	delBg:     lipgloss.Color("52"),
	addWordBg: lipgloss.Color("28"),
	delWordBg: lipgloss.Color("124"),
	wordFg:    lipgloss.Color("231"),
	gutter:    lipgloss.Color("240"),

	syntax: [tokCount]color.Color{
		tokKeyword:  lipgloss.Color("176"),
		tokString:   lipgloss.Color("186"),
		tokComment:  lipgloss.Color("249"),
		tokNumber:   lipgloss.Color("215"),
		tokType:     lipgloss.Color("79"),
		tokFunction: lipgloss.Color("111"),
		tokOperator: lipgloss.Color("152"),
		tokLiteral:  lipgloss.Color("209"),
	},
}

// lightPalette is truecolor; Bubble Tea downsamples it for lesser terminals.
var lightPalette = palette{
	accent:   lipgloss.Color("#005fb8"),
	muted:    lipgloss.Color("#5f6368"),
	faint:    lipgloss.Color("#8a8f98"),
	onAccent: lipgloss.Color("#ffffff"),

	green:  lipgloss.Color("#006100"),
	red:    lipgloss.Color("#af0000"),
	yellow: lipgloss.Color("#875300"),
	cyan:   lipgloss.Color("#005f73"),
	purple: lipgloss.Color("#6f2da8"),

	selBg:     lipgloss.Color("#cfe2f7"),
	selBgBlur: lipgloss.Color("#e8eef5"),

	addBg:     lipgloss.Color("#d7ffd7"),
	delBg:     lipgloss.Color("#ffd7d7"),
	addWordBg: lipgloss.Color("#afeeaf"),
	delWordBg: lipgloss.Color("#ffafaf"),
	wordFg:    lipgloss.Color("#000000"),
	gutter:    lipgloss.Color("#767676"),

	syntax: [tokCount]color.Color{
		tokKeyword:  lipgloss.Color("#8700af"),
		tokString:   lipgloss.Color("#00005f"),
		tokComment:  lipgloss.Color("#4e4e4e"),
		tokNumber:   lipgloss.Color("#5f3f00"),
		tokType:     lipgloss.Color("#005f5f"),
		tokFunction: lipgloss.Color("#0000af"),
		tokOperator: lipgloss.Color("#303030"),
		tokLiteral:  lipgloss.Color("#87005f"),
	},
}

// basicLightPalette is for 16-color terminals with a light background, where
// downsampling lightPalette would put green text on a green tint. It keeps the
// terminal's own colors, tints only the changed words and avoids the yellow and
// cyan that vanish on white.
var basicLightPalette = func() palette {
	blue, red, green := lipgloss.Color("4"), lipgloss.Color("1"), lipgloss.Color("2")
	gray, magenta := lipgloss.Color("8"), lipgloss.Color("5")
	none := color.Color(lipgloss.NoColor{})
	p := palette{
		accent: blue, muted: gray, faint: gray, onAccent: lipgloss.Color("15"),
		green: green, red: red, yellow: magenta, cyan: blue, purple: magenta,
		selBg: gray, selBgBlur: none,
		addBg: none, delBg: none,
		addWordBg: green, delWordBg: lipgloss.Color("9"), wordFg: lipgloss.Color("0"),
		gutter:     gray,
		plainDiffs: true,
	}
	for c := tokNone + 1; c < tokCount; c++ {
		p.syntax[c] = none // unused, see plainDiffs
	}
	return p
}()

// The styles the views draw with. applyPalette sets every one of them.
var (
	colSelBg, colSelBgBlur                                               color.Color
	colAccent, colDim, colGreen, colRed, colYellow, colCyan              color.Color
	colAddBg, colDelBg, colAddWordBg, colDelWordBg, colWordFg, colGutter color.Color
	syntaxFg                                                             [tokCount]color.Color

	styleAddLine, styleDelLine, styleAddWord, styleDelWord, styleGutter                       lipgloss.Style
	styleRefHead, styleHeader, styleTab, styleTabOn, styleTabEdge                             lipgloss.Style
	styleKey, styleBadgeGone, styleBadgeMerged, styleBadgeWT, styleDim                        lipgloss.Style
	styleSelected, styleSelectedBlur, styleRule, styleErr, styleInfo, styleBanner, styleGreen lipgloss.Style
	styleRed, styleYellow, styleCyan, styleBold, styleAccent                                  lipgloss.Style
	styleSection, stylePane, stylePaneOn, styleEdge, styleEdgeOn                              lipgloss.Style
	styleBorderTitle                                                                          lipgloss.Style
	styleLineMark                                                                             lipgloss.Style
	styleRefLocal, styleRefRemote, styleRefTag                                                lipgloss.Style
	// Pill chips: the body is filled with the kind's color, the edge is the
	// kind's color on the pane background.
	styleChipHead, styleChipLocal, styleChipRemote, styleChipTag                 lipgloss.Style
	styleChipEdgeHead, styleChipEdgeLocal, styleChipEdgeRemote, styleChipEdgeTag lipgloss.Style
	// Branch state and track pills, same body/edge pairing.
	styleChipGone, styleChipEdgeGone     lipgloss.Style
	styleChipMerged, styleChipEdgeMerged lipgloss.Style
	styleChipWT, styleChipEdgeWT         lipgloss.Style
	styleChipAhead, styleChipEdgeAhead   lipgloss.Style
	styleChipBehind, styleChipEdgeBehind lipgloss.Style
	// Pull request pills, by state.
	stylePRMerged                            lipgloss.Style
	styleChipPROpen, styleChipEdgePROpen     lipgloss.Style
	styleChipPRDraft, styleChipEdgePRDraft   lipgloss.Style
	styleChipPRMerged, styleChipEdgePRMerged lipgloss.Style
	styleChipPRClosed, styleChipEdgePRClosed lipgloss.Style
	// Age buckets: under a day, up to 30 days, older.
	styleAgeNew, styleAgeMid, styleAgeOld lipgloss.Style

	theme components.Theme

	plainDiffs bool
)

// monochrome is set when colors are off: what only a color says then needs a
// second cue.
var monochrome bool

func init() { applyPalette(darkPalette) }

// SetTheme picks the palette: "light" or "dark" force one, anything else goes
// by whether the terminal's background is dark. noColor turns on the cues that
// stand in for color; dropping the colors themselves is the program's color
// profile. basic says the terminal has only 16 colors. It rewrites package variables that drawing reads, so call it only
// before the program starts.
func SetTheme(name string, dark, noColor, basic bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	monochrome = noColor
	if dark {
		applyPalette(darkPalette)
		return
	}
	p := lightPalette
	if basic {
		p = basicLightPalette
	}
	applyPalette(p)
	theme.Input, theme.Area = lightInputStyles(p)
}

// lightInputStyles are the styles of the prompt and the editor on a light
// background. Bubbles draws both for a dark one unless told otherwise, and even
// its light styles use a prompt and cursor too pale to see.
func lightInputStyles(p palette) (*textinput.Styles, *textarea.Styles) {
	in, area := textinput.DefaultLightStyles(), textarea.DefaultLightStyles()
	prompt := lipgloss.NewStyle().Foreground(p.muted)
	in.Focused.Prompt, in.Blurred.Prompt = prompt, prompt
	area.Focused.Prompt, area.Blurred.Prompt = prompt, prompt
	in.Cursor.Color, area.Cursor.Color = p.accent, p.accent
	return &in, &area
}

// laneStyle colors lane i of the log graph. Without colors the graph
// characters say it all.
func laneStyle(i int) lipgloss.Style {
	if monochrome {
		return lipgloss.NewStyle()
	}
	lanes := [...]color.Color{colAccent, colGreen, colYellow, colCyan, colRed}
	return lipgloss.NewStyle().Foreground(lanes[i%len(lanes)])
}

// styledFileIcon is fileIcon in the color of its file type, close to the one
// the language is known by. The glyph alone still tells the types apart.
func styledFileIcon(path string) string {
	glyph := fileIcon(path)
	if glyph == "" {
		return ""
	}
	c := colDim // unknown types, lock files and Makefiles stay quiet
	switch glyph {
	case fileGlyphs[".go"]:
		c = colCyan
	case fileGlyphs[".md"], fileGlyphs[".ts"], fileGlyphs[".py"], fileGlyphs[".css"], fileGlyphs["dockerfile"]:
		c = colAccent
	case fileGlyphs[".js"], fileGlyphs[".json"]:
		c = colYellow
	case fileGlyphs[".rs"], fileGlyphs[".html"], fileGlyphs[".yaml"], fileGlyphs[".toml"]:
		c = colRed
	case fileGlyphs[".sh"]:
		c = colGreen
	}
	return lipgloss.NewStyle().Foreground(c).Render(glyph)
}

// applyPalette rebuilds every color and style from p.
func applyPalette(p palette) {
	colAccent, colDim = p.accent, p.muted
	colGreen, colRed, colYellow, colCyan = p.green, p.red, p.yellow, p.cyan
	colSelBg, colSelBgBlur = p.selBg, p.selBgBlur
	colAddBg, colDelBg = p.addBg, p.delBg
	colAddWordBg, colDelWordBg = p.addWordBg, p.delWordBg
	colWordFg, colGutter = p.wordFg, p.gutter
	syntaxFg, plainDiffs = p.syntax, p.plainDiffs

	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	bold := func(c color.Color) lipgloss.Style { return fg(c).Bold(true) }
	boxed := func(c color.Color) lipgloss.Style {
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(c)
	}

	styleAddLine = fg(colGreen).Background(colAddBg)
	styleDelLine = fg(colRed).Background(colDelBg)
	styleAddWord = bold(colWordFg).Background(colAddWordBg)
	styleDelWord = bold(colWordFg).Background(colDelWordBg)
	styleGutter = fg(colGutter)
	styleRefHead = bold(colAccent)
	styleRefLocal, styleRefRemote, styleRefTag = fg(colGreen), fg(colRed), fg(colYellow)

	chip := func(c color.Color) (body, edge lipgloss.Style) {
		if monochrome {
			return lipgloss.NewStyle(), lipgloss.NewStyle()
		}
		return bold(p.onAccent).Background(c), fg(c)
	}
	styleChipHead, styleChipEdgeHead = chip(colAccent)
	styleChipLocal, styleChipEdgeLocal = chip(colGreen)
	styleChipRemote, styleChipEdgeRemote = chip(colRed)
	styleChipTag, styleChipEdgeTag = chip(colYellow)
	styleChipGone, styleChipEdgeGone = chip(colRed)
	styleChipMerged, styleChipEdgeMerged = chip(colDim)
	styleChipWT, styleChipEdgeWT = chip(colCyan)
	styleChipAhead, styleChipEdgeAhead = chip(colGreen)
	styleChipBehind, styleChipEdgeBehind = chip(colYellow)
	styleChipPROpen, styleChipEdgePROpen = chip(colGreen)
	styleChipPRDraft, styleChipEdgePRDraft = chip(colDim)
	styleChipPRMerged, styleChipEdgePRMerged = chip(p.purple)
	styleChipPRClosed, styleChipEdgePRClosed = chip(colRed)
	stylePRMerged = fg(p.purple)

	styleAgeNew, styleAgeMid, styleAgeOld = lipgloss.NewStyle(), fg(colDim), fg(p.faint)

	styleHeader = bold(colAccent)
	styleTab = fg(colDim)
	styleTabOn = bold(p.onAccent).Background(colAccent)
	styleTabEdge = fg(colAccent)
	styleKey = bold(colAccent)

	styleBadgeGone = fg(colRed)
	styleBadgeMerged = fg(colDim)
	styleBadgeWT = fg(colCyan)
	styleDim = fg(colDim)
	styleRule = fg(p.faint)
	if monochrome {
		// No colors: the focused list keeps Reverse, the other one only bold.
		styleSelected = lipgloss.NewStyle().Bold(true).Reverse(true)
		styleSelectedBlur = lipgloss.NewStyle().Bold(true)
	} else {
		styleSelected = lipgloss.NewStyle().Bold(true).Background(colSelBg)
		styleSelectedBlur = lipgloss.NewStyle().Background(colSelBgBlur)
	}
	styleErr = bold(colRed)
	styleInfo = fg(colGreen)
	styleBanner = bold(p.onAccent).Background(colYellow)
	styleGreen = fg(colGreen)
	styleRed = fg(colRed)
	styleYellow = fg(colYellow)
	styleCyan = fg(colCyan)
	styleBold = lipgloss.NewStyle().Bold(true)
	styleAccent = bold(colAccent)
	styleLineMark = bold(colYellow)
	styleSection = bold(colAccent)

	stylePane = boxed(p.faint)
	stylePaneOn = boxed(colAccent)
	// The top edge of a pane is drawn by hand so the title can sit on it.
	styleEdge = fg(p.faint)
	styleEdgeOn = fg(colAccent)
	styleBorderTitle = lipgloss.NewStyle().Bold(true)

	theme = components.Theme{
		Box:          boxed(colAccent).Padding(1, 2),
		Title:        bold(colAccent),
		Text:         lipgloss.NewStyle(),
		Dim:          styleDim,
		Error:        styleErr,
		Warn:         styleYellow,
		Button:       fg(colDim),
		ButtonActive: bold(colAccent).Reverse(true),
		Danger:       bold(colRed).Reverse(true),
		Section:      sectionRule,
		Frame:        dialogFrame,
	}
}
