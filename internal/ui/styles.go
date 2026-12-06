package ui

import (
	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/ui/components"
)

// All colors and styles live here (see docs/conventions.md).
var (
	colAccent = lipgloss.Color("39")
	colDim    = lipgloss.Color("244")
	colGreen  = lipgloss.Color("42")
	colRed    = lipgloss.Color("203")
	colYellow = lipgloss.Color("220")
	colCyan   = lipgloss.Color("81")

	styleHeader   = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleTab      = lipgloss.NewStyle().Foreground(colDim)
	styleTabOn    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(colAccent)
	styleDim      = lipgloss.NewStyle().Foreground(colDim)
	styleSelected = lipgloss.NewStyle().Bold(true).Reverse(true)
	styleErr      = lipgloss.NewStyle().Foreground(colRed).Bold(true)
	styleInfo     = lipgloss.NewStyle().Foreground(colGreen)
	styleBanner   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(colYellow)
	styleGreen    = lipgloss.NewStyle().Foreground(colGreen)
	styleRed      = lipgloss.NewStyle().Foreground(colRed)
	styleYellow   = lipgloss.NewStyle().Foreground(colYellow)
	styleCyan     = lipgloss.NewStyle().Foreground(colCyan)
	styleBold     = lipgloss.NewStyle().Bold(true)
	styleAccent   = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleSection  = lipgloss.NewStyle().Bold(true).Foreground(colAccent)

	stylePane   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colDim)
	stylePaneOn = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent)

	theme = components.Theme{
		Box:          lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent).Padding(1, 2),
		Title:        lipgloss.NewStyle().Bold(true).Foreground(colAccent),
		Text:         lipgloss.NewStyle(),
		Dim:          styleDim,
		Error:        styleErr,
		Button:       lipgloss.NewStyle().Foreground(colDim),
		ButtonActive: lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(colAccent),
		Danger:       lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(colRed),
	}
)

// colorizeDiff colors a unified diff line by line.
func colorizeDiff(s string) string {
	lines := splitLines(s)
	for i, l := range lines {
		switch {
		case hasPrefix(l, "+++ ", "--- ", "diff ", "index "):
			lines[i] = styleBold.Render(l)
		case hasPrefix(l, "@@"):
			lines[i] = styleCyan.Render(l)
		case hasPrefix(l, "+"):
			lines[i] = styleGreen.Render(l)
		case hasPrefix(l, "-"):
			lines[i] = styleRed.Render(l)
		}
	}
	return joinLines(lines)
}
