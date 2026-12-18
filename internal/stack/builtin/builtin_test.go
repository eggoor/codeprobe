package builtin

import (
	"testing"

	"github.com/eggoor/codeprobe/internal/stack"
)

func TestRegistry(t *testing.T) {
	registry, err := Registry()
	if err != nil {
		t.Fatalf("Registry() error = %v", err)
	}
	for _, id := range []stack.ID{stack.IDCSharpDotNet, "python-cpython"} {
		adapter, ok := registry.Get(id)
		if !ok {
			t.Fatalf("stack %q not registered", id)
		}
		if adapter.Info().StackID != id {
			t.Fatalf("adapter %q info stack = %q", id, adapter.Info().StackID)
		}
	}
}
