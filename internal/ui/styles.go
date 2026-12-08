package ui

import "strings"

// The glyphs, the token classes and the startup switches. Colors and styles are
// in theme.go (see docs/conventions.md).

// iconSet is every glyph the views draw. Each is one cell wide as measured by
// ansi.StringWidth; rows leave a spare space after it for fonts that draw it
// wider.
type iconSet struct {
	branch, remote, current  string
	ahead, behind            string
	clean, stash, worktree   string
	commit, history, deleted string
	search, compare, focus   string
	tag                      string
	pillLeft, pillRight      string
}

var (
	nerdIcons = iconSet{
		branch: "\ue725", remote: "\uf0c2", current: "\uf00c",
		ahead: "↑", behind: "↓",
		clean: "\uf058", stash: "\uf01c", worktree: "\uf07b",
		commit: "\uf417", history: "\uf1da", deleted: "\uf1f8",
		search: "\uf002", compare: "\uf0ec", focus: "▸",
		pillLeft: "\ue0b6", pillRight: "\ue0b4",
		tag: "\uf02b",
	}
	unicodeIcons = iconSet{
		branch: "○", remote: "◌", current: "●",
		ahead: "↑", behind: "↓",
		clean: "✓", stash: "≡", worktree: "▣",
		commit: "◆", history: "↺", deleted: "✗",
		search: "⌕", compare: "⇄", focus: "▸",
		pillLeft: "▐", pillRight: "▌",
		tag: "◇",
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

// tokClass is the kind of a code token in a diff pane, for its color.
type tokClass uint8

const (
	tokNone tokClass = iota // plain text, in the color of its line
	tokKeyword
	tokString
	tokComment
	tokNumber
	tokType
	tokFunction
	tokOperator
	tokLiteral
	tokCount // how many classes there are
)

var syntaxOn = true

// SetSyntax turns syntax highlighting off for "off", "0", "false" or "no";
// anything else leaves it on. Call it before the program starts.
func SetSyntax(name string) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "off", "0", "false", "no":
		syntaxOn = false
	default:
		syntaxOn = true
	}
}
