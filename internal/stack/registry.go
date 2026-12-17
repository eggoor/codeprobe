package stack

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Registry stores stack adapters by canonical stack ID and selector alias.
// Registration never silently replaces an existing registration.
type Registry struct {
	adapters   map[ID]Adapter
	selectors  map[string]ID
	adapterIDs map[string]ID
	aliases    map[ID][]string
}

// NewRegistry returns an empty stack registry.
func NewRegistry() *Registry {
	return &Registry{
		adapters:   make(map[ID]Adapter),
		selectors:  make(map[string]ID),
		adapterIDs: make(map[string]ID),
		aliases:    make(map[ID][]string),
	}
}

// Register adds an adapter under its canonical stack ID and aliases. It
// validates the whole registration before mutating the registry, and rejects
// duplicate canonical IDs, adapter IDs, and aliases deterministically.
func (r *Registry) Register(adapter Adapter) error {
	if r == nil {
		return errors.New("stack registry is nil")
	}
	if adapter == nil {
		return errors.New("stack adapter is required")
	}
	info := adapter.Info()
	if err := validateAdapterInfo(info); err != nil {
		return err
	}
	r.ensureMaps()

	canonical := info.StackID
	canonicalKey := normalizeSelector(string(canonical))
	if _, exists := r.adapters[canonical]; exists {
		return fmt.Errorf("stack %q is already registered", canonical)
	}
	if owner, exists := r.selectors[canonicalKey]; exists {
		return fmt.Errorf("stack selector %q is already registered for stack %q", canonical, owner)
	}
	if owner, exists := r.adapterIDs[info.ID]; exists {
		return fmt.Errorf("adapter ID %q is already registered for stack %q", info.ID, owner)
	}

	seenAliases := make(map[string]struct{}, len(info.Aliases))
	normalizedAliases := make([]string, 0, len(info.Aliases))
	for _, alias := range info.Aliases {
		key := normalizeSelector(alias)
		if key == canonicalKey {
			return fmt.Errorf("stack %q alias %q conflicts with its canonical ID", canonical, alias)
		}
		if _, duplicate := seenAliases[key]; duplicate {
			return fmt.Errorf("stack %q declares duplicate alias %q", canonical, alias)
		}
		if owner, exists := r.selectors[key]; exists {
			return fmt.Errorf("stack selector %q is already registered for stack %q", alias, owner)
		}
		seenAliases[key] = struct{}{}
		normalizedAliases = append(normalizedAliases, key)
	}
	sort.Strings(normalizedAliases)

	r.adapters[canonical] = adapter
	r.selectors[canonicalKey] = canonical
	r.adapterIDs[info.ID] = canonical
	r.aliases[canonical] = normalizedAliases
	for _, alias := range normalizedAliases {
		r.selectors[alias] = canonical
	}
	return nil
}

// Get returns the adapter registered under an exact canonical stack ID.
func (r *Registry) Get(id ID) (Adapter, bool) {
	if r == nil {
		return nil, false
	}
	adapter, ok := r.adapters[id]
	return adapter, ok
}

// Lookup resolves a canonical stack ID or alias case-insensitively.
func (r *Registry) Lookup(selector string) (Adapter, bool) {
	id, ok := r.CanonicalID(selector)
	if !ok {
		return nil, false
	}
	return r.Get(id)
}

// CanonicalID resolves a canonical stack ID or alias to its canonical ID.
func (r *Registry) CanonicalID(selector string) (ID, bool) {
	if r == nil {
		return "", false
	}
	id, ok := r.selectors[normalizeSelector(selector)]
	return id, ok
}

// Aliases returns the sorted normalized aliases registered for a canonical
// stack ID.
func (r *Registry) Aliases(id ID) []string {
	if r == nil {
		return nil
	}
	aliases := r.aliases[id]
	return append([]string(nil), aliases...)
}

// StackIDs returns all registered canonical stack IDs in sorted order.
func (r *Registry) StackIDs() []ID {
	if r == nil {
		return nil
	}
	ids := make([]ID, 0, len(r.adapters))
	for id := range r.adapters {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// List returns all registered adapters ordered by canonical stack ID.
func (r *Registry) List() []Adapter {
	ids := r.StackIDs()
	adapters := make([]Adapter, 0, len(ids))
	for _, id := range ids {
		adapters = append(adapters, r.adapters[id])
	}
	return adapters
}

func (r *Registry) ensureMaps() {
	if r.adapters == nil {
		r.adapters = make(map[ID]Adapter)
	}
	if r.selectors == nil {
		r.selectors = make(map[string]ID)
	}
	if r.adapterIDs == nil {
		r.adapterIDs = make(map[string]ID)
	}
	if r.aliases == nil {
		r.aliases = make(map[ID][]string)
	}
}

func validateAdapterInfo(info AdapterInfo) error {
	if strings.TrimSpace(info.ID) == "" || info.ID != strings.TrimSpace(info.ID) {
		return fmt.Errorf("adapter ID %q is invalid", info.ID)
	}
	if strings.TrimSpace(info.Version) == "" || info.Version != strings.TrimSpace(info.Version) {
		return fmt.Errorf("adapter %q version %q is invalid", info.ID, info.Version)
	}
	if !validCanonicalID(string(info.StackID)) {
		return fmt.Errorf("adapter %q has invalid canonical stack ID %q", info.ID, info.StackID)
	}
	for _, alias := range info.Aliases {
		if !validAlias(alias) {
			return fmt.Errorf("adapter %q has invalid alias %q", info.ID, alias)
		}
	}
	return nil
}

func validCanonicalID(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9':
		case c == '-' || c == '_' || c == '.':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func validAlias(alias string) bool {
	if alias == "" || alias != strings.TrimSpace(alias) {
		return false
	}
	for _, r := range alias {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func normalizeSelector(selector string) string {
	return strings.ToLower(strings.TrimSpace(selector))
}
