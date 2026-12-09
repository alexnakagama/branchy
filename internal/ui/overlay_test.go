package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestOverlayExactSizeAndCenter(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, false, false)
	base := dimmed(strings.TrimRight(strings.Repeat(strings.Repeat("a", 20)+"\n", 7), "\n"))
	got := overlay(base, "┌──┐\n│hi│\n└──┘", 20, 7)
	lines := strings.Split(got, "\n")
	if len(lines) != 7 {
		t.Fatalf("height = %d", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 20 {
			t.Errorf("line %d width = %d", i, w)
		}
	}
	if p := ansi.Strip(lines[3]); !strings.Contains(p, "│hi│") || !strings.HasPrefix(p, "aaaaaaaa") {
		t.Errorf("box not centered over base: %q", p)
	}
}

func TestOverlayWideBaseStaysAligned(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, false, false)
	base := strings.Repeat("漢字x"+strings.Repeat(".", 14)+"\n", 5) + "end"
	got := overlay(dimmed(base), "[]", 20, 6)
	for i, l := range strings.Split(got, "\n") {
		if w := ansi.StringWidth(l); w != 20 {
			t.Errorf("line %d width = %d: %q", i, w, ansi.Strip(l))
		}
	}
}

func TestOverlayMonochromeShadowAndReadableBase(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, true, false)
	if d := dimmed("\x1b[31mred\x1b[0m"); d != "red" {
		t.Errorf("monochrome dimmed = %q", d)
	}
	got := overlay("....................\n....................\n....................\n....................\n....................",
		"+--+\n|hi|\n+--+", 20, 5)
	if !strings.Contains(got, "▐") || !strings.Contains(got, "▄") {
		t.Errorf("no shadow:\n%s", got)
	}
	if !strings.Contains(got, "....") {
		t.Errorf("base lost:\n%s", got)
	}
}

func TestOverlayOversizedBoxIsCropped(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, false, false)
	got := overlay("ab\ncd", strings.Repeat("x", 30)+"\n"+strings.Repeat("y", 30)+"\nz", 10, 2)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || ansi.StringWidth(lines[0]) != 10 {
		t.Errorf("not cropped to 10x2: %q", got)
	}
}
