package main

import (
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
)

// themeEnv reads the values of BRANCHY_THEME and NO_COLOR: the theme asked for,
// whether the terminal has to be asked for its background, and whether colors
// are off. Any non-empty NO_COLOR turns them off (https://no-color.org).
func themeEnv(theme, noColor string) (name string, query, mono bool) {
	name = strings.ToLower(strings.TrimSpace(theme))
	return name, name != "dark" && name != "light", noColor != ""
}

// darkBackground asks the terminal whether its background is dark. It reads the
// reply from stdin, so it must run before the program starts. Without a
// terminal, or without an answer, it says dark.
func darkBackground() bool {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return true
	}
	return lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
}
