// Package hostmetrics samples host CPU, RAM and NVIDIA GPU use while a
// benchmark runs.
package hostmetrics

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// Summary is the aggregate resource use of one sampling run. Unknown values
// stay nil and have a reason in Notes keyed by the results.Resources JSON name.
type Summary struct {
	Samples       int
	PeakRAMBytes  *int64
	AvgCPUPct     *float64
	PeakVRAMBytes *int64
	AvgGPUPct     *float64
	PeakPowerW    *float64
	EnergyJ       *float64
	PeakTempC     *float64
	Notes         map[string]string
}

// GPUSample is one aggregated GPU reading.
type GPUSample struct {
	UtilPct       *float64
	PowerW        *float64
	TempC         *float64
	VRAMUsedBytes *int64
}

// Sample is one host reading.
type Sample struct {
	CPUPct       *float64
	RAMUsedBytes *int64
	GPU          *GPUSample
	GPUReason    string
}

// Reader produces host samples.
type Reader interface {
	Read(ctx context.Context) (Sample, error)
}

const (
	notePeakRAM   = "peak_ram_bytes"
	noteAvgCPU    = "avg_cpu_pct"
	notePeakVRAM  = "peak_vram_bytes"
	noteAvgGPU    = "avg_gpu_pct"
	notePeakPower = "peak_power_w"
	noteEnergy    = "energy_j"
	notePeakTemp  = "peak_temp_c"
)

var summaryKeys = []string{
	notePeakRAM,
	noteAvgCPU,
	notePeakVRAM,
	noteAvgGPU,
	notePeakPower,
	noteEnergy,
	notePeakTemp,
}

type sampleRecord struct {
	at     time.Time
	sample Sample
}

type powerSample struct {
	at    time.Time
	watts float64
}

// Sampler periodically reads a Reader until Stop is called.
type Sampler struct {
	reader   Reader
	interval time.Duration
	clock    func() time.Time

	mu       sync.Mutex
	records  []sampleRecord
	attempts int
	failures int
	lastErr  error
	started  bool
	stopped  bool
	stopCh   chan struct{}
	doneCh   chan struct{}
}

// New returns a Sampler. A non-positive interval means five seconds.
func New(reader Reader, interval time.Duration) *Sampler {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &Sampler{
		reader:   reader,
		interval: interval,
		clock:    time.Now,
	}
}

// SetClock replaces the time source used to timestamp samples. It is intended
// for tests and must be called before Start.
func (s *Sampler) SetClock(clock func() time.Time) {
	if clock == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clock = clock
}

// Start launches one sampling goroutine. It samples immediately and then at
// every interval until Stop is called or ctx is done. Calling Start more than
// once has no effect.
func (s *Sampler) Start(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.stopCh = make(chan struct{})
	s.doneCh = make(chan struct{})
	stop, done := s.stopCh, s.doneCh
	s.mu.Unlock()
	go s.run(ctx, stop, done)
}

// Stop stops sampling, waits for the goroutine and returns the summary. It is
// safe to call twice and without Start.
func (s *Sampler) Stop() Summary {
	s.mu.Lock()
	if s.started {
		if !s.stopped {
			s.stopped = true
			close(s.stopCh)
		}
		done := s.doneCh
		s.mu.Unlock()
		<-done
	} else {
		s.mu.Unlock()
	}
	return s.summary()
}

func (s *Sampler) run(ctx context.Context, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	s.sample(ctx)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sample(ctx)
		}
	}
}

func (s *Sampler) sample(ctx context.Context) {
	at := s.now()
	var sample Sample
	var err error
	if s.reader == nil {
		err = fmt.Errorf("hostmetrics: reader is nil")
	} else {
		sample, err = s.reader.Read(ctx)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts++
	if err != nil {
		s.failures++
		s.lastErr = err
		return
	}
	s.records = append(s.records, sampleRecord{at: at, sample: sample})
}

func (s *Sampler) now() time.Time {
	s.mu.Lock()
	clock := s.clock
	s.mu.Unlock()
	if clock == nil {
		return time.Now()
	}
	return clock()
}

func (s *Sampler) summary() Summary {
	s.mu.Lock()
	records := append([]sampleRecord(nil), s.records...)
	attempts := s.attempts
	failures := s.failures
	lastErr := s.lastErr
	s.mu.Unlock()
	return summarize(records, attempts, failures, lastErr)
}

func summarize(records []sampleRecord, attempts, failures int, lastErr error) Summary {
	result := Summary{Samples: attempts, Notes: map[string]string{}}
	if len(records) == 0 {
		reason := "no samples were collected"
		if failures > 0 && lastErr != nil {
			reason = lastErr.Error()
		}
		for _, key := range summaryKeys {
			result.Notes[key] = reason
		}
		return result
	}

	var cpuSum float64
	var cpuCount int
	var gpuSum float64
	var gpuCount int
	gpuSeen := false
	gpuReason := "nvidia-smi is not available"
	var powerSamples []powerSample

	for _, record := range records {
		sample := record.sample
		if sample.CPUPct != nil {
			cpuSum += *sample.CPUPct
			cpuCount++
		}
		if sample.RAMUsedBytes != nil {
			result.PeakRAMBytes = maxInt64(result.PeakRAMBytes, *sample.RAMUsedBytes)
		}
		if sample.GPUReason != "" {
			gpuReason = sample.GPUReason
		}
		if sample.GPU == nil {
			continue
		}
		gpuSeen = true
		if sample.GPU.UtilPct != nil {
			gpuSum += *sample.GPU.UtilPct
			gpuCount++
		}
		if sample.GPU.VRAMUsedBytes != nil {
			result.PeakVRAMBytes = maxInt64(result.PeakVRAMBytes, *sample.GPU.VRAMUsedBytes)
		}
		if sample.GPU.PowerW != nil {
			result.PeakPowerW = maxFloat64(result.PeakPowerW, *sample.GPU.PowerW)
			powerSamples = append(powerSamples, powerSample{at: record.at, watts: *sample.GPU.PowerW})
		}
		if sample.GPU.TempC != nil {
			result.PeakTempC = maxFloat64(result.PeakTempC, *sample.GPU.TempC)
		}
	}

	if cpuCount > 0 {
		average := cpuSum / float64(cpuCount)
		result.AvgCPUPct = &average
	}
	if gpuCount > 0 {
		average := gpuSum / float64(gpuCount)
		result.AvgGPUPct = &average
	}
	if len(powerSamples) >= 2 {
		energy := integrateEnergy(powerSamples)
		result.EnergyJ = &energy
	}

	if result.PeakRAMBytes == nil {
		result.Notes[notePeakRAM] = "RAM usage was not reported"
	} else if runtime.GOOS == "darwin" {
		result.Notes[notePeakRAM] = "value includes file cache"
	}
	if result.AvgCPUPct == nil {
		result.Notes[noteAvgCPU] = "CPU usage was not reported"
	}
	if gpuSeen {
		gpuReason = "GPU metrics were not reported by nvidia-smi"
	}
	if result.PeakVRAMBytes == nil {
		result.Notes[notePeakVRAM] = gpuReason
	}
	if result.AvgGPUPct == nil {
		result.Notes[noteAvgGPU] = gpuReason
	}
	if result.PeakPowerW == nil {
		result.Notes[notePeakPower] = gpuReason
	}
	if result.EnergyJ == nil {
		if len(powerSamples) == 1 {
			result.Notes[noteEnergy] = "fewer than two power samples"
		} else {
			result.Notes[noteEnergy] = gpuReason
		}
	}
	if result.PeakTempC == nil {
		result.Notes[notePeakTemp] = gpuReason
	}
	return result
}

func integrateEnergy(samples []powerSample) float64 {
	var energy float64
	for index := 1; index < len(samples); index++ {
		seconds := samples[index].at.Sub(samples[index-1].at).Seconds()
		if seconds <= 0 {
			continue
		}
		energy += (samples[index-1].watts + samples[index].watts) / 2 * seconds
	}
	return energy
}

func maxInt64(current *int64, value int64) *int64 {
	if current != nil && *current >= value {
		return current
	}
	result := value
	return &result
}

func maxFloat64(current *float64, value float64) *float64 {
	if current != nil && *current >= value {
		return current
	}
	result := value
	return &result
}

// HostReader returns a Reader for the running OS. GPU metrics are read with
// nvidia-smi when it is on PATH.
func HostReader() Reader {
	reader := &hostReader{goos: runtime.GOOS}
	if path, err := exec.LookPath("nvidia-smi"); err == nil {
		reader.nvidiaSMIPath = path
	}
	return reader
}

type hostReader struct {
	goos          string
	nvidiaSMIPath string

	mu      sync.Mutex
	prevCPU *cpuTimes
}

func (r *hostReader) Read(ctx context.Context) (Sample, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	switch r.goos {
	case "linux":
		return r.readLinux(ctx)
	case "darwin":
		return r.readDarwin(ctx)
	default:
		return Sample{}, fmt.Errorf("host sampling is not supported on %s", r.goos)
	}
}

func (r *hostReader) readLinux(ctx context.Context) (Sample, error) {
	stat, err := os.ReadFile("/proc/stat")
	if err != nil {
		return Sample{}, fmt.Errorf("read /proc/stat: %w", err)
	}
	meminfo, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return Sample{}, fmt.Errorf("read /proc/meminfo: %w", err)
	}
	current, ok := parseProcStatCPU(string(stat))
	if !ok {
		return Sample{}, fmt.Errorf("parse /proc/stat: no cpu line")
	}
	used, ok := parseMeminfoUsed(string(meminfo))
	if !ok {
		return Sample{}, fmt.Errorf("parse /proc/meminfo: MemTotal or MemAvailable missing")
	}

	gpu, gpuReason := r.readGPU(ctx)
	sample := Sample{RAMUsedBytes: &used, GPU: gpu, GPUReason: gpuReason}
	r.mu.Lock()
	previous := r.prevCPU
	r.prevCPU = &current
	r.mu.Unlock()
	if previous != nil {
		sample.CPUPct = cpuPercent(*previous, current)
	}
	return sample, nil
}

func (r *hostReader) readDarwin(ctx context.Context) (Sample, error) {
	topCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(topCtx, "/usr/bin/top", "-l", "2", "-n", "0", "-s", "1").Output()
	if err != nil {
		return Sample{}, fmt.Errorf("run top: %w", err)
	}
	text := string(output)
	gpu, gpuReason := r.readGPU(ctx)
	sample := Sample{
		CPUPct:       parseTopCPU(text),
		RAMUsedBytes: parseTopPhysMem(text),
		GPU:          gpu,
		GPUReason:    gpuReason,
	}
	if sample.CPUPct == nil && sample.RAMUsedBytes == nil {
		return Sample{}, fmt.Errorf("parse top output: no CPU usage or PhysMem line")
	}
	return sample, nil
}

func (r *hostReader) readGPU(ctx context.Context) (*GPUSample, string) {
	if r.nvidiaSMIPath == "" {
		return nil, "nvidia-smi is not available"
	}
	gpuCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(gpuCtx, r.nvidiaSMIPath,
		"--query-gpu=utilization.gpu,memory.used,power.draw,temperature.gpu",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil, fmt.Sprintf("nvidia-smi failed: %v", err)
	}
	sample := parseNvidiaSMI(string(output))
	if sample == nil {
		return nil, "nvidia-smi returned no usable GPU metrics"
	}
	return sample, ""
}
