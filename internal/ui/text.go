package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// maxDetailLines caps how much of a diff or patch is kept in the viewport.
const maxDetailLines = 5000

// sanitize makes untrusted text (paths, branch names, commit subjects, git
// stderr) safe to print on one line: control characters and bidirectional
// overrides can't inject escape sequences or spoof what the user reads.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), isBidi(r):
			return '?'
		}
		return r
	}, s)
}

// sanitizeBlock is sanitize for multi-line text: newlines are kept, tabs are
// expanded, carriage returns are dropped.
func sanitizeBlock(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case unicode.IsControl(r), isBidi(r):
			return '?'
		}
		return r
	}, s)
}

func isBidi(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C
}

// capLines keeps at most n lines and says so when it drops the rest.
func capLines(s string, n int) string {
	lines := strings.SplitN(s, "\n", n+1)
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[:n], "\n") + "\n… output truncated"
}

// fit truncates a possibly styled string to w terminal cells.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}
