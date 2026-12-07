package git

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseNameStatus(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []ChangedFile
		err  bool
	}{
		{name: "empty"},
		{name: "plain", in: "M\x00a.go\x00A\x00b.go\x00D\x00c.go\x00T\x00d\x00", want: []ChangedFile{
			{Status: "M", Path: "a.go"}, {Status: "A", Path: "b.go"}, {Status: "D", Path: "c.go"}, {Status: "T", Path: "d"}}},
		{name: "rename and copy", in: "R100\x00old.go\x00new.go\x00C075\x00s.go\x00t.go\x00", want: []ChangedFile{
			{Status: "R", OldPath: "old.go", Path: "new.go"}, {Status: "C", OldPath: "s.go", Path: "t.go"}}},
		{name: "rename between plain", in: "M\x00a\x00R90\x00x\x00y\x00D\x00z\x00", want: []ChangedFile{
			{Status: "M", Path: "a"}, {Status: "R", OldPath: "x", Path: "y"}, {Status: "D", Path: "z"}}},
		{name: "unicode and tab", in: "A\x00día/ñ 日本.txt\x00A\x00a\tb\x00", want: []ChangedFile{
			{Status: "A", Path: "día/ñ 日本.txt"}, {Status: "A", Path: "a\tb"}}},
		{name: "bad status", in: "X\x00a\x00", err: true},
		{name: "empty status", in: "\x00a\x00", err: true},
		{name: "truncated", in: "M\x00a", err: true},
		{name: "missing path", in: "M\x00", err: true},
		{name: "truncated rename", in: "R100\x00old\x00", err: true},
		{name: "empty path", in: "M\x00\x00", err: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseNameStatus(tt.in)
			if (err != nil) != tt.err {
				t.Fatalf("err = %v, want error %v", err, tt.err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseNumstat(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []numstat
		err  bool
	}{
		{name: "empty"},
		{name: "plain and binary", in: "12\t3\ta.go\x00-\t-\timg.png\x00", want: []numstat{
			{path: "a.go", added: 12, deleted: 3}, {path: "img.png", binary: true}}},
		{name: "rename between plain", in: "1\t1\ta\x000\t0\t\x00old\x00new\x005\t2\tz\x00", want: []numstat{
			{path: "a", added: 1, deleted: 1}, {path: "new"}, {path: "z", added: 5, deleted: 2}}},
		{name: "unicode and tab", in: "1\t0\tdía 日本\x001\t0\ta\tb\x00", want: []numstat{
			{path: "día 日本", added: 1}, {path: "a\tb", added: 1}}},
		{name: "truncated", in: "1\t1\ta", err: true},
		{name: "no tabs", in: "junk\x00", err: true},
		{name: "bad count", in: "x\t1\ta\x00", err: true},
		{name: "half binary", in: "-\t1\ta\x00", err: true},
		{name: "truncated rename", in: "0\t0\t\x00old\x00", err: true},
		{name: "empty path", in: "1\t1\t\x00old\x00\x00", err: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseNumstat(tt.in)
			if (err != nil) != tt.err {
				t.Fatalf("err = %v, want error %v", err, tt.err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestJoinChanges(t *testing.T) {
	files := []ChangedFile{{Status: "M", Path: "a"}, {Status: "R", OldPath: "x", Path: "y"}, {Status: "A", Path: "b.png"}}
	stats := []numstat{{path: "b.png", binary: true}, {path: "a", added: 2, deleted: 1}, {path: "y", added: 4}}
	got, err := joinChanges(files, stats)
	if err != nil {
		t.Fatal(err)
	}
	want := []ChangedFile{{Status: "M", Path: "a", Added: 2, Deleted: 1},
		{Status: "R", OldPath: "x", Path: "y", Added: 4}, {Status: "A", Path: "b.png", Binary: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := joinChanges(files, stats[:2]); err == nil {
		t.Error("length mismatch: want error")
	}
	if _, err := joinChanges(files, []numstat{{path: "a"}, {path: "q"}, {path: "b.png"}}); err == nil {
		t.Error("missing path: want error")
	}
}

func fileByPath(c Comparison, p string) (ChangedFile, bool) {
	for _, f := range c.Files {
		if f.Path == p {
			return f, true
		}
	}
	return ChangedFile{}, false
}

func TestCompareAhead(t *testing.T) {
	r := newRepo(t)
	ctx := context.Background()
	commit(t, r, "a.txt", "1\n2\n3\n4\n5\n6\n", "base")
	g(t, r, "switch", "-q", "-c", "feat")
	commit(t, r, "a.txt", "1\n2\n3\n4\n5\n6\n7\n", "edit")
	commit(t, r, "b.txt", "new\n", "add")
	c, err := r.Compare(ctx, "refs/heads/main", "refs/heads/feat")
	if err != nil {
		t.Fatal(err)
	}
	if c.Ahead != 2 || c.Behind != 0 {
		t.Errorf("ahead/behind = %d/%d, want 2/0", c.Ahead, c.Behind)
	}
	if c.MergeBase != c.BaseHash || !isFullHash(c.TipHash) {
		t.Errorf("hashes: %+v", c)
	}
	if c.Added != 2 || c.Deleted != 0 {
		t.Errorf("totals = +%d -%d, want +2 -0", c.Added, c.Deleted)
	}
	if len(c.Files) != 2 || c.TotalFiles != 2 {
		t.Fatalf("files = %+v", c.Files)
	}
	if f, _ := fileByPath(c, "a.txt"); f.Status != "M" || f.Added != 1 || f.Deleted != 0 {
		t.Errorf("a.txt = %+v", f)
	}
	if f, _ := fileByPath(c, "b.txt"); f.Status != "A" || f.Added != 1 {
		t.Errorf("b.txt = %+v", f)
	}
	d, err := r.CompareDiff(ctx, c, ChangedFile{Path: "b.txt"})
	if err != nil || !strings.Contains(d, "+new") {
		t.Errorf("diff = %q, %v", d, err)
	}
	// HEAD as the base, and the branch with itself.
	if c, err = r.Compare(ctx, "HEAD", "refs/heads/feat"); err != nil || len(c.Files) != 0 || c.Ahead != 0 {
		t.Errorf("HEAD vs feat on feat: %+v, %v", c, err)
	}
	if c, err = r.Compare(ctx, "refs/heads/main", "refs/heads/main"); err != nil || len(c.Files) != 0 {
		t.Errorf("main vs main: %+v, %v", c, err)
	}
}

func TestCompareBaseMovedOn(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "1\n", "base")
	g(t, r, "switch", "-q", "-c", "feat")
	commit(t, r, "f.txt", "f\n", "feat")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "m.txt", "m\n", "main moves")
	c, err := r.Compare(context.Background(), "refs/heads/main", "refs/heads/feat")
	if err != nil {
		t.Fatal(err)
	}
	if c.Ahead != 1 || c.Behind != 1 {
		t.Errorf("ahead/behind = %d/%d, want 1/1", c.Ahead, c.Behind)
	}
	if c.MergeBase == c.BaseHash {
		t.Error("merge-base should be the fork point, not the base tip")
	}
	if len(c.Files) != 1 || c.Files[0].Path != "f.txt" {
		t.Errorf("files = %+v, want only f.txt", c.Files)
	}
}

func TestCompareRenameAndBinary(t *testing.T) {
	r := newRepo(t)
	body := strings.Repeat("some line of text\n", 30)
	commit(t, r, "old.txt", body, "base")
	commit(t, r, "keep.txt", "k\n", "keep")
	g(t, r, "switch", "-q", "-c", "feat")
	g(t, r, "mv", "old.txt", "new.txt")
	g(t, r, "commit", "-q", "-m", "rename")
	write(t, r, "bin.dat", "a\x00b\x00c\x00")
	g(t, r, "add", "bin.dat")
	g(t, r, "commit", "-q", "-m", "binary")
	c, err := r.Compare(context.Background(), "refs/heads/main", "refs/heads/feat")
	if err != nil {
		t.Fatal(err)
	}
	f, ok := fileByPath(c, "new.txt")
	if !ok || f.Status != "R" || f.OldPath != "old.txt" || f.Added != 0 || f.Deleted != 0 {
		t.Errorf("rename = %+v", f)
	}
	if b, _ := fileByPath(c, "bin.dat"); !b.Binary || b.Status != "A" {
		t.Errorf("binary = %+v", b)
	}
	d, err := r.CompareDiff(context.Background(), c, f)
	if err != nil || !strings.Contains(d, "rename from old.txt") {
		t.Errorf("rename diff = %q, %v", d, err)
	}
}

func TestCompareUserConfigIgnored(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "old.txt", strings.Repeat("line\n", 30), "base")
	g(t, r, "switch", "-q", "-c", "feat")
	g(t, r, "mv", "old.txt", "new.txt")
	g(t, r, "commit", "-q", "-m", "rename")
	commit(t, r, "x.txt", "x\n", "x")
	g(t, r, "config", "diff.renames", "false")
	g(t, r, "config", "diff.noprefix", "true")
	g(t, r, "config", "diff.external", "false")
	g(t, r, "config", "diff.relative", "true")
	c, err := r.Compare(context.Background(), "refs/heads/main", "refs/heads/feat")
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := fileByPath(c, "new.txt"); !ok || f.Status != "R" {
		t.Errorf("rename lost with diff.renames=false: %+v", c.Files)
	}
	d, err := r.CompareDiff(context.Background(), c, ChangedFile{Status: "A", Path: "x.txt"})
	if err != nil || !strings.Contains(d, "--- /dev/null") || !strings.Contains(d, "+++ b/x.txt") {
		t.Errorf("diff prefixes not pinned: %q, %v", d, err)
	}
}

func TestCompareNoCommonHistory(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "main")
	g(t, r, "switch", "-q", "--orphan", "other")
	commit(t, r, "o.txt", "o\n", "orphan")
	_, err := r.Compare(context.Background(), "refs/heads/main", "refs/heads/other")
	if !errors.Is(err, ErrNoCommonHistory) {
		t.Fatalf("err = %v, want ErrNoCommonHistory", err)
	}
}

func TestCompareRefusals(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "base")
	ctx := context.Background()
	for _, tt := range [][2]string{
		{"main", "refs/heads/main"},
		{"refs/heads/main", "main"},
		{"refs/heads/main", "HEAD"},
		{"--output=/tmp/x", "refs/heads/main"},
		{"refs/heads/main", "--output=/tmp/x"},
		{"", "refs/heads/main"},
		{"refs/heads/main", "refs/heads/missing"},
		{"refs/heads/missing", "refs/heads/main"},
	} {
		if _, err := r.Compare(ctx, tt[0], tt[1]); err == nil {
			t.Errorf("Compare(%q, %q): want error", tt[0], tt[1])
		}
	}
	c, err := r.Compare(ctx, "refs/heads/main", "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	f := ChangedFile{Path: "a.txt"}
	bad := c
	bad.MergeBase = "--output=x"
	if _, err := r.CompareDiff(ctx, bad, f); err == nil {
		t.Error("CompareDiff with a bad merge-base: want error")
	}
	bad = c
	bad.TipHash = "HEAD"
	if _, err := r.CompareDiff(ctx, bad, f); err == nil {
		t.Error("CompareDiff with a bad tip: want error")
	}
	if _, err := r.CompareDiff(ctx, c, ChangedFile{}); err == nil {
		t.Error("CompareDiff with an empty path: want error")
	}
}

func TestCompareDiffLiteralPath(t *testing.T) {
	r := newRepo(t)
	commit(t, r, "a.txt", "a\n", "base")
	g(t, r, "switch", "-q", "-c", "feat")
	commit(t, r, "-weird.txt", "w\n", "dash")
	commit(t, r, "b.txt", "b\n", "b")
	c, err := r.Compare(context.Background(), "refs/heads/main", "refs/heads/feat")
	if err != nil {
		t.Fatal(err)
	}
	d, err := r.CompareDiff(context.Background(), c, ChangedFile{Path: "-weird.txt"})
	if err != nil || !strings.Contains(d, "+w") || strings.Contains(d, "b.txt") {
		t.Errorf("diff = %q, %v", d, err)
	}
	// A glob must not match: pathspecs are literal.
	d, err = r.CompareDiff(context.Background(), c, ChangedFile{Path: "*.txt"})
	if err != nil || d != "" {
		t.Errorf("glob matched: %q, %v", d, err)
	}
}
