package metadata

import (
	"testing"
)

func ptr[T any](value T) *T { return &value }

func completeEnvironment() Environment {
	return Environment{
		SchemaVersion:  1,
		CollectedAtUTC: "2026-12-16T00:00:00Z",
		Host: HostInfo{
			Hostname:       ptr("test-host"),
			Virtualization: ptr("bare-metal"),
		},
		OS: OSInfo{
			Distribution: ptr("TestOS"),
			Version:      ptr("1.0"),
			Kernel:       ptr("6.0"),
			Architecture: ptr("arm64"),
			LibC:         ptr("libc 1"),
			Timezone:     ptr("UTC"),
		},
		CPU: CPUInfo{
			Model:               ptr("Test CPU"),
			PhysicalCores:       ptr(8),
			LogicalThreads:      ptr(16),
			BaseFrequencyMHz:    ptr(3000.0),
			CurrentFrequencyMHz: ptr(3200.0),
			L2CacheBytes:        ptr(int64(4096)),
			L3CacheBytes:        ptr(int64(8192)),
			ISAFeatures:         []string{"avx2", "neon"},
			Governor:            ptr("performance"),
		},
		Memory: MemoryInfo{
			TotalBytes:     ptr(int64(24 << 30)),
			AvailableBytes: ptr(int64(16 << 30)),
			SwapTotalBytes: ptr(int64(0)),
			SwapFreeBytes:  ptr(int64(0)),
		},
		GPU: []GPUInfo{{
			Index:          0,
			Vendor:         ptr("Test"),
			Model:          ptr("Test GPU"),
			VRAMTotalBytes: ptr(int64(8 << 30)),
			VRAMFreeBytes:  ptr(int64(4 << 30)),
			DriverVersion:  ptr("1.0"),
			MetalVersion:   ptr("3.0"),
		}},
		Storage: StorageInfo{
			ModelPath:  ptr("models/test"),
			Filesystem: ptr("apfs"),
			FreeBytes:  ptr(int64(100 << 30)),
			Local:      ptr(true),
		},
		DotNet: DotNetInfo{
			Installed: ptr(true),
			Version:   ptr("10.0.100"),
			SDKs:      []string{"10.0.100"},
			Runtimes:  []string{"Microsoft.NETCore.App 10.0.0"},
		},
		Load: LoadInfo{
			Load1:             ptr(0.1),
			FrequencyGovernor: ptr("performance"),
			ThermalState:      ptr("nominal"),
			Throttled:         ptr(false),
			PowerSource:       ptr("ac"),
		},
		Network: NetworkInfo{
			Endpoint: ptr("http://127.0.0.1:8080"),
			Remote:   ptr(false),
			TLS:      ptr(false),
		},
		Conditions: ConditionsInfo{
			Quiet: ptr(true),
		},
		Evidence: []string{"raw/commands/uname.txt"},
	}
}

func completeModel() ModelMetadata {
	return ModelMetadata{
		SchemaVersion:  1,
		CollectedAtUTC: "2026-12-16T00:00:00Z",
		Identity: ModelIdentity{
			Provider:      ptr("openai-compatible"),
			APIModelID:    ptr("test-model"),
			DisplayName:   ptr("Test Model"),
			RepositoryURL: ptr("https://example.invalid/model"),
			License:       ptr("apache-2.0"),
			Revision:      ptr("main"),
		},
		Files: ModelFiles{
			Paths: []ModelFile{{
				Path:   "model.gguf",
				Bytes:  1024,
				SHA256: "abc",
			}},
			TotalBlobBytes: 1024,
			ManifestSHA256: ptr("def"),
		},
		Format: ModelFormat{
			Name:          ptr("gguf"),
			Quantization:  ptr("Q4_K_M"),
			BitsPerWeight: ptr(4.5),
		},
		Size: ModelSize{
			ParameterCount: ptr(int64(7_000_000_000)),
			WeightsBytes:   ptr(int64(4 << 30)),
			BiasesBytes:    ptr(int64(0)),
		},
		Architecture: ModelArchitecture{
			LayerCount:     ptr(32),
			HiddenSize:     ptr(4096),
			AttentionHeads: ptr(32),
			Tokenizer:      ptr("llama"),
			ChatTemplate:   ptr("chatml"),
			NativeContext:  ptr(32768),
		},
		Memory: ModelMemory{
			WeightsBytes: ptr(int64(4 << 30)),
			KVCacheBytes: ptr(int64(1 << 30)),
		},
		Sampling: ModelSampling{
			Source:         "model.json",
			ModelOverrides: map[string]any{"temperature": 0.2},
			ServerDefaults: map[string]any{"top_p": 0.95},
			EffectiveRequestValues: map[string]any{
				"temperature": 0.2,
			},
		},
		Capabilities: ModelCapabilities{Streaming: ptr(true)},
		Evidence:     []string{"testee/model.json"},
	}
}

func completeServer() ServerMetadata {
	return ServerMetadata{
		SchemaVersion:  1,
		CollectedAtUTC: "2026-12-16T00:00:00Z",
		Software: ServerSoftware{
			Product:     ptr("llama.cpp"),
			Version:     ptr("b6000"),
			Commit:      ptr("deadbeef"),
			ImageDigest: ptr("sha256:1234"),
		},
		Launch: ServerLaunch{
			CommandLine: ptr("llama-server --port 8080"),
			Flags:       map[string]string{"--port": "8080"},
			ConfigPath:  ptr("/etc/llama/config.json"),
		},
		API: ServerAPI{
			BaseURL:    ptr("http://127.0.0.1:8080"),
			Dialect:    ptr("openai-compatible"),
			AuthScheme: ptr("none"),
		},
		Backend: ServerBackend{
			Backend:           ptr("metal"),
			Devices:           []string{"Test GPU"},
			TensorParallelism: ptr(1),
			KVCacheDType:      ptr("f16"),
		},
		Scheduler: ServerScheduler{
			MaxConcurrentRequests: ptr(1),
			ContinuousBatching:    ptr(false),
			PrefixCaching:         ptr(true),
		},
		Observability: ServerObservability{
			HealthOK: ptr(true),
			RawFiles: []string{"raw/server/health.txt"},
		},
		Accounting: ServerAccounting{
			PromptTokensReported:     ptr(true),
			CompletionTokensReported: ptr(true),
			ServerTimingsReported:    ptr(false),
		},
		Evidence: []string{"raw/server/health.txt"},
	}
}

func TestScoreMetadataComplete(t *testing.T) {
	report := ScoreMetadata(completeEnvironment(), completeModel(), completeServer())
	if report.Total != 100 {
		t.Fatalf("Total = %v, want 100; items: %+v", report.Total, report.Items)
	}
	if report.Environment != 30 || report.Model != 40 || report.Server != 30 {
		t.Errorf("area scores = %v/%v/%v", report.Environment, report.Model, report.Server)
	}
	if err := report.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestScoreMetadataEmptyIsZero(t *testing.T) {
	report := ScoreMetadata(Environment{}, ModelMetadata{}, ServerMetadata{})
	if report.Total != 0 {
		t.Fatalf("Total = %v, want 0", report.Total)
	}
	if err := report.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestScoreMetadataHalfCreditForDocumentedGap(t *testing.T) {
	environment := completeEnvironment()
	environment.OS.LibC = nil
	environment.Missing = map[string]string{
		"operating_system.libc": "libc version is not exposed on this host",
	}
	// Remove the kernel too so the group is incomplete while a reason exists.
	environment.OS.Kernel = nil
	report := ScoreMetadata(environment, ModelMetadata{}, ServerMetadata{})
	var osItem MetadataScoreItem
	for _, item := range report.Items {
		if item.Item == "OS, kernel, architecture, libc" {
			osItem = item
		}
	}
	if osItem.Status != StatusUnavailable {
		t.Fatalf("OS status = %q, want unavailable", osItem.Status)
	}
	if osItem.Earned != 2 {
		t.Fatalf("OS earned = %v, want 2", osItem.Earned)
	}
	if osItem.Points != 4 {
		t.Fatalf("OS points = %v, want maximum 4", osItem.Points)
	}
}

func TestScoreMetadataLoadUsesEnvironmentMissingReason(t *testing.T) {
	environment := completeEnvironment()
	environment.Load.Load1 = nil
	environment.Load.FrequencyGovernor = nil
	environment.Load.ThermalState = nil
	environment.Conditions.Quiet = nil
	environment.Missing = map[string]string{"conditions.quiet": "quiet state not observable"}
	report := ScoreMetadata(environment, ModelMetadata{}, ServerMetadata{})
	var loadItem MetadataScoreItem
	for _, item := range report.Items {
		if item.Item == "Load, governor, thermal/quiet state" {
			loadItem = item
		}
	}
	if loadItem.Status != StatusUnavailable || loadItem.Earned != 1 || loadItem.Reason == "" {
		t.Fatalf("load item = %+v, want half credit with environment reason", loadItem)
	}
}

func TestScoreMetadataExplicitAbsentGPU(t *testing.T) {
	environment := completeEnvironment()
	environment.GPU = nil
	environment.Missing = map[string]string{
		"gpu": "no accelerator is installed on this host; probe returned no devices",
	}
	report := ScoreMetadata(environment, ModelMetadata{}, ServerMetadata{})
	var gpuItem MetadataScoreItem
	for _, item := range report.Items {
		if item.Area == "environment" && item.Points == 8 {
			gpuItem = item
		}
	}
	if gpuItem.Status != StatusPresent || gpuItem.Earned != 8 {
		t.Fatalf("GPU item = %+v, want present with 8 points", gpuItem)
	}
}
