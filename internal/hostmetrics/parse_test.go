package hostmetrics

import (
	"math"
	"testing"
)

func TestParseProcStatCPU(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   cpuTimes
		wantOK bool
	}{
		{
			name: "aggregate line",
			input: "cpu  100 20 30 400 50 10 5 2 0 0\n" +
				"cpu0 50 10 15 200 25 5 2 1 0 0\n",
			want:   cpuTimes{total: 617, idle: 450},
			wantOK: true,
		},
		{
			name:   "short line",
			input:  "cpu 1 2 3\n",
			wantOK: false,
		},
		{
			name:   "no aggregate line",
			input:  "cpu0 1 2 3 4 5\nintr 10\n",
			wantOK: false,
		},
		{
			name:   "malformed counter",
			input:  "cpu 1 2 x 4 5\n",
			wantOK: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseProcStatCPU(test.input)
			if ok != test.wantOK {
				t.Fatalf("ok = %v, want %v", ok, test.wantOK)
			}
			if got != test.want {
				t.Fatalf("cpuTimes = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestCPUPercent(t *testing.T) {
	percent := cpuPercent(cpuTimes{total: 1000, idle: 800}, cpuTimes{total: 1200, idle: 900})
	if percent == nil {
		t.Fatal("percent is nil")
	}
	if math.Abs(*percent-50) > 1e-9 {
		t.Fatalf("percent = %v, want 50", *percent)
	}
	if cpuPercent(cpuTimes{total: 1000, idle: 800}, cpuTimes{total: 1000, idle: 800}) != nil {
		t.Fatal("expected nil for unchanged counters")
	}
}

func TestParseMeminfoUsed(t *testing.T) {
	input := "MemTotal:       16384000 kB\n" +
		"MemFree:         1000000 kB\n" +
		"MemAvailable:    8192000 kB\n" +
		"SwapTotal:             0 kB\n"
	used, ok := parseMeminfoUsed(input)
	if !ok {
		t.Fatal("parse failed")
	}
	want := int64((16384000 - 8192000) * 1024)
	if used != want {
		t.Fatalf("used = %d, want %d", used, want)
	}

	if _, ok := parseMeminfoUsed("MemTotal: 100 kB\n"); ok {
		t.Fatal("expected failure without MemAvailable")
	}
}

func TestParseTopCPU(t *testing.T) {
	output := `Processes: 400 total, 2 running, 398 sleeping, 2000 threads
2026/12/17 12:00:00
Load Avg: 1.50, 1.20, 1.10
CPU usage: 5.26% user, 10.52% sys, 84.21% idle
SharedLibs: 200M resident, 30M data, 20M linkedit.
PhysMem: 17G used (2318M wired, 14G compressor), 143M unused.
VM: 8T vsize, 4G framework vsize, 0(0) swapouts.

Processes: 400 total, 2 running, 398 sleeping, 2000 threads
2026/12/17 12:00:01
Load Avg: 1.40, 1.20, 1.10
CPU usage: 8.00% user, 12.00% sys, 80.00% idle
PhysMem: 15G used (2000M wired, 10G compressor), 1G unused.
`
	percent := parseTopCPU(output)
	if percent == nil {
		t.Fatal("percent is nil")
	}
	if math.Abs(*percent-20) > 1e-9 {
		t.Fatalf("percent = %v, want 20", *percent)
	}
	if parseTopCPU("no cpu line here") != nil {
		t.Fatal("expected nil without a CPU usage line")
	}
}

func TestParseTopPhysMem(t *testing.T) {
	output := `PhysMem: 17G used (2318M wired, 14G compressor), 143M unused.
PhysMem: 15.5G used (2000M wired, 10G compressor), 1G unused.
`
	used := parseTopPhysMem(output)
	if used == nil {
		t.Fatal("used is nil")
	}
	want := int64(15.5 * 1024 * 1024 * 1024)
	if *used != want {
		t.Fatalf("used = %d, want %d", *used, want)
	}
	if parseTopPhysMem("PhysMem: unknown") != nil {
		t.Fatal("expected nil for an unparseable PhysMem line")
	}
}

func TestParseNvidiaSMI(t *testing.T) {
	output := "12, 1024, 45.50, 60\n" +
		"80, 2048, 100.25, 72\n" +
		"[N/A], [N/A], [N/A], [N/A]\n" +
		"malformed line\n"
	gpu := parseNvidiaSMI(output)
	if gpu == nil {
		t.Fatal("gpu is nil")
	}
	if gpu.UtilPct == nil || math.Abs(*gpu.UtilPct-46) > 1e-9 {
		t.Fatalf("util = %v, want 46", gpu.UtilPct)
	}
	if gpu.VRAMUsedBytes == nil || *gpu.VRAMUsedBytes != 3072*1024*1024 {
		t.Fatalf("vram = %v, want 3072 MiB", gpu.VRAMUsedBytes)
	}
	if gpu.PowerW == nil || math.Abs(*gpu.PowerW-145.75) > 1e-9 {
		t.Fatalf("power = %v, want 145.75", gpu.PowerW)
	}
	if gpu.TempC == nil || *gpu.TempC != 72 {
		t.Fatalf("temp = %v, want 72", gpu.TempC)
	}

	allUnknown := parseNvidiaSMI("[N/A], [N/A], [N/A], [N/A]\n")
	if allUnknown == nil {
		t.Fatal("expected a GPU sample for an all-N/A line")
	}
	if allUnknown.UtilPct != nil || allUnknown.VRAMUsedBytes != nil || allUnknown.PowerW != nil || allUnknown.TempC != nil {
		t.Fatalf("expected all fields nil, got %+v", allUnknown)
	}

	if parseNvidiaSMI("") != nil {
		t.Fatal("expected nil for empty output")
	}
	if parseNvidiaSMI("not, enough\n") != nil {
		t.Fatal("expected nil for malformed output")
	}
	if parseNvidiaSMI("garbage, fields, here, now\n") != nil {
		t.Fatal("expected nil for four malformed fields")
	}
	if parseNvidiaSMI("12, [N/A], not-a-number, 60\n") != nil {
		t.Fatal("expected nil for a malformed field")
	}
}
