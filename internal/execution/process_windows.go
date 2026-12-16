//go:build windows

package execution

import (
	"os"
	"os/exec"
)

func configureProcess(command *exec.Cmd) {}

func killProcessTree(command *exec.Cmd) {
	if command == nil || command.Process == nil {
		return
	}
	_ = command.Process.Kill()
}

func processPeakMemory(state *os.ProcessState) *int64 {
	return nil
}
