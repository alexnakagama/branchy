package main

import (
	"errors"
	"flag"
	"io"
	"runtime/debug"
	"strings"
	"testing"
)

func TestParseFlags(t *testing.T) {
	tests := []struct {
		args []string
		want options
	}{
		{nil, options{dir: "."}},
		{[]string{"-C", "repo", "--no-forge"}, options{dir: "repo", noForge: true}},
		{[]string{"--version"}, options{dir: ".", version: true}},
		{[]string{"-v"}, options{dir: ".", version: true}},
	}
	for _, tt := range tests {
		got, err := parseFlags(tt.args, io.Discard)
		if err != nil || got != tt.want {
			t.Errorf("parseFlags(%q) = %+v, %v; want %+v", tt.args, got, err, tt.want)
		}
	}
}

func TestParseFlagsHelp(t *testing.T) {
	for _, arg := range []string{"-h", "--help"} {
		var out strings.Builder
		_, err := parseFlags([]string{arg}, &out)
		if !errors.Is(err, flag.ErrHelp) || out.String() != usageText {
			t.Errorf("parseFlags(%q) = %v, output %q", arg, err, out.String())
		}
	}
}

func TestParseFlagsErrors(t *testing.T) {
	for _, args := range [][]string{{"--nope"}, {"-C"}, {"version"}} {
		var out strings.Builder
		_, err := parseFlags(args, &out)
		if err == nil || !strings.Contains(err.Error(), "branchy --help") || out.Len() != 0 {
			t.Errorf("parseFlags(%q) = %v, output %q", args, err, out.String())
		}
	}
}

func TestVersionString(t *testing.T) {
	info := &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}
	if got, want := versionString(info, true), "branchy v1.2.3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	info.Settings = []debug.BuildSetting{{Key: "vcs.revision", Value: "db525de3197b7721"}}
	if got, want := versionString(info, true), "branchy v1.2.3 (commit db525de)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := versionString(nil, false), "branchy (unknown version)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
