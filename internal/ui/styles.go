package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/alexnakagama/branchy/internal/ui/components"
)

// All colors, styles and glyphs live here (see docs/conventions.md).

// iconSet is every glyph the views draw. Each is one cell wide as measured by
// ansi.StringWidth; rows leave a spare space after it for fonts that draw it
// wider.
type iconSet struct {
	branch, remote, current  string
	ahead, behind            string
	clean, stash, worktree   string
	commit, history, deleted string
	search, compare          string
	pillLeft, pillRight      string
}

var (
	nerdIcons = iconSet{
		branch: "\ue725", remote: "\uf0c2", current: "\uf00c",
		ahead: "↑", behind: "↓",
		clean: "\uf058", stash: "\uf01c", worktree: "\uf07b",
		commit: "\uf417", history: "\uf1da", deleted: "\uf1f8",
		search: "\uf002", compare: "\uf0ec",
		pillLeft: "\ue0b6", pillRight: "\ue0b4",
	}
	unicodeIcons = iconSet{
		branch: "○", remote: "◌", current: "●",
		ahead: "↑", behind: "↓",
		clean: "✓", stash: "≡", worktree: "▣",
		commit: "◆", history: "↺", deleted: "✗",
		search: "⌕", compare: "⇄",
		pillLeft: "▐", pillRight: "▌",
	}
	icons = nerdIcons
)

// SetIcons picks the glyph set: "unicode" for terminals without a Nerd Font,
// anything else for the Nerd Font default. Call it before the program starts.
func SetIcons(name string) {
	icons = nerdIcons
	if strings.EqualFold(strings.TrimSpace(name), "unicode") {
		icons = unicodeIcons
	}
}

var (
	colAccent = lipgloss.Color("39")
	colDim    = lipgloss.Color("244")
	colGreen  = lipgloss.Color("42")
	colRed    = lipgloss.Color("203")
	colYellow = lipgloss.Color("220")
	colCyan   = lipgloss.Color("81")

	// Diff panes: a subtle background on added and removed lines, a stronger
	// one on the words that changed, and the line numbers.
	colAddBg     = lipgloss.Color("22")
	colDelBg     = lipgloss.Color("52")
	colAddWordBg = lipgloss.Color("28")
	colDelWordBg = lipgloss.Color("124")
	colWordFg    = lipgloss.Color("231")
	colGutter    = lipgloss.Color("240")

	styleAddLine = lipgloss.NewStyle().Foreground(colGreen).Background(colAddBg)
	styleDelLine = lipgloss.NewStyle().Foreground(colRed).Background(colDelBg)
	styleAddWord = lipgloss.NewStyle().Bold(true).Foreground(colWordFg).Background(colAddWordBg)
	styleDelWord = lipgloss.NewStyle().Bold(true).Foreground(colWordFg).Background(colDelWordBg)
	styleGutter  = lipgloss.NewStyle().Foreground(colGutter)
	styleRefHead = lipgloss.NewStyle().Bold(true).Foreground(colAccent)

	styleHeader  = lipgloss.NewStyle().Bold(true).Foreground(colAccent)
	styleTab     = lipgloss.NewStyle().Foreground(colDim)
	styleTabOn   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(colAccent)
	styleTabEdge = lipgloss.NewStyle().Foreground(colAccent)
	styleKey     = lipgloss.NewStyle().Bold(true).Foreground(colAccent)

	styleBadgeGone   = lipgloss.NewStyle().Foreground(colRed)
	styleBadgeMerged = lipgloss.NewStyle().Foreground(colDim)
	styleBadgeWT     = lipgloss.NewStyle().Foreground(colCyan)
	styleDim         = lipgloss.NewStyle().Foreground(colDim)
	styleSelected    = lipgloss.NewStyle().Bold(true).Reverse(true)
	styleErr         = lipgloss.NewStyle().Foreground(colRed).Bold(true)
	styleInfo        = lipgloss.NewStyle().Foreground(colGreen)
	styleBanner      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("0")).Background(colYellow)
	styleGreen       = lipgloss.NewStyle().Foreground(colGreen)
	styleRed         = lipgloss.NewStyle().Foreground(colRed)
	styleYellow      = lipgloss.NewStyle().Foreground(colYellow)
	styleCyan        = lipgloss.NewStyle().Foreground(colCyan)
	styleBold        = lipgloss.NewStyle().Bold(true)
	styleAccent      = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleSection     = lipgloss.NewStyle().Bold(true).Foreground(colAccent)

	stylePane   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colDim)
	stylePaneOn = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent)
	// The top edge of a pane is drawn by hand so the title can sit on it.
	styleEdge        = lipgloss.NewStyle().Foreground(colDim)
	styleEdgeOn      = lipgloss.NewStyle().Foreground(colAccent)
	styleBorderTitle = lipgloss.NewStyle().Bold(true)

	theme = components.Theme{
		Box:          lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colAccent).Padding(1, 2),
		Title:        lipgloss.NewStyle().Bold(true).Foreground(colAccent),
		Text:         lipgloss.NewStyle(),
		Dim:          styleDim,
		Error:        styleErr,
		Warn:         styleYellow,
		Button:       lipgloss.NewStyle().Foreground(colDim),
		ButtonActive: lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(colAccent),
		Danger:       lipgloss.NewStyle().Bold(true).Reverse(true).Foreground(colRed),
	}
)
