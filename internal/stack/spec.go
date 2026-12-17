// Package stack defines CodeProbe's language-neutral stack contracts,
// deterministic project detection, and stack resolution policy.
//
// The package is independent of execution backends, task schemas, the
// Examiner, and scoring. It defines contracts only; concrete language
// adapters live in their own packages and register themselves with a Registry.
package stack

import (
	"errors"
	"fmt"
	"strings"
)

// ID is the canonical identifier of a project stack.
type ID string

const (
	// IDCSharpDotNet identifies the default C# on .NET stack. Task profiles
	// refer to this value as the plain string "csharp-dotnet" without importing
	// this package.
	IDCSharpDotNet ID = "csharp-dotnet"
)

// DefaultStackID is the canonical stack selected by the default policy when
// neither an explicit selector nor reliable implicit project evidence exists.
const DefaultStackID = IDCSharpDotNet

// SelectionSource records why a stack was selected.
type SelectionSource string

const (
	SourceExplicit SelectionSource = "explicit"
	SourceInferred SelectionSource = "inferred"
	SourceDefault  SelectionSource = "default"
)

// Valid reports whether the selection source is one of the defined values.
func (s SelectionSource) Valid() bool {
	switch s {
	case SourceExplicit, SourceInferred, SourceDefault:
		return true
	default:
		return false
	}
}

// Request is a stack selection request handed to an adapter.
type Request struct {
	// StackID is the canonical stack identifier once known.
	StackID ID `json:"stack_id,omitempty"`
	// Selector is the original selector text supplied by the user.
	Selector string `json:"selector,omitempty"`
	// Constraints are optional component constraints interpreted by the
	// adapter for its own stack (for example a toolchain channel).
	Constraints map[string]string `json:"constraints,omitempty"`
	// Source records why the request was made. Adapters may use it to select
	// default-policy behavior when the source is SourceDefault.
	Source SelectionSource `json:"source,omitempty"`
}

// AdapterIdentity identifies the adapter implementation that resolved a stack.
type AdapterIdentity struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// Language describes the selected language and its resolved version or
// standard.
type Language struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// Component describes a runtime or framework selection where applicable.
type Component struct {
	Name       string `json:"name"`
	Version    string `json:"version,omitempty"`
	Constraint string `json:"constraint,omitempty"`
}

// ToolchainVersion describes one toolchain component, its requested constraint,
// and the resolved version, if known.
type ToolchainVersion struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint,omitempty"`
	Resolved   string `json:"resolved,omitempty"`
}

// Spec is the language-neutral description of a concrete stack. It contains
// only cross-stack concepts; language-specific details belong in adapter
// capabilities or in the values stored in these fields.
type Spec struct {
	ID          ID                 `json:"id"`
	DisplayName string             `json:"display_name"`
	Language    Language           `json:"language"`
	Runtime     *Component         `json:"runtime,omitempty"`
	Framework   *Component         `json:"framework,omitempty"`
	Toolchain   []ToolchainVersion `json:"toolchain,omitempty"`
}

// Validate checks the required language-neutral fields of a stack spec.
func (s Spec) Validate() error {
	if !validCanonicalID(string(s.ID)) {
		return fmt.Errorf("invalid or missing stack ID %q", s.ID)
	}
	if strings.TrimSpace(s.DisplayName) == "" {
		return errors.New("display name is required")
	}
	if strings.TrimSpace(s.Language.Name) == "" {
		return errors.New("language name is required")
	}
	if s.Runtime != nil && strings.TrimSpace(s.Runtime.Name) == "" {
		return errors.New("runtime name is required")
	}
	if s.Framework != nil && strings.TrimSpace(s.Framework.Name) == "" {
		return errors.New("framework name is required")
	}
	for i, item := range s.Toolchain {
		if strings.TrimSpace(item.Name) == "" {
			return fmt.Errorf("toolchain entry %d name is required", i)
		}
	}
	return nil
}

// Resolved is a selected stack together with its provenance.
type Resolved struct {
	Spec      Spec            `json:"spec"`
	Adapter   AdapterIdentity `json:"adapter"`
	Source    SelectionSource `json:"source"`
	Evidence  []Evidence      `json:"evidence,omitempty"`
	Conflicts []Conflict      `json:"conflicts,omitempty"`
}
