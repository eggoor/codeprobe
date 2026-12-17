package stack

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
	// ErrUnsupportedSelector marks an explicit selector that no registered
	// adapter accepts.
	ErrUnsupportedSelector = errors.New("unsupported stack selector")
	// ErrAmbiguousSelector marks an explicit selector accepted by more than one
	// adapter.
	ErrAmbiguousSelector = errors.New("ambiguous stack selector")
	// ErrAmbiguousStack marks project evidence that reliably supports more than
	// one stack.
	ErrAmbiguousStack = errors.New("ambiguous stack selection")
)

// UnsupportedSelectorError reports an explicit selector with no registered
// adapter.
type UnsupportedSelectorError struct {
	Selector  string
	Available []ID
}

func (e *UnsupportedSelectorError) Error() string {
	available := "none"
	if len(e.Available) > 0 {
		available = joinIDs(e.Available)
	}
	return fmt.Sprintf("unsupported stack selector %q (available stacks: %s)", e.Selector, available)
}

// Unwrap allows errors.Is(err, ErrUnsupportedSelector).
func (e *UnsupportedSelectorError) Unwrap() error { return ErrUnsupportedSelector }

// AmbiguousSelectorError reports an explicit selector claimed by multiple
// adapters.
type AmbiguousSelectorError struct {
	Selector   string
	Candidates []ID
}

func (e *AmbiguousSelectorError) Error() string {
	return fmt.Sprintf("stack selector %q is ambiguous between: %s", e.Selector, joinIDs(e.Candidates))
}

// Unwrap allows errors.Is(err, ErrAmbiguousSelector).
func (e *AmbiguousSelectorError) Unwrap() error { return ErrAmbiguousSelector }

// AmbiguousEvidenceError reports reliable project evidence for multiple stacks.
// The returned Resolved value still carries the recorded evidence and conflict.
type AmbiguousEvidenceError struct {
	Candidates []ID
	Conflicts  []Conflict
}

func (e *AmbiguousEvidenceError) Error() string {
	return fmt.Sprintf("ambiguous stack detection evidence for: %s", joinIDs(e.Candidates))
}

// Unwrap allows errors.Is(err, ErrAmbiguousStack).
func (e *AmbiguousEvidenceError) Unwrap() error { return ErrAmbiguousStack }

// DefaultPolicy supplies the stack selection request used when neither an
// explicit selector nor reliable implicit project evidence determines a stack.
type DefaultPolicy interface {
	DefaultRequest(ctx context.Context) (Request, error)
}

// CSharpDefaultPolicy is the built-in default policy: C# on the latest stable
// .NET LTS SDK. It intentionally carries no target framework or SDK version;
// the C# adapter's Resolve implementation is responsible for selecting the
// latest stable C# language version supported by the latest stable .NET LTS
// SDK when Request.Source is SourceDefault.
type CSharpDefaultPolicy struct{}

// DefaultRequest returns the language-neutral default C#/.NET selection request.
func (CSharpDefaultPolicy) DefaultRequest(context.Context) (Request, error) {
	return Request{StackID: IDCSharpDotNet, Source: SourceDefault}, nil
}

// Resolver applies precedence explicit > reliable implicit > default.
type Resolver struct {
	registry      *Registry
	defaultPolicy DefaultPolicy
}

// NewResolver creates a resolver over a registry and default policy. A nil
// policy selects CSharpDefaultPolicy.
func NewResolver(registry *Registry, policy DefaultPolicy) (*Resolver, error) {
	if registry == nil {
		return nil, errors.New("stack registry is required")
	}
	if policy == nil {
		policy = CSharpDefaultPolicy{}
	}
	return &Resolver{registry: registry, defaultPolicy: policy}, nil
}

// ResolveOptions configures one resolution.
type ResolveOptions struct {
	// Selector is an optional explicit user selector.
	Selector string `json:"selector,omitempty"`
	// ProjectDir is an explicitly supplied target project directory. Empty
	// means no implicit project inspection; the working directory is never
	// substituted.
	ProjectDir string `json:"project_dir,omitempty"`
	// Project may be provided instead of ProjectDir when the caller already
	// opened a bounded ProjectContext. It is mutually exclusive with ProjectDir.
	Project *ProjectContext `json:"-"`
}

// Resolve selects a stack using the precedence explicit selector, reliable
// unambiguous project evidence, then the configured default policy. Ambiguous
// evidence returns AmbiguousEvidenceError together with the recorded conflicts.
func (r *Resolver) Resolve(ctx context.Context, options ResolveOptions) (Resolved, error) {
	if r == nil || r.registry == nil {
		return Resolved{}, errors.New("stack resolver is not configured")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	selector := strings.TrimSpace(options.Selector)
	if selector != "" {
		return r.resolveExplicit(ctx, selector)
	}

	if options.Project != nil && strings.TrimSpace(options.ProjectDir) != "" {
		return Resolved{}, errors.New("project context and project directory are mutually exclusive")
	}

	var project *ProjectContext
	var excluded *Conflict
	switch {
	case options.Project != nil:
		project = options.Project
	case strings.TrimSpace(options.ProjectDir) != "":
		opened, err := OpenProject(options.ProjectDir)
		if err != nil {
			if errors.Is(err, ErrCodeProbeRepository) {
				excluded = &Conflict{
					Kind:   ConflictExcludedContext,
					Reason: err.Error(),
				}
			} else {
				return Resolved{}, err
			}
		} else {
			project = opened
		}
	}

	detection := Detection{}
	if project != nil {
		var err error
		detection, err = Detect(ctx, r.registry, project)
		if err != nil {
			return Resolved{}, err
		}
		if len(detection.Candidates) > 1 {
			conflicts := cloneConflicts(detection.Conflicts)
			errorConflicts := cloneConflicts(conflicts)
			return Resolved{
				Evidence:  cloneEvidence(detection.Evidence),
				Conflicts: conflicts,
			}, &AmbiguousEvidenceError{
				Candidates: append([]ID(nil), detection.Candidates...),
				Conflicts:  errorConflicts,
			}
		}
		if candidate, ok := detection.UnambiguousCandidate(); ok {
			adapter, found := r.registry.Get(candidate)
			if !found {
				return Resolved{}, fmt.Errorf("detected stack %q is not registered", candidate)
			}
			supporting := evidenceForStack(detection.Evidence, candidate)
			request := Request{StackID: candidate, Source: SourceInferred}
			resolved, err := r.resolveWithAdapter(ctx, adapter, request, project, supporting)
			if err != nil {
				return Resolved{}, err
			}
			resolved.Source = SourceInferred
			resolved.Conflicts = cloneConflicts(detection.Conflicts)
			if excluded != nil {
				resolved.Conflicts = append(resolved.Conflicts, *excluded)
			}
			return resolved, nil
		}
	}

	return r.resolveDefault(ctx, project, detection, excluded)
}

func (r *Resolver) resolveExplicit(ctx context.Context, selector string) (Resolved, error) {
	adapter, request, err := r.parseExplicitSelector(selector)
	if err != nil {
		return Resolved{}, err
	}
	info := adapter.Info()
	evidence := []Evidence{{
		StackID:   request.StackID,
		AdapterID: info.ID,
		Kind:      EvidenceKindExplicitSelector,
		Detail:    selector,
		Reliable:  true,
	}}
	resolved, err := r.resolveWithAdapter(ctx, adapter, request, nil, evidence)
	if err != nil {
		return Resolved{}, err
	}
	resolved.Source = SourceExplicit
	return resolved, nil
}

func (r *Resolver) parseExplicitSelector(selector string) (Adapter, Request, error) {
	if adapter, ok := r.registry.Lookup(selector); ok {
		request, handled, err := adapter.ParseSelector(selector)
		if err != nil {
			return nil, Request{}, fmt.Errorf("invalid stack selector %q: %w", selector, err)
		}
		if !handled {
			return nil, Request{}, &UnsupportedSelectorError{
				Selector:  selector,
				Available: r.registry.StackIDs(),
			}
		}
		return r.finishExplicitRequest(adapter, selector, request)
	}

	type match struct {
		adapter Adapter
		request Request
	}
	var matches []match
	for _, adapter := range r.registry.List() {
		request, handled, err := adapter.ParseSelector(selector)
		if err != nil {
			return nil, Request{}, fmt.Errorf("invalid stack selector %q: %w", selector, err)
		}
		if handled {
			matches = append(matches, match{adapter: adapter, request: request})
		}
	}
	switch len(matches) {
	case 0:
		return nil, Request{}, &UnsupportedSelectorError{
			Selector:  selector,
			Available: r.registry.StackIDs(),
		}
	case 1:
		return r.finishExplicitRequest(matches[0].adapter, selector, matches[0].request)
	default:
		candidates := make([]ID, len(matches))
		for i, item := range matches {
			candidates[i] = item.adapter.Info().StackID
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i] < candidates[j] })
		return nil, Request{}, &AmbiguousSelectorError{Selector: selector, Candidates: candidates}
	}
}

func (r *Resolver) finishExplicitRequest(adapter Adapter, selector string, request Request) (Adapter, Request, error) {
	info := adapter.Info()
	if request.StackID == "" {
		request.StackID = info.StackID
	}
	if request.StackID != info.StackID {
		canonical, ok := r.registry.CanonicalID(string(request.StackID))
		if !ok || canonical != info.StackID {
			return nil, Request{}, fmt.Errorf(
				"adapter %q parsed selector %q for stack %q, want canonical %q",
				info.ID, selector, request.StackID, info.StackID,
			)
		}
		request.StackID = canonical
	}
	request.Selector = selector
	request.Source = SourceExplicit
	return adapter, request, nil
}

func (r *Resolver) resolveDefault(ctx context.Context, project *ProjectContext, detection Detection, excluded *Conflict) (Resolved, error) {
	policy := r.defaultPolicy
	if policy == nil {
		policy = CSharpDefaultPolicy{}
	}
	request, err := policy.DefaultRequest(ctx)
	if err != nil {
		return Resolved{}, fmt.Errorf("default stack policy: %w", err)
	}
	if strings.TrimSpace(string(request.StackID)) == "" {
		return Resolved{}, errors.New("default stack policy returned a request without a stack ID")
	}
	canonical, ok := r.registry.CanonicalID(string(request.StackID))
	if !ok {
		ids := r.registry.StackIDs()
		if len(ids) == 0 {
			return Resolved{}, fmt.Errorf("default stack %q is not registered", request.StackID)
		}
		return Resolved{}, fmt.Errorf("default stack %q is not registered (available: %s)", request.StackID, joinIDs(ids))
	}
	request.StackID = canonical
	request.Source = SourceDefault

	adapter, ok := r.registry.Get(canonical)
	if !ok {
		return Resolved{}, fmt.Errorf("default stack %q is not registered", canonical)
	}
	info := adapter.Info()
	evidence := make([]Evidence, 0, len(detection.Evidence)+1)
	evidence = append(evidence, detection.Evidence...)
	evidence = append(evidence, Evidence{
		StackID:   canonical,
		AdapterID: info.ID,
		Kind:      EvidenceKindDefaultPolicy,
		Detail:    "configured default policy",
		Reliable:  true,
	})
	sortEvidence(evidence)

	resolved, err := r.resolveWithAdapter(ctx, adapter, request, project, evidence)
	if err != nil {
		return Resolved{}, err
	}
	resolved.Source = SourceDefault
	resolved.Conflicts = cloneConflicts(detection.Conflicts)
	if excluded != nil {
		resolved.Conflicts = append(resolved.Conflicts, *excluded)
	}
	return resolved, nil
}

func (r *Resolver) resolveWithAdapter(ctx context.Context, adapter Adapter, request Request, project *ProjectContext, evidence []Evidence) (Resolved, error) {
	info := adapter.Info()
	spec, err := adapter.Resolve(ctx, ResolveInput{
		Request:  request,
		Project:  project,
		Evidence: cloneEvidence(evidence),
	})
	if err != nil {
		return Resolved{}, fmt.Errorf("resolve stack %q: %w", info.StackID, err)
	}
	if err := spec.Validate(); err != nil {
		return Resolved{}, fmt.Errorf("adapter %q returned invalid stack specification: %w", info.ID, err)
	}
	if spec.ID != info.StackID {
		return Resolved{}, fmt.Errorf(
			"adapter %q resolved stack ID %q, want canonical %q",
			info.ID, spec.ID, info.StackID,
		)
	}
	return Resolved{
		Spec:     spec,
		Adapter:  AdapterIdentity{ID: info.ID, Version: info.Version},
		Source:   request.Source,
		Evidence: cloneEvidence(evidence),
	}, nil
}

func evidenceForStack(evidence []Evidence, id ID) []Evidence {
	var matching []Evidence
	for _, item := range evidence {
		if item.StackID == id {
			matching = append(matching, item)
		}
	}
	sortEvidence(matching)
	return matching
}

func cloneConflicts(conflicts []Conflict) []Conflict {
	if len(conflicts) == 0 {
		return nil
	}
	cloned := make([]Conflict, len(conflicts))
	for i, conflict := range conflicts {
		cloned[i] = Conflict{
			Kind:       conflict.Kind,
			Reason:     conflict.Reason,
			Candidates: append([]ID(nil), conflict.Candidates...),
			Evidence:   cloneEvidence(conflict.Evidence),
		}
	}
	return cloned
}

func joinIDs(ids []ID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = string(id)
	}
	return strings.Join(names, ", ")
}
