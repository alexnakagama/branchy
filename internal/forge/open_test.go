package forge

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestOpenURL(t *testing.T) {
	for _, bad := range []string{"", "-h", "http://example.com", "file:///etc/passwd", "/bin/sh"} {
		if err := OpenURL(bad); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}

	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "got")
	name, _ := opener(runtime.GOOS)
	script := "#!/bin/sh\nprintf %s \"$1\" > '" + out + ".tmp' && mv '" + out + ".tmp' '" + out + "'\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	const url = "https://github.com/o/r/pull/1"
	if err := OpenURL(url); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := os.ReadFile(out)
		if err == nil {
			if string(got) != url {
				t.Errorf("opened %q, want %q", got, url)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("opener never ran")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
