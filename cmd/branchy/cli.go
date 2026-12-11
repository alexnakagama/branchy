package main

import (
	"flag"
	"fmt"
	"io"
	"runtime/debug"
)

const usageText = `branchy is a branch-centric git TUI.

Usage:
  branchy [flags]

Flags:
  -C <dir>        run as if started in <dir> (default ".")
  --no-forge      don't ask GitHub (through gh) for pull requests
  -v, --version   print the version and exit
  -h, --help      print this help and exit

Examples:
  branchy                    open the current repository
  branchy -C path/to/repo    open another one

Press ? inside the app for the keys.
`

type options struct {
	dir     string
	noForge bool
	version bool
}

// parseFlags reads the command line. It returns flag.ErrHelp after printing the
// help to out; any other error has not been printed.
func parseFlags(args []string, out io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("branchy", flag.ContinueOnError)
	// The flag package would print its own errors and usage; run reports them.
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.dir, "C", ".", "")
	fs.BoolVar(&o.noForge, "no-forge", false, "")
	fs.BoolVar(&o.version, "version", false, "")
	fs.BoolVar(&o.version, "v", false, "")
	err := fs.Parse(args)
	switch {
	case err == flag.ErrHelp:
		fmt.Fprint(out, usageText)
	case err != nil:
		err = fmt.Errorf("%w (see branchy --help)", err)
	case fs.NArg() > 0:
		err = fmt.Errorf("unexpected argument %q (see branchy --help)", fs.Arg(0))
	}
	return o, err
}

// versionString describes the build from what Go embeds in the binary: the
// module version, plus the commit when built from a checkout.
func versionString(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Version == "" {
		return "branchy (unknown version)"
	}
	s := "branchy " + info.Main.Version
	for _, kv := range info.Settings {
		if kv.Key == "vcs.revision" {
			s += " (commit " + kv.Value[:min(len(kv.Value), 7)] + ")"
		}
	}
	return s
}
