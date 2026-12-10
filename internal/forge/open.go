package forge

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/alexnakagama/branchy/internal/git"
)

// OpenURL opens an https URL in the user's browser. It returns once the opener
// has started.
func OpenURL(url string) error {
	// Anything else could be read as a file, a program or an option.
	if !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("open %q: not an https URL", url)
	}
	name, args := opener(runtime.GOOS)
	// CommandContext because Isolate sets Cancel, which Start rejects otherwise.
	cmd := exec.CommandContext(context.Background(), name, append(args, url)...)
	git.Isolate(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open browser: %w", err)
	}
	// Reap the opener without making the caller wait for it.
	go func() { _ = cmd.Wait() }()
	return nil
}

// opener returns the command that opens a URL on goos.
func opener(goos string) (string, []string) {
	switch goos {
	case "darwin":
		return "open", nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler"}
	}
	return "xdg-open", nil
}
