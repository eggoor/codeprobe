package app

import (
	"fmt"

	"github.com/eggoor/codeprobe/internal/workspace"
)

// Run discovers and validates the CodeProbe workspace for the selected role.
func Run(role Role) error {
	ws, err := workspace.Discover("")
	if err != nil {
		return fmt.Errorf("discover workspace: %w", err)
	}

	if err := workspace.Validate(ws); err != nil {
		return fmt.Errorf("validate workspace: %w", err)
	}

	fmt.Printf("CodeProbe %s workspace: %s\n", role, ws.Root)
	return nil
}
