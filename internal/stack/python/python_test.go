package python_test

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/python"
)

func TestInfo(t *testing.T) {
	info := python.New().Info()
	if info.ID != "codeprobe-python" {
		t.Fatalf("ID = %q, want codeprobe-python", info.ID)
	}
	if info.Version != "1" {
		t.Fatalf("Version = %q, want 1", info.Version)
	}
	if info.StackID != python.ID {
		t.Fatalf("StackID = %q, want %q", info.StackID, python.ID)
	}
	wantAliases := []string{"python", "python3", "cpython"}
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
	adapter := python.New()
	tests := []struct {
		name        string
		selector    string
		handled     bool
		wantVersion string
		wantErr     bool
	}{
		{name: "canonical", selector: "python-cpython", handled: true},
		{name: "alias python", selector: "Python", handled: true},
		{name: "alias python3", selector: "python3", handled: true},
		{name: "alias cpython", selector: "CPython", handled: true},
		{name: "explicit version", selector: "python@3.14", handled: true, wantVersion: "3.14"},
		{name: "alias with version", selector: "PYTHON3@3.12", handled: true, wantVersion: "3.12"},
		{name: "canonical with version", selector: "python-cpython@3.13", handled: true, wantVersion: "3.13"},
		{name: "invalid major version", selector: "python@2.7", handled: true, wantErr: true},
		{name: "invalid patch version", selector: "python@3.14.1", handled: true, wantErr: true},
		{name: "missing minor version", selector: "python@3", handled: true, wantErr: true},
		{name: "empty version", selector: "python@", handled: true, wantErr: true},
		{name: "bad version", selector: "cpython@foo", handled: true, wantErr: true},
		{name: "other stack", selector: "go", handled: false},
		{name: "other stack with suffix", selector: "rust@3.14", handled: false},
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
			if request.StackID != python.ID {
				t.Fatalf("StackID = %q, want %q", request.StackID, python.ID)
			}
			gotVersion := request.Constraints["version"]
			if gotVersion != tt.wantVersion {
				t.Fatalf("version = %q, want %q", gotVersion, tt.wantVersion)
			}
		})
	}
}

func TestRegistry(t *testing.T) {
	registry := stack.NewRegistry()
	if err := registry.Register(python.New()); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, ok := registry.Get(python.ID); !ok {
		t.Fatal("canonical stack not registered")
	}
	for _, selector := range []string{"python", "Python", "python3", "cpython", "CPython", "python-cpython"} {
		id, ok := registry.CanonicalID(selector)
		if !ok || id != python.ID {
			t.Fatalf("CanonicalID(%q) = %q, %v", selector, id, ok)
		}
	}
	wantAliases := []string{"cpython", "python", "python3"}
	gotAliases := registry.Aliases(python.ID)
	if strings.Join(gotAliases, ",") != strings.Join(wantAliases, ",") {
		t.Fatalf("Aliases = %v, want %v", gotAliases, wantAliases)
	}
}

func TestDetect(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		"Pipfile",
		"pyproject.toml",
		"requirements.txt",
		"setup.cfg",
		"setup.py",
		"a.py",
		"b.py",
		"c.py",
		"d.py",
		"e.py",
		"f.py",
		".venv/hidden.py",
		"venv/old.py",
		"venv/pyproject.toml",
		"node_modules/mod.py",
		"__pycache__/cached.py",
		"nested/site-packages/pkg.py",
	}
	for _, name := range files {
		writeFile(t, dir, name, "content")
	}
	project, err := stack.OpenProject(dir)
	if err != nil {
		t.Fatalf("OpenProject: %v", err)
	}
	evidence, err := python.New().Detect(context.Background(), project)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	want := []struct {
		path     string
		kind     string
		reliable bool
	}{
		{"Pipfile", "project_file", true},
		{"pyproject.toml", "project_file", true},
		{"requirements.txt", "project_file", true},
		{"setup.cfg", "project_file", true},
		{"setup.py", "project_file", true},
		{"a.py", "source_file", false},
		{"b.py", "source_file", false},
		{"c.py", "source_file", false},
		{"d.py", "source_file", false},
		{"e.py", "source_file", false},
	}
	if len(evidence) != len(want) {
		t.Fatalf("evidence len = %d, want %d: %+v", len(evidence), len(want), evidence)
	}
	for i, item := range want {
		got := evidence[i]
		if got.Path != item.path || got.Kind != item.kind || got.Reliable != item.reliable {
			t.Fatalf("evidence[%d] = %+v, want path=%q kind=%q reliable=%v", i, got, item.path, item.kind, item.reliable)
		}
		if got.StackID != python.ID || got.AdapterID != "codeprobe-python" {
			t.Fatalf("evidence[%d] identity = %q/%q", i, got.StackID, got.AdapterID)
		}
	}
}

func TestResolve(t *testing.T) {
	adapter := python.New()
	tests := []struct {
		name        string
		constraints map[string]string
		wantVersion string
		wantErr     bool
	}{
		{name: "default without constraint", wantVersion: ""},
		{name: "explicit version", constraints: map[string]string{"version": "3.14"}, wantVersion: "3.14"},
		{name: "explicit version 3.9", constraints: map[string]string{"version": "3.9"}, wantVersion: "3.9"},
		{name: "invalid version", constraints: map[string]string{"version": "bad"}, wantErr: true},
		{name: "invalid major version", constraints: map[string]string{"version": "2.7"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec, err := adapter.Resolve(context.Background(), stack.ResolveInput{
				Request: stack.Request{Constraints: tt.constraints},
			})
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			checkSpec(t, spec, tt.wantVersion)
		})
	}
}

func TestSystemPrompt(t *testing.T) {
	want := `You are a precise Python engineer. Implement the requested console application exactly. Return only fenced code blocks with file= path attributes. Use only the Python standard library and never use third-party packages.`
	if got := python.New().SystemPrompt(resolvedFor("")); got != want {
		t.Fatalf("SystemPrompt = %q, want %q", got, want)
	}
}

func TestBuildPrompt(t *testing.T) {
	adapter := python.New()
	t.Run("constrained", func(t *testing.T) {
		out, err := adapter.BuildPrompt("Implement the task.", resolvedFor("3.14"))
		if err != nil {
			t.Fatalf("BuildPrompt: %v", err)
		}
		if !strings.HasPrefix(out, "Implement the task.\n\n## Evaluation context\n\n") {
			t.Fatal("prompt does not start with input and evaluation context")
		}
		for _, snippet := range []string{
			"- Language: Python",
			"- Version: 3.14",
			"main.py",
			"`python3 main.py <args>`",
			"syntax-checked",
			"## Response format",
			"```python file=main.py",
			"standard library",
			"outside the fenced code blocks",
		} {
			if !strings.Contains(out, snippet) {
				t.Fatalf("BuildPrompt missing %q:\n%s", snippet, out)
			}
		}
		if strings.Contains(out, "the latest stable CPython 3") {
			t.Fatal("constrained prompt contains default version text")
		}
	})
	t.Run("unconstrained", func(t *testing.T) {
		out, err := adapter.BuildPrompt("Implement the task.", resolvedFor(""))
		if err != nil {
			t.Fatalf("BuildPrompt: %v", err)
		}
		if !strings.Contains(out, "the latest stable CPython 3") {
			t.Fatalf("BuildPrompt missing default version text:\n%s", out)
		}
	})
}

func TestCommands(t *testing.T) {
	adapter := python.New()
	resolved := resolvedFor("3.14")
	build, err := adapter.BuildCommand(resolved)
	if err != nil {
		t.Fatalf("BuildCommand: %v", err)
	}
	if !strings.HasPrefix(build, "python3 -S -B -c '") {
		t.Fatalf("BuildCommand = %q", build)
	}
	if !strings.Contains(build, "compile(source, display, \"exec\")") {
		t.Fatalf("BuildCommand missing compile check: %q", build)
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "no args",
			want: "python3 -S -B main.py",
		},
		{
			name: "quoted args",
			args: []string{"hello world", "a'b", "$HOME", "", "-x"},
			want: "python3 -S -B main.py 'hello world' 'a'\\''b' '$HOME' '' '-x'",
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

func TestCanary(t *testing.T) {
	adapter := python.New()
	t.Run("unconstrained", func(t *testing.T) {
		canary, err := adapter.Canary(resolvedFor(""))
		if err != nil {
			t.Fatalf("Canary: %v", err)
		}
		if canary.Marker != "codeprobe-toolchain-ok" {
			t.Fatalf("Marker = %q", canary.Marker)
		}
		program := canary.Files["main.py"]
		if program == "" {
			t.Fatalf("missing canary files: %+v", canary.Files)
		}
		for _, snippet := range []string{canary.Marker, "platform.python_version()"} {
			if !strings.Contains(program, snippet) {
				t.Fatalf("main.py missing %q:\n%s", snippet, program)
			}
		}
	})
	t.Run("constrained", func(t *testing.T) {
		canary, err := adapter.Canary(resolvedFor("3.14"))
		if err != nil {
			t.Fatalf("Canary: %v", err)
		}
		program := canary.Files["main.py"]
		for _, snippet := range []string{
			canary.Marker,
			"platform.python_version()",
			"sys.version_info[:2] != (3, 14)",
			"3.14",
			"sys.stderr",
			"sys.exit(1)",
		} {
			if !strings.Contains(program, snippet) {
				t.Fatalf("main.py missing %q:\n%s", snippet, program)
			}
		}
	})
}

func TestParseBuildLog(t *testing.T) {
	tests := []struct {
		name string
		log  string
		want stack.BuildReport
	}{
		{
			name: "unique diagnostics",
			log: "main.py:1: error SyntaxError: invalid syntax\n" +
				"main.py:1: error SyntaxError: invalid syntax\n" +
				"helper.py:2: error SyntaxError: unmatched ')'\n" +
				"main.py:3: SyntaxWarning: invalid escape sequence '\\d'\n" +
				"main.py:3: SyntaxWarning: invalid escape sequence '\\d'\n",
			want: stack.BuildReport{Warnings: 1, Errors: 2, DeadCode: false},
		},
		{
			name: "empty log",
			log:  "",
			want: stack.BuildReport{},
		},
		{
			name: "error without colon-space not counted",
			log:  "main.py:1:error SyntaxError: invalid syntax\n",
			want: stack.BuildReport{},
		},
		{
			name: "syntax warning only",
			log:  "main.py:4: SyntaxWarning: \"is\" with a literal\n",
			want: stack.BuildReport{Warnings: 1, DeadCode: false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := python.New().ParseBuildLog(tt.log); got != tt.want {
				t.Fatalf("ParseBuildLog = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDefaultImage(t *testing.T) {
	adapter := python.New()
	tests := []struct {
		version string
		want    string
	}{
		{"", "python:3-slim"},
		{"3.14", "python:3.14-slim"},
		{"3.9", "python:3.9-slim"},
	}
	for _, tt := range tests {
		if got := adapter.DefaultImage(resolvedFor(tt.version)); got != tt.want {
			t.Errorf("DefaultImage(%q) = %q, want %q", tt.version, got, tt.want)
		}
	}
}

func TestSourceRules(t *testing.T) {
	policy, err := python.New().SourceRules(resolvedFor(""))
	if err != nil {
		t.Fatalf("SourceRules: %v", err)
	}
	if !policy.ForbidDependencies {
		t.Fatal("ForbidDependencies = false, want true")
	}
	if len(policy.ForbiddenPatterns) == 0 {
		t.Fatal("ForbiddenPatterns is empty")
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
		{"import pip", "import pip\n", true},
		{"from ensurepip", "from ensurepip import bootstrap\n", true},
		{"indented import pip", "    import pip\n", true},
		{"subprocess pip", `subprocess.run(["python3", "-m", "pip", "install", "x"])`, false},
		{"multiline subprocess pip", "subprocess.run(\n    [\"pip\", \"install\", \"x\"]\n)", false},
		{"os.system pip", `os.system("pip install x")`, false},
		{"runpy ensurepip", `runpy.run_module("ensurepip")`, false},
		{"python -m ensurepip", `cmd = "python3 -m ensurepip"`, false},
		{"pip install command", `raise SystemExit("pip install x")`, false},
		{"ordinary import", "import os\nimport sys\n", false},
		{"ordinary subprocess", `subprocess.run(["python3", "main.py"])`, false},
		{"pipeline identifier", `pipeline = "install"`, false},
		{"pipe word", `print("pipe")`, false},
		{"harmless comment", "# no pip install needed\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchAny(tt.value); got != tt.want {
				t.Fatalf("match(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestExecCanary(t *testing.T) {
	requirePython3(t)
	adapter := python.New()
	resolved := resolvedFor("")
	dir := t.TempDir()
	canary, err := adapter.Canary(resolved)
	if err != nil {
		t.Fatalf("Canary: %v", err)
	}
	for name, content := range canary.Files {
		writeFile(t, dir, name, content)
	}
	build := mustBuildCommand(t, adapter, resolved)
	if _, stderr, err := runShell(dir, build); err != nil {
		t.Fatalf("build failed: %v\n%s", err, stderr)
	}
	run, err := adapter.RunCommand(resolved, nil)
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	stdout, stderr, err := runShell(dir, run)
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdout has %d lines, want 2: %q", len(lines), stdout)
	}
	if lines[0] != canary.Marker {
		t.Fatalf("line 1 = %q, want %q", lines[0], canary.Marker)
	}
	if !regexp.MustCompile(`^3\.[0-9]+`).MatchString(lines[1]) {
		t.Fatalf("line 2 = %q, want Python version", lines[1])
	}
}

func TestExecSyntaxErrorFailsBuild(t *testing.T) {
	requirePython3(t)
	adapter := python.New()
	resolved := resolvedFor("")
	dir := t.TempDir()
	writeFile(t, dir, "main.py", "def broken(:\n    pass\n")
	build := mustBuildCommand(t, adapter, resolved)
	_, stderr, err := runShell(dir, build)
	if err == nil {
		t.Fatal("build succeeded, want failure")
	}
	if !strings.Contains(stderr, "main.py") {
		t.Fatalf("stderr does not name offending file: %q", stderr)
	}
	if !strings.Contains(stderr, ": error SyntaxError:") {
		t.Fatalf("stderr does not contain SyntaxError diagnostic: %q", stderr)
	}
}

func TestExecMissingMainFailsBuild(t *testing.T) {
	requirePython3(t)
	adapter := python.New()
	build := mustBuildCommand(t, adapter, resolvedFor(""))
	dir := t.TempDir()
	writeFile(t, dir, "helper.py", "VALUE = 1\n")
	_, stderr, err := runShell(dir, build)
	if err == nil {
		t.Fatal("build succeeded, want failure")
	}
	if !strings.Contains(stderr, "main.py") {
		t.Fatalf("stderr does not mention main.py: %q", stderr)
	}
}

func TestExecArgumentsPassedUnchanged(t *testing.T) {
	requirePython3(t)
	adapter := python.New()
	resolved := resolvedFor("")
	dir := t.TempDir()
	writeFile(t, dir, "main.py", "import sys\nprint(repr(sys.argv[1:]))\n")
	args := []string{"hello world", "a'b", `a"b`, "$HOME", "", "--flag"}
	run, err := adapter.RunCommand(resolved, args)
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	stdout, stderr, err := runShell(dir, run)
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, stderr)
	}
	want := `['hello world', "a'b", 'a"b', '$HOME', '', '--flag']`
	if got := strings.TrimSpace(stdout); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestExecSiblingImportAndNoBytecode(t *testing.T) {
	requirePython3(t)
	adapter := python.New()
	resolved := resolvedFor("")
	dir := t.TempDir()
	writeFile(t, dir, "main.py", "import helper\n\nprint(helper.message)\n")
	writeFile(t, dir, "helper.py", "message = \"sibling-ok\"\n")
	build := mustBuildCommand(t, adapter, resolved)
	if _, stderr, err := runShell(dir, build); err != nil {
		t.Fatalf("build failed: %v\n%s", err, stderr)
	}
	run, err := adapter.RunCommand(resolved, nil)
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	stdout, stderr, err := runShell(dir, run)
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, stderr)
	}
	if got := strings.TrimSpace(stdout); got != "sibling-ok" {
		t.Fatalf("stdout = %q, want sibling-ok", got)
	}
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "__pycache__" {
			t.Fatalf("__pycache__ directory created at %s", path)
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".pyc") {
			t.Fatalf("bytecode file created at %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
}

func requirePython3(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not on PATH")
	}
}

func mustBuildCommand(t *testing.T, adapter *python.Adapter, resolved stack.Resolved) string {
	t.Helper()
	build, err := adapter.BuildCommand(resolved)
	if err != nil {
		t.Fatalf("BuildCommand: %v", err)
	}
	return build
}

func runShell(dir, command string) (string, string, error) {
	cmd := exec.Command("/bin/sh", "-c", command)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func resolvedFor(version string) stack.Resolved {
	constraint := version
	if constraint == "" {
		constraint = "3"
	}
	return stack.Resolved{
		Spec: stack.Spec{
			ID:          python.ID,
			DisplayName: "Python (CPython)",
			Language:    stack.Language{Name: "Python", Version: version},
			Runtime: &stack.Component{
				Name:       "CPython",
				Version:    version,
				Constraint: constraint,
			},
			Framework: nil,
			Toolchain: []stack.ToolchainVersion{{Name: "python3", Constraint: constraint}},
		},
	}
}

func checkSpec(t *testing.T, spec stack.Spec, wantVersion string) {
	t.Helper()
	constraint := wantVersion
	if constraint == "" {
		constraint = "3"
	}
	if spec.ID != python.ID {
		t.Fatalf("ID = %q, want %q", spec.ID, python.ID)
	}
	if spec.DisplayName != "Python (CPython)" {
		t.Fatalf("DisplayName = %q", spec.DisplayName)
	}
	if spec.Language.Name != "Python" || spec.Language.Version != wantVersion {
		t.Fatalf("Language = %+v, want Python %q", spec.Language, wantVersion)
	}
	if spec.Runtime == nil || spec.Runtime.Name != "CPython" || spec.Runtime.Version != wantVersion || spec.Runtime.Constraint != constraint {
		t.Fatalf("Runtime = %+v, want CPython version=%q constraint=%q", spec.Runtime, wantVersion, constraint)
	}
	if spec.Framework != nil {
		t.Fatalf("Framework = %+v, want nil", spec.Framework)
	}
	if len(spec.Toolchain) != 1 || spec.Toolchain[0].Name != "python3" || spec.Toolchain[0].Constraint != constraint || spec.Toolchain[0].Resolved != "" {
		t.Fatalf("Toolchain = %+v, want python3 constraint=%q", spec.Toolchain, constraint)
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

func TestSourceRulesAllowHarmlessPipComments(t *testing.T) {
	adapter := python.New()
	rules, err := adapter.SourceRules(resolvedFor(""))
	if err != nil {
		t.Fatalf("SourceRules() error = %v", err)
	}
	comment := []byte("# no pip install needed\nprint('ok')\n")
	for _, pattern := range rules.ForbiddenPatterns {
		re := regexp.MustCompile(pattern)
		if re.Match(comment) {
			t.Fatalf("harmless comment matched forbidden pattern %q", pattern)
		}
	}
	importSource := []byte("import pip\n")
	matched := false
	for _, pattern := range rules.ForbiddenPatterns {
		re := regexp.MustCompile(pattern)
		if re.Match(importSource) {
			matched = true
			break
		}
	}
	if !matched {
		t.Fatal("import pip should be forbidden")
	}
}
