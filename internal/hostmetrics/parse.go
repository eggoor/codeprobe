package hostmetrics

import (
	"regexp"
	"strconv"
	"strings"
)

// cpuTimes holds the aggregate CPU counters from a /proc/stat cpu line.
type cpuTimes struct {
	total float64
	idle  float64
}

// parseProcStatCPU parses the aggregate "cpu" line of /proc/stat. The guest
// counters are already included in user and nice, so only the first eight
// counters are summed.
func parseProcStatCPU(content string) (cpuTimes, bool) {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "cpu" {
			continue
		}
		if len(fields) < 5 {
			return cpuTimes{}, false
		}
		values := make([]float64, 0, len(fields)-1)
		for _, field := range fields[1:] {
			value, err := strconv.ParseFloat(field, 64)
			if err != nil {
				return cpuTimes{}, false
			}
			values = append(values, value)
		}
		if len(values) > 8 {
			values = values[:8]
		}
		var total float64
		for _, value := range values {
			total += value
		}
		idle := values[3]
		if len(values) > 4 {
			idle += values[4]
		}
		return cpuTimes{total: total, idle: idle}, true
	}
	return cpuTimes{}, false
}

// cpuPercent returns the busy percentage between two counter readings.
func cpuPercent(previous, current cpuTimes) *float64 {
	total := current.total - previous.total
	if total <= 0 {
		return nil
	}
	idle := current.idle - previous.idle
	percent := 100 * (1 - idle/total)
	percent = clampPercent(percent)
	return &percent
}

// parseMeminfoUsed returns MemTotal minus MemAvailable from /proc/meminfo.
func parseMeminfoUsed(content string) (int64, bool) {
	var total, available int64
	var hasTotal, hasAvailable bool
	for _, line := range strings.Split(content, "\n") {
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
		switch strings.TrimSpace(key) {
		case "MemTotal":
			total = number * multiplier
			hasTotal = true
		case "MemAvailable":
			available = number * multiplier
			hasAvailable = true
		}
	}
	if !hasTotal || !hasAvailable {
		return 0, false
	}
	used := total - available
	if used < 0 {
		used = 0
	}
	return used, true
}

// parseTopCPU parses the last "CPU usage:" line of top output and returns
// 100 minus idle.
func parseTopCPU(output string) *float64 {
	last := ""
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "CPU usage:") {
			last = line
		}
	}
	if last == "" {
		return nil
	}
	index := strings.Index(last, "CPU usage:")
	rest := last[index+len("CPU usage:"):]
	for _, part := range strings.Split(rest, ",") {
		part = strings.TrimSpace(part)
		if !strings.HasSuffix(part, "% idle") {
			continue
		}
		idle, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(part, "% idle")), 64)
		if err != nil {
			return nil
		}
		percent := clampPercent(100 - idle)
		return &percent
	}
	return nil
}

var topPhysMemPattern = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s*([KMGT])\s+used`)

// parseTopPhysMem parses the last "PhysMem:" line of top output. Units are
// binary multiples.
func parseTopPhysMem(output string) *int64 {
	last := ""
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "PhysMem:") {
			last = line
		}
	}
	if last == "" {
		return nil
	}
	match := topPhysMemPattern.FindStringSubmatch(last)
	if match == nil {
		return nil
	}
	number, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return nil
	}
	multipliers := map[string]float64{
		"K": 1024,
		"M": 1024 * 1024,
		"G": 1024 * 1024 * 1024,
		"T": 1024 * 1024 * 1024 * 1024,
	}
	bytes := int64(number * multipliers[strings.ToUpper(match[2])])
	return &bytes
}

// parseNvidiaSMI parses nvidia-smi CSV output with the columns
// utilization.gpu, memory.used, power.draw and temperature.gpu. VRAM and power
// are summed over GPUs, utilization is averaged and temperature is the maximum.
func parseNvidiaSMI(output string) *GPUSample {
	var gpus []GPUSample
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, ",")
		if len(fields) != 4 {
			continue
		}
		valid := true
		for index := range fields {
			fields[index] = strings.TrimSpace(fields[index])
			if !isNvidiaField(fields[index]) {
				valid = false
			}
		}
		if !valid {
			continue
		}
		var gpu GPUSample
		gpu.UtilPct = parseOptionalFloat(fields[0])
		if memory := parseOptionalFloat(fields[1]); memory != nil {
			bytes := int64(*memory * 1024 * 1024)
			gpu.VRAMUsedBytes = &bytes
		}
		gpu.PowerW = parseOptionalFloat(fields[2])
		gpu.TempC = parseOptionalFloat(fields[3])
		gpus = append(gpus, gpu)
	}
	if len(gpus) == 0 {
		return nil
	}

	result := &GPUSample{}
	var utilSum float64
	var utilCount int
	for _, gpu := range gpus {
		if gpu.UtilPct != nil {
			utilSum += *gpu.UtilPct
			utilCount++
		}
		if gpu.VRAMUsedBytes != nil {
			if result.VRAMUsedBytes == nil {
				result.VRAMUsedBytes = new(int64)
			}
			*result.VRAMUsedBytes += *gpu.VRAMUsedBytes
		}
		if gpu.PowerW != nil {
			if result.PowerW == nil {
				result.PowerW = new(float64)
			}
			*result.PowerW += *gpu.PowerW
		}
		if gpu.TempC != nil {
			if result.TempC == nil || *gpu.TempC > *result.TempC {
				value := *gpu.TempC
				result.TempC = &value
			}
		}
	}
	if utilCount > 0 {
		average := utilSum / float64(utilCount)
		result.UtilPct = &average
	}
	return result
}

// parseOptionalFloat parses a numeric field, treating nvidia-smi placeholders
// such as "[N/A]" as unknown.
func parseOptionalFloat(value string) *float64 {
	value = strings.TrimSpace(value)
	if value == "" || isNvidiaUnknown(value) {
		return nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func isNvidiaField(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if isNvidiaUnknown(value) {
		return true
	}
	_, err := strconv.ParseFloat(value, 64)
	return err == nil
}

func isNvidiaUnknown(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "[n/a]", "n/a", "[not supported]", "not supported":
		return true
	default:
		return false
	}
}

func clampPercent(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}
