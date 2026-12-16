//go:build !darwin

package execution

import "fmt"

func newSandboxBackend(config Config) (Backend, error) {
	return nil, fmt.Errorf("the sandbox-exec backend is only available on macOS; use Docker")
}
