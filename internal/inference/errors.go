package inference

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrModelNotFound  = errors.New("model not found")
	ErrUnsupported    = errors.New("operation not supported")
	ErrRateLimited    = errors.New("provider rate limit exceeded")
	ErrUnavailable    = errors.New("provider unavailable")
	ErrInvalidRequest = errors.New("invalid inference request")
	ErrContextLength  = errors.New("context length exceeded")
	ErrAuthentication = errors.New("provider authentication failed")
)

// wrapTransportError classifies a failure from http.Client.Do. Request
// cancellation and deadlines keep their identity and are not reported as
// provider availability failures; everything else is an unavailable provider.
func wrapTransportError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}
