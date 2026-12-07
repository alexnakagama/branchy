package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParsePaths(t *testing.T) {
	got := parsePaths("b\x00.env\x00dir/with space\x00new\nline\x00")
	if want := []string{"b", ".env", "dir/with space", "new\nline"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if got := parsePaths(""); got != nil {
		t.Errorf("empty: %q", got)
	}
}

// Each case untracks something on the branch and puts a local file in its way.
func TestRebaseKeepsIgnoredFiles(t *testing.T) {
	tests := []struct{ name, tracked, local string }{
		{"file", ".env", ".env"},
		{"file now a directory", "cfg", "cfg/local"},
		{"directory now a file", "cfg/a", "cfg"},
		{"inside a directory", "cfg/a", "cfg/a"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			r := featureRepo(t)
			g(t, r, "switch", "-q", "main")
			commit(t, r, tc.tracked, "old\n", "tracked on main")
			g(t, r, "switch", "-q", "-C", "feature")
			g(t, r, "rm", "-q", "-r", "--", tc.tracked)
			g(t, r, "commit", "-q", "-m", "untrack")
			commit(t, r, "f0", "f0\n", "one")
			first, _, _ := strings.Cut(tc.local, "/")
			write(t, r, ".git/info/exclude", first+"\n")
			write(t, r, tc.local, "SECRET\n")

			s, steps := scanRebase(t, r)
			steps[1].Action = ActionDrop
			head := s.Head
			check := func(err error) {
				t.Helper()
				if err == nil || !strings.Contains(err.Error(), "would be overwritten or deleted") {
					t.Fatalf("err = %v", err)
				}
				b, readErr := os.ReadFile(filepath.Join(r.Dir, tc.local))
				if readErr != nil || string(b) != "SECRET\n" || revParse(t, r, "HEAD") != head {
					t.Fatalf("local file %q (%v), HEAD moved %v", b, readErr, revParse(t, r, "HEAD") != head)
				}
			}
			check(r.InteractiveRebase(ctx, s, steps))

			stage(t, r, "f0", "fixed\n")
			fs, err := r.FixupScan(ctx)
			if err != nil {
				t.Fatal(err)
			}
			check(r.Fixup(ctx, fs, fs.Commits[1].Hash))
		})
	}
}

// Unstaging a file with `rm --cached` leaves it on disk, where the fold would
// destroy it: refused before the fixup! commit is made.
func TestFixupKeepsFileRemovedFromIndex(t *testing.T) {
	ctx := context.Background()
	r := featureRepo(t, "one")
	g(t, r, "rm", "-q", "--cached", "a.txt")
	s, err := r.FixupScan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = r.Fixup(ctx, s, s.Head)
	if err == nil || !strings.Contains(err.Error(), "a.txt would be overwritten") || revParse(t, r, "HEAD") != s.Head {
		t.Fatalf("err = %v", err)
	}
}
