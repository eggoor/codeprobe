package stack

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestDetectDeterministicEvidenceOrdering(t *testing.T) {
	registry := NewRegistry()
	mustRegister(t, registry,
		&fakeAdapter{
			info: AdapterInfo{ID: "adapter-zeta", Version: "1.0.0", StackID: "zeta"},
			detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
				return []Evidence{
					{Path: "z.txt", Kind: "file", Reliable: false},
					{Path: "a.txt", Kind: "file", Reliable: false},
				}, nil
			},
		},
		&fakeAdapter{
			info: AdapterInfo{ID: "adapter-alpha", Version: "1.0.0", StackID: "alpha"},
			detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
				return []Evidence{
					{Path: "b.txt", Kind: "hint", Detail: "two", Reliable: false},
					{Path: "a.txt", Kind: "marker", Detail: "one", Reliable: true},
				}, nil
			},
		},
	)

	project, err := OpenProject(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, err := Detect(context.Background(), registry, project)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Detect(context.Background(), registry, project)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("detection is not deterministic:\nfirst:  %+v\nsecond: %+v", first, second)
	}

	wantEvidence := []Evidence{
		{StackID: "alpha", AdapterID: "adapter-alpha", Kind: "marker", Path: "a.txt", Detail: "one", Reliable: true},
		{StackID: "alpha", AdapterID: "adapter-alpha", Kind: "hint", Path: "b.txt", Detail: "two", Reliable: false},
		{StackID: "zeta", AdapterID: "adapter-zeta", Kind: "file", Path: "a.txt", Reliable: false},
		{StackID: "zeta", AdapterID: "adapter-zeta", Kind: "file", Path: "z.txt", Reliable: false},
	}
	if !reflect.DeepEqual(first.Evidence, wantEvidence) {
		t.Fatalf("evidence = %+v, want %+v", first.Evidence, wantEvidence)
	}
	if !reflect.DeepEqual(first.Candidates, []ID{"alpha"}) {
		t.Fatalf("candidates = %v, want [alpha]", first.Candidates)
	}
	if len(first.Conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %+v", first.Conflicts)
	}
	candidate, ok := first.UnambiguousCandidate()
	if !ok || candidate != "alpha" {
		t.Fatalf("UnambiguousCandidate = (%q, %v), want alpha", candidate, ok)
	}
}

func TestDetectAmbiguousEvidenceRecordsConflict(t *testing.T) {
	t.Run("two reliable stacks", func(t *testing.T) {
		registry := NewRegistry()
		mustRegister(t, registry,
			&fakeAdapter{
				info: AdapterInfo{ID: "adapter-zeta", Version: "1.0.0", StackID: "zeta"},
				detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
					return []Evidence{{Path: "z.marker", Kind: "marker", Reliable: true}}, nil
				},
			},
			&fakeAdapter{
				info: AdapterInfo{ID: "adapter-alpha", Version: "1.0.0", StackID: "alpha"},
				detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
					return []Evidence{{Path: "a.marker", Kind: "marker", Reliable: true}}, nil
				},
			},
		)
		project, err := OpenProject(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		detection, err := Detect(context.Background(), registry, project)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(detection.Candidates, []ID{"alpha", "zeta"}) {
			t.Fatalf("candidates = %v, want [alpha zeta]", detection.Candidates)
		}
		if len(detection.Conflicts) != 1 {
			t.Fatalf("conflicts = %+v, want one", detection.Conflicts)
		}
		conflict := detection.Conflicts[0]
		if conflict.Kind != ConflictAmbiguousEvidence {
			t.Fatalf("conflict kind = %q", conflict.Kind)
		}
		if !reflect.DeepEqual(conflict.Candidates, []ID{"alpha", "zeta"}) {
			t.Fatalf("conflict candidates = %v", conflict.Candidates)
		}
		if len(conflict.Evidence) != 2 {
			t.Fatalf("conflict evidence count = %d, want 2", len(conflict.Evidence))
		}
		if !strings.Contains(conflict.Reason, "alpha") || !strings.Contains(conflict.Reason, "zeta") {
			t.Fatalf("conflict reason = %q", conflict.Reason)
		}
		if _, ok := detection.UnambiguousCandidate(); ok {
			t.Fatal("ambiguous detection must not report an unambiguous candidate")
		}
	})

	t.Run("weak evidence does not conflict", func(t *testing.T) {
		registry := NewRegistry()
		mustRegister(t, registry,
			&fakeAdapter{
				info: AdapterInfo{ID: "adapter-alpha", Version: "1.0.0", StackID: "alpha"},
				detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
					return []Evidence{{Path: "a.marker", Kind: "marker", Reliable: true}}, nil
				},
			},
			&fakeAdapter{
				info: AdapterInfo{ID: "adapter-zeta", Version: "1.0.0", StackID: "zeta"},
				detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
					return []Evidence{{Path: "z.hint", Kind: "hint", Reliable: false}}, nil
				},
			},
		)
		project, err := OpenProject(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		detection, err := Detect(context.Background(), registry, project)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(detection.Candidates, []ID{"alpha"}) {
			t.Fatalf("candidates = %v, want [alpha]", detection.Candidates)
		}
		if len(detection.Conflicts) != 0 {
			t.Fatalf("weak evidence must not create conflicts: %+v", detection.Conflicts)
		}
	})
}

func TestDetectValidatesAdapterEvidence(t *testing.T) {
	tests := []struct {
		name     string
		evidence Evidence
	}{
		{
			name:     "wrong stack ID",
			evidence: Evidence{StackID: "other", Kind: "marker", Reliable: true},
		},
		{
			name:     "missing kind",
			evidence: Evidence{Kind: "", Reliable: true},
		},
		{
			name:     "absolute path",
			evidence: Evidence{Kind: "marker", Path: "/etc/hosts", Reliable: true},
		},
		{
			name:     "traversal path",
			evidence: Evidence{Kind: "marker", Path: "../outside", Reliable: true},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			mustRegister(t, registry, &fakeAdapter{
				info: AdapterInfo{ID: "adapter-alpha", Version: "1.0.0", StackID: "alpha"},
				detectEvidence: func(context.Context, *ProjectContext) ([]Evidence, error) {
					return []Evidence{test.evidence}, nil
				},
			})
			project, err := OpenProject(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Detect(context.Background(), registry, project); err == nil {
				t.Fatal("expected evidence validation error")
			}
		})
	}
}
