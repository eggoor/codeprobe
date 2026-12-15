package app

import "fmt"

// Role identifies the CodeProbe operating mode.
type Role string

const (
	RoleEnhancer Role = "enhancer"
	RoleExaminer Role = "examiner"
)

// ParseRole converts a command-line value into a supported role.
func ParseRole(value string) (Role, error) {
	role := Role(value)

	switch role {
	case RoleEnhancer, RoleExaminer:
		return role, nil
	default:
		return "", fmt.Errorf("unknown role %q: expected %q or %q", value, RoleEnhancer, RoleExaminer)
	}
}
