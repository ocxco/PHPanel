//go:build linux

package panel

import (
	"os/exec"
	"syscall"
)

type processGuard struct{ pid int }

func nativePath(path string) string { return path }

// hideWindow puts each managed child in its own process group so the panel can
// terminate the complete service tree without signalling unrelated processes.
func hideWindow(cmd *exec.Cmd) {
	if cmd == nil || cmd.SysProcAttr != nil && cmd.SysProcAttr.Setsid {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}
func guardProcess(cmd *exec.Cmd) (*processGuard, error) {
	return &processGuard{pid: cmd.Process.Pid}, nil
}
func (g *processGuard) kill() error {
	if g == nil || g.pid <= 0 {
		return nil
	}
	err := syscall.Kill(-g.pid, syscall.SIGKILL)
	if err == syscall.ESRCH {
		return nil
	}
	return err
}
func (g *processGuard) close() {}
