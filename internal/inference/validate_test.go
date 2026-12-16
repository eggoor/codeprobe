package inference

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestValidateRequest(t *testing.T) {
	tests := []struct {
		name    string
		request Request
		wantErr bool
	}{
		{
			name: "valid request",
			request: Request{
				Model:     "test-model",
				Prompt:    "Write a function",
				MaxTokens: 100,
			},
		},
		{
			name: "valid zero temperature",
			request: Request{
				Model:       "test-model",
				Prompt:      "Write a function",
				Temperature: floatPointer(0),
			},
		},
		{
			name: "valid maximum temperature",
			request: Request{
				Model:       "test-model",
				Prompt:      "Write a function",
				Temperature: floatPointer(2),
			},
		},
		{
			name: "valid top_p and top_k",
			request: Request{
				Model:  "test-model",
				Prompt: "Write a function",
				TopP:   floatPointer(1),
				TopK:   intPointer(40),
			},
		},
		{
			name:    "missing model",
			request: Request{Prompt: "Write a function"},
			wantErr: true,
		},
		{
			name:    "missing prompt",
			request: Request{Model: "test-model"},
			wantErr: true,
		},
		{
			name: "negative maximum tokens",
			request: Request{
				Model:     "test-model",
				Prompt:    "Write a function",
				MaxTokens: -1,
			},
			wantErr: true,
		},
		{
			name: "negative temperature",
			request: Request{
				Model:       "test-model",
				Prompt:      "Write a function",
				Temperature: floatPointer(-0.1),
			},
			wantErr: true,
		},
		{
			name: "temperature above maximum",
			request: Request{
				Model:       "test-model",
				Prompt:      "Write a function",
				Temperature: floatPointer(2.1),
			},
			wantErr: true,
		},
		{
			name: "NaN temperature",
			request: Request{
				Model:       "test-model",
				Prompt:      "Write a function",
				Temperature: floatPointer(math.NaN()),
			},
			wantErr: true,
		},
		{
			name: "infinite temperature",
			request: Request{
				Model:       "test-model",
				Prompt:      "Write a function",
				Temperature: floatPointer(math.Inf(1)),
			},
			wantErr: true,
		},
		{
			name: "zero top_p",
			request: Request{
				Model:  "test-model",
				Prompt: "Write a function",
				TopP:   floatPointer(0),
			},
			wantErr: true,
		},
		{
			name: "top_p above maximum",
			request: Request{
				Model:  "test-model",
				Prompt: "Write a function",
				TopP:   floatPointer(1.1),
			},
			wantErr: true,
		},
		{
			name: "NaN top_p",
			request: Request{
				Model:  "test-model",
				Prompt: "Write a function",
				TopP:   floatPointer(math.NaN()),
			},
			wantErr: true,
		},
		{
			name: "infinite top_p",
			request: Request{
				Model:  "test-model",
				Prompt: "Write a function",
				TopP:   floatPointer(math.Inf(1)),
			},
			wantErr: true,
		},
		{
			name: "negative top_k",
			request: Request{
				Model:  "test-model",
				Prompt: "Write a function",
				TopK:   intPointer(-1),
			},
			wantErr: true,
		},
		{
			name: "multiple invalid fields",
			request: Request{
				Model:       " ",
				Prompt:      " ",
				MaxTokens:   -1,
				Temperature: floatPointer(3),
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateRequest(test.request)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateRequest() error = %v, wantErr %v", err, test.wantErr)
			}
			if test.wantErr && !errors.Is(err, ErrInvalidRequest) {
				t.Errorf("expected ErrInvalidRequest, got %v", err)
			}
		})
	}
}

func TestValidateRequestErrorDetails(t *testing.T) {
	err := ValidateRequest(Request{
		Model:     " ",
		Prompt:    "",
		MaxTokens: -1,
	})

	if err == nil {
		t.Fatal("expected validation error")
	}

	for _, detail := range []string{
		"model is required",
		"prompt is required",
		"maximum tokens cannot be negative",
	} {
		if !strings.Contains(err.Error(), detail) {
			t.Errorf("error %q does not contain %q", err, detail)
		}
	}
}

func floatPointer(value float64) *float64 {
	return &value
}

func intPointer(value int) *int {
	return &value
}
