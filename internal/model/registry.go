package model

import (
	"errors"
	"fmt"
	"sort"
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
