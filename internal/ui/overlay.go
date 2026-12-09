package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Dialogs (modal, palette, help) are drawn as a layer over the panes, which
// stay visible but dimmed, so the user keeps their place.

// dimmed is s without its colors, drawn faint. Without colors it is only
// stripped: faint text would be no different from the rest.
func dimmed(s string) string {
	lines := splitLines(ansi.Strip(s))
	if !monochrome {
		for i, l := range lines {
			lines[i] = styleDim.Render(l)
		}
	}
	return joinLines(lines)
}

// overlay puts box in the middle of base and returns exactly w×h cells.
// Without colors the box gets a drop shadow one cell right and one down.
func overlay(base, box string, w, h int) string {
	bw, bh := lipgloss.Width(box), lipgloss.Height(box)
	x, y := max((w-bw)/2, 0), max((h-bh)/2, 0)
	layers := []*lipgloss.Layer{lipgloss.NewLayer(box).X(x).Y(y).Z(2)}
	if monochrome && x+bw < w && y+bh < h {
		// Two thin layers, so the shadow covers only its own cells.
		layers = append(layers,
			lipgloss.NewLayer(strings.TrimSuffix(strings.Repeat("▐\n", bh-1), "\n")).X(x+bw).Y(y+1).Z(1),
			lipgloss.NewLayer(strings.Repeat("▄", bw)).X(x+1).Y(y+bh).Z(1))
	}
	out := splitLines(lipgloss.NewCompositor(append([]*lipgloss.Layer{lipgloss.NewLayer(base)}, layers...)...).Render())
	for i, l := range out {
		out[i] = padTo(fit(l, w), w)
	}
	for len(out) < h {
		out = append(out, strings.Repeat(" ", w))
	}
	return joinLines(out[:h])
}
