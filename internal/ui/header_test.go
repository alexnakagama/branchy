package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Every column of a tab's label must map to that tab, in both header layouts.
func TestHeaderTabAt(t *testing.T) {
	names := []string{"Branches", "Status", "Log", "Stash", "Reflog", "Worktrees", "Tags"}
	for _, width := range []int{120, minWidth} {
		for active := range names {
			a := New(t.TempDir())
			a.width, a.height, a.view = width, 30, viewID(active)
			line := ansi.Strip(a.header())
			compact := lipgloss.Width(a.headerLine(false)) > width
			for i, name := range names {
				label := name
				if compact && i != active {
					label = string(rune('1' + i))
				}
				at := strings.Index(line, label)
				if at < 0 {
					t.Fatalf("width %d: %q not in %q", width, label, line)
				}
				start := ansi.StringWidth(line[:at])
				for x := start; x < start+ansi.StringWidth(label); x++ {
					if v, ok := a.tabAt(x); !ok || v != viewID(i) {
						t.Errorf("width %d active %d: tabAt(%d) = %d,%v, want %d", width, active, x, v, ok, i)
					}
				}
			}
			for _, x := range []int{-1, 0, ansi.StringWidth("branchy "), width, width + 5} {
				// the first tab starts right after the name
				v, ok := a.tabAt(x)
				if first := x == ansi.StringWidth("branchy "); ok != first || ok && v != viewBranches {
					t.Errorf("width %d: tabAt(%d) = %d,%v", width, x, v, ok)
				}
			}
		}
	}
}
