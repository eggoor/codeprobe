package execution

import (
	"slices"
	"testing"
)

func TestSanitizedEnvironmentContainsDotnetIsolation(t *testing.T) {
	env := sanitizedEnvironment([]string{"EXTRA=1"})
	for _, want := range []string{
		"DOTNET_CLI_USE_MSBUILD_SERVER=0",
		"MSBUILDDISABLENODEREUSE=1",
		"UseSharedCompilation=false",
	} {
		if !slices.Contains(env, want) {
			t.Fatalf("sanitizedEnvironment() missing %q: %v", want, env)
		}
	}
	extraIdx := slices.Index(env, "EXTRA=1")
	for _, want := range []string{
		"DOTNET_CLI_USE_MSBUILD_SERVER=0",
		"MSBUILDDISABLENODEREUSE=1",
		"UseSharedCompilation=false",
	} {
		if idx := slices.Index(env, want); idx > extraIdx {
			t.Fatalf("%q appears after extra env (idx=%d, extra=%d)", want, idx, extraIdx)
		}
	}
}

func TestDockerRunArgsContainDotnetIsolation(t *testing.T) {
	d := &dockerBackend{config: Config{
		Image:        "test-image",
		DockerBinary: "docker",
		Limits:       DefaultLimits(),
	}}
	args := d.runArgs("test-name", "/tmp/work", DefaultLimits(), CommandSpec{
		Command: "dotnet build",
		Env:     []string{"EXTRA=1"},
	})

	for _, want := range []string{
		"DOTNET_CLI_USE_MSBUILD_SERVER=0",
		"MSBUILDDISABLENODEREUSE=1",
		"UseSharedCompilation=false",
	} {
		found := false
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--env" && args[i+1] == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("docker args missing --env %q: %v", want, args)
		}
	}

	// isolation vars must appear before spec.Env
	extraIdx := -1
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--env" && args[i+1] == "EXTRA=1" {
			extraIdx = i
			break
		}
	}
	if extraIdx < 0 {
		t.Fatalf("docker args missing extra env: %v", args)
	}
	for _, want := range []string{
		"DOTNET_CLI_USE_MSBUILD_SERVER=0",
		"MSBUILDDISABLENODEREUSE=1",
		"UseSharedCompilation=false",
	} {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "--env" && args[i+1] == want {
				if i > extraIdx {
					t.Fatalf("%q appears after extra env (idx=%d, extra=%d)", want, i, extraIdx)
				}
				break
			}
		}
	}
}
