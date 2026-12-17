package examiner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/measurement"
)

func testMetrics(index int) measurement.RequestMetrics {
	return measurement.RequestMetrics{RequestIndex: index}
}

func TestClassifyRequestError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want requestErrorClass
	}{
		{"context length", fmt.Errorf("send: %w", inference.ErrContextLength), requestErrorModel},
		{"deadline exceeded", fmt.Errorf("request: %w", context.DeadlineExceeded), requestErrorModel},
		{"unavailable and deadline", fmt.Errorf("%w: %w", inference.ErrUnavailable, context.DeadlineExceeded), requestErrorModel},
		{"authentication", inference.ErrAuthentication, requestErrorFatal},
		{"wrapped model not found", fmt.Errorf("lookup: %w", inference.ErrModelNotFound), requestErrorFatal},
		{"invalid request", inference.ErrInvalidRequest, requestErrorFatal},
		{"wrapped unsupported", fmt.Errorf("feature: %w", inference.ErrUnsupported), requestErrorFatal},
		{"rate limited", inference.ErrRateLimited, requestErrorRetryable},
		{"wrapped unavailable", fmt.Errorf("transport: %w", inference.ErrUnavailable), requestErrorRetryable},
		{"broken stream", errors.New("stream ended before completion message"), requestErrorRetryable},
		{"undecodable response", errors.New("decode response: unexpected end of JSON input"), requestErrorRetryable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyRequestError(tc.err); got != tc.want {
				t.Fatalf("classifyRequestError(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

func TestDefaultRetryDelays(t *testing.T) {
	want := []time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second}
	if !slices.Equal(defaultRetryDelays, want) {
		t.Fatalf("defaultRetryDelays = %v, want %v", defaultRetryDelays, want)
	}
}

func TestInfrastructureError(t *testing.T) {
	cause := fmt.Errorf("provider down: %w", inference.ErrUnavailable)
	err := &infrastructureError{Retries: 2, Err: cause}
	message := err.Error()
	for _, want := range []string{"inference infrastructure failure", "2", cause.Error()} {
		if !strings.Contains(message, want) {
			t.Fatalf("Error() = %q, want it to contain %q", message, want)
		}
	}
	if !errors.Is(err, inference.ErrUnavailable) {
		t.Fatalf("errors.Is(%v, ErrUnavailable) = false, want true", err)
	}
}

func TestRetryRequestSucceedsFirstTime(t *testing.T) {
	calls := 0
	text, final, failed, err := retryRequest(context.Background(), nil, func(index int) (string, measurement.RequestMetrics, error) {
		calls++
		return "answer", testMetrics(index), nil
	})
	if err != nil {
		t.Fatalf("retryRequest() error = %v, want nil", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if text != "answer" {
		t.Fatalf("text = %q, want %q", text, "answer")
	}
	if final.RequestIndex != 0 {
		t.Fatalf("final.RequestIndex = %d, want 0", final.RequestIndex)
	}
	if len(failed) != 0 {
		t.Fatalf("len(failed) = %d, want 0", len(failed))
	}
}

func TestRetryRequestSucceedsAfterTwoFailures(t *testing.T) {
	delays := []time.Duration{0, 0}
	var indices []int
	text, final, failed, err := retryRequest(context.Background(), delays, func(index int) (string, measurement.RequestMetrics, error) {
		indices = append(indices, index)
		if index < 2 {
			return "", testMetrics(index), fmt.Errorf("transient: %w", inference.ErrUnavailable)
		}
		return "answer", testMetrics(index), nil
	})
	if err != nil {
		t.Fatalf("retryRequest() error = %v, want nil", err)
	}
	if !slices.Equal(indices, []int{0, 1, 2}) {
		t.Fatalf("indices = %v, want [0 1 2]", indices)
	}
	if text != "answer" {
		t.Fatalf("text = %q, want %q", text, "answer")
	}
	if len(failed) != 2 {
		t.Fatalf("len(failed) = %d, want 2", len(failed))
	}
	for i, metrics := range failed {
		if metrics.RequestIndex != i {
			t.Fatalf("failed[%d].RequestIndex = %d, want %d", i, metrics.RequestIndex, i)
		}
	}
	if final.RequestIndex != 2 {
		t.Fatalf("final.RequestIndex = %d, want 2", final.RequestIndex)
	}
}

func TestRetryRequestExhaustsRetries(t *testing.T) {
	delays := []time.Duration{0, 0}
	sentinel := fmt.Errorf("provider down: %w", inference.ErrUnavailable)
	calls := 0
	_, final, failed, err := retryRequest(context.Background(), delays, func(index int) (string, measurement.RequestMetrics, error) {
		calls++
		return "", testMetrics(index), sentinel
	})
	if calls != 1+len(delays) {
		t.Fatalf("calls = %d, want %d", calls, 1+len(delays))
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is(err, sentinel) = false for %v", err)
	}
	var infra *infrastructureError
	if !errors.As(err, &infra) {
		t.Fatalf("errors.As(err, *infrastructureError) = false for %v", err)
	}
	if infra.Retries != len(delays) {
		t.Fatalf("infra.Retries = %d, want %d", infra.Retries, len(delays))
	}
	if len(failed) != len(delays) {
		t.Fatalf("len(failed) = %d, want %d", len(failed), len(delays))
	}
	if final.RequestIndex != len(delays) {
		t.Fatalf("final.RequestIndex = %d, want %d", final.RequestIndex, len(delays))
	}
}

func TestRetryRequestEmptyDelaysDisablesRetries(t *testing.T) {
	calls := 0
	sentinel := fmt.Errorf("provider down: %w", inference.ErrUnavailable)
	_, final, failed, err := retryRequest(context.Background(), []time.Duration{}, func(index int) (string, measurement.RequestMetrics, error) {
		calls++
		return "", testMetrics(index), sentinel
	})
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	var infra *infrastructureError
	if !errors.As(err, &infra) {
		t.Fatalf("errors.As(err, *infrastructureError) = false for %v", err)
	}
	if infra.Retries != 0 {
		t.Fatalf("infra.Retries = %d, want 0", infra.Retries)
	}
	if len(failed) != 0 {
		t.Fatalf("len(failed) = %d, want 0", len(failed))
	}
	if final.RequestIndex != 0 {
		t.Fatalf("final.RequestIndex = %d, want 0", final.RequestIndex)
	}
}

func TestRetryRequestFatalErrorMakesOneCall(t *testing.T) {
	delays := []time.Duration{0, 0}
	calls := 0
	_, final, failed, err := retryRequest(context.Background(), delays, func(index int) (string, measurement.RequestMetrics, error) {
		calls++
		return "", testMetrics(index), fmt.Errorf("auth: %w", inference.ErrAuthentication)
	})
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if !errors.Is(err, inference.ErrAuthentication) {
		t.Fatalf("errors.Is(err, ErrAuthentication) = false for %v", err)
	}
	var infra *infrastructureError
	if !errors.As(err, &infra) {
		t.Fatalf("errors.As(err, *infrastructureError) = false for %v", err)
	}
	if infra.Retries != 0 {
		t.Fatalf("infra.Retries = %d, want 0", infra.Retries)
	}
	if len(failed) != 0 {
		t.Fatalf("len(failed) = %d, want 0", len(failed))
	}
	if final.RequestIndex != 0 {
		t.Fatalf("final.RequestIndex = %d, want 0", final.RequestIndex)
	}
}

func TestRetryRequestModelErrorReturnedUnchanged(t *testing.T) {
	modelErr := fmt.Errorf("context window: %w", inference.ErrContextLength)
	calls := 0
	_, final, failed, err := retryRequest(context.Background(), []time.Duration{0, 0}, func(index int) (string, measurement.RequestMetrics, error) {
		calls++
		return "", testMetrics(index), modelErr
	})
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if err != modelErr {
		t.Fatalf("retryRequest() error = %v, want original %v", err, modelErr)
	}
	if len(failed) != 0 {
		t.Fatalf("len(failed) = %d, want 0", len(failed))
	}
	if final.RequestIndex != 0 {
		t.Fatalf("final.RequestIndex = %d, want 0", final.RequestIndex)
	}
}

func TestRetryRequestCancelledDuringDelay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(10*time.Millisecond, cancel)

	calls := 0
	start := time.Now()
	_, final, failed, err := retryRequest(ctx, []time.Duration{time.Hour}, func(index int) (string, measurement.RequestMetrics, error) {
		calls++
		return "", testMetrics(index), fmt.Errorf("down: %w", inference.ErrUnavailable)
	})
	elapsed := time.Since(start)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("retryRequest() error = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if len(failed) != 1 {
		t.Fatalf("len(failed) = %d, want 1", len(failed))
	}
	if failed[0].RequestIndex != 0 {
		t.Fatalf("failed[0].RequestIndex = %d, want 0", failed[0].RequestIndex)
	}
	if final.RequestIndex != 0 {
		t.Fatalf("final.RequestIndex = %d, want 0", final.RequestIndex)
	}
	if elapsed > time.Second {
		t.Fatalf("retryRequest() took %v, want prompt cancellation", elapsed)
	}
}
