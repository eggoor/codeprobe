//go:build darwin

package execution

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type sandboxBackend struct {
	config Config
}

func newSandboxBackend(config Config) (Backend, error) {
	config = config.Normalize()
	return &sandboxBackend{config: config}, nil
}

func (s *sandboxBackend) Name() string { return "sandbox-exec" }

func (s *sandboxBackend) Check(ctx context.Context) error {
	info, err := os.Stat(s.config.SandboxExecBinary)
	if err != nil {
		return fmt.Errorf("sandbox-exec is unavailable: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("sandbox-exec path is a directory")
	}
	probeDir, err := os.MkdirTemp("", "codeprobe-sandbox-check-")
	if err != nil {
		return fmt.Errorf("create sandbox probe directory: %w", err)
	}
	defer os.RemoveAll(probeDir)
	profile := buildSandboxProfile(probeDir)

	checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	command := exec.CommandContext(checkCtx, s.config.SandboxExecBinary, "-p", profile, "/usr/bin/true")
	command.Env = sanitizedEnvironment(nil)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("sandbox-exec profile check failed: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (s *sandboxBackend) Details() map[string]string {
	return map[string]string{
		"backend":            "sandbox-exec",
		"network":            "denied",
		"file_read":          "explicit system paths, .NET installation, and workspace contents; file metadata is readable globally",
		"file_write":         "workspace and /dev only",
		"timeout_enforced":   "true",
		"cpu_time_enforced":  "true (ulimit -t, per process)",
		"cpu_cores_enforced": "false",
		"file_size_enforced": "true (ulimit -f, per file)",
		"memory_enforced":    "false (macOS sandbox-exec has no memory limit)",
		"pid_limit_enforced": "false",
		"broad_operations":   "all process operations, Mach service lookups, sysctl-read, and POSIX shared memory are allowed",
		"warning":            "sandbox-exec is deprecated and runs commands directly on the host with broad process/Mach access; use Docker for untrusted code",
	}
}

func (s *sandboxBackend) Execute(ctx context.Context, spec CommandSpec) (Result, error) {
	if strings.TrimSpace(spec.Command) == "" {
		return Result{}, fmt.Errorf("command is empty")
	}
	workspace := spec.Dir
	if workspace == "" {
		workspace = s.config.Workspace
	}
	if workspace == "" {
		return Result{}, fmt.Errorf("workspace is required")
	}
	workspace, err := filepath.Abs(workspace)
	if err != nil {
		return Result{}, fmt.Errorf("resolve workspace: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(workspace); err == nil {
		workspace = resolved
	}
	if info, err := os.Stat(workspace); err != nil || !info.IsDir() {
		return Result{}, fmt.Errorf("workspace %s is not a directory", workspace)
	}
	for _, name := range []string{".home", ".tmp", ".nuget"} {
		if err := os.MkdirAll(filepath.Join(workspace, name), 0o755); err != nil {
			return Result{}, fmt.Errorf("create sandbox directory %s: %w", name, err)
		}
	}

	limits := resolvedLimits(spec.Limits, s.config.Limits)
	timeoutSeconds := int(limits.Timeout.Seconds()) + 5
	if timeoutSeconds < 5 {
		timeoutSeconds = 5
	}
	shellCommand := fmt.Sprintf("ulimit -t %d 2>/dev/null; ulimit -f 2097152 2>/dev/null; %s", timeoutSeconds, spec.Command)

	env := []string{
		"HOME=" + filepath.Join(workspace, ".home"),
		"TMPDIR=" + filepath.Join(workspace, ".tmp"),
		"DOTNET_CLI_HOME=" + filepath.Join(workspace, ".home"),
		"NUGET_PACKAGES=" + filepath.Join(workspace, ".nuget"),
		"XDG_CACHE_HOME=" + filepath.Join(workspace, ".home", "cache"),
		"XDG_CONFIG_HOME=" + filepath.Join(workspace, ".home", "config"),
	}
	env = append(env, spec.Env...)
	spec.Env = env
	spec.Dir = workspace
	profile := buildSandboxProfile(workspace)
	args := []string{"-p", profile, "/bin/sh", "-c", shellCommand}
	return runCommand(ctx, s.Name(), s.config.SandboxExecBinary, args, spec, limits), nil
}

func buildSandboxProfile(workspace string) string {
	var builder strings.Builder
	builder.WriteString("(version 1)\n(deny default)\n")
	builder.WriteString("(allow process*)\n")
	builder.WriteString("(allow sysctl-read)\n")
	builder.WriteString("(allow mach-lookup)\n")
	builder.WriteString("(allow ipc-posix-shm)\n")
	builder.WriteString("(allow file-read-metadata)\n")

	readPaths := []string{
		"/System", "/usr", "/bin", "/sbin", "/Library", "/dev",
		"/private/etc", "/private/var/db", "/private/var/select",
		"/opt", workspace,
	}
	if dotnetRoot := dotnetRootPath(); dotnetRoot != "" {
		readPaths = append(readPaths, dotnetRoot)
	}
	builder.WriteString("(allow file-read*\n")
	builder.WriteString("  (literal \"/\")\n")
	for _, path := range readPaths {
		builder.WriteString("  (subpath \"" + escapeSBPL(path) + "\")\n")
	}
	builder.WriteString(")\n")
	builder.WriteString("(allow file-write*\n")
	builder.WriteString("  (subpath \"" + escapeSBPL(workspace) + "\")\n")
	builder.WriteString("  (subpath \"/dev\")\n")
	builder.WriteString(")\n")
	builder.WriteString("(deny network*)\n")
	return builder.String()
}

func dotnetRootPath() string {
	path, err := exec.LookPath("dotnet")
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Dir(path)
}

func escapeSBPL(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return value
}

// ProfileSHA256 is used by tests and reports that want to identify the
// generated sandbox policy.
func ProfileSHA256(workspace string) string {
	hash := sha256.Sum256([]byte(buildSandboxProfile(workspace)))
	return hex.EncodeToString(hash[:])
}
