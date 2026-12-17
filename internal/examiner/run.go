package examiner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/metadata"
	"github.com/eggoor/codeprobe/internal/model"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
	"github.com/eggoor/codeprobe/internal/task"
)

// Report is returned after a run finishes or fails.
type Report struct {
	RunDir  string
	Record  *results.RunRecord
	Summary string
	Error   string
}

type runner struct {
	opts    Options
	started time.Time

	runDir *results.RunDir
	record results.RunRecord

	selectedModel model.Model
	modelDir      string
	catalog       *task.Catalog
	tasks         []task.Task

	provider inference.Provider
	backend  execution.Backend

	testeeEnvironment metadata.Environment
	modelMetadata     metadata.ModelMetadata
	serverMetadata    metadata.ServerMetadata
	examinerEnv       metadata.Environment
	examinerServer    metadata.ServerMetadata
	stats             metadata.ExaminerStats
	metadataScore     metadata.MetadataScoreReport

	startedMetadata time.Time
	endedMetadata   time.Time
	benchmarkStart  time.Time
	benchmarkEnd    time.Time

	requests    []measurement.RequestMetrics
	warmup      *results.Warmup
	taskRuns    []taskRun
	retries     int
	scoringWall time.Duration
	infraError  error
}

type taskRun struct {
	task    task.Task
	timing  results.TaskTiming
	score   scoring.TaskScore
	passAtK bool
}

// Run executes one benchmark run. It never overwrites an existing run and
// collects metadata before the first testee prompt.
func Run(ctx context.Context, options Options) (Report, error) {
	opts, err := options.withDefaults()
	if err != nil {
		return Report{}, err
	}

	registry, err := model.LoadRegistry(opts.Root)
	if err != nil {
		return Report{}, fmt.Errorf("load model registry: %w", err)
	}
	selectedModel, err := registry.Resolve(opts.ModelName)
	if err != nil {
		return Report{}, err
	}
	modelDir := filepath.Join(opts.Root, "models", opts.ModelName)
	info, err := os.Stat(modelDir)
	if err != nil || !info.IsDir() {
		return Report{}, fmt.Errorf("models/%s is missing or not a directory", opts.ModelName)
	}
	if selectedModel.Provider != "openai-compatible" {
		return Report{}, fmt.Errorf("model provider %q is not supported (only openai-compatible)", selectedModel.Provider)
	}

	catalog, err := task.LoadCatalog(filepath.Join(opts.Root, "tasks"))
	if err != nil {
		return Report{}, fmt.Errorf("load task catalog: %w", err)
	}
	tasks, err := selectTasks(catalog, opts.TaskIDs)
	if err != nil {
		return Report{}, err
	}

	started := opts.Now().UTC()
	resultsRoot := opts.ResultsRoot
	if !filepath.IsAbs(resultsRoot) {
		resultsRoot = filepath.Join(opts.Root, resultsRoot)
	}
	runDir, err := results.Create(resultsRoot, opts.ModelName, started)
	if err != nil {
		return Report{}, fmt.Errorf("create run directory: %w", err)
	}

	r := &runner{
		opts:          opts,
		started:       runDir.Started,
		runDir:        runDir,
		record:        initialRecord(opts, selectedModel, runDir, started),
		selectedModel: selectedModel,
		modelDir:      modelDir,
		catalog:       catalog,
		tasks:         tasks,
	}
	r.stats = metadata.NewExaminerStats(metadata.ExaminerInput{
		Harness:        opts.Harness,
		HarnessVersion: opts.HarnessVersion,
		SessionID:      opts.SessionID,
		Provider:       opts.ExaminerProvider,
		ModelID:        opts.ExaminerModel,
		Version:        opts.ExaminerVersion,
		ContextWindow:  opts.ExaminerContextWindow,
		SystemPrompt:   opts.SystemPrompt,
	}, started)

	runErr := r.execute(ctx)
	if runErr != nil {
		r.record.Status = results.StatusFailed
		r.record.Error = runErr.Error()
		r.finalizeFailed(ctx, runErr)
		return Report{
			RunDir: runDir.Path,
			Record: &r.record,
			Error:  runErr.Error(),
		}, runErr
	}
	return Report{
		RunDir:  runDir.Path,
		Record:  &r.record,
		Summary: filepath.Join(runDir.Path, "summary.md"),
	}, nil
}

func initialRecord(opts Options, selectedModel model.Model, runDir *results.RunDir, started time.Time) results.RunRecord {
	backendDetails := map[string]string{}
	record := results.RunRecord{
		SchemaVersion: results.SchemaVersion,
		Status:        results.StatusRunning,
		ModelName:     opts.ModelName,
		ModelDir:      filepath.ToSlash(filepath.Join("models", opts.ModelName)),
		StartedAtUTC:  runDir.Timestamp,
		Settings: results.Settings{
			Attempts:           opts.Attempts,
			Seed:               opts.Seed,
			Streaming:          opts.Streaming,
			MaxTokens:          opts.MaxTokens,
			Temperature:        opts.Temperature,
			TopP:               opts.TopP,
			TopK:               opts.TopK,
			TargetFramework:    opts.TargetFramework,
			Provider:           selectedModel.Provider,
			ModelID:            selectedModel.ModelID,
			BaseURL:            metadata.RedactString(opts.BaseURL),
			Backend:            opts.BackendName,
			BackendDetails:     backendDetails,
			DockerImage:        opts.DockerImage,
			EvaluationProfile:  "default",
			Warmup:             opts.Warmup,
			SystemPromptSHA256: hashString(opts.SystemPrompt),
		},
		Artifacts: results.DefaultArtifacts(),
		Derived: results.Derived{
			FailureTaxonomy: map[string]int{},
		},
		Resources: results.Resources{},
	}
	return record
}

func (r *runner) execute(ctx context.Context) error {
	defer func() {
		if r.infraError != nil {
			r.record.Status = results.StatusFailed
			r.record.Error = r.infraError.Error()
		}
	}()
	r.startedMetadata = time.Now()
	baseURL := strings.TrimSpace(r.opts.BaseURL)
	if baseURL == "" {
		baseURL = strings.TrimRight(r.selectedModel.BaseURL, "/")
	}
	if baseURL == "" {
		return errors.New("no inference endpoint is configured (models/url.txt or models/<name>/model.json base_url)")
	}
	r.record.Settings.BaseURL = metadata.RedactString(baseURL)
	apiKey := r.opts.APIKey
	if apiKey == "" {
		apiKey = r.selectedModel.APIKey()
	}

	client := &http.Client{Timeout: r.opts.RequestTimeout}
	collector := metadata.NewCollector(r.opts.Root)
	environment, environmentRaw := collector.Environment(ctx, baseURL)
	r.testeeEnvironment = environment
	if err := r.writeEvidence("raw/commands", environmentRaw); err != nil {
		return err
	}
	serverMetadata, serverRaw := metadata.CollectServer(ctx, metadata.ServerInput{
		BaseURL: baseURL,
		APIKey:  apiKey,
		Client:  client,
	})
	r.serverMetadata = serverMetadata
	if err := r.writeEvidence("raw/server", serverRaw); err != nil {
		return err
	}
	modelMetadata, modelRaw := metadata.CollectModel(ctx, metadata.ModelInput{
		Directory: r.modelDir,
		Model:     r.selectedModel,
		BaseURL:   baseURL,
		APIKey:    apiKey,
		Client:    client,
	})
	r.modelMetadata = modelMetadata
	if err := r.writeEvidence("raw/model", modelRaw); err != nil {
		return err
	}
	examinerEnvironment, examinerRaw := metadata.CollectExaminerEnvironment(ctx, r.opts.Root, r.opts.ExaminerBaseURL)
	r.examinerEnv = examinerEnvironment
	rewritten := make(map[string][]byte, len(examinerRaw))
	for name, data := range examinerRaw {
		rewritten[name] = data
	}
	if err := r.writeEvidence("raw/commands/examiner", rewritten); err != nil {
		return err
	}
	for index := range r.examinerEnv.Evidence {
		r.examinerEnv.Evidence[index] = strings.Replace(
			r.examinerEnv.Evidence[index], "raw/commands/", "raw/commands/examiner/", 1)
	}

	examinerModel := metadata.CollectExaminerModel(metadata.ExaminerInput{
		Harness:        r.opts.Harness,
		HarnessVersion: r.opts.HarnessVersion,
		SessionID:      r.opts.SessionID,
		Provider:       r.opts.ExaminerProvider,
		ModelID:        r.opts.ExaminerModel,
		Version:        r.opts.ExaminerVersion,
		ContextWindow:  r.opts.ExaminerContextWindow,
		SystemPrompt:   r.opts.SystemPrompt,
	}, r.examinerEnv)

	examinerServer, examinerServerRaw := metadata.CollectExaminerServer(ctx, metadata.ExaminerServerInput{
		BaseURL:       r.opts.ExaminerBaseURL,
		APIKey:        r.opts.ExaminerAPIKey,
		Client:        client,
		TesteeBaseURL: baseURL,
	})
	r.examinerServer = examinerServer
	if err := r.writeEvidence("raw/server", examinerServerRaw); err != nil {
		return err
	}
	if examinerServer.Shared.Shared != nil && *examinerServer.Shared.Shared {
		shared := true
		r.serverMetadata.Shared.Shared = &shared
		r.serverMetadata.Shared.Note = "the configured examiner inference endpoint equals the testee endpoint; examiner and testee requests share this server and may interfere with timing measurements"
		r.serverMetadata.Shared.Evidence = append(r.serverMetadata.Shared.Evidence,
			"configured testee base URL equals configured examiner base URL (see examiner/server.json)")
	}

	if err := r.writeMetadataArtifacts(examinerModel); err != nil {
		return err
	}
	r.metadataScore = metadata.ScoreMetadata(r.testeeEnvironment, r.modelMetadata, r.serverMetadata)
	if err := r.runDir.WriteJSON("metadata-score.json", r.metadataScore); err != nil {
		return err
	}
	r.endedMetadata = time.Now()
	r.record.MetadataCollectionS = round3(r.endedMetadata.Sub(r.startedMetadata).Seconds())
	if err := r.writeRecord(); err != nil {
		return err
	}

	// Backend preflight. This must not send a testee prompt.
	if r.opts.BackendName == "" {
		r.opts.BackendName = "auto"
	}
	backendConfig := execution.Config{
		Workspace:         filepath.Join(r.runDir.Path, "tasks"),
		Image:             r.opts.DockerImage,
		DockerBinary:      r.opts.DockerBinary,
		SandboxExecBinary: r.opts.SandboxExecBinary,
		Limits:            r.opts.Limits,
	}
	backend, err := execution.New(r.opts.BackendName, backendConfig)
	if err != nil {
		return fmt.Errorf("create execution backend: %w", err)
	}
	r.backend = backend
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := backend.Check(checkCtx); err != nil {
		return fmt.Errorf("execution backend is not ready: %w", err)
	}
	r.record.Settings.Backend = backend.Name()
	r.record.Settings.BackendDetails = backend.Details()
	if image := r.record.Settings.BackendDetails["image"]; image != "" {
		r.record.Settings.DockerImage = image
	}
	if err := r.verifyToolchain(ctx); err != nil {
		return fmt.Errorf("execution toolchain is not ready: %w", err)
	}

	r.provider, err = inference.NewOpenAICompatibleProvider(inference.OpenAIConfig{
		BaseURL:     baseURL,
		APIKey:      apiKey,
		Client:      &http.Client{Timeout: r.opts.RequestTimeout},
		StreamUsage: r.selectedModel.StreamUsage,
	})
	if err != nil {
		return fmt.Errorf("create inference provider: %w", err)
	}

	// Reachability preflight without a model response when possible.
	preflightCtx, preflightCancel := context.WithTimeout(ctx, 60*time.Second)
	_, modelsErr := r.provider.Models(preflightCtx)
	preflightCancel()
	if modelsErr != nil && !r.opts.Warmup {
		return fmt.Errorf("inference server is not reachable: %w", modelsErr)
	}

	if r.opts.Warmup {
		if err := r.performWarmup(ctx); err != nil {
			return fmt.Errorf("warm-up request failed: %w", err)
		}
	}

	r.benchmarkStart = time.Now()
	for index, spec := range r.tasks {
		if err := ctx.Err(); err != nil {
			return err
		}
		run, err := r.executeTask(ctx, spec, index)
		if err != nil {
			r.infraError = err
			return fmt.Errorf("task %s: %w", spec.ID, err)
		}
		r.taskRuns = append(r.taskRuns, run)
		if err := r.writeRecord(); err != nil {
			return err
		}
	}
	r.benchmarkEnd = time.Now()

	if err := r.finalize(ctx); err != nil {
		return err
	}
	r.record.Status = results.StatusCompleted
	if r.record.EndedAtUTC == "" {
		return errors.New("run did not record an end time")
	}
	return r.writeRecord()
}

func (r *runner) writeMetadataArtifacts(examinerModel metadata.ExaminerModel) error {
	if err := r.runDir.WriteJSON("testee/environment.json", r.testeeEnvironment); err != nil {
		return err
	}
	if err := r.runDir.WriteJSON("testee/model.json", r.modelMetadata); err != nil {
		return err
	}
	if err := r.runDir.WriteJSON("testee/server.json", r.serverMetadata); err != nil {
		return err
	}
	if err := r.runDir.WriteJSON("examiner/environment.json", r.examinerEnv); err != nil {
		return err
	}
	if err := r.runDir.WriteJSON("examiner/model.json", examinerModel); err != nil {
		return err
	}
	if err := r.runDir.WriteJSON("examiner/server.json", r.examinerServer); err != nil {
		return err
	}
	if err := r.runDir.WriteJSON("examiner/stats.json", r.stats); err != nil {
		return err
	}
	return nil
}

func (r *runner) writeEvidence(prefix string, evidence map[string][]byte) error {
	for name, data := range evidence {
		cleaned := path.Clean(strings.TrimPrefix(name, "/"))
		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
			return fmt.Errorf("invalid evidence path %q", name)
		}
		if err := r.runDir.WriteFile(path.Join(prefix, cleaned), data); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) writeRecord() error {
	return r.runDir.WriteJSON("run.json", r.record)
}

func (r *runner) finalizeFailed(ctx context.Context, runErr error) {
	now := time.Now()
	r.record.EndedAtUTC = now.UTC().Format(time.RFC3339Nano)
	r.record.TotalWallS = round3(now.Sub(r.started).Seconds())
	if r.metadataScore.Total > 0 {
		// Keep metadata evidence for a failed preflight.
	}
	metadata.FinishExaminerStats(&r.stats, now, 0, 0, 0, 0, 0)
	_ = r.runDir.WriteJSON("examiner/stats.json", r.stats)
	summary := RenderFailureSummary(&r.record, runErr)
	_ = r.runDir.WriteText("summary.md", summary)
	_ = r.writeRecord()
}

func selectTasks(catalog *task.Catalog, ids []string) ([]task.Task, error) {
	if len(ids) == 0 {
		return catalog.List(), nil
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, ok := catalog.Get(id); !ok {
			return nil, fmt.Errorf("task %q is not in the catalog", id)
		}
		wanted[id] = true
	}
	var selected []task.Task
	for _, spec := range catalog.List() {
		if wanted[spec.ID] {
			selected = append(selected, spec)
		}
	}
	return selected, nil
}

func hashString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func round3(value float64) float64 {
	if value < 0 {
		return 0
	}
	return float64(int64(value*1000+0.5)) / 1000
}
