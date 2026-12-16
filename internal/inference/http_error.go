package inference

import (
	"fmt"
	"net/http"
	"strings"
)

func httpStatusError(statusCode int, detail string) error {
	detail = strings.TrimSpace(detail)
	message := fmt.Sprintf("HTTP %d", statusCode)
	if detail != "" {
		message += ": " + detail
	}

	lowerDetail := strings.ToLower(detail)
	if statusCode == http.StatusBadRequest &&
		(strings.Contains(lowerDetail, "context length") ||
			strings.Contains(lowerDetail, "context window") ||
			strings.Contains(lowerDetail, "maximum context") ||
			strings.Contains(lowerDetail, "too many tokens")) {
		return fmt.Errorf("%w: %s", ErrContextLength, message)
	}

	var sentinel error
	switch statusCode {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		sentinel = ErrInvalidRequest
	case http.StatusUnauthorized, http.StatusForbidden:
		sentinel = ErrAuthentication
	case http.StatusNotFound:
		sentinel = ErrModelNotFound
	case http.StatusRequestTimeout:
		sentinel = ErrUnavailable
	case http.StatusTooManyRequests:
		sentinel = ErrRateLimited
	default:
		if statusCode >= 500 {
			sentinel = ErrUnavailable
		}
	}

	if sentinel == nil {
		return fmt.Errorf("%s", message)
	}
	return fmt.Errorf("%w: %s", sentinel, message)
}
