package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestModelJSON(t *testing.T) {
	model := Model{
		Name:     "test-model",
		Provider: "ollama",
		ModelID:  "test:latest",
	}

	data, err := json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}

	got := string(data)
	for _, want := range []string{`"name":"test-model"`, `"provider":"ollama"`, `"model_id":"test:latest"`} {
		if !strings.Contains(got, want) {
			t.Errorf("JSON %q does not contain %q", got, want)
		}
	}

	if strings.Contains(got, `"path"`) || strings.Contains(got, `"description"`) {
		t.Errorf("empty optional fields should be omitted: %s", got)
	}
}
