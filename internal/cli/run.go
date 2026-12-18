package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/examiner"
	"github.com/eggoor/codeprobe/internal/version"
	"github.com/eggoor/codeprobe/internal/workspace"
)

func executeRun(args []string) error {
	flags := flag.NewFlagSet("codeprobe run", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)

	var (
		root            string
		modelName       string
		taskList        string
		resultsRoot     string
		baseURL         string
		backend         string
		dockerImage     string
		dockerBinary    string
		sandboxBinary   string
		targetFramework string
		stackSelector   string
		projectDir      string
		attempts        int
		seed            int64
		maxTokens       int
		temperature     float64
		topP            float64
		topK            int
		requestTimeout  time.Duration
		noStream        bool
		noWarmup        bool
		examinerModel   string
		examinerVersion string
		examinerBaseURL string
		sessionID       string
	)
	flags.StringVar(&root, "root", ".", "workspace root")
	flags.StringVar(&modelName, "model", "", "model directory name below models/ (required)")
	flags.StringVar(&taskList, "tasks", "", "comma-separated task IDs (default: all)")
	flags.StringVar(&resultsRoot, "results-root", "", "results directory (default: <root>/results)")
	flags.StringVar(&baseURL, "base-url", "", "inference endpoint override")
	flags.StringVar(&backend, "backend", "auto", "execution backend: auto, docker or sandbox-exec")
	flags.StringVar(&dockerImage, "docker-image", "", "Docker image (default: chosen by the stack)")
	flags.StringVar(&dockerBinary, "docker", "", "Docker CLI path")
	flags.StringVar(&sandboxBinary, "sandbox-exec", "", "macOS sandbox-exec path")
	flags.StringVar(&targetFramework, "target-framework", "", "shorthand for --stack csharp-dotnet@<tfm>")
	flags.StringVar(&stackSelector, "stack", "", "stack selector (for example python or csharp-dotnet@net10.0)")
	flags.StringVar(&projectDir, "project", "", "project directory for stack inference")
	flags.IntVar(&attempts, "attempts", 1, "generation attempts per task")
	flags.Int64Var(&seed, "seed", 42, "sampling seed")
	flags.IntVar(&maxTokens, "max-tokens", 16384, "maximum output tokens per request")
	flags.Float64Var(&temperature, "temperature", 0.2, "sampling temperature")
	flags.Float64Var(&topP, "top-p", 0.95, "nucleus sampling probability")
	flags.IntVar(&topK, "top-k", -1, "top-k sampling (-1 leaves the server default)")
	flags.DurationVar(&requestTimeout, "request-timeout", 30*time.Minute, "inference request timeout")
	flags.BoolVar(&noStream, "no-stream", false, "disable streaming (TTFT will be unavailable)")
	flags.BoolVar(&noWarmup, "no-warmup", false, "skip the untimed warm-up request")
	flags.StringVar(&examinerModel, "examiner-model", "", "examiner model ID recorded in metadata")
	flags.StringVar(&examinerVersion, "examiner-version", "", "examiner model version")
	flags.StringVar(&examinerBaseURL, "examiner-base-url", "", "inference endpoint used by the examining agent (recorded separately from the testee endpoint)")
	flags.StringVar(&sessionID, "session-id", "", "examiner session ID")

	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: codeprobe run --model <name> [flags]")
		fmt.Fprintln(flags.Output(), "")
		fmt.Fprintln(flags.Output(), "Runs metadata collection, task prompts, isolated builds and scoring.")
		fmt.Fprintln(flags.Output(), "The inference endpoint comes from --base-url, models/url.txt or models/<name>/model.json.")
		fmt.Fprintln(flags.Output(), "")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if strings.TrimSpace(modelName) == "" {
		return fmt.Errorf("--model is required")
	}

	ws, err := workspace.Discover(root)
	if err != nil {
		return fmt.Errorf("discover workspace: %w", err)
	}
	if err := workspace.Validate(ws); err != nil {
		return fmt.Errorf("validate workspace: %w", err)
	}

	var taskIDs []string
	for _, value := range strings.Split(taskList, ",") {
		value = strings.TrimSpace(value)
		if value != "" {
			taskIDs = append(taskIDs, value)
		}
	}
	if sessionID == "" {
		sessionID = os.Getenv("OPENCODE_SESSION_ID")
	}

	options := examiner.Options{
		Root:              ws.Root,
		ModelName:         modelName,
		TaskIDs:           taskIDs,
		Attempts:          attempts,
		Seed:              &seed,
		MaxTokens:         maxTokens,
		Temperature:       &temperature,
		TopP:              &topP,
		Streaming:         !noStream,
		StreamingSet:      true,
		TargetFramework:   targetFramework,
		Stack:             stackSelector,
		ProjectDir:        projectDir,
		RequestTimeout:    requestTimeout,
		BackendName:       backend,
		DockerImage:       dockerImage,
		DockerBinary:      dockerBinary,
		SandboxExecBinary: sandboxBinary,
		Warmup:            !noWarmup,
		ResultsRoot:       resultsRoot,
		BaseURL:           baseURL,
		ExaminerBaseURL:   examinerBaseURL,
		ExaminerAPIKey:    os.Getenv("CODPROBE_EXAMINER_API_KEY"),
		ExaminerModel:     examinerModel,
		ExaminerVersion:   examinerVersion,
		SessionID:         sessionID,
		Harness:           "codeprobe",
		HarnessVersion:    version.Version,
	}
	if topK >= 0 {
		value := topK
		options.TopK = &value
	}

	report, runErr := examiner.Run(signalContext(), options)
	if report.RunDir != "" {
		fmt.Fprintf(os.Stderr, "run directory: %s\n", report.RunDir)
	}
	if report.Record != nil && report.Record.Scores != nil {
		fmt.Printf("overall score: %.2f\n", report.Record.Scores.OverallScore)
		fmt.Printf("metadata completeness: %.2f\n", report.Record.Scores.MetadataCompleteness)
		fmt.Printf("run quality: %.2f\n", report.Record.Scores.RunQuality)
		fmt.Printf("confidence: %s\n", report.Record.Scores.Confidence)
		fmt.Printf("pass@1: %.4f (%d/%d)\n",
			report.Record.Scores.PassAt1,
			report.Record.Scores.TasksPassedAt1,
			report.Record.Scores.TasksTotal)
		fmt.Printf("summary: %s\n", report.Summary)
	}
	return runErr
}
