package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/alexnakagama/branchy/internal/git"
)

func TestSanitizeBlock(t *testing.T) {
	got := sanitizeBlock("a\tb\r\nc\x1b[31m\u202Eevil\x00")
	if strings.ContainsAny(got, "\x1b\r\t\x00\u202E") || !strings.Contains(got, "\n") {
		t.Errorf("got %q", got)
	}
}

func TestCapLines(t *testing.T) {
	in := strings.Repeat("x\n", 10)
	if got := capLines(in, 20); got != in {
		t.Error("under the cap must be unchanged")
	}
	if got := capLines(in, 3); strings.Count(got, "\n") != 3 || !strings.HasSuffix(got, "truncated") {
		t.Errorf("got %q", got)
	}
}

func TestErrLine(t *testing.T) {
	got := errLine(errors.New("git switch: error: a\n\tfile1\n\tfile2\nPlease commit\x1b[2J"))
	if strings.ContainsAny(got, "\n\x1b") || strings.Contains(got, "Please") {
		t.Errorf("errLine = %q", got)
	}
	if errLine(nil) != "" {
		t.Error("nil error")
	}
}

func TestColorizeDiffKeepsLines(t *testing.T) {
	in := "diff --git a/x b/x\n@@ -1 +1 @@\n-a\n+b\n c"
	if got := colorizeDiff(in); strings.Count(got, "\n") != strings.Count(in, "\n") {
		t.Error("line count changed")
	}
}

func TestPrepareDetail(t *testing.T) {
	big := strings.Repeat("+line \x1b[31m\n", maxDetailLines*2)
	got, lines := prepareDetail(detailResult{text: big, diff: true})
	if lines != nil {
		t.Error("a diff without a patch must come back as text")
	}
	if strings.Count(got, "\n") > maxDetailLines+1 || strings.Contains(got, "\x1b[31m") {
		t.Errorf("not capped/sanitized: %d newlines", strings.Count(got, "\n"))
	}
}

func TestPrepareDetailKeepsHunkLineIndexes(t *testing.T) {
	d := "diff --git a/f b/f\nindex 1..2 100644\n--- a/f\n+++ b/f\n@@ -1,2 +1,2 @@\n a\r\n-b\x1b[31m\n+c\n"
	p := git.ParsePatch(d)
	text, lines := prepareDetail(detailResult{text: d, diff: true, patch: p})
	if text != "" || len(lines) < 9 {
		t.Fatalf("text=%q lines=%d", text, len(lines))
	}
	if !strings.Contains(lines[p.Hunks[0].Start], "@@") || strings.Contains(strings.Join(lines, ""), "\x1b[31m") {
		t.Errorf("hunk start %d points at %q", p.Hunks[0].Start, lines[p.Hunks[0].Start])
	}
}

func TestColumnsDropOrder(t *testing.T) {
	cols := []col{
		{width: 20, min: 8},
		{width: 6, drop: 1},
		{width: 10, drop: 2},
		{width: 40, min: 10, drop: 3, flex: true},
	}
	for width, want := range map[int][]int{
		100: {20, 6, 10, 58}, // the flex column takes the rest
		60:  {20, 6, 10, 18}, // it only gets what the others leave
		42:  {10, 6, 10, 10}, // the least droppable grows first
		38:  {18, 6, 10, 0},  // dropped first, and the others grow back
		23:  {15, 6, 0, 0},
		10:  {10, 0, 0, 0},
		4:   {8, 0, 0, 0}, // essential columns keep their minimum
	} {
		if got := columns(width, cols); !slices.Equal(got, want) {
			t.Errorf("columns(%d) = %v, want %v", width, got, want)
		}
	}
	if got := columns(30, []col{{width: 0}, {width: 5}}); !slices.Equal(got, []int{0, 5}) {
		t.Errorf("an empty column takes no gap: %v", got)
	}
}

func TestJoinCells(t *testing.T) {
	cols := []col{{width: 6}, {width: 4, right: true}, {width: 3}}
	widths := []int{6, 4, 0}
	for _, tc := range []struct{ a, b, want string }{
		{"ab", "1", "ab         1"},
		{"abcdefgh", "12345", "abcde…  123…"},
		{"分支分支", "x", "分支…      x"}, // wide glyphs never overflow
		{styleGreen.Render("ok"), "", "ok          "},
	} {
		got := ansi.Strip(joinCells(widths, cols, tc.a, tc.b, "dropped"))
		if got != tc.want || ansi.StringWidth(got) != 12 {
			t.Errorf("joinCells(%q, %q) = %q (%d), want %q", tc.a, tc.b, got, ansi.StringWidth(got), tc.want)
		}
	}
}

func TestFitPath(t *testing.T) {
	for _, tc := range []struct {
		path string
		w    int
		want string
	}{
		{"internal/ui/app.go", 40, "internal/ui/app.go"},
		{"internal/ui/app.go", 12, "…l/ui/app.go"},
		{"internal/ui/app.go", 7, "…app.go"},
		{"internal/ui/app.go", 6, "…app.…"},
		{"app/config.yaml", 12, "…config.yaml"}, // not the root config.yaml
		{"日本語/a.go", 7, "…/a.go"},               // a wide rune on the cut
		{"dir/sub/", 40, "dir/sub/"},            // an untracked directory
		{"a.go", 2, "a…"},
	} {
		if got := ansi.Strip(fitPath(tc.path, tc.w)); got != tc.want {
			t.Errorf("fitPath(%q, %d) = %q, want %q", tc.path, tc.w, got, tc.want)
		}
	}
}
