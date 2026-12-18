package hostmetrics

import (
	"context"
	"errors"
	"math"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeReader struct {
	mu      sync.Mutex
	samples []Sample
	errs    []error
	calls   int
	readCh  chan struct{}
}

func (f *fakeReader) Read(ctx context.Context) (Sample, error) {
	f.mu.Lock()
	index := f.calls
	f.calls++
	var sample Sample
	var err error
	if index < len(f.samples) {
		sample = f.samples[index]
	}
	if len(f.errs) > 0 {
		if index < len(f.errs) {
			err = f.errs[index]
		} else {
			err = f.errs[len(f.errs)-1]
		}
	}
	f.mu.Unlock()
	if f.readCh != nil {
		select {
		case f.readCh <- struct{}{}:
		default:
		}
	}
	return sample, err
}

type fakeClock struct {
	mu    sync.Mutex
	times []time.Time
	index int
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.index < len(c.times) {
		value := c.times[c.index]
		c.index++
		return value
	}
	value := c.times[len(c.times)-1].Add(time.Duration(c.index-len(c.times)+1) * time.Second)
	c.index++
	return value
}

func waitForReads(t *testing.T, reads <-chan struct{}, count int) {
	t.Helper()
	for index := 0; index < count; index++ {
		select {
		case <-reads:
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for read %d", index+1)
		}
	}
}

func floatPointer(value float64) *float64 { return &value }
func int64Pointer(value int64) *int64     { return &value }

func TestSamplerStartStop(t *testing.T) {
	reads := make(chan struct{}, 16)
	reader := &fakeReader{
		samples: []Sample{{
			CPUPct:       floatPointer(25),
			RAMUsedBytes: int64Pointer(1024),
		}},
		readCh: reads,
	}
	sampler := New(reader, time.Millisecond)
	sampler.Start(context.Background())
	waitForReads(t, reads, 2)
	summary := sampler.Stop()

	if summary.Samples < 2 {
		t.Fatalf("samples = %d, want at least 2", summary.Samples)
	}
	if summary.AvgCPUPct == nil || *summary.AvgCPUPct != 25 {
		t.Fatalf("avg cpu = %v, want 25", summary.AvgCPUPct)
	}
	if summary.PeakRAMBytes == nil || *summary.PeakRAMBytes != 1024 {
		t.Fatalf("peak ram = %v, want 1024", summary.PeakRAMBytes)
	}
	if summary.PeakVRAMBytes != nil || summary.AvgGPUPct != nil || summary.PeakPowerW != nil ||
		summary.EnergyJ != nil || summary.PeakTempC != nil {
		t.Fatalf("expected unknown GPU values, got %+v", summary)
	}
	if summary.Notes[notePeakVRAM] != "nvidia-smi is not available" {
		t.Fatalf("note = %q, want nvidia-smi is not available", summary.Notes[notePeakVRAM])
	}
	wantNotes := 5
	if runtime.GOOS == "darwin" {
		wantNotes = 6
		if summary.Notes[notePeakRAM] != "value includes file cache" {
			t.Fatalf("peak ram note = %q, want macOS file cache note", summary.Notes[notePeakRAM])
		}
	}
	if len(summary.Notes) != wantNotes {
		t.Fatalf("notes = %v, want %d notes", summary.Notes, wantNotes)
	}

	again := sampler.Stop()
	if again.Samples != summary.Samples {
		t.Fatalf("second stop samples = %d, want %d", again.Samples, summary.Samples)
	}
}

func TestSamplerStopWithoutStart(t *testing.T) {
	sampler := New(&fakeReader{}, time.Millisecond)
	summary := sampler.Stop()
	if summary.Samples != 0 {
		t.Fatalf("samples = %d, want 0", summary.Samples)
	}
	if len(summary.Notes) != len(summaryKeys) {
		t.Fatalf("notes = %v, want one per unknown field", summary.Notes)
	}
	for _, key := range summaryKeys {
		if summary.Notes[key] == "" {
			t.Fatalf("missing note for %s", key)
		}
	}
}

func TestSamplerAllReadsFail(t *testing.T) {
	readErr := errors.New("boom")
	reads := make(chan struct{}, 16)
	reader := &fakeReader{
		errs:   []error{readErr},
		readCh: reads,
	}
	sampler := New(reader, time.Millisecond)
	sampler.Start(context.Background())
	waitForReads(t, reads, 2)
	summary := sampler.Stop()

	if summary.Samples < 2 {
		t.Fatalf("samples = %d, want at least 2", summary.Samples)
	}
	if summary.PeakRAMBytes != nil || summary.AvgCPUPct != nil || summary.PeakVRAMBytes != nil ||
		summary.AvgGPUPct != nil || summary.PeakPowerW != nil || summary.EnergyJ != nil ||
		summary.PeakTempC != nil {
		t.Fatalf("expected all values unknown, got %+v", summary)
	}
	if len(summary.Notes) != len(summaryKeys) {
		t.Fatalf("notes = %v, want one per unknown field", summary.Notes)
	}
	for _, key := range summaryKeys {
		if !strings.Contains(summary.Notes[key], readErr.Error()) {
			t.Fatalf("note for %s = %q, want it to contain %q", key, summary.Notes[key], readErr.Error())
		}
	}
}

func TestSamplerEnergyIntegral(t *testing.T) {
	start := time.Unix(0, 0)
	clock := &fakeClock{times: []time.Time{start, start.Add(10 * time.Second), start.Add(20 * time.Second)}}
	reads := make(chan struct{}, 16)
	reader := &fakeReader{
		samples: []Sample{
			{GPU: &GPUSample{PowerW: floatPointer(100)}},
			{GPU: &GPUSample{PowerW: floatPointer(200)}},
			{GPU: &GPUSample{PowerW: floatPointer(100)}},
		},
		readCh: reads,
	}
	sampler := New(reader, time.Millisecond)
	sampler.SetClock(clock.Now)
	sampler.Start(context.Background())
	waitForReads(t, reads, 3)
	summary := sampler.Stop()

	if summary.EnergyJ == nil {
		t.Fatal("energy is nil")
	}
	if math.Abs(*summary.EnergyJ-3000) > 1e-9 {
		t.Fatalf("energy = %v, want 3000", *summary.EnergyJ)
	}
	if summary.PeakPowerW == nil || *summary.PeakPowerW != 200 {
		t.Fatalf("peak power = %v, want 200", summary.PeakPowerW)
	}
	if summary.Notes[noteEnergy] != "" {
		t.Fatalf("unexpected energy note %q", summary.Notes[noteEnergy])
	}
}

func TestSamplerEnergyNeedsTwoSamples(t *testing.T) {
	start := time.Unix(0, 0)
	clock := &fakeClock{times: []time.Time{start}}
	reads := make(chan struct{}, 16)
	reader := &fakeReader{
		samples: []Sample{{GPU: &GPUSample{PowerW: floatPointer(100)}}},
		readCh:  reads,
	}
	sampler := New(reader, time.Millisecond)
	sampler.SetClock(clock.Now)
	sampler.Start(context.Background())
	waitForReads(t, reads, 1)
	summary := sampler.Stop()

	if summary.EnergyJ != nil {
		t.Fatalf("energy = %v, want nil", *summary.EnergyJ)
	}
	if summary.Notes[noteEnergy] == "" {
		t.Fatal("missing energy note")
	}
}

func TestHostReaderPlausible(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skipf("host sampling is not supported on %s", runtime.GOOS)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	reader := HostReader()
	sample, err := reader.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	// On Linux, CPU usage is computed as a delta between /proc/stat readings,
	// which advance in 10 ms ticks; the first read only primes the baseline,
	// so retry with a short wait to let the counters advance.
	for i := 0; i < 10 && sample.CPUPct == nil; i++ {
		select {
		case <-ctx.Done():
			t.Fatalf("waiting for CPU usage sample: %v", ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
		sample, err = reader.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
	}
	if sample.CPUPct == nil {
		t.Fatal("CPU usage is nil")
	}
	if *sample.CPUPct < 0 || *sample.CPUPct > 100 {
		t.Fatalf("CPU usage = %v, want 0..100", *sample.CPUPct)
	}
	if sample.RAMUsedBytes == nil || *sample.RAMUsedBytes <= 0 {
		t.Fatalf("RAM used = %v, want a positive value", sample.RAMUsedBytes)
	}
}
