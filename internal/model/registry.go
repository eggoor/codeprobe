package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Registry struct {
	models map[string]Model
}

func NewRegistry() *Registry {
	return &Registry{models: make(map[string]Model)}
}

func (r *Registry) Register(model Model) error {
	if model.Name == "" {
		return errors.New("model name is required")
	}
	if model.Provider == "" {
		return errors.New("model provider is required")
	}
	if model.ModelID == "" {
		return errors.New("model ID is required")
	}
	if r.models == nil {
		r.models = make(map[string]Model)
	}
	if _, exists := r.models[model.Name]; exists {
		return fmt.Errorf("model %q is already registered", model.Name)
	}
	r.models[model.Name] = model
	return nil
}

func (r *Registry) Get(name string) (Model, bool) {
	model, ok := r.models[name]
	return model, ok
}

// Resolve returns a registered model or a descriptive error.
func (r *Registry) Resolve(name string) (Model, error) {
	if strings.TrimSpace(name) == "" {
		return Model{}, errors.New("model name is required")
	}
	model, ok := r.models[name]
	if !ok {
		names := make([]string, 0, len(r.models))
		for registered := range r.models {
			names = append(names, registered)
		}
		sort.Strings(names)
		return Model{}, fmt.Errorf("model %q is not registered (available: %s)", name, strings.Join(names, ", "))
	}
	return model, nil
}

func (r *Registry) List() []Model {
	models := make([]Model, 0, len(r.models))
	for _, model := range r.models {
		models = append(models, model)
	}
	sort.Slice(models, func(i, j int) bool {
		return models[i].Name < models[j].Name
	})
	return models
}

// LoadRegistry loads models from <root>/models. Every subdirectory is a
// registered model. A model may contain model.json with connection details;
// otherwise its directory name is used as the model ID and the shared
// models/url.txt endpoint is used when present.
func LoadRegistry(root string) (*Registry, error) {
	modelsDir := filepath.Join(root, "models")
	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		return nil, fmt.Errorf("read models directory: %w", err)
	}

	defaultBaseURL, err := readDefaultBaseURL(modelsDir)
	if err != nil {
		return nil, err
	}

	registry := NewRegistry()
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if err := validateModelName(name); err != nil {
			return nil, err
		}

		directory := filepath.Join(modelsDir, name)
		model, err := loadModel(directory, name, defaultBaseURL)
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", name, err)
		}
		if err := registry.Register(model); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

func loadModel(directory, name, defaultBaseURL string) (Model, error) {
	model := Model{
		Name:        name,
		Provider:    "openai-compatible",
		ModelID:     name,
		BaseURL:     defaultBaseURL,
		Directory:   directory,
		APIKeyEnv:   "CODEPROBE_API_KEY",
		StreamUsage: boolPointer(true),
	}
	model.Path = filepath.ToSlash(filepath.Join("models", name))

	configPath := filepath.Join(directory, "model.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return model, nil
		}
		return Model{}, fmt.Errorf("read model.json: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var configured Model
	if err := decoder.Decode(&configured); err != nil {
		return Model{}, fmt.Errorf("decode model.json: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Model{}, errors.New("model.json contains trailing data")
		}
		return Model{}, fmt.Errorf("model.json contains trailing data: %w", err)
	}
	if configured.Name != "" && configured.Name != name {
		return Model{}, fmt.Errorf("model.json name %q does not match directory name %q", configured.Name, name)
	}

	if configured.Provider != "" {
		model.Provider = configured.Provider
	}
	if configured.ModelID != "" {
		model.ModelID = configured.ModelID
	}
	if configured.BaseURL != "" {
		model.BaseURL = configured.BaseURL
	}
	if configured.APIKeyEnv != "" {
		model.APIKeyEnv = configured.APIKeyEnv
	}
	model.Path = configured.Path
	if model.Path == "" {
		model.Path = filepath.ToSlash(filepath.Join("models", name))
	}
	model.Description = configured.Description
	model.License = configured.License
	model.Repository = configured.Repository
	model.Revision = configured.Revision
	model.Quantization = configured.Quantization
	model.Sampling = configured.Sampling
	if configured.StreamUsage != nil {
		model.StreamUsage = configured.StreamUsage
	}

	if strings.TrimSpace(model.Provider) == "" {
		return Model{}, errors.New("provider is required")
	}
	if strings.TrimSpace(model.ModelID) == "" {
		return Model{}, errors.New("model_id is required")
	}
	if model.BaseURL != "" {
		if err := validateBaseURL(model.BaseURL); err != nil {
			return Model{}, err
		}
	}
	if model.APIKeyEnv != "" && !validEnvName(model.APIKeyEnv) {
		return Model{}, fmt.Errorf("invalid api_key_env %q", model.APIKeyEnv)
	}
	return model, nil
}

// APIKey returns the configured API key from the environment. It never reads
// or stores credentials from model.json.
func (m Model) APIKey() string {
	if m.APIKeyEnv == "" {
		return ""
	}
	return os.Getenv(m.APIKeyEnv)
}

func readDefaultBaseURL(modelsDir string) (string, error) {
	path := filepath.Join(modelsDir, "url.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("read models/url.txt: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := validateBaseURL(line); err != nil {
			return "", fmt.Errorf("models/url.txt: %w", err)
		}
		return line, nil
	}
	return "", nil
}

func validateBaseURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("invalid base URL: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("base URL must be an absolute HTTP or HTTPS URL")
	}
	if parsed.User != nil {
		return errors.New("base URL must not contain user information")
	}
	return nil
}

func validateModelName(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("invalid model directory name %q", name)
	}
	if strings.ContainsAny(name, `/\:`) || strings.ContainsRune(name, '\x00') {
		return fmt.Errorf("invalid model directory name %q", name)
	}
	return nil
}

func validEnvName(name string) bool {
	for i, r := range name {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return name != ""
}

func boolPointer(value bool) *bool {
	return &value
}
