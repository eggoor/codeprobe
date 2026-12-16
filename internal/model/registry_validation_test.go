package model

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryRejectsInvalidConfiguredBaseURLs(t *testing.T) {
	for name, baseURL := range map[string]string{
		"query":       "https://example.test/v1?api_key=secret",
		"fragment":    "https://example.test/v1#fragment",
		"credentials": "https://user:pass@example.test/v1",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			modelDir := filepath.Join(root, "models", "test-model")
			if err := os.MkdirAll(modelDir, 0o755); err != nil {
				t.Fatal(err)
			}
			config := `{"name":"test-model","provider":"openai-compatible","model_id":"test-model","base_url":"` + baseURL + `"}`
			if err := os.WriteFile(filepath.Join(modelDir, "model.json"), []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadRegistry(root); err == nil {
				t.Fatalf("LoadRegistry accepted invalid base_url %q", baseURL)
			}
		})
	}
}
