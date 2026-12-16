package metadata

// Environment describes the host that executes or builds code. Values that are
// unknown are left as nil and explained in Missing.
type Environment struct {
	SchemaVersion  int               `json:"schema_version"`
	CollectedAtUTC string            `json:"collected_at_utc"`
	Host           HostInfo          `json:"host"`
	OS             OSInfo            `json:"operating_system"`
	CPU            CPUInfo           `json:"cpu"`
	Memory         MemoryInfo        `json:"memory"`
	GPU            []GPUInfo         `json:"gpu"`
	Storage        StorageInfo       `json:"storage"`
	DotNet         DotNetInfo        `json:"dotnet"`
	Load           LoadInfo          `json:"load"`
	Network        NetworkInfo       `json:"network"`
	Conditions     ConditionsInfo    `json:"conditions"`
	Missing        map[string]string `json:"missing,omitempty"`
	Evidence       []string          `json:"evidence"`
}

// HostInfo identifies the machine.
type HostInfo struct {
	Hostname               *string `json:"hostname"`
	MachineIDHash          *string `json:"machine_id_hash"`
	Vendor                 *string `json:"vendor"`
	Model                  *string `json:"model"`
	Virtualization         *string `json:"virtualization"`
	CloudInstanceType      *string `json:"cloud_instance_type"`
	CgroupCPULimit         *string `json:"cgroup_cpu_limit"`
	CgroupMemoryLimitBytes *int64  `json:"cgroup_memory_limit_bytes"`
}

// OSInfo describes the operating system.
type OSInfo struct {
	Distribution  *string  `json:"distribution"`
	Version       *string  `json:"version"`
	Kernel        *string  `json:"kernel"`
	Architecture  *string  `json:"architecture"`
	LibC          *string  `json:"libc"`
	Timezone      *string  `json:"timezone"`
	BootTimeUTC   *string  `json:"boot_time_utc"`
	UptimeSeconds *float64 `json:"uptime_seconds"`
}

// CPUInfo describes the processor.
type CPUInfo struct {
	Model               *string  `json:"model"`
	Vendor              *string  `json:"vendor"`
	Sockets             *int     `json:"sockets"`
	PhysicalCores       *int     `json:"physical_cores"`
	LogicalThreads      *int     `json:"logical_threads"`
	BaseFrequencyMHz    *float64 `json:"base_frequency_mhz"`
	BoostFrequencyMHz   *float64 `json:"boost_frequency_mhz"`
	CurrentFrequencyMHz *float64 `json:"current_frequency_mhz"`
	L1CacheBytes        *int64   `json:"l1_cache_bytes"`
	L2CacheBytes        *int64   `json:"l2_cache_bytes"`
	L3CacheBytes        *int64   `json:"l3_cache_bytes"`
	NUMANodes           *int     `json:"numa_nodes"`
	ISAFeatures         []string `json:"isa_features"`
	Governor            *string  `json:"governor"`
}

// MemoryInfo describes RAM and swap.
type MemoryInfo struct {
	TotalBytes     *int64   `json:"total_bytes"`
	AvailableBytes *int64   `json:"available_bytes"`
	SwapTotalBytes *int64   `json:"swap_total_bytes"`
	SwapFreeBytes  *int64   `json:"swap_free_bytes"`
	Type           *string  `json:"type"`
	SpeedMHz       *float64 `json:"speed_mhz"`
}

// GPUInfo describes one accelerator.
type GPUInfo struct {
	Index             int      `json:"index"`
	Vendor            *string  `json:"vendor"`
	Model             *string  `json:"model"`
	Count             *int     `json:"count"`
	VRAMTotalBytes    *int64   `json:"vram_total_bytes"`
	VRAMFreeBytes     *int64   `json:"vram_free_bytes"`
	DriverVersion     *string  `json:"driver_version"`
	CUDAVersion       *string  `json:"cuda_version"`
	ROCmVersion       *string  `json:"rocm_version"`
	MetalVersion      *string  `json:"metal_version"`
	VulkanVersion     *string  `json:"vulkan_version"`
	ComputeCapability *string  `json:"compute_capability"`
	ClockCurrentMHz   *float64 `json:"clock_current_mhz"`
	ClockMaxMHz       *float64 `json:"clock_max_mhz"`
	PowerLimitW       *float64 `json:"power_limit_w"`
	TemperatureC      *float64 `json:"temperature_c"`
	ECC               *bool    `json:"ecc"`
	MIG               *string  `json:"mig"`
	PCIeGeneration    *int     `json:"pcie_generation"`
	PCIeWidth         *int     `json:"pcie_width"`
	UtilizationPct    *float64 `json:"utilization_pct"`
}

// StorageInfo describes model storage.
type StorageInfo struct {
	ModelPath               *string  `json:"model_path"`
	Filesystem              *string  `json:"filesystem"`
	FreeBytes               *int64   `json:"free_bytes"`
	TotalBytes              *int64   `json:"total_bytes"`
	Local                   *bool    `json:"local"`
	ReadThroughputBytesPerS *float64 `json:"read_throughput_bytes_per_s"`
}

// DotNetInfo describes the installed .NET toolchain.
type DotNetInfo struct {
	Installed               *bool    `json:"installed"`
	Version                 *string  `json:"version"`
	SDKs                    []string `json:"sdks"`
	Runtimes                []string `json:"runtimes"`
	GlobalJSONPath          *string  `json:"global_json_path"`
	SelectedLanguageVersion *string  `json:"selected_csharp_language_version"`
	InfoOutput              string   `json:"info_output,omitempty"`
}

// LoadInfo records machine load and thermal conditions.
type LoadInfo struct {
	Load1              *float64 `json:"load1"`
	Load5              *float64 `json:"load5"`
	Load15             *float64 `json:"load15"`
	CPUUtilizationPct  *float64 `json:"cpu_utilization_pct"`
	PowerSource        *string  `json:"power_source"`
	ThermalState       *string  `json:"thermal_state"`
	Throttled          *bool    `json:"throttled"`
	FrequencyGovernor  *string  `json:"frequency_governor"`
	CompetingProcesses []string `json:"competing_processes,omitempty"`
}

// NetworkInfo describes the inference endpoint.
type NetworkInfo struct {
	Endpoint      *string  `json:"endpoint"`
	Remote        *bool    `json:"remote"`
	RTTMS         *float64 `json:"rtt_ms"`
	BandwidthMbps *float64 `json:"bandwidth_mbps"`
	Proxy         *string  `json:"proxy"`
	TLS           *bool    `json:"tls"`
}

// ConditionsInfo records measurement conditions.
type ConditionsInfo struct {
	Quiet           *bool    `json:"quiet"`
	DisplaySession  *string  `json:"display_session"`
	OtherBenchmarks *string  `json:"other_benchmarks"`
	Notes           []string `json:"notes,omitempty"`
}

// ModelMetadata records the exact testee model and its provenance.
type ModelMetadata struct {
	SchemaVersion  int               `json:"schema_version"`
	CollectedAtUTC string            `json:"collected_at_utc"`
	Identity       ModelIdentity     `json:"identity"`
	Files          ModelFiles        `json:"files"`
	Format         ModelFormat       `json:"format"`
	Size           ModelSize         `json:"size"`
	Architecture   ModelArchitecture `json:"architecture"`
	Memory         ModelMemory       `json:"memory"`
	Sampling       ModelSampling     `json:"sampling"`
	Capabilities   ModelCapabilities `json:"capabilities"`
	Provenance     ModelProvenance   `json:"provenance"`
	ServerReported map[string]any    `json:"server_reported,omitempty"`
	Missing        map[string]string `json:"missing,omitempty"`
	Evidence       []string          `json:"evidence"`
}

// ModelIdentity identifies a model.
type ModelIdentity struct {
	Provider      *string `json:"provider"`
	APIModelID    *string `json:"api_model_id"`
	DisplayName   *string `json:"display_name"`
	Version       *string `json:"version"`
	Family        *string `json:"family"`
	RepositoryURL *string `json:"repository_url"`
	License       *string `json:"license"`
	Revision      *string `json:"revision"`
	Quantization  *string `json:"quantization"`
	DirectoryName *string `json:"directory_name"`
	APIAlias      *string `json:"api_alias"`
	AliasNote     *string `json:"alias_note"`
}

// ModelFile is one file below the model directory.
type ModelFile struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// ModelFiles records model file hashes.
type ModelFiles struct {
	Paths           []ModelFile `json:"paths"`
	TotalBlobBytes  int64       `json:"total_blob_bytes"`
	ManifestSHA256  *string     `json:"manifest_sha256"`
	ServerSidePaths []string    `json:"server_side_paths,omitempty"`
}

// ModelFormat describes format and quantization.
type ModelFormat struct {
	Name           *string  `json:"name"`
	Quantization   *string  `json:"quantization"`
	BitsPerWeight  *float64 `json:"bits_per_weight"`
	GroupSize      *int     `json:"group_size"`
	TensorDTypes   []string `json:"tensor_dtypes,omitempty"`
	KVCacheDType   *string  `json:"kv_cache_dtype"`
	MixedPrecision *string  `json:"mixed_precision"`
}

// ModelSize describes model storage and parameters.
type ModelSize struct {
	ParameterCount   *int64  `json:"parameter_count"`
	ActiveParameters *int64  `json:"active_parameter_count"`
	WeightsBytes     *int64  `json:"weights_bytes"`
	BiasesBytes      *int64  `json:"biases_bytes"`
	BiasesNote       *string `json:"biases_note"`
	EmbeddingBytes   *int64  `json:"embedding_bytes"`
	OutputBytes      *int64  `json:"output_bytes"`
	OtherTensorBytes *int64  `json:"other_tensor_bytes"`
}

// ModelArchitecture describes the transformer configuration.
type ModelArchitecture struct {
	LayerCount       *int           `json:"layer_count"`
	HiddenSize       *int           `json:"hidden_size"`
	AttentionHeads   *int           `json:"attention_heads"`
	KVHeads          *int           `json:"kv_heads"`
	AttentionType    *string        `json:"attention_type"`
	IntermediateSize *int           `json:"intermediate_size"`
	Activation       *string        `json:"activation"`
	RoPEScaling      *string        `json:"rope_scaling"`
	SlidingWindow    *int           `json:"sliding_window"`
	ExpertCount      *int           `json:"expert_count"`
	ExpertTopK       *int           `json:"expert_top_k"`
	VocabularySize   *int           `json:"vocabulary_size"`
	Tokenizer        *string        `json:"tokenizer"`
	ChatTemplate     *string        `json:"chat_template"`
	SpecialTokens    map[string]any `json:"special_tokens,omitempty"`
	NativeContext    *int           `json:"native_context_window"`
	EffectiveContext *int           `json:"effective_context_window"`
	MaxOutputTokens  *int           `json:"max_output_tokens"`
}

// ModelMemory records model memory footprint.
type ModelMemory struct {
	WeightsBytes         *int64 `json:"weights_bytes"`
	KVCacheBytes         *int64 `json:"kv_cache_bytes_native_context"`
	KVCacheEstimated     bool   `json:"kv_cache_estimated"`
	LoadRAMBytes         *int64 `json:"load_ram_bytes"`
	LoadVRAMBytes        *int64 `json:"load_vram_bytes"`
	RuntimeOverheadBytes *int64 `json:"runtime_overhead_bytes"`
	PeakRAMBytes         *int64 `json:"peak_ram_bytes"`
	PeakVRAMBytes        *int64 `json:"peak_vram_bytes"`
}

// ModelSampling records server defaults and model-level overrides.
type ModelSampling struct {
	ServerDefaults         map[string]any `json:"server_defaults,omitempty"`
	ModelOverrides         map[string]any `json:"model_overrides,omitempty"`
	EffectiveRequestValues map[string]any `json:"effective_request_values,omitempty"`
	Source                 string         `json:"source,omitempty"`
}

// ModelCapabilities records supported features.
type ModelCapabilities struct {
	Streaming           *bool    `json:"streaming"`
	ToolCalling         *bool    `json:"tool_calling"`
	JSONMode            *bool    `json:"json_mode"`
	Vision              *bool    `json:"vision"`
	Audio               *bool    `json:"audio"`
	Embeddings          *bool    `json:"embeddings"`
	SpeculativeDecoding *bool    `json:"speculative_decoding"`
	Notes               []string `json:"notes,omitempty"`
}

// ModelProvenance records where the model came from.
type ModelProvenance struct {
	DownloadURL        *string        `json:"download_url"`
	ConfigPath         *string        `json:"config_path"`
	LatestFileMtimeUTC *string        `json:"latest_file_mtime_utc"`
	ServerModelList    map[string]any `json:"server_model_list,omitempty"`
}

// ServerMetadata describes the inference server.
type ServerMetadata struct {
	SchemaVersion  int                 `json:"schema_version"`
	CollectedAtUTC string              `json:"collected_at_utc"`
	Software       ServerSoftware      `json:"software"`
	Launch         ServerLaunch        `json:"launch"`
	API            ServerAPI           `json:"api"`
	Backend        ServerBackend       `json:"backend"`
	Scheduler      ServerScheduler     `json:"scheduler"`
	Observability  ServerObservability `json:"observability"`
	Accounting     ServerAccounting    `json:"accounting"`
	Shared         ServerShared        `json:"shared"`
	Missing        map[string]string   `json:"missing,omitempty"`
	Evidence       []string            `json:"evidence"`
}

// ServerSoftware identifies the inference server.
type ServerSoftware struct {
	Product     *string `json:"product"`
	Version     *string `json:"version"`
	Commit      *string `json:"commit"`
	ImageDigest *string `json:"image_digest"`
	Package     *string `json:"package"`
}

// ServerLaunch records process and configuration details.
type ServerLaunch struct {
	CommandLine   *string           `json:"command_line"`
	Flags         map[string]string `json:"flags,omitempty"`
	Environment   map[string]string `json:"environment,omitempty"`
	ConfigPath    *string           `json:"config_path"`
	ConfigSHA256  *string           `json:"config_sha256"`
	WorkingDir    *string           `json:"working_directory"`
	PID           *int              `json:"pid"`
	StartTimeUTC  *string           `json:"start_time_utc"`
	UptimeSeconds *float64          `json:"uptime_seconds"`
}

// ServerAPI describes the HTTP API.
type ServerAPI struct {
	BaseURL         *string  `json:"base_url"`
	Dialect         *string  `json:"dialect"`
	ModelAlias      *string  `json:"model_alias"`
	Endpoints       []string `json:"endpoints_used"`
	AuthScheme      *string  `json:"auth_scheme"`
	RequestTimeoutS *float64 `json:"request_timeout_s"`
	Streaming       *bool    `json:"streaming"`
}

// ServerBackend describes hardware and parallelism.
type ServerBackend struct {
	Backend             *string  `json:"backend"`
	Devices             []string `json:"devices,omitempty"`
	TensorParallelism   *int     `json:"tensor_parallelism"`
	PipelineParallelism *int     `json:"pipeline_parallelism"`
	GPULayers           *int     `json:"gpu_offload_layers"`
	ComputeDType        *string  `json:"compute_dtype"`
	FlashAttention      *bool    `json:"flash_attention"`
	PagedAttention      *bool    `json:"paged_attention"`
	KVCacheDType        *string  `json:"kv_cache_dtype"`
	KVCacheBytes        *int64   `json:"kv_cache_bytes"`
}

// ServerScheduler describes batching and limits.
type ServerScheduler struct {
	MaxConcurrentRequests *int    `json:"max_concurrent_requests"`
	ContinuousBatching    *bool   `json:"continuous_batching"`
	BatchSize             *int    `json:"batch_size"`
	QueueDepth            *int    `json:"queue_depth"`
	PrefillLimit          *int    `json:"prefill_limit"`
	DecodeLimit           *int    `json:"decode_limit"`
	PrefixCaching         *bool   `json:"prefix_caching"`
	SpeculativeDecoding   *bool   `json:"speculative_decoding"`
	DraftModel            *string `json:"draft_model"`
}

// ServerObservability records endpoints and raw evidence.
type ServerObservability struct {
	HealthURL    *string  `json:"health_url"`
	HealthOK     *bool    `json:"health_ok"`
	VersionURL   *string  `json:"version_url"`
	PropsURL     *string  `json:"props_url"`
	MetricsURL   *string  `json:"metrics_url"`
	MetricsSaved *bool    `json:"metrics_saved"`
	LogsPath     *string  `json:"logs_path"`
	ServerHeader *string  `json:"server_header"`
	RawFiles     []string `json:"raw_files,omitempty"`
}

// ServerAccounting describes token and timing accounting.
type ServerAccounting struct {
	PromptTokensReported     *bool   `json:"prompt_tokens_reported"`
	CompletionTokensReported *bool   `json:"completion_tokens_reported"`
	ReasoningTokensReported  *bool   `json:"reasoning_tokens_reported"`
	CachedTokensReported     *bool   `json:"cached_tokens_reported"`
	ServerTimingsReported    *bool   `json:"server_timings_reported"`
	TimingUnits              *string `json:"timing_units"`
	Notes                    string  `json:"notes,omitempty"`
}

// ServerShared records whether the server was shared.
type ServerShared struct {
	Shared            *bool    `json:"shared"`
	ConcurrentClients *int     `json:"concurrent_clients"`
	Evidence          []string `json:"evidence,omitempty"`
	Note              string   `json:"note,omitempty"`
}

// ExaminerModel describes the examining agent or harness.
type ExaminerModel struct {
	Harness            string         `json:"harness"`
	HarnessVersion     string         `json:"harness_version"`
	AgentProvider      *string        `json:"agent_provider"`
	ModelID            *string        `json:"model_id"`
	Version            *string        `json:"version"`
	ContextWindow      *int           `json:"context_window"`
	Sampling           map[string]any `json:"sampling,omitempty"`
	SystemPromptSHA256 *string        `json:"system_prompt_sha256"`
	Capabilities       map[string]any `json:"capabilities,omitempty"`
	Notes              []string       `json:"notes,omitempty"`
}

// ExaminerStats records the examiner's own activity.
type ExaminerStats struct {
	Harness              string   `json:"harness"`
	HarnessVersion       string   `json:"harness_version"`
	SessionID            *string  `json:"session_id"`
	StartedAtUTC         string   `json:"started_at_utc"`
	EndedAtUTC           *string  `json:"ended_at_utc"`
	TotalWallS           *float64 `json:"total_wall_s"`
	Turns                *int     `json:"turns"`
	ToolCalls            *int     `json:"tool_calls"`
	ShellCommands        *int     `json:"shell_commands"`
	FilesWritten         *int     `json:"files_written"`
	Retries              *int     `json:"retries"`
	Errors               *int     `json:"errors"`
	TesteeRequests       *int     `json:"testee_requests"`
	PromptTokens         *int     `json:"prompt_tokens"`
	CompletionTokens     *int     `json:"completion_tokens"`
	ReasoningTokens      *int     `json:"reasoning_tokens"`
	CachedPromptTokens   *int     `json:"cached_prompt_tokens"`
	TTFTMS               *float64 `json:"ttft_ms"`
	PromptTokensPerS     *float64 `json:"prompt_tokens_per_s"`
	GenerationTokensPerS *float64 `json:"generation_tokens_per_s"`
	CostUSD              *float64 `json:"cost_usd"`
	Notes                []string `json:"notes,omitempty"`
}
