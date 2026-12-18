package execution

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type dockerBackend struct {
	config  Config
	version string
}

func newDockerBackend(config Config) *dockerBackend {
	return &dockerBackend{config: config}
}

func (d *dockerBackend) Name() string { return "docker" }

func (d *dockerBackend) Check(ctx context.Context) error {
	checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	command := exec.CommandContext(checkCtx, d.config.DockerBinary, "version", "--format", "{{.Server.Version}}")
	command.Env = sanitizedEnvironment(nil)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker is unavailable: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	d.version = strings.TrimSpace(string(output))

	imageCtx, imageCancel := context.WithTimeout(ctx, 20*time.Second)
	defer imageCancel()
	inspect := exec.CommandContext(imageCtx, d.config.DockerBinary, "image", "inspect", d.config.Image)
	inspect.Env = sanitizedEnvironment(nil)
	if output, err := inspect.CombinedOutput(); err != nil {
		return fmt.Errorf("docker image %q is not present; pull it first: docker pull %s (%s)",
			d.config.Image, d.config.Image, strings.TrimSpace(string(output)))
	}
	return nil
}

func (d *dockerBackend) Details() map[string]string {
	return map[string]string{
		"backend":             "docker",
		"docker_version":      d.version,
		"image":               d.config.Image,
		"network":             "none",
		"root_filesystem":     "read-only",
		"capabilities":        "all dropped",
		"no_new_privileges":   "true",
		"memory_limit":        fmt.Sprintf("%d bytes", d.config.Limits.MemoryBytes),
		"cpu_limit":           fmt.Sprintf("%.2f cores", d.config.Limits.CPUCores),
		"pid_limit":           fmt.Sprintf("%d", d.config.Limits.PIDs),
		"workspace_mount":     "/work (read-write)",
		"timeout_enforced":    "true",
		"memory_enforced":     "true",
		"network_enforced":    "true",
		"filesystem_enforced": "container root is read-only; only /work and tmpfs are writable",
	}
}

func (d *dockerBackend) runArgs(name, workspace string, limits Limits, spec CommandSpec) []string {
	memory := fmt.Sprintf("%dm", limits.MemoryBytes/(1<<20))
	if limits.MemoryBytes < 1<<20 {
		memory = "64m"
	}
	tmpfsSize := "1g"
	if limits.MemoryBytes < 1<<30 {
		tmpfsSize = fmt.Sprintf("%dm", maxInt64(limits.MemoryBytes/(1<<20), 64))
	}

	args := []string{
		"run", "--rm", "--name", name,
		"--network", "none",
		"--memory", memory,
		"--memory-swap", memory,
		"--cpus", fmt.Sprintf("%.2f", limits.CPUCores),
		"--pids-limit", fmt.Sprintf("%d", limits.PIDs),
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=" + tmpfsSize,
		"--mount", "type=bind,src=" + workspace + ",dst=/work",
		"--workdir", "/work",
		"--env", "HOME=/tmp/home",
		"--env", "DOTNET_CLI_HOME=/tmp/home",
		"--env", "NUGET_PACKAGES=/tmp/nuget",
		"--env", "TMPDIR=/tmp",
	}
	if user := dockerUser(); user != "" {
		args = append(args, "--user", user)
	}
	for _, entry := range dotnetIsolationEnv {
		args = append(args, "--env", entry)
	}
	for _, entry := range spec.Env {
		args = append(args, "--env", entry)
	}
	args = append(args, d.config.Image, "/bin/sh", "-c", spec.Command)
	return args
}

func (d *dockerBackend) Execute(ctx context.Context, spec CommandSpec) (Result, error) {
	if strings.TrimSpace(spec.Command) == "" {
		return Result{}, fmt.Errorf("command is empty")
	}
	workspace := spec.Dir
	if workspace == "" {
		workspace = d.config.Workspace
	}
	if workspace == "" {
		return Result{}, fmt.Errorf("workspace is required")
	}
	absolute, err := filepath.Abs(workspace)
	if err != nil {
		return Result{}, fmt.Errorf("resolve workspace: %w", err)
	}
	if info, err := os.Stat(absolute); err != nil || !info.IsDir() {
		return Result{}, fmt.Errorf("workspace %s is not a directory", absolute)
	}
	if strings.ContainsAny(absolute, ",\"\r\n") {
		return Result{}, fmt.Errorf("workspace path %q contains characters that cannot be used in a Docker bind mount", absolute)
	}

	limits := resolvedLimits(spec.Limits, d.config.Limits)
	name := "codeprobe-" + randomID()
	args := d.runArgs(name, absolute, limits, spec)

	result := runCommand(ctx, d.Name(), d.config.DockerBinary, args, spec, limits)
	if result.TimedOut || ctx.Err() != nil {
		// Killing the Docker CLI does not stop the container. Clean up by name
		// after a timeout or an interrupted run; normal exits use --rm.
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		kill := exec.CommandContext(cleanupCtx, d.config.DockerBinary, "kill", name)
		kill.Env = sanitizedEnvironment(nil)
		_ = kill.Run()
		remove := exec.CommandContext(cleanupCtx, d.config.DockerBinary, "rm", "-f", name)
		remove.Env = sanitizedEnvironment(nil)
		_ = remove.Run()
	}
	if result.Error != "" && result.ExitCode != 0 && strings.Contains(result.Error, "executable file not found") {
		return result, fmt.Errorf("docker executable %q was not found", d.config.DockerBinary)
	}
	return result, nil
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
