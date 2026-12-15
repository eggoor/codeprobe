package cli

import (
	"flag"

	"github.com/eggoor/codeprobe/internal/app"
)

// RegisterRoleFlag registers the operating role flag.
func RegisterRoleFlag(flags *flag.FlagSet) *string {
	return flags.String("role", "", "Operating role: enhancer or examiner")
}

// ParseRoleFlag validates the selected operating role.
func ParseRoleFlag(value string) (app.Role, error) {
	return app.ParseRole(value)
}
