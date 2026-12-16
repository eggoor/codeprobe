package inference

import (
	"fmt"
	"math"
	"strings"
)

// ValidateRequest checks the required fields and generation settings.
func ValidateRequest(request Request) error {
	var problems []string

	if strings.TrimSpace(request.Model) == "" {
		problems = append(problems, "model is required")
	}
	if strings.TrimSpace(request.Prompt) == "" {
		problems = append(problems, "prompt is required")
	}
	if request.MaxTokens < 0 {
		problems = append(problems, "maximum tokens cannot be negative")
	}
	if request.Temperature != nil {
		value := *request.Temperature
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 2 {
			problems = append(problems, "temperature must be finite and between 0 and 2")
		}
	}
	if request.TopP != nil {
		value := *request.TopP
		if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 || value > 1 {
			problems = append(problems, "top_p must be finite and greater than 0 and at most 1")
		}
	}
	if request.TopK != nil && *request.TopK < 0 {
		problems = append(problems, "top_k cannot be negative")
	}

	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrInvalidRequest, strings.Join(problems, "; "))
	}
	return nil
}
