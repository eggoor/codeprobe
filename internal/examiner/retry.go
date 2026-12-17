package examiner

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/eggoor/codeprobe/internal/inference"
	"github.com/eggoor/codeprobe/internal/measurement"
)

// requestErrorClass describes how an inference failure should be handled.
type requestErrorClass int

const (
	requestErrorModel requestErrorClass = iota
	requestErrorFatal
	requestErrorRetryable
)

// classifyRequestError maps an inference failure to its retry policy. Model
// errors are the caller's fault and are reported unchanged, fatal errors mean
// the run cannot continue, and everything else is worth retrying.
func classifyRequestError(err error) requestErrorClass {
	switch {
	case errors.Is(err, inference.ErrContextLength),
		errors.Is(err, context.DeadlineExceeded):
		return requestErrorModel
	case errors.Is(err, inference.ErrAuthentication),
		errors.Is(err, inference.ErrModelNotFound),
		errors.Is(err, inference.ErrInvalidRequest),
		errors.Is(err, inference.ErrUnsupported):
		return requestErrorFatal
	default:
		return requestErrorRetryable
	}
}

// defaultRetryDelays is the backoff schedule used when retryRequest is called
// without an explicit schedule.
var defaultRetryDelays = []time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second}

// infrastructureError reports a request that could not be completed because
// the inference infrastructure kept failing.
type infrastructureError struct {
	Retries int
	Err     error
}

func (e *infrastructureError) Error() string {
	return fmt.Sprintf("inference infrastructure failure after %d retries: %v", e.Retries, e.Err)
}

func (e *infrastructureError) Unwrap() error { return e.Err }

// requestAttempt performs one inference request identified by requestIndex.
type requestAttempt func(requestIndex int) (string, measurement.RequestMetrics, error)

// retryRequest sends an inference request, retrying retryable failures with the
// given delays. A nil delays slice selects defaultRetryDelays; an empty non-nil
// slice disables retries. The metrics of every failed request are returned in
// failed, while final belongs to the last request made.
func retryRequest(ctx context.Context, delays []time.Duration, send requestAttempt) (text string, final measurement.RequestMetrics, failed []measurement.RequestMetrics, err error) {
	if delays == nil {
		delays = defaultRetryDelays
	}
	for index := 0; ; index++ {
		text, final, err = send(index)
		if err == nil {
			return text, final, failed, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return text, final, failed, ctxErr
		}
		switch classifyRequestError(err) {
		case requestErrorModel:
			return text, final, failed, err
		case requestErrorFatal:
			return text, final, failed, &infrastructureError{Retries: len(failed), Err: err}
		}
		if index >= len(delays) {
			return text, final, failed, &infrastructureError{Retries: len(failed), Err: err}
		}
		failed = append(failed, final)
		timer := time.NewTimer(delays[index])
		select {
		case <-ctx.Done():
			timer.Stop()
			return text, final, failed, ctx.Err()
		case <-timer.C:
		}
	}
}
