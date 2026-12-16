package model

// Model describes a model registered with CodeProbe.
type Model struct {
	Name         string    `json:"name"`
	Provider     string    `json:"provider"`
	ModelID      string    `json:"model_id"`
	Path         string    `json:"path,omitempty"`
	Description  string    `json:"description,omitempty"`
	BaseURL      string    `json:"base_url,omitempty"`
	APIKeyEnv    string    `json:"api_key_env,omitempty"`
	License      string    `json:"license,omitempty"`
	Repository   string    `json:"repository,omitempty"`
	Revision     string    `json:"revision,omitempty"`
	Quantization string    `json:"quantization,omitempty"`
	StreamUsage  *bool     `json:"stream_usage,omitempty"`
	Sampling     *Sampling `json:"sampling,omitempty"`

	// Directory is the model's registration directory. It is not serialized
	// because it is host-specific.
	Directory string `json:"-"`
}

// Sampling holds model-level default generation settings.
type Sampling struct {
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	TopK        *int     `json:"top_k,omitempty"`
	MaxTokens   *int     `json:"max_tokens,omitempty"`
	Seed        *int64   `json:"seed,omitempty"`
	Stop        []string `json:"stop,omitempty"`
}
