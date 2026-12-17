package stack

// EvidenceKind values used by the core resolver. Adapters may define their own
// additional kind strings for their stack-specific observations.
const (
	EvidenceKindExplicitSelector = "explicit_selector"
	EvidenceKindDefaultPolicy    = "default_policy"
)

// Evidence is one serializable observation supporting or opposing a stack.
// Reliable marks evidence strong enough to select a stack; weak evidence is
// preserved for diagnostics but never selects a stack on its own.
type Evidence struct {
	StackID   ID     `json:"stack_id"`
	AdapterID string `json:"adapter_id,omitempty"`
	Kind      string `json:"kind"`
	Path      string `json:"path,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Reliable  bool   `json:"reliable"`
}

// ConflictKind identifies why detection evidence could not be used to select a
// stack unambiguously.
type ConflictKind string

const (
	ConflictAmbiguousEvidence ConflictKind = "ambiguous_evidence"
	ConflictExcludedContext   ConflictKind = "excluded_context"
)

// Conflict records ambiguous or conflicting detection evidence instead of
// silently guessing a stack.
type Conflict struct {
	Kind       ConflictKind `json:"kind"`
	Reason     string       `json:"reason"`
	Candidates []ID         `json:"candidates,omitempty"`
	Evidence   []Evidence   `json:"evidence,omitempty"`
}
