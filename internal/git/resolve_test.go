package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseUnmergedStages(t *testing.T) {
	const oid = "78981922613b2afb6025042ff6bd878ac1994e85"
	rec := func(mode, stage, path string) string { return mode + " " + oid + " " + stage + "\t" + path + "\x00" }
	stages := func(path string, n ...string) string {
		var s string
		for _, st := range n {
			s += rec("100644", st, path)
		}
		return s
	}
	cases := []struct {
		name         string
		out          string
		ours, theirs bool
		err          error // nil: success; errAny: any error
	}{
		{"UU", stages("f", "1", "2", "3"), true, true, nil},
		{"AA", stages("f", "2", "3"), true, true, nil},
		{"DD", stages("f", "1"), false, false, nil},
		{"AU", stages("f", "2"), true, false, nil},
		{"UA", stages("f", "3"), false, true, nil},
		{"DU", stages("f", "1", "3"), false, true, nil},
		{"UD", stages("f", "1", "2"), true, false, nil},
		{"executable", rec("100755", "2", "f"), true, false, nil},
		{"other paths ignored", stages("f/x", "2", "3") + stages("f", "2"), true, false, nil},
		{"empty", "", false, false, ErrNotUnmerged},
		{"only other paths", stages("f/x", "2"), false, false, ErrNotUnmerged},
		{"symlink", rec("120000", "2", "f"), false, false, ErrUnsupportedConflict},
		{"submodule", rec("160000", "3", "f"), false, false, ErrUnsupportedConflict},
		{"no tab", "100644 " + oid + " 2 f\x00", false, false, errAny},
		{"short", "100644 2\tf\x00", false, false, errAny},
		{"bad oid", "100644 zz 2\tf\x00", false, false, errAny},
		{"bad stage", rec("100644", "0", "f"), false, false, errAny},
		{"bad mode", rec("040000", "2", "f"), false, false, errAny},
		{"truncated", strings.TrimSuffix(stages("f", "2"), "\x00"), false, false, errAny},
		{"empty record", "\x00", false, false, errAny},
	}
	for _, c := range cases {
		ours, theirs, err := parseUnmergedStages(c.out, "f")
		switch {
		case c.err == errAny:
			if err == nil {
				t.Errorf("%s: want an error", c.name)
			}
		case !errors.Is(err, c.err):
			t.Errorf("%s: err = %v, want %v", c.name, err, c.err)
		}
		if ours != c.ours || theirs != c.theirs {
			t.Errorf("%s: ours, theirs = %v, %v", c.name, ours, theirs)
		}
	}
}

var errAny = errors.New("any error")

// sidesRepo leaves a merge or rebase of "side" stopped on conflicts. ours
// and theirs change name: nil deletes it.
func sidesRepo(t *testing.T, name, op string, main, side *string) Runner {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := newRepo(t)
	commit(t, r, name, "base\n", "base")
	change := func(content *string, msg string) {
		if content == nil {
			g(t, r, "rm", "-q", "--", name)
			g(t, r, "commit", "-q", "-m", msg)
			return
		}
		commit(t, r, name, *content, msg)
	}
	g(t, r, "switch", "-q", "-c", "side")
	change(side, "side")
	g(t, r, "switch", "-q", "main")
	change(main, "main")
	if _, err := r.Run(context.Background(), nil, op, "side"); err == nil {
		t.Fatalf("%s: expected a conflict", op)
	}
	return r
}

// resolved checks path has no conflict left and holds want (nil: gone from both
// the index and the work tree).
func resolved(t *testing.T, r Runner, name string, want *string) {
	t.Helper()
	if out := g(t, r, "ls-files", "-u"); out != "" {
		t.Errorf("still unmerged:\n%s", out)
	}
	b, err := os.ReadFile(filepath.Join(r.Dir, name))
	if want == nil {
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still in the work tree: %q, %v", name, b, err)
		}
		if out := g(t, r, "ls-files", "--", name); out != "" {
			t.Errorf("%s still in the index", name)
		}
		return
	}
	if err != nil || string(b) != *want {
		t.Errorf("%s = %q, %v; want %q", name, b, err, *want)
	}
	if got := g(t, r, "show", ":0:"+name); got != *want {
		t.Errorf("index = %q, want %q", got, *want)
	}
}

func TestResolve(t *testing.T) {
	mine, other := "main\n", "side\n"
	cases := []struct {
		name       string
		file, op   string
		main, side *string
		take       Side
		want       *string
	}{
		{"merge ours", "f.txt", "merge", &mine, &other, SideOurs, &mine},
		{"merge theirs", "f.txt", "merge", &mine, &other, SideTheirs, &other},
		// A rebase replays main onto side, so the sides swap.
		{"rebase ours is the base", "f.txt", "rebase", &mine, &other, SideOurs, &other},
		{"rebase theirs is the commit", "f.txt", "rebase", &mine, &other, SideTheirs, &mine},
		{"deleted by them, ours", "f.txt", "merge", &mine, nil, SideOurs, &mine},
		{"deleted by them, theirs", "f.txt", "merge", &mine, nil, SideTheirs, nil},
		{"deleted by us, ours", "f.txt", "merge", nil, &other, SideOurs, nil},
		{"deleted by us, theirs", "f.txt", "merge", nil, &other, SideTheirs, &other},
		{"leading dash", "-f.txt", "merge", &mine, &other, SideTheirs, &other},
		{"pathspec magic", ":(top)*", "merge", &mine, &other, SideOurs, &mine},
		{"nested with spaces", "a dir/f g.txt", "merge", &mine, &other, SideTheirs, &other},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := sidesRepo(t, c.file, c.op, c.main, c.side)
			if err := r.Resolve(context.Background(), c.file, c.take); err != nil {
				t.Fatal(err)
			}
			resolved(t, r, c.file, c.want)
		})
	}
}

func TestResolveAddAdd(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := newRepo(t)
	commit(t, r, "base", "base\n", "base")
	g(t, r, "switch", "-q", "-c", "side")
	commit(t, r, "new", "side\n", "side")
	g(t, r, "switch", "-q", "main")
	commit(t, r, "new", "main\n", "main")
	if _, err := r.Run(context.Background(), nil, "merge", "side"); err == nil {
		t.Fatal("expected a conflict")
	}
	if err := r.Resolve(context.Background(), "new", SideTheirs); err != nil {
		t.Fatal(err)
	}
	want := "side\n"
	resolved(t, r, "new", &want)
}

func TestResolveSubmoduleRefused(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	ctx := context.Background()
	r := newRepo(t)
	commit(t, r, "base", "base\n", "base")
	// A gitlink needs no real submodule: any commit hash will do.
	link := func(msg, hash string) {
		g(t, r, "update-index", "--add", "--cacheinfo", "160000,"+hash+",sub")
		g(t, r, "commit", "-q", "-m", msg)
	}
	if err := os.Mkdir(filepath.Join(r.Dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	g(t, r, "switch", "-q", "-c", "side")
	link("side", strings.Repeat("1", 40))
	g(t, r, "switch", "-q", "main")
	if err := os.MkdirAll(filepath.Join(r.Dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link("main", strings.Repeat("2", 40))
	if _, err := r.Run(ctx, nil, "merge", "side"); err == nil {
		t.Fatal("expected a conflict")
	}
	if err := r.Resolve(ctx, "sub", SideOurs); !errors.Is(err, ErrUnsupportedConflict) {
		t.Errorf("err = %v", err)
	}
}

// A rename/rename conflict leaves the old name deleted by both (DD) and each
// new name added by one side (AU, UA).
func TestResolveRenameRename(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	ctx := context.Background()
	r := newRepo(t)
	body := "one\ntwo\nthree\n"
	commit(t, r, "old", body, "base")
	g(t, r, "switch", "-q", "-c", "side")
	g(t, r, "mv", "old", "theirs.txt")
	g(t, r, "commit", "-q", "-m", "side")
	g(t, r, "switch", "-q", "main")
	g(t, r, "mv", "old", "ours.txt")
	g(t, r, "commit", "-q", "-m", "main")
	if _, err := r.Run(ctx, nil, "merge", "side"); err == nil {
		t.Fatal("expected a conflict")
	}
	for path, side := range map[string]Side{"old": SideOurs, "ours.txt": SideOurs, "theirs.txt": SideOurs} {
		if err := r.Resolve(ctx, path, side); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	resolved(t, r, "ours.txt", &body)
	resolved(t, r, "old", nil)
	resolved(t, r, "theirs.txt", nil)
}

func TestResolveRefusals(t *testing.T) {
	ctx := context.Background()
	mine, other := "main\n", "side\n"

	t.Run("already staged", func(t *testing.T) {
		r := sidesRepo(t, "f.txt", "merge", &mine, &other)
		write(t, r, "f.txt", "by hand\n")
		g(t, r, "add", "--", "f.txt")
		for _, s := range []Side{SideOurs, SideTheirs} {
			if err := r.Resolve(ctx, "f.txt", s); !errors.Is(err, ErrNotUnmerged) {
				t.Errorf("err = %v", err)
			}
		}
		want := "by hand\n"
		resolved(t, r, "f.txt", &want)
	})

	t.Run("invalid side and path", func(t *testing.T) {
		r := sidesRepo(t, "f.txt", "merge", &mine, &other)
		if err := r.Resolve(ctx, "f.txt", Side(0)); err == nil {
			t.Error("side 0 accepted")
		}
		for _, p := range []string{"", "../f.txt", "/etc/passwd", "."} {
			if err := r.Resolve(ctx, p, SideOurs); err == nil {
				t.Errorf("path %q accepted", p)
			}
		}
	})

	t.Run("path is now a directory", func(t *testing.T) {
		r := sidesRepo(t, "f.txt", "merge", &mine, &other)
		if err := os.Remove(filepath.Join(r.Dir, "f.txt")); err != nil {
			t.Fatal(err)
		}
		write(t, r, "f.txt/keep", "precious\n")
		if err := r.Resolve(ctx, "f.txt", SideOurs); err == nil {
			t.Fatal("resolved over a directory")
		}
		if _, err := os.Stat(filepath.Join(r.Dir, "f.txt", "keep")); err != nil {
			t.Fatalf("file lost: %v", err)
		}
	})

	t.Run("parent is now a symlink", func(t *testing.T) {
		r := sidesRepo(t, "d/f.txt", "merge", &mine, &other)
		outside := t.TempDir()
		if err := os.RemoveAll(filepath.Join(r.Dir, "d")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(r.Dir, "d")); err != nil {
			t.Skip(err)
		}
		if err := r.Resolve(ctx, "d/f.txt", SideOurs); err == nil {
			t.Fatal("resolved through a symlink")
		}
		if _, err := os.Lstat(filepath.Join(r.Dir, "d")); err != nil {
			t.Fatalf("symlink removed: %v", err)
		}
		if _, err := r.EditorCmd(ctx, "d/f.txt"); err == nil {
			t.Fatal("editor through a symlink")
		}
	})

	t.Run("symlink conflict", func(t *testing.T) {
		t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
		t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
		r := newRepo(t)
		commit(t, r, "base", "base\n", "base")
		link := func(target string) {
			if err := os.Symlink(target, filepath.Join(r.Dir, "l")); err != nil {
				t.Skip(err)
			}
			g(t, r, "add", "--", "l")
			g(t, r, "commit", "-q", "-m", target)
		}
		g(t, r, "switch", "-q", "-c", "side")
		link("there")
		g(t, r, "switch", "-q", "main")
		link("here")
		if _, err := r.Run(ctx, nil, "merge", "side"); err == nil {
			t.Fatal("expected a conflict")
		}
		if err := r.Resolve(ctx, "l", SideTheirs); !errors.Is(err, ErrUnsupportedConflict) {
			t.Errorf("err = %v", err)
		}
		if _, err := r.EditorCmd(ctx, "l"); err == nil {
			t.Error("editor opened a symlink")
		}
	})
}

func TestEditorCmd(t *testing.T) {
	ctx := context.Background()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := newRepo(t)
	// A name the shell would mangle or run if it ever parsed it.
	name := "a b;$(touch pwned) 'q\".txt"
	write(t, r, name, "x\n")
	run := func(t *testing.T, want string) {
		t.Helper()
		write(t, r, name, "x\n")
		cmd, err := r.EditorCmd(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		b, err := os.ReadFile(filepath.Join(r.Dir, name))
		if err != nil || string(b) != want {
			t.Errorf("content = %q, %v; want %q", b, err, want)
		}
		if _, err := os.Stat(filepath.Join(r.Dir, "pwned")); err == nil {
			t.Error("the path was run by the shell")
		}
	}
	// The editor is a shell snippet; the appended path becomes $1 of f.
	editor := func(word string) string { return `f() { echo ` + word + ` > "$1"; }; f` }
	g(t, r, "config", "core.editor", editor("config"))

	t.Run("core.editor when GIT_EDITOR is unset", func(t *testing.T) {
		t.Setenv("GIT_EDITOR", "")
		os.Unsetenv("GIT_EDITOR")
		run(t, "config\n")
	})
	t.Run("GIT_EDITOR wins", func(t *testing.T) {
		t.Setenv("GIT_EDITOR", editor("env"))
		run(t, "env\n")
	})
	t.Run("refusals", func(t *testing.T) {
		write(t, r, "dir/x", "x\n")
		for _, p := range []string{"missing", "dir", "../outside", ""} {
			if _, err := r.EditorCmd(ctx, p); err == nil {
				t.Errorf("path %q accepted", p)
			}
		}
	})
	t.Run("redirect variables are dropped", func(t *testing.T) {
		t.Setenv("GIT_EDITOR", "true")
		t.Setenv("GIT_DIR", "/nowhere")
		cmd, err := r.EditorCmd(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		for _, kv := range cmd.Env {
			if strings.HasPrefix(kv, "GIT_DIR=") {
				t.Errorf("env keeps %s", kv)
			}
		}
	})
}
