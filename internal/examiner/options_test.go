package examiner

import "testing"

func TestOptionsRejectInvalidBaseURLBeforeRunning(t *testing.T) {
	for _, baseURL := range []string{
		"https://user:pass@example.test/v1",
		"https://example.test/v1?api_key=secret",
		"https://example.test/v1#fragment",
		"ftp://example.test/v1",
	} {
		t.Run(baseURL, func(t *testing.T) {
			if _, err := (Options{Root: t.TempDir(), ModelName: "m", BaseURL: baseURL}).withDefaults(); err == nil {
				t.Fatalf("withDefaults accepted invalid base URL %q", baseURL)
			}
			if _, err := (Options{Root: t.TempDir(), ModelName: "m", ExaminerBaseURL: baseURL}).withDefaults(); err == nil {
				t.Fatalf("withDefaults accepted invalid examiner base URL %q", baseURL)
			}
		})
	}
}
