package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxProbeBody = 2 << 20

// EndpointProbe is one raw HTTP probe against the inference server.
type EndpointProbe struct {
	Label      string
	URL        string
	Method     string
	StatusCode int
	Header     http.Header
	Body       []byte
	Error      string
	Duration   time.Duration
}

// ProbeEndpoint performs one bounded HTTP request and returns the raw result.
func ProbeEndpoint(ctx context.Context, client *http.Client, baseURL, label, method, endpoint string, body []byte) EndpointProbe {
	return probeEndpointWithAPIKey(ctx, client, baseURL, label, method, endpoint, body, "")
}

func probeEndpointWithAPIKey(ctx context.Context, client *http.Client, baseURL, label, method, endpoint string, body []byte, apiKey string) EndpointProbe {
	probe := EndpointProbe{Label: label, Method: method}
	target := strings.TrimRight(baseURL, "/") + endpoint
	probe.URL = redactURL(target)

	request, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		probe.Error = err.Error()
		return probe
	}
	if len(body) > 0 {
		request.Body = io.NopCloser(strings.NewReader(string(body)))
		request.ContentLength = int64(len(body))
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	if apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}

	start := time.Now()
	response, err := client.Do(request)
	probe.Duration = time.Since(start)
	if err != nil {
		probe.Error = err.Error()
		return probe
	}
	defer response.Body.Close()
	probe.StatusCode = response.StatusCode
	probe.Header = response.Header.Clone()
	data, readErr := io.ReadAll(io.LimitReader(response.Body, maxProbeBody))
	probe.Body = data
	if readErr != nil {
		probe.Error = readErr.Error()
	}
	return probe
}

// Evidence renders a probe as a UTF-8 text artifact with redacted secrets.
func (p EndpointProbe) Evidence() []byte {
	var builder strings.Builder
	builder.WriteString("# request: " + p.Method + " " + p.URL + "\n")
	builder.WriteString(fmt.Sprintf("# duration_ms: %.3f\n", float64(p.Duration)/float64(time.Millisecond)))
	if p.Error != "" {
		builder.WriteString("# error: " + p.Error + "\n")
	}
	if p.StatusCode > 0 {
		builder.WriteString(fmt.Sprintf("# status: %d\n", p.StatusCode))
	}
	keys := make([]string, 0, len(p.Header))
	for key := range p.Header {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.EqualFold(key, "Set-Cookie") || strings.EqualFold(key, "Authorization") {
			continue
		}
		builder.WriteString("# header " + key + ": " + strings.Join(p.Header.Values(key), ", ") + "\n")
	}
	builder.WriteString("\n[body]\n")
	builder.Write(p.Body)
	if len(p.Body) == 0 || p.Body[len(p.Body)-1] != '\n' {
		builder.WriteByte('\n')
	}
	return redactBytes([]byte(builder.String()))
}

// ServerInput configures inference-server metadata collection.
type ServerInput struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

// CollectServer probes the inference server and returns metadata plus raw
// evidence keyed by a path below the run's raw/server directory.
func CollectServer(ctx context.Context, input ServerInput) (ServerMetadata, map[string][]byte) {
	now := time.Now().UTC()
	metadata := ServerMetadata{
		SchemaVersion:  1,
		CollectedAtUTC: now.Format(time.RFC3339Nano),
		Missing:        make(map[string]string),
		Evidence:       []string{},
		Shared: ServerShared{
			Note: "the harness cannot observe concurrent clients through the OpenAI-compatible API; exclusive use of the server is not guaranteed",
		},
		API: ServerAPI{
			Endpoints: []string{},
		},
	}
	metadata.Missing["shared.concurrent_clients"] = "concurrent client count is not exposed by the OpenAI-compatible API"
	raw := make(map[string][]byte)
	if strings.TrimSpace(input.BaseURL) == "" {
		metadata.Missing["api.base_url"] = "no inference endpoint is configured (models/url.txt or model.json base_url)"
		return metadata, raw
	}

	baseURL := strings.TrimRight(input.BaseURL, "/")
	metadata.API.BaseURL = stringPointer(redactURL(baseURL))
	metadata.API.Dialect = stringPointer("openai-compatible")
	// OpenAI-compatible base URLs usually end in /v1 for chat and model
	// endpoints, while health/version/props/metrics are served from the root.
	probeBaseURL := strings.TrimSuffix(baseURL, "/v1")

	client := input.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	probes := []struct {
		label    string
		method   string
		endpoint string
	}{
		{"health", http.MethodGet, "/health"},
		{"version", http.MethodGet, "/version"},
		{"props", http.MethodGet, "/props"},
		{"models", http.MethodGet, "/models"},
		{"metrics", http.MethodGet, "/metrics"},
	}
	results := make([]EndpointProbe, 0, len(probes))
	for _, spec := range probes {
		targetBase := probeBaseURL
		if spec.label == "models" {
			targetBase = baseURL
		}
		probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		probe := probeEndpointWithAPIKey(probeCtx, client, targetBase, spec.label, spec.method, spec.endpoint, nil, input.APIKey)
		cancel()
		results = append(results, probe)
		raw[spec.label+".txt"] = probe.Evidence()
		metadata.Evidence = append(metadata.Evidence, "raw/server/"+spec.label+".txt")
		metadata.Observability.RawFiles = append(metadata.Observability.RawFiles, "raw/server/"+spec.label+".txt")
		if spec.label == "health" {
			metadata.Observability.HealthURL = stringPointer(redactURL(targetBase + spec.endpoint))
		}
	}

	for _, probe := range results {
		if probe.StatusCode > 0 {
			if server := probe.Header.Get("Server"); server != "" && metadata.Observability.ServerHeader == nil {
				metadata.Observability.ServerHeader = stringPointer(redactString(server))
			}
			if date := probe.Header.Get("Date"); date != "" && metadata.Launch.StartTimeUTC == nil {
				// The Date header is the response time, not the server start time.
				// It is recorded in raw evidence only.
				_ = date
			}
		}
	}

	health := findProbe(results, "health")
	version := findProbe(results, "version")
	props := findProbe(results, "props")
	models := findProbe(results, "models")
	metrics := findProbe(results, "metrics")

	if metrics.StatusCode >= 200 && metrics.StatusCode < 300 && len(metrics.Body) > 0 {
		metadata.Observability.MetricsURL = stringPointer(redactURL(probeBaseURL + "/metrics"))
		metadata.Observability.MetricsSaved = boolPointer(true)
	} else {
		metadata.Missing["observability.metrics"] = "GET /metrics was unavailable; token and timing metrics are client-measured"
	}
	if health.StatusCode >= 200 && health.StatusCode < 300 && health.Error == "" {
		metadata.Observability.HealthOK = boolPointer(true)
	} else {
		metadata.Observability.HealthOK = boolPointer(false)
		metadata.Missing["observability.health"] = "GET /health did not return a complete 2xx response"
	}
	if version.StatusCode >= 200 && version.StatusCode < 300 {
		metadata.Observability.VersionURL = stringPointer(redactURL(probeBaseURL + "/version"))
	}
	if props.StatusCode >= 200 && props.StatusCode < 300 {
		metadata.Observability.PropsURL = stringPointer(redactURL(probeBaseURL + "/props"))
	} else {
		metadata.Missing["observability.props"] = "GET /props was unavailable"
	}

	// Software identification.
	software := parseJSONObject(version.Body)
	if software == nil {
		software = parseJSONObject(props.Body)
	}
	for _, key := range []string{"version", "build", "commit", "commit_hash", "revision"} {
		if value := stringValue(software, key); value != "" {
			if metadata.Software.Version == nil {
				metadata.Software.Version = stringPointer(value)
			}
		}
	}
	for _, key := range []string{"product", "name", "server", "backend"} {
		if value := stringValue(software, key); value != "" {
			if metadata.Software.Product == nil {
				metadata.Software.Product = stringPointer(value)
			}
		}
	}
	if metadata.Software.Version == nil {
		if buildInfo := strings.TrimSpace(stringValue(software, "build_info")); buildInfo != "" {
			product, parsedVersion := parseBuildInfo(buildInfo)
			metadata.Software.Version = stringPointer(parsedVersion)
			if metadata.Software.Product == nil && product != "" {
				metadata.Software.Product = stringPointer(product)
			}
		}
	}
	if metadata.Software.Product == nil {
		if header := metadata.Observability.ServerHeader; header != nil {
			metadata.Software.Product = header
		}
	}
	if metadata.Software.Product == nil {
		metadata.Missing["software.product"] = "server did not expose a product name via /version, /props, or the Server header"
	}
	if metadata.Software.Version == nil {
		metadata.Missing["software.version"] = "server did not expose a version via /version or /props"
	}
	if metadata.Software.Commit == nil {
		metadata.Missing["software.commit"] = "server did not expose a commit hash"
	}
	if metadata.Software.ImageDigest == nil {
		metadata.Missing["software.image_digest"] = "container image digest is not observable from the HTTP API"
	}

	// Model alias and server-reported model list.
	if models.StatusCode >= 200 && models.StatusCode < 300 {
		var list struct {
			Data []map[string]any `json:"data"`
		}
		if json.Unmarshal(models.Body, &list) == nil {
			ids := make([]string, 0, len(list.Data))
			for _, item := range list.Data {
				if id := stringValue(item, "id"); id != "" {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			if len(ids) > 0 {
				metadata.API.ModelAlias = stringPointer(ids[0])
			}
		}
	} else {
		metadata.Missing["api.model_alias"] = "GET /models was unavailable"
	}

	// Generation defaults exposed by common servers under props.
	propsObject := parseJSONObject(props.Body)
	if propsObject != nil {
		if settings, ok := propsObject["default_generation_settings"].(map[string]any); ok {
			metadata.Backend.ComputeDType = optionalString(stringValue(settings, "dtype"))
			if value, ok := numberValue(settings, "n_ctx"); ok {
				metadata.Scheduler.PrefillLimit = intPointer(int(value))
			}
		}
		if value := stringValue(propsObject, "model_path"); value != "" {
			metadata.API.ModelAlias = firstNonNil(metadata.API.ModelAlias, redactPath(value))
		}
		if slots, ok := numberValue(propsObject, "total_slots"); ok {
			metadata.Scheduler.MaxConcurrentRequests = intPointer(int(slots))
		}
		if value, ok := boolValue(propsObject, "streaming"); ok {
			metadata.API.Streaming = boolPointer(value)
		}
	}

	if metadata.API.Streaming == nil {
		// OpenAI-compatible chat completions support streaming in practice; this
		// is a declared capability rather than a measured one.
		metadata.API.Streaming = boolPointer(true)
		metadata.Accounting.Notes = "streaming support is assumed for the OpenAI-compatible API and verified by the streamed request"
	}
	if input.APIKey == "" {
		metadata.API.AuthScheme = stringPointer("none")
	} else {
		metadata.API.AuthScheme = stringPointer("bearer (value redacted)")
	}
	metadata.API.Endpoints = []string{"/chat/completions", "/models"}
	if metadata.Observability.PropsURL != nil {
		metadata.API.Endpoints = append(metadata.API.Endpoints, "/props")
	}

	metadata.Accounting.PromptTokensReported = boolPointer(false)
	metadata.Accounting.CompletionTokensReported = boolPointer(false)
	metadata.Accounting.ReasoningTokensReported = boolPointer(false)
	metadata.Accounting.CachedTokensReported = boolPointer(false)
	metadata.Accounting.ServerTimingsReported = boolPointer(false)
	metadata.Accounting.TimingUnits = stringPointer("client wall-clock milliseconds; server usage counts are recorded when returned")
	metadata.Accounting.Notes = "the benchmark records both client-measured timings and any usage counts returned by the API"

	metadata.Missing["launch.command_line"] = "the inference server process is remote or not discoverable from the HTTP API"
	metadata.Missing["launch.environment"] = "server environment variables are not exposed by the HTTP API"
	metadata.Missing["launch.pid"] = "server process ID is not exposed by the HTTP API"
	metadata.Missing["launch.start_time_utc"] = "server start time is not exposed by the HTTP API"
	metadata.Missing["backend.devices"] = "server hardware devices are not exposed by the HTTP API"
	metadata.Missing["backend.flash_attention"] = "flash-attention state is not exposed by the HTTP API"
	metadata.Missing["backend.paged_attention"] = "paged-attention state is not exposed by the HTTP API"
	metadata.Missing["backend.kv_cache"] = "KV-cache configuration is not exposed by the HTTP API"
	metadata.Missing["scheduler.batching"] = "batching configuration is not exposed by the HTTP API"
	metadata.Missing["shared.concurrent_clients"] = "concurrent clients cannot be enumerated; assume the endpoint may be shared"

	return metadata, raw
}

// ModelListEntry is one model reported by the inference server.
type ModelListEntry map[string]any

// ProbeServerModelList returns the raw /models list for model metadata.
func ProbeServerModelList(ctx context.Context, client *http.Client, baseURL, apiKey string) ([]ModelListEntry, []byte) {
	if strings.TrimSpace(baseURL) == "" {
		return nil, nil
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	probe := probeEndpointWithAPIKey(probeCtx, client, strings.TrimRight(baseURL, "/"), "models", http.MethodGet, "/models", nil, apiKey)
	if probe.StatusCode < 200 || probe.StatusCode >= 300 {
		return nil, probe.Evidence()
	}
	var list struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(probe.Body, &list); err != nil {
		return nil, probe.Evidence()
	}
	entries := make([]ModelListEntry, 0, len(list.Data))
	for _, item := range list.Data {
		entries = append(entries, ModelListEntry(item))
	}
	return entries, probe.Evidence()
}

func findProbe(probes []EndpointProbe, label string) EndpointProbe {
	for _, probe := range probes {
		if probe.Label == label {
			return probe
		}
	}
	return EndpointProbe{}
}

func parseJSONObject(data []byte) map[string]any {
	if len(data) == 0 {
		return nil
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		return nil
	}
	return object
}

func stringValue(values map[string]any, key string) string {
	if values == nil {
		return ""
	}
	value, ok := values[key]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return fmt.Sprintf("%v", typed)
	default:
		return ""
	}
}

func numberValue(values map[string]any, key string) (float64, bool) {
	if values == nil {
		return 0, false
	}
	value, ok := values[key]
	if !ok {
		return 0, false
	}
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func boolValue(values map[string]any, key string) (bool, bool) {
	if values == nil {
		return false, false
	}
	value, ok := values[key]
	if !ok {
		return false, false
	}
	typed, ok := value.(bool)
	return typed, ok
}

func firstNonNil(values ...*string) *string {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func parseBuildInfo(s string) (product, version string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	fields := strings.Fields(s)
	if len(fields) == 2 && isVersionLike(fields[1]) {
		return fields[0], fields[1]
	}
	return "", s
}

func isVersionLike(s string) bool {
	if s == "" {
		return false
	}
	if s[0] >= '0' && s[0] <= '9' {
		return true
	}
	if s[0] == 'v' && len(s) > 1 && s[1] >= '0' && s[1] <= '9' {
		return true
	}
	return false
}

func redactPath(value string) *string {
	cleaned := path.Clean(value)
	if cleaned == "/" {
		return nil
	}
	// Keep only the base name: absolute server paths may reveal usernames or
	// volume layout that are not needed for reproducibility.
	return stringPointer(path.Base(cleaned))
}

func redactURL(value string) string {
	parsed, err := url.Parse(value)
	if err != nil {
		return redactString(value)
	}
	if parsed.User != nil {
		parsed.User = url.User("[REDACTED]")
	}
	query := parsed.Query()
	for key := range query {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "key") || strings.Contains(lower, "token") ||
			strings.Contains(lower, "secret") || strings.Contains(lower, "password") {
			query.Set(key, "[REDACTED]")
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// WriteEvidence saves raw evidence under a base directory. It refuses paths
// that escape the base directory.
func WriteEvidence(base string, evidence map[string][]byte) error {
	absoluteBase, err := filepath.Abs(base)
	if err != nil {
		return fmt.Errorf("resolve evidence base: %w", err)
	}
	type evidenceFile struct {
		path string
		data []byte
	}
	files := make([]evidenceFile, 0, len(evidence))
	for name, data := range evidence {
		slashed := filepath.ToSlash(strings.TrimPrefix(name, "/"))
		cleaned := path.Clean(slashed)
		if strings.TrimSpace(name) == "" || strings.ContainsRune(name, '\x00') ||
			cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
			return fmt.Errorf("evidence path %q escapes its base directory", name)
		}
		fullPath := filepath.Join(absoluteBase, filepath.FromSlash(cleaned))
		relative, err := filepath.Rel(absoluteBase, fullPath)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return fmt.Errorf("evidence path %q escapes its base directory", name)
		}
		files = append(files, evidenceFile{path: fullPath, data: data})
	}
	for _, file := range files {
		if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
			return fmt.Errorf("create evidence directory: %w", err)
		}
		if err := os.WriteFile(file.path, file.data, 0o644); err != nil {
			return fmt.Errorf("write evidence %s: %w", file.path, err)
		}
	}
	return nil
}
