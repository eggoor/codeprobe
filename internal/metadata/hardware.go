package metadata

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (c *Collector) collectDarwinHardware(ctx context.Context, environment *Environment) {
	hardwareJSON := c.capture(ctx, "system_profiler_hardware", "system_profiler", "SPHardwareDataType", "-json")
	var hardware struct {
		Items []map[string]any `json:"SPHardwareDataType"`
	}
	if err := json.Unmarshal(hardwareJSON, &hardware); err == nil && len(hardware.Items) > 0 {
		item := hardware.Items[0]
		chip := mapString(item, "chip_type")
		if chip == "" {
			chip = mapString(item, "processor_name")
		}
		if chip != "" {
			environment.CPU.Model = stringPointer(chip)
			environment.Host.Vendor = stringPointer("Apple")
		}
		machineName := mapString(item, "machine_name")
		machineModel := mapString(item, "machine_model")
		if machineName != "" || machineModel != "" {
			model := strings.TrimSpace(machineName + " " + machineModel)
			environment.Host.Model = stringPointer(model)
		}
		if uuid := mapString(item, "platform_UUID"); uuid != "" {
			environment.Host.MachineIDHash = stringPointer(hashIdentifier(uuid))
		}
		if memory := parseByteQuantity(mapString(item, "physical_memory")); memory != nil {
			environment.Memory.TotalBytes = memory
		}
	} else {
		environment.Missing["host.model"] = "system_profiler SPHardwareDataType -json was unavailable or unparseable"
	}

	if hostname, err := c.Hostname(); err == nil && hostname != "" && environment.Host.Hostname == nil {
		environment.Host.Hostname = stringPointer(hostname)
	}

	if value := parseSysctlInt(c.capture(ctx, "hw_memsize", "sysctl", "-n", "hw.memsize")); value != nil && environment.Memory.TotalBytes == nil {
		environment.Memory.TotalBytes = value
	}
	if value := parseSysctlInt(c.capture(ctx, "hw_ncpu", "sysctl", "-n", "hw.ncpu")); value != nil {
		environment.CPU.LogicalThreads = intPointer(int(*value))
	}
	if value := parseSysctlInt(c.capture(ctx, "hw_physicalcpu", "sysctl", "-n", "hw.physicalcpu")); value != nil {
		environment.CPU.PhysicalCores = intPointer(int(*value))
	}
	if value := parseSysctlInt(c.capture(ctx, "hw_logicalcpu", "sysctl", "-n", "hw.logicalcpu")); value != nil {
		environment.CPU.LogicalThreads = intPointer(int(*value))
	}
	environment.CPU.Sockets = intPointer(1)
	if value := parseSizeValue(c.capture(ctx, "hw_l1icachesize", "sysctl", "-n", "hw.l1icachesize")); value != nil {
		environment.CPU.L1CacheBytes = value
	}
	if value := parseSizeValue(c.capture(ctx, "hw_l2cachesize", "sysctl", "-n", "hw.l2cachesize")); value != nil {
		environment.CPU.L2CacheBytes = value
	}
	if value := parseSizeValue(c.capture(ctx, "hw_l3cachesize", "sysctl", "-n", "hw.l3cachesize")); value != nil {
		environment.CPU.L3CacheBytes = value
	} else {
		environment.Missing["cpu.l3_cache_bytes"] = "hw.l3cachesize is not exposed by this Mac"
	}
	if value := parseFloatPointer(firstLine(c.capture(ctx, "hw_cpufrequency", "sysctl", "-n", "hw.cpufrequency"))); value != nil && *value > 0 {
		environment.CPU.BaseFrequencyMHz = floatPointer(*value / 1_000_000)
	} else {
		environment.Missing["cpu.base_frequency_mhz"] = "hw.cpufrequency is not exposed on Apple Silicon"
	}
	if features := strings.Fields(string(c.capture(ctx, "machdep_cpu_features", "sysctl", "-n", "machdep.cpu.features"))); len(features) > 0 {
		environment.CPU.ISAFeatures = features
	} else {
		environment.CPU.ISAFeatures = []string{}
		environment.Missing["cpu.isa_features"] = "CPU feature flags are not exposed by sysctl on Apple Silicon"
	}
	environment.Missing["cpu.governor"] = "macOS does not expose a Linux-style frequency governor"
	environment.Missing["cpu.boost_frequency_mhz"] = "macOS does not expose a stable boost-frequency value"
	environment.Missing["memory.available_bytes"] = "vm_stat free pages are not a reliable available-memory measure"
	environment.Missing["memory.type"] = "unified memory type is not reported by the platform"
	environment.Missing["memory.speed_mhz"] = "memory speed is not reported on Apple Silicon"

	// Machine identifier fallback.
	if environment.Host.MachineIDHash == nil {
		ioreg := c.capture(ctx, "ioreg_platform", "ioreg", "-rd1", "-c", "IOPlatformExpertDevice")
		if uuid := parseQuotedValue(string(ioreg), "IOPlatformUUID"); uuid != "" {
			environment.Host.MachineIDHash = stringPointer(hashIdentifier(uuid))
		}
	}

	c.collectDarwinGPU(ctx, environment)
}

func (c *Collector) collectDarwinGPU(ctx context.Context, environment *Environment) {
	data := c.capture(ctx, "system_profiler_gpu", "system_profiler", "SPDisplaysDataType", "-json")
	var payload struct {
		Items []map[string]any `json:"SPDisplaysDataType"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || len(payload.Items) == 0 {
		environment.GPU = []GPUInfo{}
		environment.Missing["gpu"] = "system_profiler SPDisplaysDataType -json returned no accelerator details"
		return
	}
	for index, item := range payload.Items {
		vendor := mapString(item, "spdisplays_vendor")
		vendor = strings.TrimPrefix(vendor, "sppci_vendor_")
		if vendor == "Apple" {
			vendor = "Apple"
		}
		model := firstNonEmpty(mapString(item, "sppci_model"), mapString(item, "_name"))
		gpu := GPUInfo{
			Index:  index,
			Vendor: optionalString(vendor),
			Model:  optionalString(model),
			Count:  intPointer(1),
		}
		if cores := mapString(item, "sppci_cores"); cores != "" {
			if value, err := strconv.Atoi(cores); err == nil {
				gpu.Count = intPointer(value)
			}
		}
		if metal := mapString(item, "spdisplays_mtlgpufamilysupport"); metal != "" {
			gpu.MetalVersion = stringPointer(strings.ReplaceAll(metal, "spdisplays_", ""))
		}
		environment.GPU = append(environment.GPU, gpu)
	}
	environment.Missing["gpu.vram_total_bytes"] = "Apple unified memory does not expose a separate VRAM size"
	environment.Missing["gpu.driver_version"] = "macOS does not expose a discrete GPU driver version"
}

func (c *Collector) collectLinuxHardware(ctx context.Context, environment *Environment) {
	lscpu := parseColonLines(c.capture(ctx, "lscpu", "lscpu"))
	setIfNotEmpty(&environment.CPU.Model, lscpu["Model name"])
	setIfNotEmpty(&environment.CPU.Vendor, lscpu["Vendor ID"])
	if value := parseFirstInt(lscpu["Socket(s)"]); value != nil {
		environment.CPU.Sockets = value
	}
	if value := parseFirstInt(lscpu["Core(s) per socket"]); value != nil {
		if environment.CPU.Sockets != nil {
			cores := *value * *environment.CPU.Sockets
			environment.CPU.PhysicalCores = intPointer(cores)
		} else {
			environment.CPU.PhysicalCores = value
		}
	}
	if value := parseFirstInt(lscpu["CPU(s)"]); value != nil {
		environment.CPU.LogicalThreads = value
	}
	if value := parseFirstFloat(lscpu["CPU MHz"]); value != nil {
		environment.CPU.CurrentFrequencyMHz = value
	}
	if value := parseFirstFloat(lscpu["CPU max MHz"]); value != nil {
		environment.CPU.BoostFrequencyMHz = value
	}
	if value := parseFirstFloat(lscpu["CPU min MHz"]); value != nil {
		environment.CPU.BaseFrequencyMHz = value
	}
	if value := parseFirstInt(lscpu["NUMA node(s)"]); value != nil {
		environment.CPU.NUMANodes = value
	}
	cacheValues := []*int64{
		parseCacheSize(lscpu["L1d cache"]),
		parseCacheSize(lscpu["L1i cache"]),
		parseCacheSize(lscpu["L2 cache"]),
		parseCacheSize(lscpu["L3 cache"]),
	}
	if cacheValues[0] != nil || cacheValues[1] != nil {
		var total int64
		for _, value := range cacheValues[:2] {
			if value != nil {
				total += *value
			}
		}
		environment.CPU.L1CacheBytes = &total
	}
	environment.CPU.L2CacheBytes = cacheValues[2]
	environment.CPU.L3CacheBytes = cacheValues[3]
	if flags := strings.Fields(lscpu["Flags"]); len(flags) > 0 {
		environment.CPU.ISAFeatures = flags
	} else {
		environment.CPU.ISAFeatures = []string{}
		environment.Missing["cpu.isa_features"] = "lscpu did not report CPU flags"
	}
	if environment.CPU.L3CacheBytes == nil {
		environment.Missing["cpu.l3_cache_bytes"] = "lscpu did not report an L3 cache"
	}
	if environment.CPU.Vendor == nil {
		environment.Missing["cpu.vendor"] = "lscpu did not report a vendor"
	}

	if content := c.readFileEvidence("etc_machine_id", "/etc/machine-id"); len(content) > 0 {
		environment.Host.MachineIDHash = stringPointer(hashIdentifier(strings.TrimSpace(string(content))))
	} else if content := c.readFileEvidence("dbus_machine_id", "/var/lib/dbus/machine-id"); len(content) > 0 {
		environment.Host.MachineIDHash = stringPointer(hashIdentifier(strings.TrimSpace(string(content))))
	} else {
		environment.Missing["host.machine_id_hash"] = "no machine-id file was readable"
	}
	setIfNotEmpty(&environment.Host.Vendor, strings.TrimSpace(string(c.readFileEvidence("dmi_vendor", "/sys/devices/virtual/dmi/id/sys_vendor"))))
	setIfNotEmpty(&environment.Host.Model, strings.TrimSpace(string(c.readFileEvidence("dmi_product", "/sys/devices/virtual/dmi/id/product_name"))))

	parseLinuxMemory(c, environment)
	c.collectNvidiaSMI(ctx, environment)
	environment.Missing["gpu.rocm_version"] = "ROCm and other accelerator backends were not probed on this host"
}

func (c *Collector) collectWindowsHardware(ctx context.Context, environment *Environment) {
	cpuJSON := c.capture(ctx, "windows_cpu", "powershell", "-NoProfile", "-Command",
		"Get-CimInstance Win32_Processor | Select-Object Name,NumberOfCores,NumberOfLogicalProcessors,MaxClockSpeed | ConvertTo-Json -Compress")
	var cpu map[string]any
	if err := json.Unmarshal(cpuJSON, &cpu); err == nil {
		setIfNotEmpty(&environment.CPU.Model, mapString(cpu, "Name"))
		if value := mapInt(cpu, "NumberOfCores"); value != nil {
			environment.CPU.PhysicalCores = value
		}
		if value := mapInt(cpu, "NumberOfLogicalProcessors"); value != nil {
			environment.CPU.LogicalThreads = value
		}
		if value := mapFloat(cpu, "MaxClockSpeed"); value != nil {
			environment.CPU.BaseFrequencyMHz = value
		}
	}
	systemJSON := c.capture(ctx, "windows_system", "powershell", "-NoProfile", "-Command",
		"Get-CimInstance Win32_ComputerSystem | Select-Object Manufacturer,Model,TotalPhysicalMemory | ConvertTo-Json -Compress")
	var system map[string]any
	if err := json.Unmarshal(systemJSON, &system); err == nil {
		setIfNotEmpty(&environment.Host.Vendor, mapString(system, "Manufacturer"))
		setIfNotEmpty(&environment.Host.Model, mapString(system, "Model"))
		if value := mapInt64(system, "TotalPhysicalMemory"); value != nil {
			environment.Memory.TotalBytes = value
		}
	}
	uuidJSON := c.capture(ctx, "windows_uuid", "powershell", "-NoProfile", "-Command",
		"Get-CimInstance Win32_ComputerSystemProduct | Select-Object UUID | ConvertTo-Json -Compress")
	var product map[string]any
	if err := json.Unmarshal(uuidJSON, &product); err == nil {
		if uuid := mapString(product, "UUID"); uuid != "" {
			environment.Host.MachineIDHash = stringPointer(hashIdentifier(uuid))
		}
	}
	gpuJSON := c.capture(ctx, "windows_gpu", "powershell", "-NoProfile", "-Command",
		"Get-CimInstance Win32_VideoController | Select-Object Name,AdapterRAM,DriverVersion | ConvertTo-Json -Compress")
	var gpuPayload any
	if err := json.Unmarshal(gpuJSON, &gpuPayload); err == nil {
		environment.GPU = parseWindowsGPUs(gpuPayload)
	}
	environment.CPU.ISAFeatures = []string{}
	environment.Missing["cpu.isa_features"] = "Windows CPU feature flags were not probed"
	environment.Missing["memory.swap_total_bytes"] = "Windows page-file size was not probed"
}

func parseWindowsGPUs(payload any) []GPUInfo {
	var items []map[string]any
	switch value := payload.(type) {
	case []any:
		for _, item := range value {
			if object, ok := item.(map[string]any); ok {
				items = append(items, object)
			}
		}
	case map[string]any:
		items = append(items, value)
	}
	result := make([]GPUInfo, 0, len(items))
	for index, item := range items {
		gpu := GPUInfo{
			Index:         index,
			Model:         optionalString(mapString(item, "Name")),
			Count:         intPointer(1),
			DriverVersion: optionalString(mapString(item, "DriverVersion")),
		}
		if bytes := mapInt64(item, "AdapterRAM"); bytes != nil && *bytes > 0 {
			gpu.VRAMTotalBytes = bytes
		}
		result = append(result, gpu)
	}
	return result
}

func parseLinuxMemory(c *Collector, environment *Environment) {
	values := make(map[string]int64)
	for _, line := range strings.Split(string(c.readFileEvidence("proc_meminfo", "/proc/meminfo")), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		number, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		multiplier := int64(1)
		if len(fields) > 1 && strings.EqualFold(fields[1], "kB") {
			multiplier = 1024
		}
		values[strings.TrimSpace(key)] = number * multiplier
	}
	if value, ok := values["MemTotal"]; ok {
		environment.Memory.TotalBytes = int64Pointer(value)
	}
	if value, ok := values["MemAvailable"]; ok {
		environment.Memory.AvailableBytes = int64Pointer(value)
	}
	if value, ok := values["SwapTotal"]; ok {
		environment.Memory.SwapTotalBytes = int64Pointer(value)
	}
	if value, ok := values["SwapFree"]; ok {
		environment.Memory.SwapFreeBytes = int64Pointer(value)
	}
}

func (c *Collector) collectNvidiaSMI(ctx context.Context, environment *Environment) {
	query := "index,name,memory.total,memory.free,driver_version,compute_cap,clocks.current.graphics,clocks.max.graphics,power.limit,temperature.gpu,utilization.gpu"
	result := c.Runner.Run(ctx, "nvidia-smi", "--query-gpu="+query, "--format=csv,noheader,nounits")
	if result.Err != nil {
		var builder strings.Builder
		builder.WriteString("# command: nvidia-smi --query-gpu=" + query + " --format=csv,noheader,nounits\n")
		builder.WriteString("# error: " + errorText(result.Err) + "\n")
		builder.WriteString("\n[stderr]\n")
		builder.Write(result.Stderr)
		c.raw["nvidia_smi.txt"] = redactBytes([]byte(builder.String()))
		environment.Missing["gpu"] = "nvidia-smi is unavailable; no NVIDIA accelerator was detected"
		return
	}
	lines := nonEmptyLines(string(result.Stdout))
	for index, line := range lines {
		fields := strings.Split(line, ",")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		if len(fields) < 11 {
			continue
		}
		gpu := GPUInfo{
			Index:             index,
			Model:             optionalString(fields[1]),
			Count:             intPointer(1),
			DriverVersion:     optionalString(fields[4]),
			ComputeCapability: optionalString(fields[5]),
			ClockCurrentMHz:   parseFloatPointer(fields[6]),
			ClockMaxMHz:       parseFloatPointer(fields[7]),
			PowerLimitW:       parseFloatPointer(fields[8]),
			TemperatureC:      parseFloatPointer(fields[9]),
			UtilizationPct:    parseFloatPointer(fields[10]),
		}
		if value := parseFloatPointer(fields[2]); value != nil {
			gpu.VRAMTotalBytes = int64Pointer(int64(*value * 1024 * 1024))
		}
		if value := parseFloatPointer(fields[3]); value != nil {
			gpu.VRAMFreeBytes = int64Pointer(int64(*value * 1024 * 1024))
		}
		environment.GPU = append(environment.GPU, gpu)
	}
}

func parseByteQuantity(value string) *int64 {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) == 0 {
		return nil
	}
	number := parseFloatPointer(fields[0])
	if number == nil {
		return nil
	}
	unit := ""
	if len(fields) > 1 {
		unit = strings.ToUpper(strings.TrimSpace(fields[1]))
	}
	multiplier := map[string]float64{
		"B": 1, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12,
		"KIB": 1024, "MIB": 1024 * 1024, "GIB": 1024 * 1024 * 1024,
		"TIB": 1024 * 1024 * 1024 * 1024,
	}[unit]
	if multiplier == 0 {
		multiplier = 1
	}
	result := int64(*number * multiplier)
	return &result
}

func parseSysctlInt(data []byte) *int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return nil
	}
	return &value
}

func parseSizeValue(data []byte) *int64 {
	return parseSysctlInt(data)
}

func parseFirstInt(value string) *int {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return nil
	}
	parsed, err := strconv.Atoi(fields[0])
	if err != nil {
		return nil
	}
	return &parsed
}

func parseFirstFloat(value string) *float64 {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return nil
	}
	return parseFloatPointer(fields[0])
}

func parseCacheSize(value string) *int64 {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return nil
	}
	number := parseFloatPointer(fields[0])
	if number == nil {
		return nil
	}
	unit := ""
	if len(fields) > 1 {
		unit = strings.ToUpper(fields[1])
	}
	multiplier := map[string]float64{
		"B": 1, "K": 1024, "KB": 1024, "M": 1024 * 1024, "MB": 1024 * 1024,
		"G": 1024 * 1024 * 1024, "GB": 1024 * 1024 * 1024,
	}[unit]
	if multiplier == 0 {
		multiplier = 1024
	}
	result := int64(*number * multiplier)
	return &result
}

func parseQuotedValue(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, key) {
			continue
		}
		parts := strings.Split(line, `"`)
		for i := 1; i < len(parts); i += 2 {
			if strings.TrimSpace(parts[i]) != "" {
				return parts[i]
			}
		}
	}
	return ""
}

func mapString(values map[string]any, key string) string {
	value, exists := values[key]
	if !exists {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return ""
	}
}

func mapInt(values map[string]any, key string) *int {
	value, exists := values[key]
	if !exists {
		return nil
	}
	switch typed := value.(type) {
	case float64:
		result := int(typed)
		return &result
	case string:
		parsed, err := strconv.Atoi(typed)
		if err == nil {
			return &parsed
		}
	}
	return nil
}

func mapInt64(values map[string]any, key string) *int64 {
	value, exists := values[key]
	if !exists {
		return nil
	}
	switch typed := value.(type) {
	case float64:
		result := int64(typed)
		return &result
	case string:
		parsed, err := strconv.ParseInt(typed, 10, 64)
		if err == nil {
			return &parsed
		}
	}
	return nil
}

func mapFloat(values map[string]any, key string) *float64 {
	value, exists := values[key]
	if !exists {
		return nil
	}
	switch typed := value.(type) {
	case float64:
		return &typed
	case string:
		return parseFloatPointer(typed)
	}
	return nil
}

func optionalString(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return stringPointer(strings.TrimSpace(value))
}

func int64Pointer(value int64) *int64 { return &value }

func readCgroupCPULimit() *string {
	data, err := os.ReadFile("/sys/fs/cgroup/cpu.max")
	if err == nil {
		fields := strings.Fields(string(data))
		if len(fields) == 2 && fields[0] != "max" {
			return stringPointer(strings.TrimSpace(string(data)))
		}
	}
	for _, path := range []string{
		"/sys/fs/cgroup/cpu/cpu.cfs_quota_us",
		"/sys/fs/cgroup/cpu,cpuacct/cpu.cfs_quota_us",
	} {
		quota, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		period, periodErr := os.ReadFile(filepath.Join(filepath.Dir(path), "cpu.cfs_period_us"))
		if periodErr != nil {
			continue
		}
		return stringPointer(strings.TrimSpace(string(quota)) + "/" + strings.TrimSpace(string(period)))
	}
	return nil
}

func readCgroupMemoryLimit() *int64 {
	if data, err := os.ReadFile("/sys/fs/cgroup/memory.max"); err == nil {
		value := strings.TrimSpace(string(data))
		if value != "max" {
			if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
				return &parsed
			}
		}
	}
	for _, path := range []string{
		"/sys/fs/cgroup/memory/memory.limit_in_bytes",
		"/sys/fs/cgroup/memory,memory,cpu/memory.limit_in_bytes",
	} {
		if data, err := os.ReadFile(path); err == nil {
			if parsed, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64); err == nil {
				return &parsed
			}
		}
	}
	return nil
}
