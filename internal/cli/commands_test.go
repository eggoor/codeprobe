package cli

import (
	"testing"
)

func TestExecuteArgsRejectsUnknownCommand(t *testing.T) {
	if err := ExecuteArgs([]string{"frobnicate"}); err == nil {
		t.Fatal("ExecuteArgs() accepted an unknown command")
	}
}

func TestExecuteArgsVersion(t *testing.T) {
	if err := ExecuteArgs([]string{"version"}); err != nil {
		t.Fatalf("ExecuteArgs(version) error = %v", err)
	}
}

func TestExecuteRunRequiresModel(t *testing.T) {
	if err := ExecuteArgs([]string{"run"}); err == nil {
		t.Fatal("ExecuteArgs(run) accepted a missing --model flag")
	}
}
