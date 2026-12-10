package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestWordDiff(t *testing.T) {
	marked := func(s string, spans []span) []string {
		var out []string
		for _, sp := range spans {
			out = append(out, s[sp.start:sp.end])
		}
		return out
	}
	for _, tc := range []struct {
		name, a, b   string
		wantA, wantB []string
	}{
		{"rename inside a line", "x := oldName(a, b)", "x := newName(a, b)", []string{"oldName"}, []string{"newName"}},
		{"insertion", "f(a)", "f(a, b)", nil, []string{", b"}},
		{"all new line", "return nil", "panic(err)", nil, nil},
		{"only spaces shared", "a b c", "d e f", nil, nil},
		{"unicode", "olá mundo grande aqui", "olá 世界 grande aqui", []string{"mundo"}, []string{"世界"}},
		{"equal", "same line", "same line", nil, nil},
		{"empty", "", "", nil, nil},
		{"token cap", strings.Repeat("a.", 150), strings.Repeat("a.", 149) + "b.", nil, nil},
	} {
		a, b := wordDiff(tc.a, tc.b)
		if got := marked(tc.a, a); !slices.Equal(got, tc.wantA) {
			t.Errorf("%s: old marks %q, want %q", tc.name, got, tc.wantA)
		}
		if got := marked(tc.b, b); !slices.Equal(got, tc.wantB) {
			t.Errorf("%s: new marks %q, want %q", tc.name, got, tc.wantB)
		}
	}
	if _, ok := tokenize(strings.Repeat(".", maxDiffTokens)); !ok {
		t.Error("the cap itself is allowed")
	}
	if _, ok := tokenize(strings.Repeat(".", maxDiffTokens+1)); ok {
		t.Error("over the cap")
	}
}

const modifyDiff = `diff --git a/app.go b/app.go
index 1111111..2222222 100644
--- a/app.go
+++ b/app.go
@@ -9,3 +9,3 @@ func main() {
 keep
-x := oldName(1)
+x := newName(1)
 tail
`

func stripped(rows []string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = ansi.Strip(r)
	}
	return out
}

// checkRowOf asserts that rowOf is complete, ordered and that every line that
// is not a file header is shown by the row it maps to.
func checkRowOf(t *testing.T, text string, rows []string, rowOf []int) {
	t.Helper()
	src := splitLines(text)
	if len(rowOf) != len(src) {
		t.Fatalf("rowOf has %d entries for %d lines", len(rowOf), len(src))
	}
	plain := stripped(rows)
	inHeader := false
	for i, l := range src {
		r := rowOf[i]
		if r < 0 || r >= len(rows) || (i > 0 && r < rowOf[i-1]) {
			t.Fatalf("line %d %q maps to row %d of %d", i, l, r, len(rows))
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			inHeader = true
		case strings.HasPrefix(l, "@@"):
			inHeader = false
		case inHeader && hasPrefix(l, headerPrefixes...):
			if r != rowOf[i-1] {
				t.Errorf("header line %q must share the bar row", l)
			}
			continue
		default:
			inHeader = false
		}
		if !inHeader && !strings.Contains(plain[r], strings.TrimRight(l, " ")) {
			t.Errorf("line %d %q maps to row %q", i, l, plain[r])
		}
	}
}

func TestRenderDiff(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     []string // substrings of the stripped rows, in order
	}{
		{"modify", modifyDiff, []string{"M  app.go  +1 −1", "@@ -9,3 +9,3 @@", "keep", "-x := oldName(1)", "+x := newName(1)", "tail"}},
		{"rename", "diff --git a/old.go b/new.go\nsimilarity index 100%\nrename from old.go\nrename to new.go\n",
			[]string{"R  old.go → new.go"}},
		{"new", "diff --git a/n b/n\nnew file mode 100755\nindex 0000000..1111111\n--- /dev/null\n+++ b/n\n@@ -0,0 +1 @@\n+hi\n",
			[]string{"A  n  executable  +1 −0", "+hi"}},
		{"deleted", "diff --git a/d b/d\ndeleted file mode 100644\nindex 1111111..0000000\n--- a/d\n+++ /dev/null\n@@ -1 +0,0 @@\n-bye\n",
			[]string{"D  d  +0 −1", "-bye"}},
		{"binary", "diff --git a/i.png b/i.png\nnew file mode 100644\nindex 0000000..1111111\nBinary files /dev/null and b/i.png differ\n",
			[]string{"A  i.png  bin"}},
		{"mode only", "diff --git a/run b b/run b\nold mode 100644\nnew mode 100755\n", []string{"M  run b  now executable"}},
		{"symlink", "diff --git a/l b/l\nindex 1..2 120000\n--- a/l\n+++ b/l\n@@ -1 +1 @@\n-a\n+b\n", []string{"M  l  symlink  +1 −1"}},
		{"quoted path", "diff --git \"a/\\303\\251.txt\" \"b/\\303\\251.txt\"\nnew file mode 100644\n--- /dev/null\n+++ \"b/\\303\\251.txt\"\n@@ -0,0 +1 @@\n+x\n",
			[]string{"A  é.txt  +1 −0", "+x"}},
		{"path with a space", "diff --git a/s p b/s p\nindex 1..2 100644\n--- a/s p    \n+++ b/s p    \n@@ -1 +1 @@\n-a\n+b\n",
			[]string{"M  s p  +1 −1"}},
		{"two files", modifyDiff + "diff --git a/b b/b\nindex 1..2 100644\n--- a/b\n+++ b/b\n@@ -1 +1,2 @@\n one\n+two\n",
			[]string{"M  app.go  +1 −1", "M  b  +1 −0", "+two"}},
		{"no newline", "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1 +1 @@\n-a\n\\ No newline at end of file\n+b\n\\ No newline at end of file\n",
			[]string{"M  f  +1 −1", "-a", "\\ No newline", "+b", "\\ No newline"}},
		{"content that looks like a header", "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1,2 +1,2 @@\n--- a/x\n+++ b/x\n diff --git a/y b/y\n",
			[]string{"M  f  +1 −1", "--- a/x", "+++ b/x", "diff --git a/y b/y"}},
		{"combined", "diff --cc f\nindex 1,2..3\n--- a/f\n+++ b/f\n@@@ -1,1 -1,1 +1,1 @@@\n- a\n -b\n++c\n",
			[]string{"diff --cc f", "@@@ -1,1 -1,1 +1,1 @@@", "++c"}},
		{"stat block before the diff", " app.go | 2 +-\n 1 file changed\n\n" + modifyDiff,
			[]string{"app.go | 2 +-", "1 file changed", "M  app.go", "+x := newName(1)"}},
		{"stash untracked files", modifyDiff + "\nUntracked files (1):\n  u.txt\n",
			[]string{"M  app.go", "Untracked files (1):", "u.txt"}},
		{"truncated", "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1,9 +1,9 @@\n+a\n" + truncatedLine,
			[]string{"M  f  +1 −0…", "+a", "output truncated"}},
		{"not a diff", "just text\n", []string{"just text"}},
	} {
		rows, rowOf := renderDiff(tc.in, 100, false)
		checkRowOf(t, tc.in, rows, rowOf)
		all := strings.Join(stripped(rows), "\n")
		rest := all
		for _, w := range tc.want {
			i := strings.Index(rest, w)
			if i < 0 {
				t.Errorf("%s: missing %q (in order) in:\n%s", tc.name, w, all)
				break
			}
			rest = rest[i+len(w):]
		}
		for _, header := range []string{"index ", "+++ b/app", "rename from", "Binary files"} {
			if tc.name != "combined" && strings.Contains(all, header) {
				t.Errorf("%s: header line not collapsed:\n%s", tc.name, all)
			}
		}
	}
}

func TestRenderDiffGutter(t *testing.T) {
	if gutterMode(80) != gutterBoth || gutterMode(79) != gutterNew || gutterMode(50) != gutterNew || gutterMode(49) != gutterNone {
		t.Error("gutter buckets")
	}
	for width, want := range map[int][]string{
		80: {"  9   9  keep", " 10     -x := oldName(1)", "     10 +x := newName(1)", " 11  11  tail"},
		50: {"  9  keep", "    -x := oldName(1)", " 10 +x := newName(1)", " 11  tail"},
		40: {" keep", "-x := oldName(1)", "+x := newName(1)", " tail"},
	} {
		rows, _ := renderDiff(modifyDiff, width, false)
		got := stripped(rows)[2:6]
		for i := range want {
			if strings.TrimRight(got[i], " ") != want[i] {
				t.Errorf("width %d row %d = %q, want %q", width, i, got[i], want[i])
			}
		}
		// The tint of a changed line reaches the edge of the pane.
		for _, i := range []int{3, 4} {
			if n := ansi.StringWidth(rows[i]); n != width {
				t.Errorf("width %d: tinted row is %d cells", width, n)
			}
		}
	}
}

func TestRenderDiffFitsWidth(t *testing.T) {
	long := strings.Repeat("宽 word ", 100)
	in := fmt.Sprintf("diff --git a/%[1]s b/%[1]s\n--- a/f\n+++ b/%[1]s\n@@ -1,2 +1,2 @@ %[2]s\n %[2]s\n-%[2]sx\n+%[2]sy\n", strings.Repeat("dir/", 60)+"f", long)
	for _, width := range []int{1, 2, 7, 20, 49, 50, 80, 121} {
		rows, rowOf := renderDiff(in, width, false)
		if len(rowOf) != len(splitLines(in)) {
			t.Fatal("rowOf")
		}
		for _, r := range rows {
			// Below the gutter's own width only the marker is guaranteed.
			if n := ansi.StringWidth(r); n > width && width >= 20 {
				t.Errorf("width %d: %d cells: %q", width, n, ansi.Strip(r))
			}
		}
	}
}

func TestRenderDiffHighlightsWords(t *testing.T) {
	rows, _ := renderDiff(modifyDiff, 60, false)
	word := newPainter(styleAddWord)
	if !strings.Contains(rows[4], word.open+"newName"+word.close) {
		t.Errorf("added word not highlighted: %q", rows[4])
	}
	word = newPainter(styleDelWord)
	if !strings.Contains(rows[3], word.open+"oldName"+word.close) {
		t.Errorf("removed word not highlighted: %q", rows[3])
	}
}

const syntaxDiff = `diff --git a/app.go b/app.go
--- a/app.go
+++ b/app.go
@@ -1,2 +1,2 @@
 func main() {
-func oldName() { return }
+func newName() { return }
`

func TestRenderDiffSyntax(t *testing.T) {
	prev := syntaxOn
	t.Cleanup(func() { syntaxOn = prev })

	syntaxOn = true
	rows, _ := renderDiff(syntaxDiff, 60, false)
	keyword := func(base lipgloss.Style) string {
		p := newPainter(base.Foreground(syntaxFg[tokKeyword]))
		return p.open + "func" + p.close
	}
	for i, want := range map[int]string{
		2: keyword(lipgloss.NewStyle()),
		3: keyword(styleDelLine),
		4: keyword(styleAddLine),
	} {
		if !strings.Contains(rows[i], want) {
			t.Errorf("row %d: no keyword color: %q", i, rows[i])
		}
	}
	word := newPainter(styleAddWord)
	if !strings.Contains(rows[4], word.open+"newName"+word.close) {
		t.Errorf("a changed word must win over its token color: %q", rows[4])
	}

	syntaxOn = false
	plain, _ := renderDiff(syntaxDiff, 60, false)
	if !slices.Equal(stripped(rows), stripped(plain)) {
		t.Errorf("colors changed the text:\n%q\n%q", stripped(rows), stripped(plain))
	}
	// Off, a line is drawn as without any lexer: tint and changed words only.
	line, add := newPainter(styleAddLine), newPainter(styleAddWord)
	var sb strings.Builder
	line.paint(&sb, "+func ")
	add.paint(&sb, "newName")
	text := "+func newName() { return }"
	line.paint(&sb, "() { return }"+strings.Repeat(" ", 60-4-len(text)))
	if !strings.HasSuffix(plain[4], sb.String()) {
		t.Errorf("off: row = %q, want suffix %q", plain[4], sb.String())
	}
	if !strings.HasSuffix(plain[2], " func main() {") {
		t.Errorf("off: context row = %q", plain[2])
	}
}

// A line cut inside a token or a changed word still ends with its marker, and
// colors never change what a row says or how wide it is.
func TestRenderDiffSyntaxCut(t *testing.T) {
	prev := syntaxOn
	t.Cleanup(func() { syntaxOn = prev })
	in := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,2 +1,2 @@\n " +
		`s := "世界世界世界世界世界" // 宽宽宽宽` + "\n-x := \"aaaaaaaaaaaaaaaaaaaaaaaa\"\n+x := \"bbbbbbbbbbbbbbbbbbbbbbbb\"\n"
	for width := 1; width <= 60; width++ {
		syntaxOn = true
		on, _ := renderDiff(in, width, false)
		syntaxOn = false
		off, _ := renderDiff(in, width, false)
		if !slices.Equal(stripped(on), stripped(off)) {
			t.Fatalf("width %d:\n%q\n%q", width, stripped(on), stripped(off))
		}
	}
}

// A quoted path can hold control characters that only appear once unquoted.
func TestRenderDiffSanitizesQuotedPaths(t *testing.T) {
	in := "diff --git \"a/x\\033]0;t\\007\\342\\200\\256\\ny\" \"b/x\\033]0;t\\007\\342\\200\\256\\ny\"\nold mode 100644\nnew mode 100755\n"
	rows, _ := renderDiff(in, 80, false)
	if got := ansi.Strip(rows[0]); strings.ContainsAny(got, "\x1b\x07\n‮") || !strings.Contains(got, "x?]0;t??") {
		t.Errorf("bar = %q", got)
	}
	if strings.Contains(rows[0], "\x1b]0;") {
		t.Errorf("escape sequence in %q", rows[0])
	}
}

func FuzzRenderDiff(f *testing.F) {
	f.Add(modifyDiff, 80)
	f.Add("diff --git \"\n@@ -999999999,1 +1 @@\n-\n+", 3)
	f.Add("diff --git a/ b/\n--- \n+++ \"\n@@ -1 +1 @@\n", 50)
	f.Add(syntaxDiff, 20)
	f.Fuzz(func(t *testing.T, in string, width int) {
		in = sanitizeBlock(in)
		rows, rowOf := renderDiff(in, width%300, false)
		if len(rowOf) != len(splitLines(in)) {
			t.Fatalf("rowOf %d", len(rowOf))
		}
		for i, r := range rowOf {
			if r < 0 || r >= len(rows) || (i > 0 && r < rowOf[i-1]) {
				t.Fatalf("line %d maps to row %d of %d", i, r, len(rows))
			}
		}
		for _, r := range rows {
			if strings.Contains(r, "\n") {
				t.Fatalf("row with a newline: %q", r)
			}
		}
	})
}

// benchDiff is a diff at the display cap, every line of which is half of a changed pair.
func benchDiff(path, line string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "diff --git a/%[1]s b/%[1]s\n--- a/%[1]s\n+++ b/%[1]s\n", path)
	for h := range maxDetailLines / 21 {
		fmt.Fprintf(&sb, "@@ -%d,10 +%d,10 @@\n", h*30+1, h*30+1)
		for i := range 10 {
			fmt.Fprintf(&sb, "-%s old%d\n", line, i)
		}
		for i := range 10 {
			fmt.Fprintf(&sb, "+%s new%d\n", line, i)
		}
	}
	return sb.String()
}

func BenchmarkRenderDiff(b *testing.B) {
	prev := syntaxOn
	b.Cleanup(func() { syntaxOn = prev })
	const code = "\tvalue, err := repository.Lookup(ctx, key) // comment"
	for _, bc := range []struct {
		name, path, line string
		syntax           bool
	}{
		{"code", "f", code, false},
		{"worst", "f", "x " + strings.Repeat("a.", 97), false},
		{"go/off", "f.go", code, false},
		{"go/on", "f.go", code, true},
	} {
		in := sanitizeBlock(benchDiff(bc.path, bc.line))
		b.Run(bc.name, func(b *testing.B) {
			syntaxOn = bc.syntax
			for b.Loop() {
				renderDiff(in, 120, false)
			}
		})
	}
}

func TestRenderDiffNarrowBar(t *testing.T) {
	rename := "diff --git a/internal/ui/old_name.go b/internal/ui/new_name.go\nsimilarity index 100%\nrename from internal/ui/old_name.go\nrename to internal/ui/new_name.go\n"
	mode := "diff --git a/internal/ui/some_long_name.go b/internal/ui/some_long_name.go\nold mode 100644\nnew mode 100755\n--- a/internal/ui/some_long_name.go\n+++ b/internal/ui/some_long_name.go\n@@ -1 +1 @@\n-a\n+b\n"
	for _, width := range []int{29, 40, 120} {
		rows, _ := renderDiff(rename, width, false)
		got := ansi.Strip(rows[0])
		if ansi.StringWidth(got) > width || !strings.Contains(got, "old_") || !strings.Contains(got, "new_") {
			t.Errorf("width %d: rename bar %q", width, got)
		}
		rows, _ = renderDiff(mode, width, false)
		got = ansi.Strip(rows[0])
		if ansi.StringWidth(got) > width || !strings.Contains(got, "now executable") {
			t.Errorf("width %d: mode bar %q", width, got)
		}
	}
}

func TestRenderDiffKeepsTrailingSpacesInNames(t *testing.T) {
	rows, _ := renderDiff("diff --git a/notes  b/notes\nrename from notes \nrename to notes\n", 0, false)
	if got := ansi.Strip(rows[0]); got != "R  notes  → notes" {
		t.Errorf("bar = %q", got)
	}
}

// Without color the sign is all that tells added from removed lines.
func TestRenderDiffKeepsSignsWithoutColor(t *testing.T) {
	restoreTheme(t)
	SetTheme("dark", true, true, false)
	diff := "diff --git a/f.go b/f.go\n--- a/f.go\n+++ b/f.go\n@@ -1,2 +1,2 @@\n same\n-old := 1\n+new := 2"
	for _, width := range []int{30, 60, 100} {
		rows, rowOf := renderDiff(diff, width, false)
		for line, want := range map[int]string{5: "-old := 1", 6: "+new := 2"} {
			if got := ansi.Strip(rows[rowOf[line]]); !strings.Contains(got, want) {
				t.Errorf("width %d: row %q does not show %q", width, got, want)
			}
		}
	}
}

func TestColorStat(t *testing.T) {
	g, r, c := styleGreen.Render, styleRed.Render, styleCyan.Render
	for in, want := range map[string]string{
		" a.go | 5 +++--":         " a.go | 5 " + g("+++") + r("--"),
		" a b.go   |  1 +":        " a b.go   |  1 " + g("+"),
		" a.go | 2 --":            " a.go | 2 " + r("--"),
		" run.sh | 0":             " run.sh | 0",
		" img | Bin 0 -> 9 bytes": " img | Bin 0 -> 9 bytes",
		" 2 files changed, 3 insertions(+), 1 deletion(-)": c(" 2 files changed") + ", " + g("3 insertions(+)") + ", " + r("1 deletion(-)"),
		" 1 file changed, 4 deletions(-)":                  c(" 1 file changed") + ", " + r("4 deletions(-)"),
		" 1 file changed, 1 insertion(+)":                  c(" 1 file changed") + ", " + g("1 insertion(+)"),
		"    a | b":                                        "    a | b",
	} {
		if got := colorStat(in); got != want {
			t.Errorf("colorStat(%q) = %q, want %q", in, got, want)
		}
	}
}
