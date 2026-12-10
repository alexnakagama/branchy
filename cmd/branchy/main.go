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
	"github.com/charmbracelet/colorprofile"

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
	noForge := flag.Bool("no-forge", false, "don't ask GitHub (through gh) for pull requests")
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
	ui.SetForge(!*noForge)
	ui.SetSyntax(os.Getenv("BRANCHY_SYNTAX"))           // "off" turns highlighting off
	ui.SetAutoRefresh(os.Getenv("BRANCHY_AUTOREFRESH")) // "off" leaves refreshing to `r`
	ui.SetMouse(os.Getenv("BRANCHY_MOUSE"))             // "off" leaves the mouse to the terminal
	ui.SetDiff(os.Getenv("BRANCHY_DIFF"))               // "split" or "unified"; default picks by width

	theme, query, mono := themeEnv(os.Getenv("BRANCHY_THEME"), os.Getenv("NO_COLOR"))
	// Without colors the palette doesn't matter, so don't ask.
	dark := !query || mono || darkBackground()
	// A signal during the query only cancels appCtx: leave rather than open an
	// app that can't run git.
	if appCtx.Err() != nil {
		return nil
	}
	// The same detection Bubble Tea downsamples colors by.
	basic := !mono && colorprofile.Detect(os.Stdout, os.Environ()) == colorprofile.ANSI
	ui.SetTheme(theme, dark, mono, basic)
	var opts []tea.ProgramOption
	if mono {
		// Bubble Tea itself only honours NO_COLOR values that parse as true.
		opts = append(opts, tea.WithColorProfile(colorprofile.Ascii))
	}

	_, err = tea.NewProgram(ui.NewWithContext(appCtx, root), opts...).Run()
	return err
}
