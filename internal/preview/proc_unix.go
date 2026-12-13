//go:build !windows

package preview

import (
	"os/exec"
	"syscall"
)

// setProcessGroup puts the command in its own process group, so that Stop
// also stops the processes it starts (npm starts node, for example).
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup asks the command and its children to stop, or kills
// them with force.
func killProcessGroup(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil {
		return
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	_ = syscall.Kill(-cmd.Process.Pid, sig)
}
