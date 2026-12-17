package stack

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type fakeAdapter struct {
	info           AdapterInfo
	parseSelector  func(string) (Request, bool, error)
	detectEvidence func(context.Context, *ProjectContext) ([]Evidence, error)
	resolveSpec    func(context.Context, ResolveInput) (Spec, error)
	detectCalls    int
	lastResolve    *ResolveInput
}

func (f *fakeAdapter) Info() AdapterInfo {
	return f.info
}

func (f *fakeAdapter) ParseSelector(selector string) (Request, bool, error) {
	if f.parseSelector != nil {
		return f.parseSelector(selector)
	}
	normalized := strings.ToLower(strings.TrimSpace(selector))
	if normalized == strings.ToLower(string(f.info.StackID)) {
		return Request{StackID: f.info.StackID, Selector: selector, Source: SourceExplicit}, true, nil
	}
	for _, alias := range f.info.Aliases {
		if normalized == strings.ToLower(alias) {
			return Request{StackID: f.info.StackID, Selector: selector, Source: SourceExplicit}, true, nil
		}
	}
	return Request{}, false, nil
}

func (f *fakeAdapter) Detect(ctx context.Context, project *ProjectContext) ([]Evidence, error) {
	f.detectCalls++
	if f.detectEvidence != nil {
		return f.detectEvidence(ctx, project)
	}
	return nil, nil
}

func (f *fakeAdapter) Resolve(ctx context.Context, input ResolveInput) (Spec, error) {
	copied := input
	copied.Request.Constraints = cloneStringMap(input.Request.Constraints)
	copied.Evidence = cloneEvidence(input.Evidence)
	f.lastResolve = &copied
	if f.resolveSpec != nil {
		return f.resolveSpec(ctx, input)
	}
	return fakeSpec(f.info.StackID, string(f.info.StackID)), nil
}

func fakeSpec(id ID, displayName string) Spec {
	return Spec{
		ID:          id,
		DisplayName: displayName,
		Language: Language{
			Name:    string(id),
			Version: "test-language-version",
		},
		Runtime: &Component{
			Name:    "test-runtime",
			Version: "test-runtime-version",
		},
		Toolchain: []ToolchainVersion{{
			Name:       "test-toolchain",
			Constraint: "latest",
			Resolved:   "test-toolchain-version",
		}},
	}
}

func cloneStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func writeProjectFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("create project directory for %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write project file %s: %v", rel, err)
	}
}

func mustRegister(t *testing.T, registry *Registry, adapters ...Adapter) {
	t.Helper()
	for _, adapter := range adapters {
		if err := registry.Register(adapter); err != nil {
			t.Fatalf("register adapter %q: %v", adapter.Info().ID, err)
		}
	}
}

func codeProbeRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}
