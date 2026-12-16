package inference

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestHTTPStatusError(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   error
	}{
		{"bad request", http.StatusBadRequest, ErrInvalidRequest},
		{"unauthorized", http.StatusUnauthorized, ErrAuthentication},
		{"forbidden", http.StatusForbidden, ErrAuthentication},
		{"not found", http.StatusNotFound, ErrModelNotFound},
		{"request timeout", http.StatusRequestTimeout, ErrUnavailable},
		{"rate limited", http.StatusTooManyRequests, ErrRateLimited},
		{"internal server error", http.StatusInternalServerError, ErrUnavailable},
		{"service unavailable", http.StatusServiceUnavailable, ErrUnavailable},
		{"unknown client error", http.StatusConflict, nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := httpStatusError(test.status, "test detail")
			if err == nil {
				t.Fatal("httpStatusError() returned nil")
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Errorf("errors.Is(%v, %v) = false", err, test.want)
			}
			if test.want == nil && errors.Is(err, ErrInvalidRequest) {
				t.Errorf("unclassified status was incorrectly mapped: %v", err)
			}
			if !strings.Contains(err.Error(), "test detail") {
				t.Errorf("error %q does not contain response detail", err)
			}
			if !strings.Contains(err.Error(), http.StatusText(test.status)) &&
				!strings.Contains(err.Error(), "HTTP") {
				t.Errorf("error %q does not contain HTTP status", err)
			}
		})
	}
}

func TestHTTPStatusErrorEmptyDetail(t *testing.T) {
	err := httpStatusError(http.StatusBadGateway, "")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
	if !strings.Contains(err.Error(), "HTTP 502") {
		t.Errorf("error = %q, want HTTP status", err)
	}
}
