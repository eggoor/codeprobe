package builtin

import (
	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/csharp"
	"github.com/eggoor/codeprobe/internal/stack/python"
)

// Registry returns a registry containing the built-in stack adapters.
func Registry() (*stack.Registry, error) {
	registry := stack.NewRegistry()
	for _, adapter := range []stack.Adapter{csharp.New(), python.New()} {
		if err := registry.Register(adapter); err != nil {
			return nil, err
		}
	}
	return registry, nil
}
