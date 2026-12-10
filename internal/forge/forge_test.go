package forge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// stubGH puts a shell script named gh first on PATH.
func stubGH(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRun(t *testing.T) {
	stubGH(t, `echo "$* $GH_PROMPT_DISABLED$NO_COLOR$GH_NO_UPDATE_NOTIFIER"`)
	out, err := Client{Dir: t.TempDir()}.run(context.Background(), "pr", "list")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(out)), "pr list 111"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestUnavailable(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	for name, c := range map[string]Client{
		"missing path": {Bin: missing},
		"missing name": {Bin: "branchy-no-such-binary"},
	} {
		if _, err := c.run(context.Background(), "pr"); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s: err = %v, want ErrUnavailable", name, err)
		}
	}

	tests := []struct {
		name, script string
		want         bool
	}{
		{"not logged in", "echo 'run gh auth login' >&2; exit 4", true},
		{"no remotes", "echo 'no git remotes found' >&2; exit 1", true},
		{"no github remote", "echo 'none of the git remotes configured for this repository point to a known GitHub host' >&2; exit 1", true},
		{"other failure", "echo 'HTTP 502' >&2; exit 1", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubGH(t, tc.script)
			_, err := Client{Dir: t.TempDir()}.run(context.Background(), "pr")
			if err == nil || errors.Is(err, ErrUnavailable) != tc.want {
				t.Errorf("err = %v, unavailable want %v", err, tc.want)
			}
		})
	}

	// A bad directory is a real error, not a missing gh.
	stubGH(t, "exit 0")
	if _, err := (Client{Dir: missing}).run(context.Background(), "pr"); err == nil || errors.Is(err, ErrUnavailable) {
		t.Errorf("missing dir: err = %v", err)
	}
}
