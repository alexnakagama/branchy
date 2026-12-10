package git

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"
)

// logRec builds one commit of `log --name-status -z` output.
func logRec(hash, subject string, status ...string) string {
	out := "\x1e" + hash + "\x00" + hash[:4] + "\x00Ann\x00100\x00" + subject + "\x00\x00"
	for i, s := range status {
		if i == 0 {
			out += "\n"
		}
		out += s + "\x00"
	}
	return out
}

func fileCommit(hash, subject, status, path, oldPath string) FileCommit {
	return FileCommit{
		Commit: Commit{Hash: hash, Short: hash[:4], Author: "Ann", Date: time.Unix(100, 0), Subject: subject},
		Status: status, Path: path, OldPath: oldPath,
	}
}

func TestParseFileLog(t *testing.T) {
	tests := []struct {
		name, in string
		want     []FileCommit
	}{
		{"empty", "", nil},
		{
			"plain",
			logRec("aaaa1111", "edit", "M", "f") + logRec("bbbb2222", "add", "A", "f"),
			[]FileCommit{
				fileCommit("aaaa1111", "edit", "M", "f", ""),
				fileCommit("bbbb2222", "add", "A", "f", ""),
			},
		},
		{
			"rename",
			logRec("aaaa1111", "move", "R100", "old", "new") + logRec("bbbb2222", "add", "A", "old"),
			[]FileCommit{
				fileCommit("aaaa1111", "move", "R", "new", "old"),
				fileCommit("bbbb2222", "add", "A", "old", ""),
			},
		},
		{
			"merge without record",
			logRec("aaaa1111", "move", "R090", "old", "new") + logRec("bbbb2222", "merge") +
				logRec("cccc3333", "add", "A", "old"),
			[]FileCommit{
				fileCommit("aaaa1111", "move", "R", "new", "old"),
				fileCommit("bbbb2222", "merge", "", "old", ""),
				fileCommit("cccc3333", "add", "A", "old", ""),
			},
		},
		{
			"unicode path",
			logRec("aaaa1111", "ñ \x1e subject", "M", "dir/ñ ✓.txt"),
			[]FileCommit{fileCommit("aaaa1111", "ñ \x1e subject", "M", "dir/ñ ✓.txt", "")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseFileLog(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
	for _, bad := range []string{"junk\x00", "\x1eaaaa\x00", logRec("aaaa1111", "s", "R100", "old"), "\x1eaaaa"} {
		if _, err := parseFileLog(bad); err == nil {
			t.Errorf("parseFileLog(%q): want error", bad)
		}
	}
}

func TestFileLog(t *testing.T) {
	ctx := context.Background()
	r := newRepo(t)
	if got, err := r.FileLog(ctx, "f", 0); err != nil || got != nil {
		t.Fatalf("unborn: %+v, %v", got, err)
	}
	commit(t, r, "old.txt", "a\nb\nc\nd\ne\n", "add")
	g(t, r, "mv", "old.txt", "ñ [new].txt")
	g(t, r, "commit", "-q", "-m", "rename")
	commit(t, r, "ñ [new].txt", "a\nb\nc\nd\ne\nf\n", "edit")
	commit(t, r, "other", "x\n", "unrelated")

	got, err := r.FileLog(ctx, "ñ [new].txt", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ subject, status, path, oldPath string }{
		{"edit", "M", "ñ [new].txt", ""},
		{"rename", "R", "ñ [new].txt", "old.txt"},
		{"add", "A", "old.txt", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		c := got[i]
		if c.Subject != w.subject || c.Status != w.status || c.Path != w.path || c.OldPath != w.oldPath || !hashRe.MatchString(c.Hash) {
			t.Errorf("commit %d: got %+v, want %+v", i, c, w)
		}
	}

	if got, err := r.FileLog(ctx, "ñ [new].txt", 1); err != nil || len(got) != 1 {
		t.Errorf("limit: %+v, %v", got, err)
	}
	write(t, r, "untracked", "x\n")
	if got, err := r.FileLog(ctx, "untracked", 0); err != nil || len(got) != 0 {
		t.Errorf("untracked: %+v, %v", got, err)
	}
}

// historyRepo has a root commit, a rename with an edit, and a merge.
func historyRepo(t *testing.T) Runner {
	t.Helper()
	r := newRepo(t)
	commit(t, r, "old.txt", "a\nb\nc\nd\ne\n", "root")
	g(t, r, "mv", "old.txt", "new.txt")
	commit(t, r, "new.txt", "a\nb\nc\nd\ne\nf\n", "rename")
	g(t, r, "switch", "-q", "-c", "side")
	commit(t, r, "new.txt", "side\nb\nc\nd\ne\nf\n", "side")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "other", "x\n", "other")
	g(t, r, "merge", "-q", "--no-ff", "-m", "merge", "side")
	return r
}

func revHash(t *testing.T, r Runner, rev string) string {
	t.Helper()
	return strings.TrimSpace(g(t, r, "rev-parse", rev))
}

func TestFileDiffAt(t *testing.T) {
	ctx := context.Background()
	r := historyRepo(t)
	g(t, r, "config", "diff.noprefix", "true")
	g(t, r, "config", "log.showRoot", "false")
	tests := []struct {
		name string
		c    FileCommit
		want []string
	}{
		{"root", FileCommit{Commit: Commit{Hash: revHash(t, r, "HEAD~3")}, Path: "old.txt"},
			[]string{"diff --git a/old.txt b/old.txt", "+a\n"}},
		{"rename", FileCommit{Commit: Commit{Hash: revHash(t, r, "HEAD~2")}, Path: "new.txt", OldPath: "old.txt"},
			[]string{"rename from old.txt", "rename to new.txt", "+f\n"}},
		{"merge", FileCommit{Commit: Commit{Hash: revHash(t, r, "HEAD")}, Path: "new.txt"},
			[]string{"--- a/new.txt", "-a\n+side\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := r.FileDiffAt(ctx, tt.c)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(out, "diff --git ") {
				t.Errorf("not a bare patch:\n%s", out)
			}
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
		})
	}
	if _, err := r.FileDiffAt(ctx, FileCommit{Commit: Commit{Hash: "--output=x"}, Path: "f"}); err == nil {
		t.Error("bad hash: want error")
	}
}

func TestCommitFiles(t *testing.T) {
	ctx := context.Background()
	r := historyRepo(t)
	g(t, r, "config", "log.showRoot", "false")
	tests := []struct {
		rev  string
		want []ChangedFile
	}{
		{"HEAD~3", []ChangedFile{{Status: "A", Path: "old.txt"}}},
		{"HEAD~2", []ChangedFile{{Status: "R", Path: "new.txt", OldPath: "old.txt"}}},
		{"HEAD", []ChangedFile{{Status: "M", Path: "new.txt"}}},
	}
	for _, tt := range tests {
		got, err := r.CommitFiles(ctx, revHash(t, r, tt.rev))
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, %v; want %+v", tt.rev, got, err, tt.want)
		}
	}
	if _, err := r.CommitFiles(ctx, "HEAD"); err == nil {
		t.Error("bad hash: want error")
	}
}
