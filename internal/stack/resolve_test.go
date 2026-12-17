package stack

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type staticDefaultPolicy struct {
	request Request
	err     error
}

func (p staticDefaultPolicy) DefaultRequest(context.Context) (Request, error) {
	return p.request, p.err
}

func TestCSharpDefaultPolicyBoundary(t *testing.T) {
	request, err := CSharpDefaultPolicy{}.DefaultRequest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if request.StackID != IDCSharpDotNet || request.Source != SourceDefault {
		t.Fatalf("default request = %+v", request)
	}
	if request.Selector != "" || len(request.Constraints) != 0 {
		t.Fatalf("default policy must leave version/framework resolution to the adapter: %+v", request)
	}
}

func TestResolveExplicitSelectionWins(t *testing.T) {
	projectDir := t.TempDir()
	writeProjectFile(t, projectDir, "App.csproj", "<Project />")
	writeProjectFile(t, projectDir, "go.mod", "module example.com/target\n")

	csharp := &fakeAdapter{info: AdapterInfo{
		ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet, Aliases: []string{"cs"},
	}}
	goAdapter := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-go", Version: "1.0.0", StackID: "go"},
		detectEvidence: func(_ context.Context, project *ProjectContext) ([]Evidence, error) {
			if project.HasFile("go.mod") {
				return []Evidence{{Kind: "project_file", Path: "go.mod", Reliable: true}}, nil
			}
			return nil, nil
		},
	}
	registry := NewRegistry()
	mustRegister(t, registry, csharp, goAdapter)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := resolver.Resolve(context.Background(), ResolveOptions{
		Selector:   "cs",
		ProjectDir: projectDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Source != SourceExplicit {
		t.Fatalf("source = %q, want explicit", resolved.Source)
	}
	if resolved.Spec.ID != IDCSharpDotNet {
		t.Fatalf("stack ID = %q, want %q", resolved.Spec.ID, IDCSharpDotNet)
	}
	if resolved.Adapter != (AdapterIdentity{ID: "adapter-csharp", Version: "1.0.0"}) {
		t.Fatalf("adapter = %+v", resolved.Adapter)
	}
	if len(resolved.Evidence) != 1 || resolved.Evidence[0].Kind != EvidenceKindExplicitSelector ||
		resolved.Evidence[0].Detail != "cs" || !resolved.Evidence[0].Reliable {
		t.Fatalf("evidence = %+v", resolved.Evidence)
	}
	if len(resolved.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %+v", resolved.Conflicts)
	}
	if csharp.lastResolve == nil || csharp.lastResolve.Request.Source != SourceExplicit ||
		csharp.lastResolve.Request.Selector != "cs" {
		t.Fatalf("resolver did not pass explicit request to adapter: %+v", csharp.lastResolve)
	}
	if csharp.detectCalls != 0 || goAdapter.detectCalls != 0 {
		t.Fatal("explicit selection must not run implicit detection")
	}
}

func TestResolveAdapterParsedSelector(t *testing.T) {
	csharp := &fakeAdapter{info: AdapterInfo{
		ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet,
	}}
	csharp.parseSelector = func(selector string) (Request, bool, error) {
		if selector == "csharp@preview" {
			return Request{
				StackID:     IDCSharpDotNet,
				Constraints: map[string]string{"language": "preview"},
			}, true, nil
		}
		return Request{}, false, nil
	}
	goAdapter := &fakeAdapter{info: AdapterInfo{
		ID: "adapter-go", Version: "1.0.0", StackID: "go",
	}}
	registry := NewRegistry()
	mustRegister(t, registry, csharp, goAdapter)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := resolver.Resolve(context.Background(), ResolveOptions{Selector: "csharp@preview"})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Source != SourceExplicit || resolved.Spec.ID != IDCSharpDotNet {
		t.Fatalf("resolved = %+v", resolved)
	}
	if csharp.lastResolve == nil || csharp.lastResolve.Request.Constraints["language"] != "preview" {
		t.Fatalf("parsed constraints not passed to adapter: %+v", csharp.lastResolve)
	}
}

func TestResolveUnsupportedExplicitSelector(t *testing.T) {
	csharp := &fakeAdapter{info: AdapterInfo{
		ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet, Aliases: []string{"cs"},
	}}
	registry := NewRegistry()
	mustRegister(t, registry, csharp)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := resolver.Resolve(context.Background(), ResolveOptions{Selector: "rust"})
	if err == nil {
		t.Fatal("expected error for unsupported selector")
	}
	if !errors.Is(err, ErrUnsupportedSelector) {
		t.Fatalf("error = %v, want ErrUnsupportedSelector", err)
	}
	var unsupported *UnsupportedSelectorError
	if !errors.As(err, &unsupported) {
		t.Fatalf("error type = %T, want *UnsupportedSelectorError", err)
	}
	if unsupported.Selector != "rust" {
		t.Fatalf("selector = %q", unsupported.Selector)
	}
	if !reflect.DeepEqual(unsupported.Available, []ID{IDCSharpDotNet}) {
		t.Fatalf("available = %v", unsupported.Available)
	}
	if !strings.Contains(err.Error(), "rust") || !strings.Contains(err.Error(), string(IDCSharpDotNet)) {
		t.Fatalf("error message is not descriptive: %v", err)
	}
	if resolved.Spec.ID != "" || resolved.Source != "" {
		t.Fatalf("failed resolution must not select a stack: %+v", resolved)
	}
}

func TestResolveAmbiguousExplicitSelector(t *testing.T) {
	alpha := &fakeAdapter{info: AdapterInfo{ID: "adapter-alpha", Version: "1.0.0", StackID: "alpha"}}
	zeta := &fakeAdapter{info: AdapterInfo{ID: "adapter-zeta", Version: "1.0.0", StackID: "zeta"}}
	for _, adapter := range []*fakeAdapter{zeta, alpha} {
		a := adapter
		a.parseSelector = func(string) (Request, bool, error) {
			return Request{StackID: a.info.StackID}, true, nil
		}
	}
	registry := NewRegistry()
	mustRegister(t, registry, zeta, alpha)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolver.Resolve(context.Background(), ResolveOptions{Selector: "shared"})
	if !errors.Is(err, ErrAmbiguousSelector) {
		t.Fatalf("error = %v, want ErrAmbiguousSelector", err)
	}
	var ambiguous *AmbiguousSelectorError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("error type = %T", err)
	}
	if !reflect.DeepEqual(ambiguous.Candidates, []ID{"alpha", "zeta"}) {
		t.Fatalf("candidates = %v", ambiguous.Candidates)
	}
}

func TestResolveImplicitSelection(t *testing.T) {
	projectDir := t.TempDir()
	writeProjectFile(t, projectDir, "App.csproj", "<Project />")

	csharp := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet},
		detectEvidence: func(_ context.Context, project *ProjectContext) ([]Evidence, error) {
			if project.HasFile("App.csproj") {
				return []Evidence{{
					Kind: "project_file", Path: "App.csproj", Detail: "csharp project", Reliable: true,
				}}, nil
			}
			return nil, nil
		},
	}
	goAdapter := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-go", Version: "1.0.0", StackID: "go"},
		detectEvidence: func(_ context.Context, project *ProjectContext) ([]Evidence, error) {
			if project.HasFile("go.mod") {
				return []Evidence{{Kind: "project_file", Path: "go.mod", Reliable: true}}, nil
			}
			return nil, nil
		},
	}
	registry := NewRegistry()
	mustRegister(t, registry, goAdapter, csharp)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := resolver.Resolve(context.Background(), ResolveOptions{ProjectDir: projectDir})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Source != SourceInferred {
		t.Fatalf("source = %q, want inferred", resolved.Source)
	}
	if resolved.Spec.ID != IDCSharpDotNet {
		t.Fatalf("stack ID = %q, want %q", resolved.Spec.ID, IDCSharpDotNet)
	}
	if len(resolved.Evidence) != 1 {
		t.Fatalf("evidence = %+v", resolved.Evidence)
	}
	evidence := resolved.Evidence[0]
	if evidence.StackID != IDCSharpDotNet || evidence.AdapterID != "adapter-csharp" ||
		evidence.Kind != "project_file" || evidence.Path != "App.csproj" || !evidence.Reliable {
		t.Fatalf("evidence = %+v", evidence)
	}
	if len(resolved.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %+v", resolved.Conflicts)
	}
	if csharp.lastResolve == nil || csharp.lastResolve.Request.Source != SourceInferred ||
		csharp.lastResolve.Request.StackID != IDCSharpDotNet {
		t.Fatalf("adapter request = %+v", csharp.lastResolve)
	}
	if csharp.lastResolve.Project == nil || !csharp.lastResolve.Project.HasFile("App.csproj") {
		t.Fatal("inferred resolution must pass the project context to the adapter")
	}
	if csharp.detectCalls != 1 || goAdapter.detectCalls != 1 {
		t.Fatalf("detect calls = csharp:%d go:%d, want 1 each", csharp.detectCalls, goAdapter.detectCalls)
	}
}

func TestResolveDefaultSelection(t *testing.T) {
	t.Run("no project uses configured default", func(t *testing.T) {
		csharp := &fakeAdapter{
			info: AdapterInfo{ID: "adapter-csharp", Version: "2.0.0", StackID: IDCSharpDotNet},
			resolveSpec: func(_ context.Context, input ResolveInput) (Spec, error) {
				if input.Request.Source != SourceDefault {
					t.Errorf("request source = %q, want default", input.Request.Source)
				}
				return Spec{
					ID:          IDCSharpDotNet,
					DisplayName: "C# / .NET",
					Language:    Language{Name: "csharp", Version: "resolved-language"},
					Runtime:     &Component{Name: ".NET", Version: "resolved-runtime"},
					Toolchain: []ToolchainVersion{{
						Name: "dotnet-sdk", Constraint: "latest-lts", Resolved: "resolved-sdk",
					}},
				}, nil
			},
		}
		registry := NewRegistry()
		mustRegister(t, registry, csharp)
		resolver, err := NewResolver(registry, nil)
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := resolver.Resolve(context.Background(), ResolveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if resolved.Source != SourceDefault {
			t.Fatalf("source = %q, want default", resolved.Source)
		}
		if resolved.Spec.ID != IDCSharpDotNet || resolved.Spec.Language.Version != "resolved-language" ||
			resolved.Spec.Runtime == nil || resolved.Spec.Runtime.Version != "resolved-runtime" ||
			len(resolved.Spec.Toolchain) != 1 || resolved.Spec.Toolchain[0].Resolved != "resolved-sdk" {
			t.Fatalf("spec = %+v", resolved.Spec)
		}
		if resolved.Adapter != (AdapterIdentity{ID: "adapter-csharp", Version: "2.0.0"}) {
			t.Fatalf("adapter = %+v", resolved.Adapter)
		}
		if len(resolved.Conflicts) != 0 {
			t.Fatalf("unexpected conflicts: %+v", resolved.Conflicts)
		}
		if !hasEvidenceKind(resolved.Evidence, EvidenceKindDefaultPolicy) {
			t.Fatalf("result lacks default-policy evidence: %+v", resolved.Evidence)
		}
		if csharp.detectCalls != 0 {
			t.Fatal("no project directory must not trigger implicit detection")
		}
		if csharp.lastResolve == nil || len(csharp.lastResolve.Request.Constraints) != 0 {
			t.Fatalf("default request must not hardcode framework/version constraints: %+v", csharp.lastResolve)
		}
	})

	t.Run("weak evidence falls back to default", func(t *testing.T) {
		projectDir := t.TempDir()
		csharp := &fakeAdapter{
			info: AdapterInfo{ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet},
			detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
				return []Evidence{{Kind: "hint", Path: "README.md", Detail: "maybe csharp", Reliable: false}}, nil
			},
		}
		registry := NewRegistry()
		mustRegister(t, registry, csharp)
		resolver, err := NewResolver(registry, nil)
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := resolver.Resolve(context.Background(), ResolveOptions{ProjectDir: projectDir})
		if err != nil {
			t.Fatal(err)
		}
		if resolved.Source != SourceDefault || resolved.Spec.ID != IDCSharpDotNet {
			t.Fatalf("resolved = %+v", resolved)
		}
		if !hasEvidenceKind(resolved.Evidence, EvidenceKindDefaultPolicy) ||
			!hasEvidenceKind(resolved.Evidence, "hint") {
			t.Fatalf("evidence = %+v", resolved.Evidence)
		}
		if csharp.detectCalls != 1 {
			t.Fatalf("detect calls = %d, want 1", csharp.detectCalls)
		}
	})

	t.Run("custom policy and registration errors", func(t *testing.T) {
		goAdapter := &fakeAdapter{
			info: AdapterInfo{ID: "adapter-go", Version: "1.0.0", StackID: "go"},
		}
		registry := NewRegistry()
		mustRegister(t, registry, goAdapter)
		resolver, err := NewResolver(registry, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := resolver.Resolve(context.Background(), ResolveOptions{}); err == nil ||
			!strings.Contains(err.Error(), "not registered") {
			t.Fatalf("missing default stack error = %v", err)
		}

		custom, err := NewResolver(registry, staticDefaultPolicy{
			request: Request{StackID: "go", Source: SourceDefault},
		})
		if err != nil {
			t.Fatal(err)
		}
		resolved, err := custom.Resolve(context.Background(), ResolveOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if resolved.Spec.ID != "go" || resolved.Source != SourceDefault {
			t.Fatalf("custom default resolved = %+v", resolved)
		}

		broken, err := NewResolver(registry, staticDefaultPolicy{err: errors.New("boom")})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := broken.Resolve(context.Background(), ResolveOptions{}); err == nil ||
			!strings.Contains(err.Error(), "boom") {
			t.Fatalf("broken policy error = %v", err)
		}

		empty, err := NewResolver(registry, staticDefaultPolicy{request: Request{}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := empty.Resolve(context.Background(), ResolveOptions{}); err == nil {
			t.Fatal("default policy without stack ID must fail")
		}
	})
}

func TestResolveAmbiguousEvidenceRecorded(t *testing.T) {
	projectDir := t.TempDir()
	writeProjectFile(t, projectDir, "App.csproj", "<Project />")
	writeProjectFile(t, projectDir, "go.mod", "module example.com/target\n")

	csharp := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet},
		detectEvidence: func(_ context.Context, project *ProjectContext) ([]Evidence, error) {
			if project.HasFile("App.csproj") {
				return []Evidence{{Kind: "project_file", Path: "App.csproj", Reliable: true}}, nil
			}
			return nil, nil
		},
	}
	goAdapter := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-go", Version: "1.0.0", StackID: "go"},
		detectEvidence: func(_ context.Context, project *ProjectContext) ([]Evidence, error) {
			if project.HasFile("go.mod") {
				return []Evidence{{Kind: "project_file", Path: "go.mod", Reliable: true}}, nil
			}
			return nil, nil
		},
	}
	registry := NewRegistry()
	mustRegister(t, registry, csharp, goAdapter)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := resolver.Resolve(context.Background(), ResolveOptions{ProjectDir: projectDir})
	if err == nil {
		t.Fatal("expected ambiguous evidence error")
	}
	if !errors.Is(err, ErrAmbiguousStack) {
		t.Fatalf("error = %v, want ErrAmbiguousStack", err)
	}
	var ambiguous *AmbiguousEvidenceError
	if !errors.As(err, &ambiguous) {
		t.Fatalf("error type = %T, want *AmbiguousEvidenceError", err)
	}
	wantCandidates := []ID{IDCSharpDotNet, "go"}
	if !reflect.DeepEqual(ambiguous.Candidates, wantCandidates) {
		t.Fatalf("error candidates = %v, want %v", ambiguous.Candidates, wantCandidates)
	}
	if len(ambiguous.Conflicts) != 1 || ambiguous.Conflicts[0].Kind != ConflictAmbiguousEvidence {
		t.Fatalf("error conflicts = %+v", ambiguous.Conflicts)
	}
	if resolved.Spec.ID != "" || resolved.Source != "" {
		t.Fatalf("ambiguous evidence must not guess a stack: %+v", resolved)
	}
	if len(resolved.Conflicts) != 1 || resolved.Conflicts[0].Kind != ConflictAmbiguousEvidence {
		t.Fatalf("resolution conflicts = %+v", resolved.Conflicts)
	}
	if !reflect.DeepEqual(resolved.Conflicts[0].Candidates, wantCandidates) {
		t.Fatalf("conflict candidates = %v", resolved.Conflicts[0].Candidates)
	}
	if len(resolved.Evidence) != 2 {
		t.Fatalf("resolution evidence = %+v", resolved.Evidence)
	}
	if csharp.lastResolve != nil || goAdapter.lastResolve != nil {
		t.Fatal("ambiguous resolution must not invoke adapter Resolve")
	}

	againResolved, againErr := resolver.Resolve(context.Background(), ResolveOptions{ProjectDir: projectDir})
	if againErr == nil || againErr.Error() != err.Error() {
		t.Fatalf("ambiguous error is not deterministic: %v vs %v", err, againErr)
	}
	if !reflect.DeepEqual(resolved, againResolved) {
		t.Fatalf("ambiguous resolution is not deterministic:\n%+v\n%+v", resolved, againResolved)
	}
}

func TestResolveExcludesCodeProbeRepository(t *testing.T) {
	repoRoot := codeProbeRepoRoot(t)
	csharp := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet},
	}
	goAdapter := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-go", Version: "1.0.0", StackID: "go"},
		detectEvidence: func(_ context.Context, project *ProjectContext) ([]Evidence, error) {
			if project.HasFile("go.mod") {
				return []Evidence{{Kind: "project_file", Path: "go.mod", Reliable: true}}, nil
			}
			return nil, nil
		},
	}
	registry := NewRegistry()
	mustRegister(t, registry, csharp, goAdapter)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := resolver.Resolve(context.Background(), ResolveOptions{ProjectDir: repoRoot})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Source != SourceDefault || resolved.Spec.ID != IDCSharpDotNet {
		t.Fatalf("resolved = %+v, want default C#", resolved)
	}
	if len(resolved.Conflicts) != 1 || resolved.Conflicts[0].Kind != ConflictExcludedContext {
		t.Fatalf("conflicts = %+v, want excluded context record", resolved.Conflicts)
	}
	if !strings.Contains(resolved.Conflicts[0].Reason, "CodeProbe") {
		t.Fatalf("excluded context reason = %q", resolved.Conflicts[0].Reason)
	}
	if csharp.detectCalls != 0 || goAdapter.detectCalls != 0 {
		t.Fatalf("CodeProbe repository must not be inspected: csharp=%d go=%d", csharp.detectCalls, goAdapter.detectCalls)
	}
}

func TestResolveDeterministicForIdenticalInputs(t *testing.T) {
	projectDir := t.TempDir()
	writeProjectFile(t, projectDir, "App.csproj", "<Project />")

	csharp := &fakeAdapter{
		info: AdapterInfo{ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet},
		detectEvidence: func(_ context.Context, project *ProjectContext) ([]Evidence, error) {
			if project.HasFile("App.csproj") {
				return []Evidence{
					{Path: "App.csproj", Kind: "project_file", Reliable: true},
					{Path: "other.txt", Kind: "hint", Reliable: false},
				}, nil
			}
			return nil, nil
		},
	}
	registry := NewRegistry()
	mustRegister(t, registry, csharp)
	resolver, err := NewResolver(registry, nil)
	if err != nil {
		t.Fatal(err)
	}

	first, err := resolver.Resolve(context.Background(), ResolveOptions{ProjectDir: projectDir})
	if err != nil {
		t.Fatal(err)
	}
	second, err := resolver.Resolve(context.Background(), ResolveOptions{ProjectDir: projectDir})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("resolution is not deterministic:\nfirst:  %+v\nsecond: %+v", first, second)
	}
}

func TestResolveValidatesAdapterOutput(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
	}{
		{
			name: "invalid spec",
			spec: Spec{ID: IDCSharpDotNet, Language: Language{Name: "csharp"}},
		},
		{
			name: "wrong stack ID",
			spec: fakeSpec("other", "Other"),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			csharp := &fakeAdapter{
				info: AdapterInfo{ID: "adapter-csharp", Version: "1.0.0", StackID: IDCSharpDotNet},
				resolveSpec: func(context.Context, ResolveInput) (Spec, error) {
					return test.spec, nil
				},
			}
			registry := NewRegistry()
			mustRegister(t, registry, csharp)
			resolver, err := NewResolver(registry, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := resolver.Resolve(context.Background(), ResolveOptions{Selector: "csharp-dotnet"}); err == nil {
				t.Fatal("expected adapter output validation error")
			}
		})
	}
}

func hasEvidenceKind(evidence []Evidence, kind string) bool {
	for _, item := range evidence {
		if item.Kind == kind {
			return true
		}
	}
	return false
}
