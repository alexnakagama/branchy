package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const hdr = "diff --git a/f.txt b/f.txt\nindex 1111111..2222222 100644\n--- a/f.txt\n+++ b/f.txt\n"

func TestParsePatchOneHunk(t *testing.T) {
	d := hdr + "@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n"
	p := ParsePatch(d)
	if !p.Plain || len(p.Hunks) != 1 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	h := p.Hunks[0]
	if h.OldStart != 1 || h.OldLines != 3 || h.NewStart != 1 || h.NewLines != 3 || h.Start != 4 || len(h.Lines) != 5 {
		t.Errorf("hunk = %+v", h)
	}
	if got := p.One(0); got != d {
		t.Errorf("One(0) = %q, want %q", got, d)
	}
	if p.One(1) != "" || p.One(-1) != "" {
		t.Error("One out of range must be empty")
	}
}

func TestParsePatchSeveralHunks(t *testing.T) {
	d := hdr + "@@ -1,2 +1,2 @@\n-a\n+A\n b\n@@ -10 +10,2 @@\n x\n+y\n@@ -20,2 +21 @@\n-p\n q\n"
	p := ParsePatch(d)
	if !p.Plain || len(p.Hunks) != 3 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	// omitted counts mean 1
	if h := p.Hunks[1]; h.OldStart != 10 || h.OldLines != 1 || h.NewLines != 2 || h.Start != 8 {
		t.Errorf("hunk 2 = %+v", h)
	}
	if h := p.Hunks[2]; h.NewStart != 21 || h.NewLines != 1 {
		t.Errorf("hunk 3 = %+v", h)
	}
	want := hdr + "@@ -10 +10,2 @@\n x\n+y\n"
	if got := p.One(1); got != want {
		t.Errorf("One(1) = %q, want %q", got, want)
	}
}

func TestParsePatchNoNewlineMarker(t *testing.T) {
	d := hdr + "@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+B\n\\ No newline at end of file\n"
	p := ParsePatch(d)
	if !p.Plain || len(p.Hunks) != 1 {
		t.Fatalf("plain=%v reason=%q", p.Plain, p.Reason)
	}
	if n := len(p.Hunks[0].Lines); n != 6 {
		t.Errorf("lines = %d, want 6 (marker lines stay attached)", n)
	}
	if p.One(0) != d {
		t.Errorf("One(0) changed the text: %q", p.One(0))
	}
}

func TestParsePatchBlankContextLine(t *testing.T) {
	// diff.suppressBlankEmpty prints a blank context line as an empty line.
	d := hdr + "@@ -1,3 +1,3 @@\n a\n\n-c\n+C\n"
	p := ParsePatch(d)
	if !p.Plain || len(p.Hunks) != 1 || len(p.Hunks[0].Lines) != 5 {
		t.Fatalf("plain=%v reason=%q hunks=%+v", p.Plain, p.Reason, p.Hunks)
	}
	if p.One(0) != d {
		t.Error("blank line must be kept as is")
	}
}

func TestParsePatchCRLF(t *testing.T) {
	d := hdr + "@@ -1,2 +1,2 @@\n a\r\n-b\r\n+B\r\n"
	p := ParsePatch(d)
	if !p.Plain || len(p.Hunks) != 1 {
		t.Fatalf("plain=%v reason=%q", p.Plain, p.Reason)
	}
	if p.One(0) != d {
		t.Errorf("CR bytes must survive: %q", p.One(0))
	}
}

func TestParsePatchContentLooksLikeStructure(t *testing.T) {
	// Removed/added lines that read like headers must stay inside the hunk.
	d := hdr + "@@ -1,3 +1,3 @@\n-diff --git a/x b/x\n--- a/x\n+++ b/x\n-@@ -1 +1 @@\n+ok\n+fine\n"
	p := ParsePatch(d)
	if !p.Plain || len(p.Hunks) != 1 {
		t.Fatalf("plain=%v reason=%q hunks=%d", p.Plain, p.Reason, len(p.Hunks))
	}
	if len(p.Hunks[0].Lines) != 7 {
		t.Errorf("lines = %d", len(p.Hunks[0].Lines))
	}
}

func TestParsePatchQuotedAndUnicodePath(t *testing.T) {
	d := "diff --git \"a/caf\\303\\251 \\\"x\\\".txt\" \"b/caf\\303\\251 \\\"x\\\".txt\"\nindex 1..2 100644\n--- \"a/caf\\303\\251 \\\"x\\\".txt\"\n+++ \"b/caf\\303\\251 \\\"x\\\".txt\"\n@@ -1 +1 @@\n-a\n+b\n"
	p := ParsePatch(d)
	if !p.Plain || p.One(0) != d {
		t.Errorf("plain=%v reason=%q", p.Plain, p.Reason)
	}
	d = "diff --git a/é.txt b/é.txt\nindex 1..2 100644\n--- a/é.txt\n+++ b/é.txt\n@@ -1 +1 @@\n-a\n+b\n"
	if p := ParsePatch(d); !p.Plain {
		t.Errorf("unicode path: %q", p.Reason)
	}
}

func TestParsePatchNotPlain(t *testing.T) {
	body := "@@ -1 +1 @@\n-a\n+b\n"
	cases := map[string]string{
		"empty":    "",
		"new file": "diff --git a/n b/n\nnew file mode 100644\nindex 0000000..1\n--- /dev/null\n+++ b/n\n@@ -0,0 +1 @@\n+a\n",
		"deleted":  "diff --git a/n b/n\ndeleted file mode 100644\nindex 1..0000000\n--- a/n\n+++ /dev/null\n@@ -1 +0,0 @@\n-a\n",
		"binary":   "diff --git a/n b/n\nindex 1..2 100644\nBinary files a/n and b/n differ\n",
		"rename":   "diff --git a/n b/m\nsimilarity index 90%\nrename from n\nrename to m\nindex 1..2 100644\n--- a/n\n+++ b/m\n" + body,
		"copy":     "diff --git a/n b/m\nsimilarity index 90%\ncopy from n\ncopy to m\nindex 1..2 100644\n--- a/n\n+++ b/m\n" + body,
		"mode":     "diff --git a/n b/n\nold mode 100644\nnew mode 100755\n",
		"mode+txt": "diff --git a/n b/n\nold mode 100644\nnew mode 100755\nindex 1..2\n--- a/n\n+++ b/n\n" + body,
		"symlink":  "diff --git a/n b/n\nindex 1..2 120000\n--- a/n\n+++ b/n\n" + body,
		"submod":   "diff --git a/n b/n\nindex 1..2 160000\n--- a/n\n+++ b/n\n" + body,
		"two files": hdr + body +
			"diff --git a/g b/g\nindex 1..2 100644\n--- a/g\n+++ b/g\n" + body,
		"truncated":     hdr + "@@ -1,5 +1,5 @@\n a\n",
		"count overrun": hdr + "@@ -1 +1 @@\n-a\n-b\n+c\n",
		"bad header":    hdr + "@@ nonsense @@\n a\n",
		"garbage line":  hdr + "@@ -1 +1 @@\n-a\n+b\nTRAILING\n",
		"no hunks":      hdr,
		"no header":     "@@ -1 +1 @@\n-a\n+b\n",
		"huge number":   hdr + "@@ -1,99999999999 +1 @@\n-a\n+b\n",
	}
	for name, d := range cases {
		p := ParsePatch(d)
		if p.Plain || p.Reason == "" || len(p.Hunks) != 0 {
			t.Errorf("%s: plain=%v reason=%q hunks=%d, want refused", name, p.Plain, p.Reason, len(p.Hunks))
		}
	}
}

func TestParsePatchReasons(t *testing.T) {
	for want, d := range map[string]string{
		"new file":       "diff --git a/n b/n\nnew file mode 100644\nindex 0..1\n--- /dev/null\n+++ b/n\n@@ -0,0 +1 @@\n+a\n",
		"deleted file":   "diff --git a/n b/n\ndeleted file mode 100644\nindex 1..0\n--- a/n\n+++ /dev/null\n@@ -1 +0,0 @@\n-a\n",
		"binary file":    "diff --git a/n b/n\nindex 1..2 100644\nBinary files a/n and b/n differ\n",
		"rename or copy": "diff --git a/n b/m\nsimilarity index 100%\nrename from n\nrename to m\n",
		"mode change":    "diff --git a/n b/n\nold mode 100644\nnew mode 100755\n",
	} {
		if got := ParsePatch(d).Reason; got != want {
			t.Errorf("reason = %q, want %q", got, want)
		}
	}
}

func TestPatchLines(t *testing.T) {
	// indexes:      1   2    3    4   5   6
	mixed := "@@ -1,4 +1,4 @@ func x()\n a\n-b\n-c\n+B\n+C\n d\n"
	noEOL := "@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+B\n\\ No newline at end of file\n"
	crlf := "@@ -1,2 +1,3 @@\n a\r\n-b\r\n+B\r\n+C\r\n"
	cases := []struct {
		name, hunk string
		lo, hi     int
		reverse    bool
		want       string
	}{
		{"forward first", mixed, 2, 2, false, "@@ -1,4 +1,3 @@ func x()\n a\n-b\n c\n d\n"},
		{"forward middle", mixed, 4, 4, false, "@@ -1,4 +1,5 @@ func x()\n a\n b\n c\n+B\n d\n"},
		{"forward last", mixed, 5, 5, false, "@@ -1,4 +1,5 @@ func x()\n a\n b\n c\n+C\n d\n"},
		{"forward mixed", mixed, 3, 4, false, "@@ -1,4 +1,4 @@ func x()\n a\n b\n-c\n+B\n d\n"},
		{"forward everything", mixed, 1, 6, false, "@@ -1,4 +1,4 @@ func x()\n a\n-b\n-c\n+B\n+C\n d\n"},
		{"reverse first", mixed, 2, 2, true, "@@ -1,5 +1,4 @@ func x()\n a\n-b\n B\n C\n d\n"},
		{"reverse middle", mixed, 4, 4, true, "@@ -1,3 +1,4 @@ func x()\n a\n+B\n C\n d\n"},
		{"reverse last", mixed, 5, 5, true, "@@ -1,3 +1,4 @@ func x()\n a\n B\n+C\n d\n"},
		{"reverse mixed", mixed, 3, 4, true, "@@ -1,4 +1,4 @@ func x()\n a\n-c\n+B\n C\n d\n"},

		// the marker goes with a dropped line
		{"marker dropped with +", noEOL, 2, 2, false, "@@ -1,2 +1,1 @@\n a\n-b\n\\ No newline at end of file\n"},
		{"marker dropped with -", noEOL, 4, 4, true, "@@ -1,1 +1,2 @@\n a\n+B\n\\ No newline at end of file\n"},
		// and stays with a line that becomes context
		{"marker kept on context", noEOL, 2, 2, true, "@@ -1,3 +1,2 @@\n a\n-b\n B\n\\ No newline at end of file\n"},
		// context followed by an added line has to gain its newline
		{"context gains newline", noEOL, 4, 4, false, "@@ -1,2 +1,3 @@\n a\n-b\n\\ No newline at end of file\n+b\n+B\n\\ No newline at end of file\n"},
		{"both sides keep markers", noEOL, 2, 4, false, noEOL},

		{"crlf", crlf, 4, 4, false, "@@ -1,2 +1,3 @@\n a\r\n b\r\n+C\r\n"},
	}
	for _, c := range cases {
		p := ParsePatch(hdr + c.hunk)
		if !p.Plain {
			t.Fatalf("%s: %q", c.name, p.Reason)
		}
		got, err := p.Lines(0, c.lo, c.hi, c.reverse)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		want := hdr + c.want
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, want)
		}
		if q := ParsePatch(got); !q.Plain {
			t.Errorf("%s: result does not parse: %s", c.name, q.Reason)
		}
	}
}

func TestPatchLinesRefused(t *testing.T) {
	p := ParsePatch(hdr + "@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n")
	for _, r := range [][2]int{{1, 1}, {4, 4}} {
		if _, err := p.Lines(0, r[0], r[1], false); !errors.Is(err, ErrNoLinesSelected) {
			t.Errorf("%v: err = %v, want ErrNoLinesSelected", r, err)
		}
	}
	for _, r := range [][3]int{{0, 0, 2}, {0, 2, 5}, {0, 3, 2}, {1, 2, 2}, {-1, 2, 2}} {
		if _, err := p.Lines(r[0], r[1], r[2], false); err == nil || errors.Is(err, ErrNoLinesSelected) {
			t.Errorf("%v: err = %v, want a range error", r, err)
		}
	}
	if _, err := ParsePatch("").Lines(0, 1, 1, false); err == nil {
		t.Error("a non-plain patch must be refused")
	}
}

// --- integration ------------------------------------------------------------

// numbered returns "line 1\nline 2\n..." with n lines.
func numbered(n int) string {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	return sb.String()
}

// threeHunks commits a 40-line file, then changes lines 2, 20 and 39.
func threeHunks(t *testing.T) Runner {
	t.Helper()
	r := newRepo(t)
	commit(t, r, "f.txt", numbered(40), "init")
	write(t, r, "f.txt", strings.NewReplacer("line 2\n", "LINE 2\n", "line 20\n", "LINE 20\n", "line 39\n", "LINE 39\n").Replace(numbered(40)))
	return r
}

func fileDiffOf(t *testing.T, r Runner, path string, staged bool) *Patch {
	t.Helper()
	d, err := r.FileDiff(context.Background(), FileChange{Path: path, X: '.', Y: 'M'}, staged)
	if err != nil {
		t.Fatal(err)
	}
	return ParsePatch(d)
}

func TestStageMiddleHunk(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	p := fileDiffOf(t, r, "f.txt", false)
	if !p.Plain || len(p.Hunks) != 3 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	if err := r.StageHunk(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	staged := fileDiffOf(t, r, "f.txt", true)
	if len(staged.Hunks) != 1 || !strings.Contains(staged.One(0), "+LINE 20") || strings.Contains(staged.One(0), "LINE 2\n") {
		t.Errorf("staged diff:\n%s", staged.One(0))
	}
	rest := fileDiffOf(t, r, "f.txt", false)
	if len(rest.Hunks) != 2 {
		t.Fatalf("unstaged hunks = %d, want 2", len(rest.Hunks))
	}
	if !strings.Contains(rest.One(0), "+LINE 2\n") || !strings.Contains(rest.One(1), "+LINE 39\n") {
		t.Error("hunks 1 and 3 must stay unstaged")
	}
	// the work tree is untouched
	b, _ := os.ReadFile(filepath.Join(r.Dir, "f.txt"))
	if !strings.Contains(string(b), "LINE 2\n") || !strings.Contains(string(b), "LINE 20\n") || !strings.Contains(string(b), "LINE 39\n") {
		t.Error("work tree changed")
	}
}

func TestUnstageOneHunk(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	g(t, r, "add", "--", "f.txt")
	p := fileDiffOf(t, r, "f.txt", true)
	if len(p.Hunks) != 3 {
		t.Fatalf("hunks = %d", len(p.Hunks))
	}
	if err := r.UnstageHunk(ctx, p, 2); err != nil {
		t.Fatal(err)
	}
	staged := fileDiffOf(t, r, "f.txt", true)
	if len(staged.Hunks) != 2 || strings.Contains(staged.One(0)+staged.One(1), "LINE 39") {
		t.Errorf("staged hunks = %d", len(staged.Hunks))
	}
	un := fileDiffOf(t, r, "f.txt", false)
	if len(un.Hunks) != 1 || !strings.Contains(un.One(0), "+LINE 39") {
		t.Error("hunk 3 must be back in the work tree diff")
	}
	b, _ := os.ReadFile(filepath.Join(r.Dir, "f.txt"))
	if !strings.Contains(string(b), "LINE 39\n") {
		t.Error("unstage must keep the work tree")
	}
}

func TestDiscardOneHunk(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	p := fileDiffOf(t, r, "f.txt", false)
	if err := r.DiscardHunk(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(r.Dir, "f.txt"))
	s := string(b)
	if strings.Contains(s, "LINE 20") || !strings.Contains(s, "line 20\n") {
		t.Error("hunk 2 must be reverted")
	}
	if !strings.Contains(s, "LINE 2\n") || !strings.Contains(s, "LINE 39\n") {
		t.Error("hunks 1 and 3 must be kept")
	}
	if out := g(t, r, "diff", "--cached", "--name-only"); out != "" {
		t.Errorf("index touched: %q", out)
	}
}

func TestDiscardHunkKeepsStagedChange(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	g(t, r, "add", "--", "f.txt")
	write(t, r, "f.txt", strings.Replace(numbered(40), "line 2\n", "LINE 2\n", 1)+"extra\n") // MM
	p := fileDiffOf(t, r, "f.txt", false)
	if err := r.DiscardHunk(ctx, p, 0); err != nil {
		t.Fatal(err)
	}
	if out := g(t, r, "diff", "--cached", "--stat"); !strings.Contains(out, "f.txt") {
		t.Error("staged change must survive a work-tree discard")
	}
}

func TestStaleHunkRefusedAndIndexUnchanged(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	p := fileDiffOf(t, r, "f.txt", false)
	// the file changes after the diff was read
	write(t, r, "f.txt", numbered(40))
	before := g(t, r, "ls-files", "--stage")
	err := r.StageHunk(ctx, p, 1)
	if !errors.Is(err, ErrHunkRejected) {
		t.Fatalf("err = %v, want ErrHunkRejected", err)
	}
	if after := g(t, r, "ls-files", "--stage"); after != before {
		t.Error("index changed by a rejected hunk")
	}
	if out := g(t, r, "diff", "--cached", "--name-only"); out != "" {
		t.Errorf("staged: %q", out)
	}
	// staging twice: the second apply must be refused, not duplicated
	write(t, r, "f.txt", strings.Replace(numbered(40), "line 20\n", "LINE 20\n", 1))
	p = fileDiffOf(t, r, "f.txt", false)
	if err := r.StageHunk(ctx, p, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.StageHunk(ctx, p, 0); !errors.Is(err, ErrHunkRejected) {
		t.Errorf("second stage err = %v", err)
	}
}

func TestHunkWorksWithHostileDiffConfig(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	g(t, r, "config", "diff.noprefix", "true")
	g(t, r, "config", "diff.mnemonicPrefix", "true")
	g(t, r, "config", "diff.context", "0")
	g(t, r, "config", "diff.relative", "true")
	g(t, r, "config", "diff.suppressBlankEmpty", "true")
	g(t, r, "config", "diff.external", "false")
	p := fileDiffOf(t, r, "f.txt", false)
	if !p.Plain || len(p.Hunks) != 3 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	if !strings.Contains(p.Header[2], "--- a/f.txt") {
		t.Errorf("header = %q", p.Header)
	}
	if err := r.StageHunk(ctx, p, 0); err != nil {
		t.Fatal(err)
	}
	// from a subdirectory with diff.relative the path would otherwise change
	if st := fileDiffOf(t, r, "f.txt", true); len(st.Hunks) != 1 {
		t.Errorf("staged hunks = %d", len(st.Hunks))
	}
}

func TestHunkOnFileWithoutTrailingNewline(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	base := numbered(30)
	commit(t, r, "f.txt", strings.TrimSuffix(base, "\n"), "init")
	write(t, r, "f.txt", strings.Replace(strings.TrimSuffix(base, "\n"), "line 1\n", "LINE 1\n", 1)+"\nmore")
	p := fileDiffOf(t, r, "f.txt", false)
	if !p.Plain || len(p.Hunks) != 2 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	if err := r.StageHunk(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	if st := fileDiffOf(t, r, "f.txt", true); len(st.Hunks) != 1 || !strings.Contains(st.One(0), "No newline") {
		t.Error("the end-of-file hunk must be staged with its marker")
	}
}

func TestHunkOnCRLFFile(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	g(t, r, "config", "core.autocrlf", "false")
	crlf := strings.ReplaceAll(numbered(30), "\n", "\r\n")
	commit(t, r, "f.txt", crlf, "init")
	write(t, r, "f.txt", strings.NewReplacer("line 2\r\n", "LINE 2\r\n", "line 29\r\n", "LINE 29\r\n").Replace(crlf))
	p := fileDiffOf(t, r, "f.txt", false)
	if !p.Plain || len(p.Hunks) != 2 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	if err := r.StageHunk(ctx, p, 1); err != nil {
		t.Fatal(err)
	}
	if out := g(t, r, "show", ":f.txt"); !strings.Contains(out, "LINE 29\r\n") || strings.Contains(out, "LINE 2\r\n") {
		t.Error("CRLF hunk staged wrongly")
	}
}

func TestHunkEmptyFileGainsContent(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "e.txt", "", "init")
	write(t, r, "e.txt", "hello\n")
	p := fileDiffOf(t, r, "e.txt", false)
	if !p.Plain || len(p.Hunks) != 1 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	if err := r.StageHunk(ctx, p, 0); err != nil {
		t.Fatal(err)
	}
	if out := g(t, r, "show", ":e.txt"); out != "hello\n" {
		t.Errorf("index = %q", out)
	}
}

func TestHunkPathWithSpacesAndUnicode(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	name := "dir x/café \"q\".txt"
	commit(t, r, name, numbered(40), "init")
	write(t, r, name, strings.NewReplacer("line 2\n", "LINE 2\n", "line 39\n", "LINE 39\n").Replace(numbered(40)))
	p := fileDiffOf(t, r, name, false)
	if !p.Plain || len(p.Hunks) != 2 {
		t.Fatalf("plain=%v hunks=%d reason=%q", p.Plain, len(p.Hunks), p.Reason)
	}
	if err := r.StageHunk(ctx, p, 0); err != nil {
		t.Fatal(err)
	}
	if out := g(t, r, "diff", "--cached", "--numstat", "-z"); !strings.HasPrefix(out, "1\t1\t") {
		t.Errorf("numstat = %q", out)
	}
}

func TestHunkActionsRefuseNonPlain(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "init")
	if err := os.WriteFile(filepath.Join(r.Dir, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	g(t, r, "add", "a.txt")
	write(t, r, "new.txt", "x\n")
	g(t, r, "add", "new.txt")
	p := fileDiffOf(t, r, "new.txt", true)
	if p.Plain {
		t.Fatal("a new file must not be plain")
	}
	before := g(t, r, "ls-files", "--stage")
	for name, fn := range map[string]func() error{
		"stage":   func() error { return r.StageHunk(ctx, p, 0) },
		"unstage": func() error { return r.UnstageHunk(ctx, p, 0) },
		"discard": func() error { return r.DiscardHunk(ctx, p, 0) },
	} {
		if err := fn(); err == nil || errors.Is(err, ErrHunkRejected) {
			t.Errorf("%s: err = %v, want a refusal before git runs", name, err)
		}
	}
	if g(t, r, "ls-files", "--stage") != before {
		t.Error("index changed")
	}
	// untracked files diff as new files too
	d, err := r.FileDiff(ctx, FileChange{Path: "u.txt", X: '?', Y: '?'}, false)
	_ = d
	_ = err
	write(t, r, "u.txt", "u\n")
	d, err = r.FileDiff(ctx, FileChange{Path: "u.txt", X: '?', Y: '?'}, false)
	if err != nil {
		t.Fatal(err)
	}
	if ParsePatch(d).Plain {
		t.Error("untracked file diff must not be plain")
	}
}

func TestHunkActionsRejectBadArguments(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	p := fileDiffOf(t, r, "f.txt", false)
	for _, i := range []int{-1, 3, 100} {
		if err := r.StageHunk(ctx, p, i); err == nil || errors.Is(err, ErrHunkRejected) {
			t.Errorf("index %d: err = %v", i, err)
		}
	}
	if err := r.StageHunk(ctx, nil, 0); err == nil {
		t.Error("nil patch must be refused")
	}
	if out := g(t, r, "diff", "--cached", "--name-only"); out != "" {
		t.Errorf("staged: %q", out)
	}
}

func TestHunkCancelledContext(t *testing.T) {
	r := threeHunks(t)
	p := fileDiffOf(t, r, "f.txt", false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := r.StageHunk(ctx, p, 0)
	if err == nil || errors.Is(err, ErrHunkRejected) {
		t.Errorf("err = %v, want the context error", err)
	}
}

// changed returns the index in hunk i of the line that reads exactly want.
func changed(t *testing.T, p *Patch, i int, want string) int {
	t.Helper()
	for j, l := range p.Hunks[i].Lines {
		if l == want {
			return j
		}
	}
	t.Fatalf("no line %q in hunk %d: %q", want, i, p.Hunks[i].Lines)
	return 0
}

func workFile(t *testing.T, r Runner, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.Dir, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestStageLinesOneSideOfAReplace(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	p := fileDiffOf(t, r, "f.txt", false)
	j := changed(t, p, 1, "+LINE 20")
	before := workFile(t, r, "f.txt")
	if err := r.StageLines(ctx, p, 1, j, j); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(numbered(40), "line 20\n", "line 20\nLINE 20\n", 1)
	if got := g(t, r, "show", ":f.txt"); got != want {
		t.Errorf("index = %q", got)
	}
	if workFile(t, r, "f.txt") != before {
		t.Error("work tree changed")
	}
}

func TestUnstageLinesPartOfAHunk(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	g(t, r, "add", "--", "f.txt")
	p := fileDiffOf(t, r, "f.txt", true)
	j := changed(t, p, 1, "+LINE 20")
	before := workFile(t, r, "f.txt")
	if err := r.UnstageLines(ctx, p, 1, j, j); err != nil {
		t.Fatal(err)
	}
	// "line 20" stays removed; only the addition leaves the index
	want := strings.Replace(before, "LINE 20\n", "", 1)
	if got := g(t, r, "show", ":f.txt"); got != want {
		t.Errorf("index = %q", got)
	}
	if workFile(t, r, "f.txt") != before {
		t.Error("work tree changed")
	}
}

func TestDiscardLinesKeepsStagedSide(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	g(t, r, "add", "--", "f.txt")
	staged := g(t, r, "show", ":f.txt")
	write(t, r, "f.txt", strings.Replace(staged, "line 10\n", "line 10\nkeep\ndrop\n", 1))
	p := fileDiffOf(t, r, "f.txt", false)
	j := changed(t, p, 0, "+drop")
	if err := r.DiscardLines(ctx, p, 0, j, j); err != nil {
		t.Fatal(err)
	}
	if got, want := workFile(t, r, "f.txt"), strings.Replace(staged, "line 10\n", "line 10\nkeep\n", 1); got != want {
		t.Errorf("work tree = %q", got)
	}
	if g(t, r, "show", ":f.txt") != staged {
		t.Error("index changed")
	}
}

func TestStageLinesStaleDiffRefused(t *testing.T) {
	ctx := context.Background()
	r := threeHunks(t)
	p := fileDiffOf(t, r, "f.txt", false)
	j := changed(t, p, 1, "+LINE 20")
	write(t, r, "f.txt", numbered(40))
	before := g(t, r, "ls-files", "--stage")
	if err := r.StageLines(ctx, p, 1, j, j); !errors.Is(err, ErrHunkRejected) {
		t.Fatalf("err = %v, want ErrHunkRejected", err)
	}
	if g(t, r, "ls-files", "--stage") != before {
		t.Error("index changed by rejected lines")
	}
}

// Every contiguous selection of a hunk must apply, including ones that cut
// through the end of a file with no trailing newline.
func TestStageLinesEveryRange(t *testing.T) {
	ctx := context.Background()
	cases := map[string][2]string{
		"replace all":          {"a\nb\n", "A\nB\n"},
		"middle and end":       {"1\n2\n3\n4\n5\n", "1\nx\n3\ny\nz\n"},
		"no newline both":      {"a\nb", "a\nB"},
		"no newline appended":  {"a\nb", "a\nb\nc"},
		"newline added":        {"a\nb", "a\nB\nC\n"},
		"newline removed":      {"a\nb\nc\n", "a\nB"},
		"no newline two lines": {"a\nb\nc", "A\nB\nC"},
	}
	for name, c := range cases {
		r := newRepo(t)
		commit(t, r, "f.txt", c[0], "init")
		write(t, r, "f.txt", c[1])
		p := fileDiffOf(t, r, "f.txt", false)
		if !p.Plain || len(p.Hunks) != 1 {
			t.Fatalf("%s: plain=%v hunks=%d", name, p.Plain, len(p.Hunks))
		}
		for lo := 1; lo < len(p.Hunks[0].Lines); lo++ {
			for hi := lo; hi < len(p.Hunks[0].Lines); hi++ {
				g(t, r, "reset", "-q")
				write(t, r, "f.txt", c[1])
				err := r.StageLines(ctx, p, 0, lo, hi)
				if errors.Is(err, ErrNoLinesSelected) {
					continue
				}
				if err != nil {
					t.Errorf("%s: stage %d-%d: %v", name, lo, hi, err)
					continue
				}
				if err := r.UnstageLines(ctx, fileDiffOf(t, r, "f.txt", true), 0, 1, len(fileDiffOf(t, r, "f.txt", true).Hunks[0].Lines)-1); err != nil {
					t.Errorf("%s: unstage after %d-%d: %v", name, lo, hi, err)
				}
				if err := r.DiscardLines(ctx, p, 0, lo, hi); err != nil {
					t.Errorf("%s: discard %d-%d: %v", name, lo, hi, err)
				}
			}
		}
	}
}

func TestStageLinesNoTrailingNewline(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "f.txt", "a\nb", "init")
	write(t, r, "f.txt", "a\nb\nc")
	p := fileDiffOf(t, r, "f.txt", false)
	j := changed(t, p, 0, "+c")
	if err := r.StageLines(ctx, p, 0, j, j); err != nil {
		t.Fatal(err)
	}
	if got := g(t, r, "show", ":f.txt"); got != "a\nb\nc" {
		t.Errorf("index = %q", got)
	}
}
