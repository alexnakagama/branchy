//go:build !unix

package git

import "os/exec"

// Isolate does nothing on this platform.
func Isolate(cmd *exec.Cmd) {}
