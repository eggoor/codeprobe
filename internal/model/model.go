package model

// Model describes a model registered with CodeProbe.
type Model struct {
	Name        string `json:"name"`
	Provider    string `json:"provider"`
	ModelID     string `json:"model_id"`
	Path        string `json:"path,omitempty"`
	Description string `json:"description,omitempty"`
}
