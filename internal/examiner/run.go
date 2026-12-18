package examiner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/hostmetrics"
	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/measurement"
	"github.com/eggoor/codeprobe/internal/metadata"
	"github.com/eggoor/codeprobe/internal/model"
	"github.com/eggoor/codeprobe/internal/results"
	"github.com/eggoor/codeprobe/internal/scoring"
	"github.com/eggoor/codeprobe/internal/stack"
	"github.com/eggoor/codeprobe/internal/stack/builtin"
	"github.com/eggoor/codeprobe/internal/task"
)

// Report is returned after a run finishes or fails.
type Report struct {
	RunDir  string
	Record  *results.RunRecord
	Summary string
	Error   string
}

type resourceSampler interface {
	Start(context.Context)
	Stop() hostmetrics.Summary
}

var newHostResourceSampler = func() resourceSampler {
	return hostmetrics.New(hostmetrics.HostReader(), 0)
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

	resolved stack.Resolved
	adapter  stack.ExecutableAdapter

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

	newSampler func() resourceSampler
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

	stackRegistry, err := builtin.Registry()
	if err != nil {
		return Report{}, fmt.Errorf("load stack registry: %w", err)
	}
	resolver, err := stack.NewResolver(stackRegistry, nil)
	if err != nil {
		return Report{}, fmt.Errorf("create stack resolver: %w", err)
	}
	resolved, err := resolver.Resolve(ctx, stack.ResolveOptions{
		Selector:   opts.Stack,
		ProjectDir: opts.ProjectDir,
	})
	if err != nil {
		return Report{}, err
	}
	adapterAny, ok := stackRegistry.Get(resolved.Spec.ID)
	if !ok {
		return Report{}, fmt.Errorf("resolved stack %q is not registered", resolved.Spec.ID)
	}
	adapter, ok := adapterAny.(stack.ExecutableAdapter)
	if !ok {
		return Report{}, fmt.Errorf("stack adapter %q does not support execution", adapterAny.Info().ID)
	}
	if strings.TrimSpace(opts.SystemPrompt) == "" {
		opts.SystemPrompt = adapter.SystemPrompt(resolved)
	}

	catalog, err := task.LoadCatalog(filepath.Join(opts.Root, "tasks"))
	if err != nil {
		return Report{}, fmt.Errorf("load task catalog: %w", err)
	}
	tasks, skippedTasks, err := selectTasks(catalog, opts.TaskIDs, string(resolved.Spec.ID))
	if err != nil {
		return Report{}, err
	}
	taskSetSHA256, err := computeTaskSetSHA256(tasks)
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
		record:        initialRecord(opts, selectedModel, resolved, adapter, runDir, started, skippedTasks, taskSetSHA256),
		selectedModel: selectedModel,
		modelDir:      modelDir,
		catalog:       catalog,
		tasks:         tasks,
		resolved:      resolved,
		adapter:       adapter,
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

func initialRecord(opts Options, selectedModel model.Model, resolved stack.Resolved, adapter stack.ExecutableAdapter, runDir *results.RunDir, started time.Time, skippedTasks []string, taskSetSHA256 string) results.RunRecord {
	backendDetails := map[string]string{}
	stackRecord := stackRecordFor(resolved, adapter)
	targetFramework := ""
	if resolved.Spec.Framework != nil {
		targetFramework = resolved.Spec.Framework.Version
	}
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
			TargetFramework:    targetFramework,
			Provider:           selectedModel.Provider,
			ModelID:            selectedModel.ModelID,
			BaseURL:            metadata.RedactString(opts.BaseURL),
			Backend:            opts.BackendName,
			BackendDetails:     backendDetails,
			DockerImage:        opts.DockerImage,
			EvaluationProfile:  "default",
			Warmup:             opts.Warmup,
			SystemPromptSHA256: hashString(opts.SystemPrompt),
			Stack:              &stackRecord,
			TaskSetSHA256:      taskSetSHA256,
		},
		Artifacts:    results.DefaultArtifacts(),
		Derived:      results.Derived{FailureTaxonomy: map[string]int{}},
		Resources:    results.Resources{},
		SkippedTasks: skippedTasks,
	}
	return record
}

func stackRecordFor(resolved stack.Resolved, adapter stack.ExecutableAdapter) results.StackRecord {
	version := ""
	if resolved.Spec.Framework != nil && strings.TrimSpace(resolved.Spec.Framework.Version) != "" {
		version = resolved.Spec.Framework.Version
	} else if resolved.Spec.Runtime != nil && strings.TrimSpace(resolved.Spec.Runtime.Version) != "" {
		version = resolved.Spec.Runtime.Version
	} else {
		version = resolved.Spec.Language.Version
	}
	return results.StackRecord{
		ID:          string(resolved.Spec.ID),
		DisplayName: resolved.Spec.DisplayName,
		Language:    resolved.Spec.Language.Name,
		Version:     version,
		Source:      string(resolved.Source),
		Adapter:     resolved.Adapter.ID + "/" + resolved.Adapter.Version,
	}
}

func computeTaskSetSHA256(tasks []task.Task) (string, error) {
	hasher := sha256.New()
	for _, spec := range tasks {
		payload, err := json.Marshal(spec)
		if err != nil {
			return "", fmt.Errorf("marshal task %s: %w", spec.ID, err)
		}
		sum := sha256.Sum256(payload)
		hasher.Write([]byte(spec.ID))
		hasher.Write([]byte("\n"))
		hasher.Write([]byte(hex.EncodeToString(sum[:])))
		hasher.Write([]byte("\n"))
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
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
	image := r.opts.DockerImage
	if image == "" {
		image = r.adapter.DefaultImage(r.resolved)
	}
	r.record.Settings.DockerImage = image
	backendConfig := execution.Config{
		Workspace:         filepath.Join(r.runDir.Path, "tasks"),
		Image:             image,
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
	toolchainVersion, err := r.verifyToolchain(ctx)
	if err != nil {
		return err
	}
	if r.record.Settings.Stack != nil {
		r.record.Settings.Stack.Toolchain = toolchainVersion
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

	if err := r.runBenchmark(ctx, baseURL); err != nil {
		return err
	}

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
	metadata.FinishExaminerStats(&r.stats, now, 0)
	_ = r.runDir.WriteJSON("examiner/stats.json", r.stats)
	summary := RenderFailureSummary(&r.record, runErr)
	_ = r.runDir.WriteText("summary.md", summary)
	_ = r.writeRecord()
}

func selectTasks(catalog *task.Catalog, ids []string, stackID string) ([]task.Task, []string, error) {
	if len(ids) == 0 {
		var selected []task.Task
		var skipped []string
		for _, spec := range catalog.List() {
			if !spec.SupportsStack(stackID) {
				skipped = append(skipped, spec.ID)
				continue
			}
			selected = append(selected, spec)
		}
		if len(selected) == 0 {
			return nil, skipped, fmt.Errorf("no tasks support stack %q", stackID)
		}
		return selected, skipped, nil
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if _, ok := catalog.Get(id); !ok {
			return nil, nil, fmt.Errorf("task %q is not in the catalog", id)
		}
		wanted[id] = true
	}
	var selected []task.Task
	for _, spec := range catalog.List() {
		if !wanted[spec.ID] {
			continue
		}
		if !spec.SupportsStack(stackID) {
			return nil, nil, fmt.Errorf("task %s does not support stack %q", spec.ID, stackID)
		}
		selected = append(selected, spec)
	}
	if len(selected) == 0 {
		return nil, nil, fmt.Errorf("no tasks support stack %q", stackID)
	}
	return selected, nil, nil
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

func (r *runner) runBenchmark(ctx context.Context, baseURL string) error {
	sampler := r.startResourceSampler(ctx, baseURL)
	defer func() { r.stopResourceSampler(sampler) }()
	r.benchmarkStart = time.Now()
	for index, spec := range r.tasks {
		if err := ctx.Err(); err != nil {
			return ensureTaskID(spec.ID, err)
		}
		run, err := r.executeTask(ctx, spec, index)
		if err != nil {
			err = ensureTaskID(spec.ID, err)
			r.infraError = err
			return err
		}
		r.taskRuns = append(r.taskRuns, run)
		if err := r.writeRecord(); err != nil {
			return ensureTaskID(spec.ID, err)
		}
	}
	r.benchmarkEnd = time.Now()
	return nil
}

func (r *runner) startResourceSampler(ctx context.Context, baseURL string) resourceSampler {
	if !isLocalEndpoint(baseURL) {
		r.record.Resources = remoteResources()
		return nil
	}
	factory := r.newSampler
	if factory == nil {
		factory = newHostResourceSampler
	}
	if factory == nil {
		return nil
	}
	sampler := factory()
	if sampler == nil {
		return nil
	}
	sampler.Start(ctx)
	return sampler
}

func (r *runner) stopResourceSampler(sampler resourceSampler) {
	if sampler == nil {
		return
	}
	summary := sampler.Stop()
	r.record.Resources = resourcesFromSummary(summary)
}

func remoteResources() results.Resources {
	note := "the inference server is remote; its resource use was not measured"
	return results.Resources{
		Notes: map[string]string{
			"peak_ram_bytes":  note,
			"peak_vram_bytes": note,
			"avg_cpu_pct":     note,
			"avg_gpu_pct":     note,
			"peak_power_w":    note,
			"energy_j":        note,
			"peak_temp_c":     note,
			"throttled":       note,
		},
	}
}

func resourcesFromSummary(summary hostmetrics.Summary) results.Resources {
	resources := results.Resources{
		PeakRAMBytes:  summary.PeakRAMBytes,
		PeakVRAMBytes: summary.PeakVRAMBytes,
		AvgCPUPct:     summary.AvgCPUPct,
		AvgGPUPct:     summary.AvgGPUPct,
		PeakPowerW:    summary.PeakPowerW,
		EnergyJ:       summary.EnergyJ,
		PeakTempC:     summary.PeakTempC,
		Notes:         map[string]string{},
	}
	for key, value := range summary.Notes {
		if value != "" {
			resources.Notes[key] = value
		}
	}
	if hasAnyResourceValue(resources) {
		resources.Notes["scope"] = "system-wide values, including builds and the examiner"
	}
	if len(resources.Notes) == 0 {
		resources.Notes = nil
	}
	return resources
}

func hasAnyResourceValue(resources results.Resources) bool {
	return resources.PeakRAMBytes != nil || resources.PeakVRAMBytes != nil ||
		resources.AvgCPUPct != nil || resources.AvgGPUPct != nil ||
		resources.PeakPowerW != nil || resources.EnergyJ != nil ||
		resources.PeakTempC != nil
}

func ensureTaskID(taskID string, err error) error {
	if err == nil {
		return nil
	}
	if strings.Count(err.Error(), taskID) == 1 {
		return err
	}
	if strings.Count(err.Error(), taskID) > 1 {
		return err
	}
	return fmt.Errorf("task %s: %w", taskID, err)
}

func isLocalEndpoint(baseURL string) bool {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	return isLocalInterfaceIP(ip)
}

func isLocalInterfaceIP(ip net.IP) bool {
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range interfaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var candidate net.IP
			switch value := addr.(type) {
			case *net.IPNet:
				candidate = value.IP
			case *net.IPAddr:
				candidate = value.IP
			}
			if candidate != nil && candidate.Equal(ip) {
				return true
			}
		}
	}
	return false
}
