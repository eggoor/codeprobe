package inference

import "errors"

var (
	ErrModelNotFound  = errors.New("model not found")
	ErrUnsupported    = errors.New("operation not supported")
	ErrRateLimited    = errors.New("provider rate limit exceeded")
	ErrUnavailable    = errors.New("provider unavailable")
	ErrInvalidRequest = errors.New("invalid inference request")
	ErrContextLength  = errors.New("context length exceeded")
	ErrAuthentication = errors.New("provider authentication failed")
)
