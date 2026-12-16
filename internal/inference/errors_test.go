package inference

import "testing"

func TestInferenceErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"model not found", ErrModelNotFound},
		{"unsupported operation", ErrUnsupported},
		{"rate limited", ErrRateLimited},
		{"provider unavailable", ErrUnavailable},
		{"invalid request", ErrInvalidRequest},
		{"context length", ErrContextLength},
	}

	seen := make(map[string]bool)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.err == nil {
				t.Fatal("expected non-nil error")
			}
			if seen[test.err.Error()] {
				t.Errorf("duplicate error message: %q", test.err)
			}
			seen[test.err.Error()] = true
		})
	}
}
