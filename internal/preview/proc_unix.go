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

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}
