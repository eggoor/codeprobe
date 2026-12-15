package cli

import (
	"os"
	"testing"
)

func TestExecuteRejectsMissingRole(t *testing.T) {
	originalArgs := os.Args
	os.Args = []string{"codeprobe"}
	defer func() { os.Args = originalArgs }()

	if err := Execute(); err == nil {
		t.Fatal("Execute() error = nil, want missing-role error")
	}
}

func TestExecuteRejectsInvalidRole(t *testing.T) {
	originalArgs := os.Args
	os.Args = []string{"codeprobe", "--role=invalid"}
	defer func() { os.Args = originalArgs }()

	if err := Execute(); err == nil {
		t.Fatal("Execute() error = nil, want invalid-role error")
	}
}

func TestExecuteAcceptsHelp(t *testing.T) {
	originalArgs := os.Args
	os.Args = []string{"codeprobe", "--help"}
	defer func() { os.Args = originalArgs }()

	if err := Execute(); err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
}
