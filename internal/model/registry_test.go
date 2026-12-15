package model

import "testing"

func TestRegistryRegisterAndGet(t *testing.T) {
	registry := NewRegistry()
	want := Model{Name: "alpha", Provider: "ollama", ModelID: "alpha:latest"}

	if err := registry.Register(want); err != nil {
		t.Fatal(err)
	}

	got, ok := registry.Get("alpha")
	if !ok {
		t.Fatal("registered model not found")
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestRegistryRejectsInvalidModels(t *testing.T) {
	tests := []struct {
		name  string
		model Model
	}{
		{"missing name", Model{Provider: "ollama", ModelID: "x"}},
		{"missing provider", Model{Name: "x", ModelID: "x"}},
		{"missing model ID", Model{Name: "x", Provider: "ollama"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := NewRegistry().Register(test.model); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestRegistryRejectsDuplicates(t *testing.T) {
	registry := NewRegistry()
	model := Model{Name: "alpha", Provider: "ollama", ModelID: "alpha"}

	if err := registry.Register(model); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(model); err == nil {
		t.Fatal("expected duplicate registration error")
	}
}

func TestRegistryListSorted(t *testing.T) {
	registry := NewRegistry()
	for _, name := range []string{"gamma", "alpha", "beta"} {
		if err := registry.Register(Model{Name: name, Provider: "ollama", ModelID: name}); err != nil {
			t.Fatal(err)
		}
	}

	got := registry.List()
	if len(got) != 3 {
		t.Fatalf("got %d models, want 3", len(got))
	}
	for i, want := range []string{"alpha", "beta", "gamma"} {
		if got[i].Name != want {
			t.Errorf("model %d: got %q, want %q", i, got[i].Name, want)
		}
	}
}
