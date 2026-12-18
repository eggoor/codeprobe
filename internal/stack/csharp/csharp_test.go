package csharp_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/csharp"
)

func TestInfo(t *testing.T) {
	info := csharp.New().Info()
	if info.ID != "codeprobe-csharp" {
		t.Fatalf("ID = %q, want codeprobe-csharp", info.ID)
	}
	if info.Version != "1" {
		t.Fatalf("Version = %q, want 1", info.Version)
	}
	if info.StackID != stack.IDCSharpDotNet {
		t.Fatalf("StackID = %q, want %q", info.StackID, stack.IDCSharpDotNet)
	}
	wantAliases := []string{"csharp", "c#", "dotnet", ".net"}
	if len(info.Aliases) != len(wantAliases) {
		t.Fatalf("Aliases = %v, want %v", info.Aliases, wantAliases)
	}
	for i, alias := range wantAliases {
		if info.Aliases[i] != alias {
			t.Fatalf("Aliases = %v, want %v", info.Aliases, wantAliases)
		}
	}
}

func TestParseSelector(t *testing.T) {
	adapter := csharp.New()
	tests := []struct {
		name     string
		selector string
		handled  bool
		wantTFM  string
		wantErr  bool
	}{
		{name: "canonical", selector: "csharp-dotnet", handled: true},
		{name: "alias csharp", selector: "CSharp", handled: true},
		{name: "alias c#", selector: "c#", handled: true},
		{name: "alias dotnet", selector: ".NET", handled: true},
		{name: "explicit net tfm", selector: "csharp@net11.0", handled: true, wantTFM: "net11.0"},
		{name: "bare version suffix", selector: "CSHARP@11.0", handled: true, wantTFM: "net11.0"},
		{name: "alias with tfm", selector: "dotnet@net10.0", handled: true, wantTFM: "net10.0"},
		{name: "invalid framework", selector: "csharp@net11", handled: true, wantErr: true},
		{name: "empty framework", selector: "csharp@", handled: true, wantErr: true},
		{name: "bad framework", selector: "dotnet@foo", handled: true, wantErr: true},
		{name: "other stack", selector: "go", handled: false},
		{name: "other stack with suffix", selector: "rust@net8.0", handled: false},
		{name: "empty selector", selector: "", handled: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request, handled, err := adapter.ParseSelector(tt.selector)
			if handled != tt.handled {
				t.Fatalf("handled = %v, want %v", handled, tt.handled)
			}
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.handled {
				return
			}
			if request.StackID != stack.IDCSharpDotNet {
				t.Fatalf("StackID = %q, want %q", request.StackID, stack.IDCSharpDotNet)
			}
			gotTFM := request.Constraints["target_framework"]
			if gotTFM != tt.wantTFM {
				t.Fatalf("target_framework = %q, want %q", gotTFM, tt.wantTFM)
			}
		})
	}
}

func TestRegistryAndResolver(t *testing.T) {
	registry := stack.NewRegistry()
	if err := registry.Register(csharp.New()); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, ok := registry.Get(stack.IDCSharpDotNet); !ok {
		t.Fatal("canonical stack not registered")
	}
	for _, selector := range []string{"csharp", "C#", "dotnet", ".NET", "csharp-dotnet"} {
		id, ok := registry.CanonicalID(selector)
		if !ok || id != stack.IDCSharpDotNet {
			t.Fatalf("CanonicalID(%q) = %q, %v", selector, id, ok)
		}
	}
	wantAliases := []string{".net", "c#", "csharp", "dotnet"}
	gotAliases := registry.Aliases(stack.IDCSharpDotNet)
	if strings.Join(gotAliases, ",") != strings.Join(wantAliases, ",") {
		t.Fatalf("Aliases = %v, want %v", gotAliases, wantAliases)
	}

	resolver, err := stack.NewResolver(registry, stack.CSharpDefaultPolicy{})
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	resolved, err := resolver.Resolve(context.Background(), stack.ResolveOptions{})
	if err != nil {
		t.Fatalf("Resolve default: %v", err)
	}
	if resolved.Source != stack.SourceDefault {
		t.Fatalf("default Source = %q, want %q", resolved.Source, stack.SourceDefault)
	}
	checkSpec(t, resolved.Spec, csharp.DefaultTargetFramework)

	resolved, err = resolver.Resolve(context.Background(), stack.ResolveOptions{Selector: "csharp@net11.0"})
	if err != nil {
		t.Fatalf("Resolve csharp@net11.0: %v", err)
	}
	if resolved.Source != stack.SourceExplicit {
		t.Fatalf("explicit Source = %q, want %q", resolved.Source, stack.SourceExplicit)
	}
	checkSpec(t, resolved.Spec, "net11.0")

	if _, err := resolver.Resolve(context.Background(), stack.ResolveOptions{Selector: "csharp@bad"}); err == nil {
		t.Fatal("expected invalid suffix error, got nil")
	}
	if _, err := resolver.Resolve(context.Background(), stack.ResolveOptions{Selector: "python"}); err == nil {
		t.Fatal("expected unsupported selector error, got nil")
	}
}

func TestDetect(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"App.csproj",
		"App.sln",
		"App.slnx",
		"global.json",
		"a.cs",
		"b.cs",
		"c.cs",
		"d.cs",
		"e.cs",
		"f.cs",
		"bin/Gen.cs",
		"obj/Gen.cs",
		"nested/obj/Other.csproj",
	}
	for _, name := range files {
		writeFile(t, dir, name, "content")
	}
	project, err := stack.OpenProject(dir)
	if err != nil {
		t.Fatalf("OpenProject: %v", err)
	}
	evidence, err := csharp.New().Detect(context.Background(), project)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	want := []struct {
		path     string
		kind     string
		reliable bool
	}{
		{"App.csproj", "project_file", true},
		{"App.sln", "project_file", true},
		{"App.slnx", "project_file", true},
		{"global.json", "project_file", true},
		{"a.cs", "source_file", false},
		{"b.cs", "source_file", false},
		{"c.cs", "source_file", false},
		{"d.cs", "source_file", false},
		{"e.cs", "source_file", false},
	}
	if len(evidence) != len(want) {
		t.Fatalf("evidence len = %d, want %d: %+v", len(evidence), len(want), evidence)
	}
	for i, item := range want {
		got := evidence[i]
		if got.Path != item.path || got.Kind != item.kind || got.Reliable != item.reliable {
			t.Fatalf("evidence[%d] = %+v, want path=%q kind=%q reliable=%v", i, got, item.path, item.kind, item.reliable)
		}
		if got.StackID != stack.IDCSharpDotNet || got.AdapterID != "codeprobe-csharp" {
			t.Fatalf("evidence[%d] identity = %q/%q", i, got.StackID, got.AdapterID)
		}
	}
}

func TestResolveFramework(t *testing.T) {
	adapter := csharp.New()
	tests := []struct {
		name        string
		constraints map[string]string
		files       map[string]string
		wantTFM     string
		wantErr     bool
	}{
		{
			name:    "default without project",
			wantTFM: "net10.0",
		},
		{
			name:        "explicit constraint",
			constraints: map[string]string{"target_framework": "net11.0"},
			wantTFM:     "net11.0",
		},
		{
			name:        "bare version constraint",
			constraints: map[string]string{"target_framework": "11.0"},
			wantTFM:     "net11.0",
		},
		{
			name:        "invalid constraint",
			constraints: map[string]string{"target_framework": "bad"},
			wantErr:     true,
		},
		{
			name: "single project framework",
			files: map[string]string{
				"App.csproj": `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><TargetFramework>net11.0</TargetFramework></PropertyGroup></Project>`,
			},
			wantTFM: "net11.0",
		},
		{
			name: "ambiguous project frameworks",
			files: map[string]string{
				"App.csproj": `<Project><TargetFramework>net11.0</TargetFramework></Project>`,
				"Lib.csproj": `<Project><TargetFramework>net10.0</TargetFramework></Project>`,
			},
			wantTFM: "net10.0",
		},
		{
			name: "invalid project framework",
			files: map[string]string{
				"App.csproj": `<Project><TargetFramework>foo</TargetFramework></Project>`,
			},
			wantTFM: "net10.0",
		},
		{
			name:        "constraint overrides project",
			constraints: map[string]string{"target_framework": "net11.0"},
			files: map[string]string{
				"App.csproj": `<Project><TargetFramework>net10.0</TargetFramework></Project>`,
			},
			wantTFM: "net11.0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := stack.ResolveInput{Request: stack.Request{Constraints: tt.constraints}}
			if tt.files != nil {
				dir := t.TempDir()
				for name, content := range tt.files {
					writeFile(t, dir, name, content)
				}
				project, err := stack.OpenProject(dir)
				if err != nil {
					t.Fatalf("OpenProject: %v", err)
				}
				input.Project = project
			}
			spec, err := adapter.Resolve(context.Background(), input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			checkSpec(t, spec, tt.wantTFM)
		})
	}
}

func TestSystemPrompt(t *testing.T) {
	want := `You are a precise C# engineer. Implement the requested console application exactly. Return only fenced code blocks with file= path attributes. Never use third-party packages.`
	if got := csharp.New().SystemPrompt(resolvedFor("net10.0")); got != want {
		t.Fatalf("SystemPrompt = %q, want %q", got, want)
	}
}

func TestBuildPrompt(t *testing.T) {
	adapter := csharp.New()
	frameworkPattern := regexp.MustCompile(`net[0-9]+\.[0-9]+`)
	for _, tfm := range []string{"net10.0", "net11.0"} {
		t.Run(tfm, func(t *testing.T) {
			out, err := adapter.BuildPrompt("Implement the task.", resolvedFor(tfm))
			if err != nil {
				t.Fatalf("BuildPrompt: %v", err)
			}
			if !strings.HasPrefix(out, "Implement the task.\n\n## Evaluation context\n\n") {
				t.Fatal("prompt does not start with input and evaluation context")
			}
			if strings.Count(out, tfm) < 2 {
				t.Fatalf("BuildPrompt contains %q %d times, want at least 2", tfm, strings.Count(out, tfm))
			}
			matches := frameworkPattern.FindAllString(out, -1)
			if len(matches) < 2 {
				t.Fatalf("found frameworks %v, want at least 2", matches)
			}
			for _, got := range matches {
				if got != tfm {
					t.Fatalf("BuildPrompt contains framework %q, want only %q", got, tfm)
				}
			}
			if !strings.Contains(out, "<TargetFramework>"+tfm+"</TargetFramework>") {
				t.Fatalf("BuildPrompt missing example target framework %q", tfm)
			}
		})
	}
}

func TestCommands(t *testing.T) {
	adapter := csharp.New()
	resolved := resolvedFor("net11.0")
	build, err := adapter.BuildCommand(resolved)
	if err != nil {
		t.Fatalf("BuildCommand: %v", err)
	}
	if build != "dotnet build App.csproj -c Release --nologo" {
		t.Fatalf("BuildCommand = %q", build)
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "no args",
			want: "dotnet run --project App.csproj -c Release --no-build",
		},
		{
			name: "quoted args",
			args: []string{"hello world", "a'b", "$HOME", "", "-x"},
			want: "dotnet run --project App.csproj -c Release --no-build -- 'hello world' 'a'\\''b' '$HOME' '' '-x'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := adapter.RunCommand(resolved, tt.args)
			if err != nil {
				t.Fatalf("RunCommand: %v", err)
			}
			if got != tt.want {
				t.Fatalf("RunCommand = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestQuoteShellArg(t *testing.T) {
	tests := []struct {
		arg  string
		want string
	}{
		{"", "''"},
		{"abc", "'abc'"},
		{"a b", "'a b'"},
		{"a'b", "'a'\\''b'"},
		{"$HOME", "'$HOME'"},
		{"-flag", "'-flag'"},
		{`a"b`, `'a"b'`},
	}
	for _, tt := range tests {
		if got := stack.QuoteShellArg(tt.arg); got != tt.want {
			t.Errorf("QuoteShellArg(%q) = %q, want %q", tt.arg, got, tt.want)
		}
	}
}

func TestCanary(t *testing.T) {
	adapter := csharp.New()
	for _, tfm := range []string{"net10.0", "net11.0"} {
		t.Run(tfm, func(t *testing.T) {
			canary, err := adapter.Canary(resolvedFor(tfm))
			if err != nil {
				t.Fatalf("Canary: %v", err)
			}
			if canary.Marker != "codeprobe-toolchain-ok" {
				t.Fatalf("Marker = %q", canary.Marker)
			}
			csproj := canary.Files["App.csproj"]
			program := canary.Files["Program.cs"]
			if csproj == "" || program == "" {
				t.Fatalf("missing canary files: %+v", canary.Files)
			}
			for _, snippet := range []string{
				"<OutputType>Exe</OutputType>",
				"<TargetFramework>" + tfm + "</TargetFramework>",
				"<ImplicitUsings>enable</ImplicitUsings>",
			} {
				if !strings.Contains(csproj, snippet) {
					t.Fatalf("App.csproj missing %q:\n%s", snippet, csproj)
				}
			}
			for _, snippet := range []string{canary.Marker, "System.Environment.Version"} {
				if !strings.Contains(program, snippet) {
					t.Fatalf("Program.cs missing %q:\n%s", snippet, program)
				}
			}
		})
	}
}

func TestParseBuildLog(t *testing.T) {
	tests := []struct {
		name string
		log  string
		want stack.BuildReport
	}{
		{
			name: "unique diagnostics and dead code",
			log: "Program.cs(1,1): warning CS0168: unused\n" +
				"Program.cs(1,1): warning CS0168: unused\n" +
				"Program.cs(2,2): error CS1002: ; expected\n" +
				"    1 Warning(s)\n" +
				"    1 Error(s)\n",
			want: stack.BuildReport{Warnings: 1, Errors: 1, DeadCode: true},
		},
		{
			name: "summary only",
			log:  "    1 Warning(s)\n    1 Error(s)\n",
			want: stack.BuildReport{},
		},
		{
			name: "lowercase dead code warning",
			log:  "Program.cs(3,3): warning cs8321: unused local function\n",
			want: stack.BuildReport{Warnings: 1, DeadCode: true},
		},
		{
			name: "CS0219 dead code",
			log:  "Program.cs(4,4): warning CS0219: variable assigned but never used\n",
			want: stack.BuildReport{Warnings: 1, DeadCode: true},
		},
		{
			name: "no dead code",
			log:  "Program.cs(5,5): warning CS8600: null converted\n",
			want: stack.BuildReport{Warnings: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := csharp.New().ParseBuildLog(tt.log); got != tt.want {
				t.Fatalf("ParseBuildLog = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDefaultImage(t *testing.T) {
	adapter := csharp.New()
	tests := []struct {
		tfm  string
		want string
	}{
		{"net10.0", "mcr.microsoft.com/dotnet/sdk:10.0"},
		{"net11.0", "mcr.microsoft.com/dotnet/sdk:11.0"},
	}
	for _, tt := range tests {
		if got := adapter.DefaultImage(resolvedFor(tt.tfm)); got != tt.want {
			t.Errorf("DefaultImage(%s) = %q, want %q", tt.tfm, got, tt.want)
		}
	}
}

func TestSourceRules(t *testing.T) {
	policy, err := csharp.New().SourceRules(resolvedFor("net10.0"))
	if err != nil {
		t.Fatalf("SourceRules: %v", err)
	}
	if !policy.ForbidDependencies {
		t.Fatal("ForbidDependencies = false, want true")
	}
	if len(policy.ForbiddenPatterns) != 3 {
		t.Fatalf("ForbiddenPatterns = %v, want 3 patterns", policy.ForbiddenPatterns)
	}
	compiled := make([]*regexp.Regexp, len(policy.ForbiddenPatterns))
	for i, pattern := range policy.ForbiddenPatterns {
		re, err := regexp.Compile(pattern)
		if err != nil {
			t.Fatalf("pattern %q does not compile: %v", pattern, err)
		}
		compiled[i] = re
	}
	matchAny := func(value string) bool {
		for _, re := range compiled {
			if re.MatchString(value) {
				return true
			}
		}
		return false
	}
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{"package reference", `<PackageReference Include="Foo" />`, true},
		{"package reference lowercase", `<packagereference Include="Foo" />`, true},
		{"project reference", `<ProjectReference Include="Lib.csproj" />`, true},
		{"project reference lowercase", `<projectreference Include="Lib.csproj" />`, true},
		{"package directive", "#:package Humanizer@2.14.1", true},
		{"package directive after newline", "using System;\n#:package Foo", true},
		{"indented directive", "  #:package Foo", false},
		{"directive prefix mismatch", "#:packages Foo", false},
		{"directive in string", `var x = "#:package Foo";`, false},
		{"unrelated xml", `<Compile Include="Program.cs" />`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchAny(tt.value); got != tt.want {
				t.Fatalf("match(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestDefaultTargetFramework(t *testing.T) {
	if csharp.DefaultTargetFramework != "net10.0" {
		t.Fatalf("DefaultTargetFramework = %q, want net10.0", csharp.DefaultTargetFramework)
	}
}

func resolvedFor(targetFramework string) stack.Resolved {
	version := strings.TrimPrefix(targetFramework, "net")
	return stack.Resolved{
		Spec: stack.Spec{
			ID:          stack.IDCSharpDotNet,
			DisplayName: "C# on .NET",
			Language:    stack.Language{Name: "C#"},
			Runtime:     &stack.Component{Name: ".NET", Version: version},
			Framework:   &stack.Component{Name: "target_framework", Version: targetFramework},
			Toolchain:   []stack.ToolchainVersion{{Name: "dotnet-sdk", Constraint: version}},
		},
	}
}

func checkSpec(t *testing.T, spec stack.Spec, wantTFM string) {
	t.Helper()
	version := strings.TrimPrefix(wantTFM, "net")
	if spec.ID != stack.IDCSharpDotNet {
		t.Fatalf("ID = %q, want %q", spec.ID, stack.IDCSharpDotNet)
	}
	if spec.DisplayName != "C# on .NET" {
		t.Fatalf("DisplayName = %q", spec.DisplayName)
	}
	if spec.Language.Name != "C#" {
		t.Fatalf("Language.Name = %q", spec.Language.Name)
	}
	if spec.Runtime == nil || spec.Runtime.Name != ".NET" || spec.Runtime.Version != version {
		t.Fatalf("Runtime = %+v, want .NET %s", spec.Runtime, version)
	}
	if spec.Framework == nil || spec.Framework.Name != "target_framework" || spec.Framework.Version != wantTFM {
		t.Fatalf("Framework = %+v, want target_framework %s", spec.Framework, wantTFM)
	}
	if len(spec.Toolchain) != 1 || spec.Toolchain[0].Name != "dotnet-sdk" || spec.Toolchain[0].Constraint != version {
		t.Fatalf("Toolchain = %+v, want dotnet-sdk %s", spec.Toolchain, version)
	}
	if err := spec.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	target := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestBuildPromptExampleIncludesImplicitUsings(t *testing.T) {
	adapter := csharp.New()
	prompt, err := adapter.BuildPrompt("solve it", resolvedFor("net10.0"))
	if err != nil {
		t.Fatalf("BuildPrompt() error = %v", err)
	}
	if !strings.Contains(prompt, "<ImplicitUsings>enable</ImplicitUsings>") {
		t.Fatalf("prompt example missing ImplicitUsings:\n%s", prompt)
	}
}
