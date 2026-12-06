package ui

import (
	"errors"
	"strings"
	"testing"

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
