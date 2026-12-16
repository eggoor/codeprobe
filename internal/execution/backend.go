package execution

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// Limits are enforced per executed command. Zero values use backend defaults.
type Limits struct {
	CPUCores       float64
	MemoryBytes    int64
	PIDs           int
	Timeout        time.Duration
	MaxOutputBytes int64
}

// DefaultLimits returns conservative limits for a single benchmark command.
func DefaultLimits() Limits {
	return Limits{
		CPUCores:       2,
		MemoryBytes:    2 << 30,
		PIDs:           256,
		Timeout:        2 * time.Minute,
		MaxOutputBytes: 4 << 20,
	}
}

// CommandSpec is one trusted command executed against a submission workspace.
type CommandSpec struct {
	Name    string
	Command string
	Dir     string
	Stdin   string
	Env     []string
	Limits  Limits
}

// Result is the outcome of a command. A non-zero exit code is a normal result,
// not a backend error.
type Result struct {
	Name            string        `json:"name"`
	Command         string        `json:"command"`
	ExitCode        int           `json:"exit_code"`
	Stdout          string        `json:"-"`
	Stderr          string        `json:"-"`
	StdoutBytes     int           `json:"stdout_bytes"`
	StderrBytes     int           `json:"stderr_bytes"`
	StdoutTruncated bool          `json:"stdout_truncated"`
	StderrTruncated bool          `json:"stderr_truncated"`
	Duration        time.Duration `json:"-"`
	DurationMS      float64       `json:"duration_ms"`
	TimedOut        bool          `json:"timed_out"`
	PeakMemoryBytes *int64        `json:"peak_memory_bytes"`
	Backend         string        `json:"backend"`
	Error           string        `json:"error,omitempty"`
}

// Backend executes untrusted generated code inside an isolated environment.
type Backend interface {
	// Name is the stable backend identifier recorded in run.json.
	Name() string
	// Check verifies that the backend is available and ready.
	Check(ctx context.Context) error
	// Details records enforcement guarantees in run.json.settings.
	Details() map[string]string
	// Execute runs one command. The error return is reserved for backend or
	// harness failures; a non-zero process exit is reported in Result.
	Execute(ctx context.Context, spec CommandSpec) (Result, error)
}

// Config configures a backend.
type Config struct {
	// Workspace is the generated project directory mounted or allowed by the
	// backend.
	Workspace string
	// Image is the Docker image. It defaults to the .NET 10 SDK image.
	Image string
	// DockerBinary is the Docker CLI executable.
	DockerBinary string
	// SandboxExecBinary is the macOS sandbox-exec executable.
	SandboxExecBinary string
	// Limits are the default command limits.
	Limits Limits
}

// Normalize fills defaults.
func (c Config) Normalize() Config {
	if c.Image == "" {
		c.Image = "mcr.microsoft.com/dotnet/sdk:10.0"
	}
	if c.DockerBinary == "" {
		c.DockerBinary = "docker"
	}
	if c.SandboxExecBinary == "" {
		c.SandboxExecBinary = "/usr/bin/sandbox-exec"
	}
	if c.Limits.Timeout <= 0 || c.Limits.MaxOutputBytes <= 0 || c.Limits.PIDs <= 0 ||
		c.Limits.MemoryBytes <= 0 || c.Limits.CPUCores <= 0 {
		defaults := DefaultLimits()
		if c.Limits.Timeout <= 0 {
			c.Limits.Timeout = defaults.Timeout
		}
		if c.Limits.MaxOutputBytes <= 0 {
			c.Limits.MaxOutputBytes = defaults.MaxOutputBytes
		}
		if c.Limits.PIDs <= 0 {
			c.Limits.PIDs = defaults.PIDs
		}
		if c.Limits.MemoryBytes <= 0 {
			c.Limits.MemoryBytes = defaults.MemoryBytes
		}
		if c.Limits.CPUCores <= 0 {
			c.Limits.CPUCores = defaults.CPUCores
		}
	}
	return c
}

// New creates a backend by name. The "auto" backend selects Docker and fails
// when Docker is unavailable: the macOS sandbox compatibility backend must be
// requested explicitly with --backend sandbox-exec.
func New(name string, config Config) (Backend, error) {
	config = config.Normalize()
	switch name {
	case "docker":
		return newDockerBackend(config), nil
	case "sandbox-exec", "sandbox":
		return newSandboxBackend(config)
	case "auto":
		docker := newDockerBackend(config)
		if err := docker.Check(context.Background()); err != nil {
			return nil, fmt.Errorf(
				"docker backend is not available: %w (install Docker, or pass --backend sandbox-exec on macOS to use the deprecated compatibility backend)",
				err,
			)
		}
		return docker, nil
	case "":
		return nil, errors.New("execution backend is required (docker or sandbox-exec)")
	default:
		return nil, fmt.Errorf("unknown execution backend %q (expected docker or sandbox-exec)", name)
	}
}

// Available reports which backends are usable on this host. It does not pull
// images or install software.
func Available(ctx context.Context, config Config) map[string]error {
	config = config.Normalize()
	result := make(map[string]error)
	result["docker"] = newDockerBackend(config).Check(ctx)
	if backend, err := newSandboxBackend(config); err != nil {
		result["sandbox-exec"] = err
	} else {
		result["sandbox-exec"] = backend.Check(ctx)
	}
	return result
}

func randomID() string {
	var buffer [8]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return fmt.Sprintf("t%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buffer[:])
}
