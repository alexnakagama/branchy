package ui

import (
	"path/filepath"
	"strings"
)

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
	// The CI checks of a pull request.
	checkPass, checkFail, checkPending string
	lineMark                           string // gutter of a selected diff line
	pillLeft, pillRight                string
	// files says the set has file-type icons (fileIcon). The unicode set has
	// none, so its rows show no icon column.
	files bool
}

var (
	nerdIcons = iconSet{
		branch: "\ue725", remote: "\uf0c2", current: "\uf00c",
		ahead: "↑", behind: "↓",
		clean: "\uf058", stash: "\uf01c", worktree: "\uf07b",
		commit: "\uf417", history: "\uf1da", deleted: "\uf1f8",
		search: "\uf002", compare: "\uf0ec", focus: "▸",
		pillLeft: "\ue0b6", pillRight: "\ue0b4",
		checkPass: "✓", checkFail: "✗", checkPending: "●",
		tag: "\uf02b", files: true, lineMark: "┃",
	}
	unicodeIcons = iconSet{
		branch: "○", remote: "◌", current: "●",
		ahead: "↑", behind: "↓",
		clean: "✓", stash: "≡", worktree: "▣",
		commit: "◆", history: "↺", deleted: "✗",
		search: "⌕", compare: "⇄", focus: "▸",
		pillLeft: "▐", pillRight: "▌",
		checkPass: "✓", checkFail: "✗", checkPending: "●",
		tag: "◇", lineMark: "┃",
	}
	icons = nerdIcons
)

// fileGlyphs are the Nerd Font icons by lowercased extension, and by base name
// for files that have none.
var fileGlyphs = map[string]string{
	".go": "\ue627", ".md": "\ue73e", ".json": "\ue60b",
	".yaml": "\ue6a8", ".yml": "\ue6a8", ".toml": "\ue6b2",
	".js": "\ue74e", ".ts": "\ue628", ".py": "\ue606", ".rs": "\ue7a8",
	".sh": "\uf489", ".html": "\ue736", ".css": "\ue749", ".lock": "\uf023",
	"makefile": "\ue779", "dockerfile": "\uf308",
}

const genericFileGlyph = "\uf15b"

// fileIcon is the icon for a path, or "" when the icon set has none.
func fileIcon(path string) string {
	if !icons.files {
		return ""
	}
	base := strings.ToLower(filepath.Base(path))
	if g, ok := fileGlyphs[base]; ok {
		return g
	}
	if g, ok := fileGlyphs[filepath.Ext(base)]; ok {
		return g
	}
	return genericFileGlyph
}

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

// diffMode says how diff panes are drawn.
type diffMode int

const (
	diffAuto    diffMode = iota // side by side when the pane is wide enough
	diffUnified                 // always unified
	diffSplit                   // side by side wherever it fits
)

var diffDefault = diffAuto

// SetDiff picks the mode diff panes start in: "split" or "unified"; anything
// else means auto. Call it before the program starts.
func SetDiff(name string) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "split":
		diffDefault = diffSplit
	case "unified":
		diffDefault = diffUnified
	default:
		diffDefault = diffAuto
	}
}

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
