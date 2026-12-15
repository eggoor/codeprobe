package cli

import (
	"flag"
	"testing"

	"github.com/eggoor/codeprobe/internal/app"
)

func TestRegisterRoleFlag(t *testing.T) {
	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	got := RegisterRoleFlag(flags)

	if got == nil {
		t.Fatal("RegisterRoleFlag() returned nil")
	}
	if *got != "" {
		t.Errorf("default role = %q, want empty string", *got)
	}
	if err := flags.Parse([]string{"--role=enhancer"}); err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if *got != string(app.RoleEnhancer) {
		t.Errorf("role = %q, want %q", *got, app.RoleEnhancer)
	}
}

func TestParseRoleFlag(t *testing.T) {
	got, err := ParseRoleFlag("examiner")
	if err != nil {
		t.Fatalf("ParseRoleFlag() error = %v", err)
	}
	if got != app.RoleExaminer {
		t.Errorf("ParseRoleFlag() = %q, want %q", got, app.RoleExaminer)
	}

	if _, err := ParseRoleFlag("invalid"); err == nil {
		t.Fatal("ParseRoleFlag() error = nil, want an error")
	}
}
