package stack

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Detection is the result of deterministic evidence collection across all
// registered adapters.
type Detection struct {
	Evidence   []Evidence `json:"evidence,omitempty"`
	Candidates []ID       `json:"candidates,omitempty"`
	Conflicts  []Conflict `json:"conflicts,omitempty"`
}

// UnambiguousCandidate returns the single reliable candidate, if exactly one
// stack is supported by reliable evidence.
func (d Detection) UnambiguousCandidate() (ID, bool) {
	if len(d.Candidates) != 1 {
		return "", false
	}
	return d.Candidates[0], true
}

// Detect collects project evidence from every registered adapter in canonical
// stack-ID order. Evidence is normalized and sorted deterministically. Reliable
// evidence for more than one stack produces a conflict record and no guess.
func Detect(ctx context.Context, registry *Registry, project *ProjectContext) (Detection, error) {
	if registry == nil {
		return Detection{}, errors.New("stack registry is required")
	}
	if project == nil {
		return Detection{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var evidence []Evidence
	for _, adapter := range registry.List() {
		if err := ctx.Err(); err != nil {
			return Detection{}, err
		}
		info := adapter.Info()
		collected, err := adapter.Detect(ctx, project)
		if err != nil {
			return Detection{}, fmt.Errorf("detect stack %q: %w", info.StackID, err)
		}
		for _, item := range collected {
			if item.StackID == "" {
				item.StackID = info.StackID
			}
			if item.StackID != info.StackID {
				return Detection{}, fmt.Errorf(
					"adapter %q reported evidence for stack %q, want %q",
					info.ID, item.StackID, info.StackID,
				)
			}
			if item.AdapterID == "" {
				item.AdapterID = info.ID
			}
			if strings.TrimSpace(item.Kind) == "" {
				return Detection{}, fmt.Errorf("adapter %q reported evidence without kind", info.ID)
			}
			if item.Path != "" {
				clean, err := cleanProjectPath(item.Path)
				if err != nil {
					return Detection{}, fmt.Errorf("adapter %q reported invalid evidence path: %w", info.ID, err)
				}
				item.Path = clean
			}
			evidence = append(evidence, item)
		}
	}

	return summarizeDetection(evidence), nil
}

func summarizeDetection(evidence []Evidence) Detection {
	sortEvidence(evidence)
	seen := make(map[ID]struct{})
	var candidates []ID
	var reliable []Evidence
	for _, item := range evidence {
		if !item.Reliable {
			continue
		}
		reliable = append(reliable, item)
		if _, ok := seen[item.StackID]; !ok {
			seen[item.StackID] = struct{}{}
			candidates = append(candidates, item.StackID)
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i] < candidates[j] })

	result := Detection{
		Evidence:   cloneEvidence(evidence),
		Candidates: candidates,
	}
	if len(candidates) > 1 {
		names := make([]string, len(candidates))
		for i, id := range candidates {
			names[i] = string(id)
		}
		result.Conflicts = []Conflict{{
			Kind:       ConflictAmbiguousEvidence,
			Reason:     "reliable evidence supports multiple stacks: " + strings.Join(names, ", "),
			Candidates: append([]ID(nil), candidates...),
			Evidence:   cloneEvidence(reliable),
		}}
	}
	return result
}

func sortEvidence(evidence []Evidence) {
	sort.Slice(evidence, func(i, j int) bool {
		a, b := evidence[i], evidence[j]
		if a.StackID != b.StackID {
			return a.StackID < b.StackID
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Detail != b.Detail {
			return a.Detail < b.Detail
		}
		if a.AdapterID != b.AdapterID {
			return a.AdapterID < b.AdapterID
		}
		return !a.Reliable && b.Reliable
	})
}

func cloneEvidence(evidence []Evidence) []Evidence {
	if len(evidence) == 0 {
		return nil
	}
	return append([]Evidence(nil), evidence...)
}
