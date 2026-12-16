//go:build unix

package execution

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func configureProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessTree(command *exec.Cmd) {
	if command == nil || command.Process == nil {
		return
	}
	pid := command.Process.Pid
	// Kill the whole process group; generated code may spawn children.
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = command.Process.Kill()
}

func processPeakMemory(state *os.ProcessState) *int64 {
	if state == nil {
		return nil
	}
	usage, ok := state.SysUsage().(*syscall.Rusage)
	if !ok || usage == nil {
		return nil
	}
	value := usage.Maxrss
	if runtime.GOOS == "linux" {
		// Linux reports KiB.
		value *= 1024
	}
	if value <= 0 {
		return nil
	}
	return &value
}
