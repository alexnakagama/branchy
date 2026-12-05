// Command branchy is a branch-centric git TUI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/alexnakagama/branchy/internal/git"
	"github.com/alexnakagama/branchy/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "branchy:", err)
		os.Exit(1)
	}
}

func run() error {
	dir := flag.String("C", ".", "run as if started in `dir`")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	root, err := git.RepoRoot(ctx, *dir)
	cancel()
	switch {
	case errors.Is(err, git.ErrNotARepo):
		return fmt.Errorf("%s is not inside a git repository", *dir)
	case errors.Is(err, git.ErrBareRepo):
		return fmt.Errorf("%s is a bare repository; branchy needs a work tree", *dir)
	case err != nil:
		return err
	}

	_, err = tea.NewProgram(ui.New(root)).Run()
	return err
}
