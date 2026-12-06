package ui

import (
	"errors"
	"strings"
	"testing"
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
	got := prepareDetail(big, true)
	if strings.Count(got, "\n") > maxDetailLines+1 || strings.Contains(got, "\x1b[31m") {
		t.Errorf("not capped/sanitized: %d newlines", strings.Count(got, "\n"))
	}
}
