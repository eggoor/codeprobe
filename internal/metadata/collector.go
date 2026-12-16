package metadata

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const maxCommandOutput = 8 << 20

// CommandResult is the result of a metadata probe.
type CommandResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
	Err      error
	Duration time.Duration
}

// Runner executes an external metadata command.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) CommandResult
}

// ExecRunner runs commands on the host using os/exec.
type ExecRunner struct{}

// Run executes a command with a bounded output buffer and a clean locale.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) CommandResult {
	start := time.Now()
	command := exec.CommandContext(ctx, name, args...)
	command.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")

	stdout := &limitedBuffer{limit: maxCommandOutput}
	stderr := &limitedBuffer{limit: maxCommandOutput}
	command.Stdout = stdout
	command.Stderr = stderr

	err := command.Run()
	result := CommandResult{
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.Bytes(),
		ExitCode: 0,
		Err:      err,
		Duration: time.Since(start),
	}
	if err != nil {
		var exitError *exec.ExitError
		if ok := asExitError(err, &exitError); ok {
			result.ExitCode = exitError.ExitCode()
		} else {
			result.ExitCode = -1
		}
	}
	return result
}

func asExitError(err error, target **exec.ExitError) bool {
	exitError, ok := err.(*exec.ExitError)
	if ok {
		*target = exitError
	}
	return ok
}

type limitedBuffer struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	original := len(data)
	remaining := b.limit - b.buffer.Len()
	if remaining <= 0 {
		b.truncated = true
		return original, nil
	}
	if len(data) > remaining {
		data = data[:remaining]
		b.truncated = true
	}
	_, _ = b.buffer.Write(data)
	return original, nil
}

func (b *limitedBuffer) Bytes() []byte {
	data := b.buffer.Bytes()
	if !b.truncated {
		return data
	}
	result := append([]byte(nil), data...)
	return append(result, []byte("\n[output truncated]\n")...)
}

// Collector gathers environment metadata and keeps raw command evidence.
type Collector struct {
	Root     string
	Runner   Runner
	Now      func() time.Time
	Hostname func() (string, error)

	raw map[string][]byte
}

// NewCollector creates a collector rooted at a CodeProbe workspace.
func NewCollector(root string) *Collector {
	return &Collector{
		Root:     root,
		Runner:   ExecRunner{},
		Now:      func() time.Time { return time.Now().UTC() },
		Hostname: os.Hostname,
		raw:      make(map[string][]byte),
	}
}

// Environment collects a pre-test snapshot of the host. Unknown values are
// left null and explained in Missing.
func (c *Collector) Environment(ctx context.Context, endpoint string) (Environment, map[string][]byte) {
	c.raw = make(map[string][]byte)
	now := c.Now().UTC()
	environment := Environment{
		SchemaVersion:  1,
		CollectedAtUTC: now.Format(time.RFC3339Nano),
		Missing:        make(map[string]string),
		GPU:            []GPUInfo{},
	}

	if hostname, err := c.Hostname(); err == nil && hostname != "" {
		environment.Host.Hostname = stringPointer(hostname)
	} else {
		environment.Missing["host.hostname"] = "os.Hostname failed: " + errorText(err)
	}

	c.collectOperatingSystem(ctx, &environment, now)
	c.collectHardware(ctx, &environment, now)
	c.collectDotNet(ctx, &environment)
	c.collectLoad(ctx, &environment)
	c.collectNetwork(&environment, endpoint)

	environment.Conditions.Quiet = nil
	environment.Missing["conditions.quiet"] = "quiet-machine state is not observable without a controlled runbook"
	environment.Conditions.OtherBenchmarks = nil
	environment.Missing["conditions.other_benchmarks"] = "cannot enumerate unrelated workloads"

	for name := range c.raw {
		environment.Evidence = append(environment.Evidence, "raw/commands/"+name)
	}
	sortStrings(environment.Evidence)
	return environment, copyRaw(c.raw)
}

func (c *Collector) collectOperatingSystem(ctx context.Context, environment *Environment, now time.Time) {
	osInfo := &environment.OS
	osInfo.Architecture = stringPointer(runtime.GOARCH)
	osInfo.Timezone = stringPointer(now.Location().String())

	switch runtime.GOOS {
	case "darwin":
		swVers := c.capture(ctx, "sw_vers", "sw_vers")
		values := parseColonLines(swVers)
		setIfNotEmpty(&osInfo.Distribution, values["ProductName"])
		if version := values["ProductVersion"]; version != "" {
			osInfo.Version = stringPointer(version)
			if build := values["BuildVersion"]; build != "" {
				osInfo.Version = stringPointer(version + " (" + build + ")")
			}
		}
		if kernel := firstLine(c.capture(ctx, "uname", "uname", "-r")); kernel != "" {
			osInfo.Kernel = stringPointer(kernel)
		}
		if libc := parseLibC(c.capture(ctx, "libc", "otool", "-L", "/usr/lib/libSystem.B.dylib")); libc != "" {
			osInfo.LibC = stringPointer(libc)
		}
		boot := parseDarwinBootTime(c.capture(ctx, "kern_boottime", "sysctl", "-n", "kern.boottime"))
		if !boot.IsZero() {
			osInfo.BootTimeUTC = stringPointer(boot.UTC().Format(time.RFC3339))
			uptime := now.Sub(boot).Seconds()
			osInfo.UptimeSeconds = floatPointer(uptime)
		} else {
			environment.Missing["operating_system.boot_time_utc"] = "kern.boottime was unavailable or unparseable"
		}
		environment.Host.Virtualization = virtualizationFromMacOS(firstLine(c.capture(ctx, "hv_vmm_present", "sysctl", "-n", "kern.hv_vmm_present")))
		if environment.Host.Virtualization == nil {
			environment.Missing["host.virtualization"] = "kern.hv_vmm_present unavailable"
		}
	case "linux":
		release := c.readFileEvidence("os_release", filepath.Join("/etc", "os-release"))
		values := parseOSRelease(release)
		setIfNotEmpty(&osInfo.Distribution, firstNonEmpty(values["PRETTY_NAME"], values["NAME"]))
		setIfNotEmpty(&osInfo.Version, values["VERSION_ID"])
		if kernel := firstLine(c.capture(ctx, "uname", "uname", "-r")); kernel != "" {
			osInfo.Kernel = stringPointer(kernel)
		}
		if libc := parseLibC(c.capture(ctx, "libc", "ldd", "--version")); libc != "" {
			osInfo.LibC = stringPointer(libc)
		}
		if boot := parseLinuxBootTime(c.readFileEvidence("proc_stat", "/proc/stat")); !boot.IsZero() {
			osInfo.BootTimeUTC = stringPointer(boot.UTC().Format(time.RFC3339))
			osInfo.UptimeSeconds = floatPointer(now.Sub(boot).Seconds())
		} else {
			environment.Missing["operating_system.boot_time_utc"] = "/proc/stat btime unavailable"
		}
		environment.Host.Virtualization = detectLinuxVirtualization(c)
		if environment.Host.Virtualization == nil {
			environment.Missing["host.virtualization"] = "no cgroup, container, or hypervisor marker was found"
		}
		environment.Host.CgroupCPULimit = readCgroupCPULimit()
		environment.Host.CgroupMemoryLimitBytes = readCgroupMemoryLimit()
	case "windows":
		version := c.capture(ctx, "windows_version", "cmd", "/c", "ver")
		setIfNotEmpty(&osInfo.Distribution, "Windows")
		if line := firstNonEmptyLine(version); line != "" {
			osInfo.Version = stringPointer(line)
		}
		environment.Host.Virtualization = nil
		environment.Missing["host.virtualization"] = "Windows virtualization detection is not implemented"
	default:
		environment.Missing["operating_system.distribution"] = "unsupported platform " + runtime.GOOS
	}

	if osInfo.Distribution == nil {
		environment.Missing["operating_system.distribution"] = "distribution probe unavailable"
	}
	if osInfo.Version == nil {
		environment.Missing["operating_system.version"] = "version probe unavailable"
	}
	if osInfo.Kernel == nil {
		environment.Missing["operating_system.kernel"] = "kernel probe unavailable"
	}
	if osInfo.LibC == nil {
		environment.Missing["operating_system.libc"] = "libc version is not exposed by the platform tooling"
	}
}

func (c *Collector) collectHardware(ctx context.Context, environment *Environment, now time.Time) {
	switch runtime.GOOS {
	case "darwin":
		c.collectDarwinHardware(ctx, environment)
	case "linux":
		c.collectLinuxHardware(ctx, environment)
	case "windows":
		c.collectWindowsHardware(ctx, environment)
	}
	if environment.CPU.Model == nil {
		environment.Missing["cpu.model"] = "CPU model probe unavailable"
	}
	if environment.CPU.PhysicalCores == nil {
		environment.Missing["cpu.physical_cores"] = "physical core count not exposed"
	}
	if environment.CPU.LogicalThreads == nil && runtime.NumCPU() > 0 {
		environment.CPU.LogicalThreads = intPointer(runtime.NumCPU())
	}
	if environment.Memory.TotalBytes == nil {
		environment.Missing["memory.total_bytes"] = "RAM size probe unavailable"
	}
	if environment.Memory.SwapTotalBytes == nil {
		environment.Missing["memory.swap_total_bytes"] = "swap information not exposed"
	}
	if environment.GPU == nil {
		environment.GPU = []GPUInfo{}
	}
	if len(environment.GPU) == 0 {
		environment.Conditions.Notes = append(environment.Conditions.Notes,
			"gpu list is empty because no accelerator was detected by the platform probe")
	}

	storage := collectStorage(c.Root)
	environment.Storage = storage
	if storage.ModelPath == nil {
		environment.Missing["storage.model_path"] = "workspace path could not be resolved"
	}
	if storage.FreeBytes == nil {
		environment.Missing["storage.free_bytes"] = "free-space probe unavailable on this platform"
	}
	if storage.Filesystem == nil {
		environment.Missing["storage.filesystem"] = "filesystem name not exposed by the portable probe"
	}
	if storage.Local == nil {
		environment.Missing["storage.local"] = "storage locality could not be verified"
	}
	if storage.ReadThroughputBytesPerS == nil {
		environment.Missing["storage.read_throughput_bytes_per_s"] = "no storage throughput benchmark was run"
	}
}

func (c *Collector) collectDotNet(ctx context.Context, environment *Environment) {
	info := c.capture(ctx, "dotnet_info", "dotnet", "--info")
	environment.DotNet.InfoOutput = string(info)
	architecture := runtime.GOARCH
	_ = architecture

	if result := c.Runner.Run(ctx, "dotnet", "--version"); result.Err == nil {
		environment.DotNet.Installed = boolPointer(true)
		version := strings.TrimSpace(string(result.Stdout))
		if version != "" {
			environment.DotNet.Version = stringPointer(version)
		}
	} else {
		environment.DotNet.Installed = boolPointer(false)
		environment.Missing["dotnet.version"] = "dotnet --version failed: " + errorText(result.Err)
	}

	sdkOutput := c.capture(ctx, "dotnet_sdks", "dotnet", "--list-sdks")
	environment.DotNet.SDKs = nonEmptyLines(string(sdkOutput))
	runtimeOutput := c.capture(ctx, "dotnet_runtimes", "dotnet", "--list-runtimes")
	environment.DotNet.Runtimes = nonEmptyLines(string(runtimeOutput))
	if len(environment.DotNet.SDKs) == 0 {
		environment.Missing["dotnet.sdks"] = "dotnet --list-sdks returned no SDKs"
	}
	if len(environment.DotNet.Runtimes) == 0 {
		environment.Missing["dotnet.runtimes"] = "dotnet --list-runtimes returned no runtimes"
	}

	globalJSON := filepath.Join(c.Root, "global.json")
	if info, err := os.Stat(globalJSON); err == nil && info.Mode().IsRegular() {
		environment.DotNet.GlobalJSONPath = stringPointer(globalJSON)
		data, err := os.ReadFile(globalJSON)
		if err == nil {
			c.raw["global_json.json"] = redactBytes(data)
		}
	} else {
		environment.Missing["dotnet.global_json_path"] = "no global.json exists at the workspace root"
	}
	environment.Missing["dotnet.selected_csharp_language_version"] =
		"the C# language version depends on the selected SDK and project file; it is resolved during build"
}

func (c *Collector) collectLoad(ctx context.Context, environment *Environment) {
	switch runtime.GOOS {
	case "darwin":
		loadAvg := strings.TrimSpace(string(c.capture(ctx, "vm_loadavg", "sysctl", "-n", "vm.loadavg")))
		values := strings.Fields(strings.Trim(loadAvg, "{}"))
		if len(values) >= 3 {
			environment.Load.Load1 = parseFloatPointer(values[0])
			environment.Load.Load5 = parseFloatPointer(values[1])
			environment.Load.Load15 = parseFloatPointer(values[2])
		}
		swap := c.capture(ctx, "vm_swapusage", "sysctl", "-n", "vm.swapusage")
		environment.Memory.SwapTotalBytes, environment.Memory.SwapFreeBytes = parseDarwinSwap(string(swap))
		if environment.Memory.SwapTotalBytes == nil {
			environment.Missing["memory.swap_total_bytes"] = "vm.swapusage could not be parsed"
		}
		power := c.capture(ctx, "pmset_batt", "pmset", "-g", "batt")
		if source := parsePowerSource(string(power)); source != "" {
			environment.Load.PowerSource = stringPointer(source)
		} else {
			environment.Missing["load.power_source"] = "pmset -g batt did not report a power source"
		}
		thermal := c.capture(ctx, "pmset_therm", "pmset", "-g", "therm")
		if state := parseThermalState(string(thermal)); state != "" {
			environment.Load.ThermalState = stringPointer(state)
		} else {
			environment.Missing["load.thermal_state"] = "pmset -g therm did not report a thermal state"
		}
	case "linux":
		if values := strings.Fields(string(c.readFileEvidence("proc_loadavg", "/proc/loadavg"))); len(values) >= 3 {
			environment.Load.Load1 = parseFloatPointer(values[0])
			environment.Load.Load5 = parseFloatPointer(values[1])
			environment.Load.Load15 = parseFloatPointer(values[2])
		} else {
			environment.Missing["load.load1"] = "/proc/loadavg unavailable"
		}
		governor := c.readFileEvidence("cpu_governor", "/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor")
		if strings.TrimSpace(string(governor)) != "" {
			environment.Load.FrequencyGovernor = stringPointer(strings.TrimSpace(string(governor)))
		}
	case "windows":
		environment.Missing["load.load1"] = "Windows load-average probe is not implemented"
	}
	if environment.Load.CPUUtilizationPct == nil {
		environment.Missing["load.cpu_utilization_pct"] = "instantaneous CPU utilization was not sampled"
	}
	if environment.Load.Throttled == nil {
		environment.Missing["load.throttled"] = "throttling is not exposed by a portable probe"
	}
	if environment.Load.Load1 != nil {
		environment.Conditions.Notes = append(environment.Conditions.Notes,
			"load average was recorded but quiet-machine status is not asserted")
	}
}

func (c *Collector) collectNetwork(environment *Environment, endpoint string) {
	if strings.TrimSpace(endpoint) == "" {
		environment.Missing["network.endpoint"] = "no inference endpoint was configured"
		return
	}
	environment.Network.Endpoint = stringPointer(endpoint)
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" {
		environment.Missing["network.remote"] = "endpoint could not be parsed"
		return
	}
	host := parsed.Hostname()
	remote := !isLoopbackHost(host)
	environment.Network.Remote = boolPointer(remote)
	environment.Network.TLS = boolPointer(parsed.Scheme == "https")
	environment.Missing["network.rtt_ms"] = "RTT is measured with the inference health request, not inferred here"
	environment.Missing["network.bandwidth_mbps"] = "network bandwidth is not measured by the benchmark"
	if proxy := firstNonEmpty(os.Getenv("HTTPS_PROXY"), os.Getenv("HTTP_PROXY"), os.Getenv("ALL_PROXY")); proxy != "" {
		environment.Network.Proxy = stringPointer(redactString(proxy))
	} else {
		environment.Missing["network.proxy"] = "no proxy environment variable is set"
	}
}

func (c *Collector) capture(ctx context.Context, label string, name string, args ...string) []byte {
	probeContext, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	result := c.Runner.Run(probeContext, name, args...)

	var builder strings.Builder
	commandLine := strings.TrimSpace(name + " " + strings.Join(args, " "))
	builder.WriteString("# command: " + commandLine + "\n")
	builder.WriteString(fmt.Sprintf("# exit_code: %d\n", result.ExitCode))
	builder.WriteString(fmt.Sprintf("# duration_ms: %.3f\n", float64(result.Duration)/float64(time.Millisecond)))
	if result.Err != nil {
		builder.WriteString("# error: " + errorText(result.Err) + "\n")
	}
	builder.WriteString("\n[stdout]\n")
	builder.Write(result.Stdout)
	builder.WriteString("\n[stderr]\n")
	builder.Write(result.Stderr)
	if len(result.Stderr) == 0 || result.Stderr[len(result.Stderr)-1] != '\n' {
		builder.WriteByte('\n')
	}

	fileName := sanitizeEvidenceName(label) + ".txt"
	c.raw[fileName] = redactBytes([]byte(builder.String()))
	return bytes.TrimSpace(result.Stdout)
}

func (c *Collector) readFileEvidence(label, path string) []byte {
	data, err := os.ReadFile(path)
	var builder strings.Builder
	builder.WriteString("# file: " + path + "\n")
	if err != nil {
		builder.WriteString("# error: " + errorText(err) + "\n")
	}
	builder.WriteString("\n[content]\n")
	builder.Write(data)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		builder.WriteByte('\n')
	}
	c.raw[sanitizeEvidenceName(label)+".txt"] = redactBytes([]byte(builder.String()))
	return bytes.TrimSpace(data)
}

func hashIdentifier(value string) string {
	sum := sha256.Sum256([]byte("codeprobe-machine:" + value))
	return hex.EncodeToString(sum[:])
}

func sanitizeEvidenceName(name string) string {
	var builder strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			builder.WriteRune(r)
		} else {
			builder.WriteByte('_')
		}
	}
	if builder.Len() == 0 {
		return "probe"
	}
	return builder.String()
}

var (
	authorizationPattern = regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic)\s+)[^\s]+`)
	secretPattern        = regexp.MustCompile(`(?i)(api[_-]?key|token|password|secret|access[_-]?key)\s*[=:]\s*[^\s,;]+`)
	openAIKeyPattern     = regexp.MustCompile(`sk-[A-Za-z0-9_-]{10,}`)
)

func redactString(value string) string {
	value = authorizationPattern.ReplaceAllString(value, "${1}[REDACTED]")
	value = secretPattern.ReplaceAllString(value, "${1}=[REDACTED]")
	value = openAIKeyPattern.ReplaceAllString(value, "sk-[REDACTED]")
	return value
}

func redactBytes(value []byte) []byte {
	if !bytes.Contains(value, []byte("authorization")) &&
		!bytes.Contains(value, []byte("Authorization")) &&
		!bytes.Contains(value, []byte("api_key")) &&
		!bytes.Contains(value, []byte("token")) &&
		!bytes.Contains(value, []byte("sk-")) &&
		!bytes.Contains(value, []byte("SECRET")) &&
		!bytes.Contains(value, []byte("secret")) {
		return value
	}
	return []byte(redactString(string(value)))
}

func copyRaw(raw map[string][]byte) map[string][]byte {
	result := make(map[string][]byte, len(raw))
	for name, data := range raw {
		result[name] = append([]byte(nil), data...)
	}
	return result
}

func parseColonLines(text []byte) map[string]string {
	result := make(map[string]string)
	for _, line := range strings.Split(string(text), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		result[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return result
}

func parseOSRelease(data []byte) map[string]string {
	result := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		result[key] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return result
}

func parseLibC(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.Contains(lower, "glibc") ||
			strings.Contains(lower, "libsystem") ||
			strings.Contains(lower, "musl") ||
			strings.Contains(lower, "version") {
			return line
		}
	}
	return ""
}

func parseDarwinBootTime(data []byte) time.Time {
	text := strings.TrimSpace(string(data))
	start := strings.Index(text, "sec = ")
	if start < 0 {
		return time.Time{}
	}
	rest := text[start+len("sec = "):]
	end := strings.IndexAny(rest, ", }")
	if end >= 0 {
		rest = rest[:end]
	}
	seconds, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

func parseLinuxBootTime(data []byte) time.Time {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "btime" {
			seconds, err := strconv.ParseInt(fields[1], 10, 64)
			if err == nil {
				return time.Unix(seconds, 0).UTC()
			}
		}
	}
	return time.Time{}
}

func parseDarwinSwap(text string) (*int64, *int64) {
	total := regexp.MustCompile(`total\s*=\s*([0-9.]+)([KMGTP]?)`).FindStringSubmatch(text)
	free := regexp.MustCompile(`free\s*=\s*([0-9.]+)([KMGTP]?)`).FindStringSubmatch(text)
	return parseSizeMatch(total), parseSizeMatch(free)
}

func parseSizeMatch(match []string) *int64 {
	if len(match) < 3 {
		return nil
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return nil
	}
	multiplier := map[string]float64{
		"": 1, "K": 1024, "M": 1024 * 1024, "G": 1024 * 1024 * 1024,
		"T": 1024 * 1024 * 1024 * 1024, "P": 1024 * 1024 * 1024 * 1024 * 1024,
	}[match[2]]
	bytes := int64(value * multiplier)
	return &bytes
}

func virtualizationFromMacOS(value string) *string {
	switch strings.TrimSpace(value) {
	case "0":
		return stringPointer("bare-metal")
	case "1":
		return stringPointer("vm")
	default:
		return nil
	}
}

func detectLinuxVirtualization(c *Collector) *string {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return stringPointer("container")
	}
	cgroup := string(c.readFileEvidence("proc_1_cgroup", "/proc/1/cgroup"))
	if strings.Contains(cgroup, "docker") || strings.Contains(cgroup, "containerd") || strings.Contains(cgroup, "kubepods") {
		return stringPointer("container")
	}
	if _, err := os.Stat("/run/systemd/system"); err == nil {
		cpuinfo := string(c.readFileEvidence("proc_cpuinfo", "/proc/cpuinfo"))
		if strings.Contains(cpuinfo, "hypervisor") {
			return stringPointer("vm")
		}
	}
	return stringPointer("bare-metal")
}

func parsePowerSource(output string) string {
	lower := strings.ToLower(output)
	switch {
	case strings.Contains(lower, "ac power"):
		return "ac"
	case strings.Contains(lower, "battery power"):
		return "battery"
	default:
		return ""
	}
}

func parseThermalState(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(strings.ToLower(line), "cpu_speed_limit") {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1", "0.0.0.0":
		return true
	default:
		return strings.HasPrefix(host, "127.")
	}
}

func firstLine(data []byte) string {
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line)
}

func firstNonEmptyLine(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func nonEmptyLines(value string) []string {
	var result []string
	for _, line := range strings.Split(value, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func setIfNotEmpty(target **string, value string) {
	if strings.TrimSpace(value) != "" {
		*target = stringPointer(strings.TrimSpace(value))
	}
}

func stringPointer(value string) *string  { return &value }
func boolPointer(value bool) *bool        { return &value }
func intPointer(value int) *int           { return &value }
func floatPointer(value float64) *float64 { return &value }

func parseFloatPointer(value string) *float64 {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func errorText(err error) string {
	if err == nil {
		return "unknown error"
	}
	return err.Error()
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
