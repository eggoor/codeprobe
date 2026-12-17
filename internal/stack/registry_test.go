package stack

import (
	"slices"
	"testing"
)

func TestRegistryRegisterLookupAndAliases(t *testing.T) {
	csharp := &fakeAdapter{info: AdapterInfo{
		ID:      "adapter-csharp",
		Version: "1.2.3",
		StackID: IDCSharpDotNet,
		Aliases: []string{"csharp", ".NET", "C#"},
	}}
	goAdapter := &fakeAdapter{info: AdapterInfo{
		ID:      "adapter-go",
		Version: "1.0.0",
		StackID: "go",
		Aliases: []string{"golang"},
	}}
	registry := NewRegistry()
	mustRegister(t, registry, csharp, goAdapter)

	got, ok := registry.Get(IDCSharpDotNet)
	if !ok || got != csharp {
		t.Fatalf("Get canonical: got (%v, %v), want csharp adapter", got, ok)
	}
	for _, selector := range []string{"csharp-dotnet", "csharp", " C# ", ".net", ".NET"} {
		got, ok := registry.Lookup(selector)
		if !ok || got != csharp {
			t.Errorf("Lookup(%q) = (%v, %v), want csharp adapter", selector, got, ok)
		}
	}
	if got, ok := registry.Lookup("GOLANG"); !ok || got != goAdapter {
		t.Fatalf("Lookup alias: got (%v, %v), want go adapter", got, ok)
	}
	if got, ok := registry.Lookup("python"); ok || got != nil {
		t.Fatalf("Lookup unknown: got %v, want nil", got)
	}
	canonical, ok := registry.CanonicalID("C#")
	if !ok || canonical != IDCSharpDotNet {
		t.Fatalf("CanonicalID alias = (%q, %v), want %q", canonical, ok, IDCSharpDotNet)
	}

	aliases := registry.Aliases(IDCSharpDotNet)
	wantAliases := []string{".net", "c#", "csharp"}
	if !slices.Equal(aliases, wantAliases) {
		t.Fatalf("Aliases = %v, want %v", aliases, wantAliases)
	}
	aliases[0] = "mutated"
	if got := registry.Aliases(IDCSharpDotNet); !slices.Equal(got, wantAliases) {
		t.Fatal("Aliases returned mutable registry storage")
	}

	ids := registry.StackIDs()
	wantIDs := []ID{IDCSharpDotNet, "go"}
	if !slices.Equal(ids, wantIDs) {
		t.Fatalf("StackIDs = %v, want %v", ids, wantIDs)
	}
	list := registry.List()
	if len(list) != 2 || list[0] != csharp || list[1] != goAdapter {
		t.Fatalf("List = %v, want adapters sorted by canonical ID", list)
	}
}

func TestRegistryRejectsDuplicateRegistrations(t *testing.T) {
	baseCSharp := &fakeAdapter{info: AdapterInfo{
		ID:      "adapter-csharp",
		Version: "1.0.0",
		StackID: IDCSharpDotNet,
		Aliases: []string{"csharp"},
	}}
	baseGo := &fakeAdapter{info: AdapterInfo{
		ID:      "adapter-go",
		Version: "1.0.0",
		StackID: "go",
		Aliases: []string{"golang"},
	}}

	tests := []struct {
		name       string
		duplicate  Adapter
		keepLookup string
		wantOwner  Adapter
	}{
		{
			name: "duplicate canonical stack ID",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-csharp-other", Version: "1.0.0", StackID: IDCSharpDotNet,
			}},
			keepLookup: "csharp",
			wantOwner:  baseCSharp,
		},
		{
			name: "duplicate adapter ID",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-go", Version: "2.0.0", StackID: "rust", Aliases: []string{"cargo"},
			}},
			keepLookup: "golang",
			wantOwner:  baseGo,
		},
		{
			name: "alias collides with canonical ID",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-rust", Version: "1.0.0", StackID: "rust", Aliases: []string{"GO"},
			}},
			keepLookup: "go",
			wantOwner:  baseGo,
		},
		{
			name: "alias collides with existing alias",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-rust", Version: "1.0.0", StackID: "rust", Aliases: []string{"golang"},
			}},
			keepLookup: "golang",
			wantOwner:  baseGo,
		},
		{
			name: "duplicate alias within adapter",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-rust", Version: "1.0.0", StackID: "rust", Aliases: []string{"rustc", "RUSTC"},
			}},
			keepLookup: "golang",
			wantOwner:  baseGo,
		},
		{
			name: "alias equals own canonical ID",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-rust", Version: "1.0.0", StackID: "rust", Aliases: []string{"rust"},
			}},
			keepLookup: "golang",
			wantOwner:  baseGo,
		},
		{
			name: "invalid canonical ID",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-rust", Version: "1.0.0", StackID: "Rust",
			}},
			keepLookup: "golang",
			wantOwner:  baseGo,
		},
		{
			name: "missing adapter version",
			duplicate: &fakeAdapter{info: AdapterInfo{
				ID: "adapter-rust", Version: "", StackID: "rust",
			}},
			keepLookup: "golang",
			wantOwner:  baseGo,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			mustRegister(t, registry, baseCSharp, baseGo)
			beforeIDs := registry.StackIDs()
			if err := registry.Register(test.duplicate); err == nil {
				t.Fatal("expected registration error")
			}
			if err := registry.Register(test.duplicate); err == nil {
				t.Fatal("duplicate registration must stay rejected deterministically")
			}
			got, ok := registry.Lookup(test.keepLookup)
			if !ok || got != test.wantOwner {
				t.Fatalf("existing registration was replaced or lost for %q", test.keepLookup)
			}
			if ids := registry.StackIDs(); !slices.Equal(ids, beforeIDs) {
				t.Fatalf("failed registration mutated registry: got %v, want %v", ids, beforeIDs)
			}
		})
	}
}
