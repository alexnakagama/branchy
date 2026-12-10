//go:build unix

package git

import (
	"os/exec"
	"syscall"
)

// Isolate starts a command in its own session, so neither it nor the hooks and
// ssh processes it spawns can open the controlling tty and draw over the TUI. On
// cancellation it sends SIGTERM to the whole process group, so git can release
// index.lock and hooks stop; WaitDelay is the SIGKILL fallback.
func Isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
}
