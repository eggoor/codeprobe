package app

import "testing"

func TestParseRole(t *testing.T) {
	tests := []struct {
		input string
		want  Role
	}{
		{input: "enhancer", want: RoleEnhancer},
		{input: "examiner", want: RoleExaminer},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseRole(tt.input)
			if err != nil {
				t.Fatalf("ParseRole() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("ParseRole() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseRoleRejectsInvalidInput(t *testing.T) {
	for _, input := range []string{"", "Enhancer", "unknown"} {
		if _, err := ParseRole(input); err == nil {
			t.Errorf("ParseRole(%q) error = nil, want an error", input)
		}
	}
}
