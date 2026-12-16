package metadata

import (
	"fmt"
	"sort"
	"strings"
)

// MetadataScoreStatus values follow the AGENTS.md rules: present earns full
// points, unavailable earns half when a reason is recorded, and missing earns
// zero.
type MetadataScoreStatus string

const (
	StatusPresent     MetadataScoreStatus = "present"
	StatusUnavailable MetadataScoreStatus = "unavailable"
	StatusMissing     MetadataScoreStatus = "missing"
)

// MetadataScoreItem is one checklist row.
type MetadataScoreItem struct {
	Area     string              `json:"area"`
	Item     string              `json:"item"`
	Points   float64             `json:"points"`
	Status   MetadataScoreStatus `json:"status"`
	Earned   float64             `json:"earned"`
	Reason   string              `json:"reason,omitempty"`
	Evidence string              `json:"evidence,omitempty"`
}

// MetadataScoreReport is written to metadata-score.json.
type MetadataScoreReport struct {
	SchemaVersion int                 `json:"schema_version"`
	Total         float64             `json:"total"`
	MaxTotal      float64             `json:"max_total"`
	Environment   float64             `json:"environment"`
	Model         float64             `json:"model"`
	Server        float64             `json:"server"`
	ByArea        map[string]float64  `json:"by_area"`
	ByAreaMax     map[string]float64  `json:"by_area_max"`
	Items         []MetadataScoreItem `json:"items"`
	Notes         []string            `json:"notes,omitempty"`
}

type scoreContext struct {
	environment Environment
	model       ModelMetadata
	server      ServerMetadata
}

// ScoreMetadata computes metadata completeness. It never awards points for a
// field that is not backed by a recorded value or an explicit reason.
func ScoreMetadata(environment Environment, modelMetadata ModelMetadata, serverMetadata ServerMetadata) MetadataScoreReport {
	context := scoreContext{environment: environment, model: modelMetadata, server: serverMetadata}
	report := MetadataScoreReport{
		SchemaVersion: 1,
		ByArea:        make(map[string]float64),
		ByAreaMax:     make(map[string]float64),
	}

	add := func(area, item string, points float64, status MetadataScoreStatus, reason, evidence string) {
		if status == StatusPresent {
			// keep full points
		} else if status == StatusUnavailable && reason != "" {
			points /= 2
		} else if status != StatusPresent {
			points = 0
		}
		report.Items = append(report.Items, MetadataScoreItem{
			Area:     area,
			Item:     item,
			Points:   points,
			Status:   status,
			Earned:   points,
			Reason:   reason,
			Evidence: evidence,
		})
		report.ByArea[area] += points
	}

	// Environment: 30 points.
	add("environment", "OS, kernel, architecture, libc", 4,
		groupStatus(context, []bool{
			environment.OS.Distribution != nil, environment.OS.Version != nil,
			environment.OS.Kernel != nil, environment.OS.Architecture != nil,
			environment.OS.LibC != nil,
		}, "operating_system"), environmentMArea(environment, "operating_system"), "raw/commands/")
	add("environment", "CPU model, cores, clocks, cache, ISA", 6,
		groupStatus(context, []bool{
			environment.CPU.Model != nil, environment.CPU.PhysicalCores != nil,
			environment.CPU.LogicalThreads != nil, environment.CPU.BaseFrequencyMHz != nil ||
				environment.CPU.CurrentFrequencyMHz != nil,
			environment.CPU.L2CacheBytes != nil || environment.CPU.L3CacheBytes != nil,
			len(environment.CPU.ISAFeatures) > 0,
		}, "cpu"), environmentMArea(environment, "cpu"), "raw/commands/")
	add("environment", "RAM and swap", 3,
		groupStatus(context, []bool{
			environment.Memory.TotalBytes != nil, environment.Memory.AvailableBytes != nil,
			environment.Memory.SwapTotalBytes != nil, environment.Memory.SwapFreeBytes != nil,
		}, "memory"), environmentMArea(environment, "memory"), "raw/commands/")
	add("environment", "GPU/NPU, VRAM, driver, backend versions", 8,
		gpuStatus(context), environmentMArea(environment, "gpu"), "raw/commands/")
	add("environment", "Storage and model location", 2,
		groupStatus(context, []bool{
			environment.Storage.ModelPath != nil, environment.Storage.FreeBytes != nil,
			environment.Storage.Filesystem != nil, environment.Storage.Local != nil,
		}, "storage"), environmentMArea(environment, "storage"), "raw/commands/")
	add("environment", ".NET SDK/runtime/global.json", 3,
		groupStatus(context, []bool{
			environment.DotNet.Installed != nil, environment.DotNet.Version != nil,
			len(environment.DotNet.SDKs) > 0, len(environment.DotNet.Runtimes) > 0,
		}, "dotnet"), environmentMArea(environment, "dotnet"), "raw/commands/")
	add("environment", "Load, governor, thermal/quiet state", 2,
		groupStatus(context, []bool{
			environment.Load.Load1 != nil,
			environment.Load.FrequencyGovernor != nil || environment.Load.ThermalState != nil,
			environment.Conditions.Quiet != nil,
		}, "load"), environmentMArea(environment, "load"), "raw/commands/")
	add("environment", "Network, container, virtualization", 2,
		groupStatus(context, []bool{
			environment.Network.Endpoint != nil, environment.Network.Remote != nil,
			environment.Host.Virtualization != nil,
		}, "network"), environmentMArea(environment, "network"), "raw/commands/")

	// Model: 40 points.
	add("model", "Identity, license, repo, revision", 4,
		groupStatus(context, []bool{
			modelMetadata.Identity.Provider != nil, modelMetadata.Identity.APIModelID != nil,
			modelMetadata.Identity.DisplayName != nil, modelMetadata.Identity.License != nil,
			modelMetadata.Identity.RepositoryURL != nil, modelMetadata.Identity.Revision != nil,
		}, "identity"), modelMArea(modelMetadata, "identity"), "testee/model.json")
	add("model", "Files, shard sizes, total blob size, SHA-256", 8,
		modelFilesStatus(modelMetadata), modelMArea(modelMetadata, "files"), "raw/model/files.txt")
	add("model", "Format, quantization, bits per weight", 6,
		groupStatus(context, []bool{
			modelMetadata.Format.Name != nil, modelMetadata.Format.Quantization != nil,
			modelMetadata.Format.BitsPerWeight != nil,
		}, "format"), modelMArea(modelMetadata, "format"), "testee/model.json")
	add("model", "Parameter count, weights bytes, biases bytes", 6,
		groupStatus(context, []bool{
			modelMetadata.Size.ParameterCount != nil, modelMetadata.Size.WeightsBytes != nil,
			modelMetadata.Size.BiasesBytes != nil || modelMetadata.Size.BiasesNote != nil,
		}, "size"), modelMArea(modelMetadata, "size"), "testee/model.json")
	add("model", "Architecture, context, tokenizer, chat template", 6,
		groupStatus(context, []bool{
			modelMetadata.Architecture.LayerCount != nil, modelMetadata.Architecture.NativeContext != nil,
			modelMetadata.Architecture.Tokenizer != nil, modelMetadata.Architecture.ChatTemplate != nil,
			modelMetadata.Architecture.HiddenSize != nil, modelMetadata.Architecture.AttentionHeads != nil,
		}, "architecture"), modelMArea(modelMetadata, "architecture"), "testee/model.json")
	add("model", "Memory footprint (weights + KV cache)", 4,
		groupStatus(context, []bool{
			modelMetadata.Memory.WeightsBytes != nil, modelMetadata.Memory.KVCacheBytes != nil,
		}, "memory"), modelMArea(modelMetadata, "memory"), "testee/model.json")
	add("model", "Sampling defaults and effective overrides", 4,
		groupStatus(context, []bool{
			modelMetadata.Sampling.Source != "", len(modelMetadata.Sampling.ModelOverrides) > 0 ||
				len(modelMetadata.Sampling.ServerDefaults) > 0,
			len(modelMetadata.Sampling.EffectiveRequestValues) > 0,
		}, "sampling"), modelMArea(modelMetadata, "sampling"), "run.json.settings")
	add("model", "Capabilities", 2,
		groupStatus(context, []bool{
			modelMetadata.Capabilities.Streaming != nil,
		}, "capabilities"), modelMArea(modelMetadata, "capabilities"), "testee/model.json")

	// Server: 30 points.
	add("server", "Software, version, commit, image digest", 8,
		groupStatus(context, []bool{
			serverMetadata.Software.Product != nil, serverMetadata.Software.Version != nil,
			serverMetadata.Software.Commit != nil, serverMetadata.Software.ImageDigest != nil,
		}, "software"), serverMArea(serverMetadata, "software"), "raw/server/version.txt")
	add("server", "Launch command, flags, config", 5,
		groupStatus(context, []bool{
			serverMetadata.Launch.CommandLine != nil, len(serverMetadata.Launch.Flags) > 0,
			serverMetadata.Launch.ConfigPath != nil,
		}, "launch"), serverMArea(serverMetadata, "launch"), "raw/server/")
	add("server", "API endpoint, dialect, auth (redacted)", 4,
		groupStatus(context, []bool{
			serverMetadata.API.BaseURL != nil, serverMetadata.API.Dialect != nil,
			serverMetadata.API.AuthScheme != nil,
		}, "api"), serverMArea(serverMetadata, "api"), "testee/server.json")
	add("server", "Backend, device, parallelism", 5,
		groupStatus(context, []bool{
			serverMetadata.Backend.Backend != nil, len(serverMetadata.Backend.Devices) > 0,
			serverMetadata.Backend.TensorParallelism != nil || serverMetadata.Backend.PipelineParallelism != nil,
		}, "backend"), serverMArea(serverMetadata, "backend"), "testee/server.json")
	add("server", "KV cache, batching, features", 4,
		groupStatus(context, []bool{
			serverMetadata.Backend.KVCacheDType != nil || serverMetadata.Backend.KVCacheBytes != nil,
			serverMetadata.Scheduler.MaxConcurrentRequests != nil ||
				serverMetadata.Scheduler.ContinuousBatching != nil,
			serverMetadata.Scheduler.PrefixCaching != nil || serverMetadata.Scheduler.SpeculativeDecoding != nil,
		}, "kv_cache"), serverMArea(serverMetadata, "kv_cache"), "testee/server.json")
	add("server", "Health, logs, metrics, token/timing accounting", 4,
		groupStatus(context, []bool{
			serverMetadata.Observability.HealthOK != nil, len(serverMetadata.Observability.RawFiles) > 0,
			serverMetadata.Accounting.PromptTokensReported != nil,
			serverMetadata.Accounting.ServerTimingsReported != nil,
		}, "observability"), serverMArea(serverMetadata, "observability"), "raw/server/")

	report.Environment = round2(report.ByArea["environment"])
	report.Model = round2(report.ByArea["model"])
	report.Server = round2(report.ByArea["server"])
	report.MaxTotal = 100
	report.Total = round2(report.Environment + report.Model + report.Server)
	report.ByAreaMax = map[string]float64{"environment": 30, "model": 40, "server": 30}

	if report.Total < 70 {
		report.Notes = append(report.Notes,
			"metadata completeness below 70 makes the run provisional")
	}
	return report
}

func groupStatus(context scoreContext, checks []bool, key string) MetadataScoreStatus {
	present := 0
	for _, check := range checks {
		if check {
			present++
		}
	}
	if present == len(checks) {
		return StatusPresent
	}
	if reason := firstMissingReason(context, key); reason != "" {
		return StatusUnavailable
	}
	if present > 0 {
		return StatusUnavailable
	}
	return StatusMissing
}

func firstMissingReason(context scoreContext, key string) string {
	prefixes := []string{
		"host.", "operating_system.", "cpu.", "memory.", "gpu", "storage.",
		"dotnet.", "load.", "network.", "conditions.",
		"identity.", "files", "format.", "size.", "architecture.", "sampling.",
		"capabilities", "software.", "launch.", "api.", "backend.", "scheduler.",
		"kv_cache", "observability.", "accounting.", "shared.",
	}
	_ = prefixes
	keys := []string{key}
	if key == "memory" {
		keys = []string{"memory.", "architecture."}
	}
	if key == "load" {
		keys = []string{"load.", "conditions.", "cpu.governor"}
	}
	if key == "gpu" {
		keys = []string{"gpu", "gpu."}
	}
	if key == "kv_cache" {
		keys = []string{"backend.kv_cache", "backend.", "scheduler."}
	}
	for _, missingKey := range keys {
		if reason, ok := context.model.Missing[missingKey]; ok && reason != "" {
			return reason
		}
		if reason, ok := context.server.Missing[missingKey]; ok && reason != "" {
			return reason
		}
	}
	// Fall back to prefix matching across all Missing maps.
	for missingKey, reason := range context.environment.Missing {
		if strings.HasPrefix(missingKey, key) && reason != "" {
			return reason
		}
	}
	for missingKey, reason := range context.model.Missing {
		if strings.HasPrefix(missingKey, key) && reason != "" {
			return reason
		}
	}
	for missingKey, reason := range context.server.Missing {
		if strings.HasPrefix(missingKey, key) && reason != "" {
			return reason
		}
	}
	return ""
}

func gpuStatus(context scoreContext) MetadataScoreStatus {
	if len(context.environment.GPU) == 0 {
		if reason := context.environment.Missing["gpu"]; reason != "" {
			return StatusPresent
		}
		return StatusUnavailable
	}
	complete := true
	for _, gpu := range context.environment.GPU {
		if gpu.Model == nil {
			complete = false
		}
		backendKnown := gpu.CUDAVersion != nil || gpu.ROCmVersion != nil ||
			gpu.MetalVersion != nil || gpu.VulkanVersion != nil
		if !backendKnown {
			complete = false
		}
		if gpu.VRAMTotalBytes == nil && gpu.Vendor != nil && *gpu.Vendor == "Apple" {
			// Apple unified memory has no separate VRAM; that absence is documented.
			continue
		}
		if gpu.VRAMTotalBytes == nil || gpu.DriverVersion == nil {
			complete = false
		}
	}
	if complete {
		return StatusPresent
	}
	return StatusUnavailable
}

func modelFilesStatus(metadata ModelMetadata) MetadataScoreStatus {
	if len(metadata.Files.Paths) > 0 && metadata.Files.TotalBlobBytes > 0 &&
		metadata.Files.ManifestSHA256 != nil {
		for _, file := range metadata.Files.Paths {
			if file.SHA256 == "" || file.Bytes < 0 {
				return StatusUnavailable
			}
		}
		return StatusPresent
	}
	if reason := metadata.Missing["files"]; reason != "" {
		return StatusUnavailable
	}
	return StatusMissing
}

func environmentMArea(environment Environment, key string) string {
	if len(environment.Evidence) > 0 {
		return "raw/commands/"
	}
	return ""
}

func modelMArea(metadata ModelMetadata, key string) string {
	if len(metadata.Evidence) > 0 {
		return "testee/model.json, raw/model/"
	}
	return "testee/model.json"
}

func serverMArea(metadata ServerMetadata, key string) string {
	if len(metadata.Evidence) > 0 {
		return "testee/server.json, raw/server/"
	}
	return "testee/server.json"
}

func round2(value float64) float64 {
	return float64(int64(value*100+0.5)) / 100
}

// SortedItemAreas returns the distinct areas in report order.
func (r MetadataScoreReport) SortedItemAreas() []string {
	seen := make(map[string]bool)
	var areas []string
	for _, item := range r.Items {
		if !seen[item.Area] {
			seen[item.Area] = true
			areas = append(areas, item.Area)
		}
	}
	sort.Strings(areas)
	return areas
}

// Validate checks that the report totals are internally consistent.
func (r MetadataScoreReport) Validate() error {
	if r.Total < 0 || r.Total > 100 {
		return fmt.Errorf("metadata total %v is outside [0,100]", r.Total)
	}
	var sum float64
	for _, item := range r.Items {
		if item.Earned < 0 || item.Earned > item.Points {
			return fmt.Errorf("item %q earned %v of %v", item.Item, item.Earned, item.Points)
		}
		sum += item.Earned
	}
	if diff := sum - r.Total; diff > 0.01 || diff < -0.01 {
		return fmt.Errorf("metadata total %v does not match item sum %v", r.Total, sum)
	}
	return nil
}
