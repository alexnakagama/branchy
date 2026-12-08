// Command branchy is a branch-centric git TUI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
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

	// Cancelling the context on exit or SIGTERM stops any git child process.
	appCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Users without a Nerd Font set BRANCHY_ICONS=unicode.
	ui.SetIcons(os.Getenv("BRANCHY_ICONS"))
	ui.SetSyntax(os.Getenv("BRANCHY_SYNTAX")) // "off" turns highlighting off
	_, err = tea.NewProgram(ui.NewWithContext(appCtx, root)).Run()
	return err
}
