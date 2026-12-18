package examiner

import (
	"testing"

	"github.com/eggoor/codeprobe/internal/execution"
	"github.com/eggoor/codeprobe/internal/task"
)

func TestEvaluateCheckNormalizesOutput(t *testing.T) {
	check := task.Check{Name: "text", Type: task.CheckStdoutEquals, Value: "hello\nworld\n"}
	result := execution.Result{Stdout: "hello\r\nworld\r\n\r\n", ExitCode: 0}
	outcome := EvaluateCheck(check, t.TempDir(), result)
	if !outcome.Passed {
		t.Fatalf("outcome = %+v, want passed", outcome)
	}
}

func TestEvaluateCheckStdoutExact(t *testing.T) {
	tests := []struct {
		name string
		want string
		got  string
		pass bool
	}{
		{"final newline", "Hello, World!\n", "Hello, World!\n", true},
		{"missing final newline", "Hello, World!\n", "Hello, World!", false},
		{"extra final newline", "Hello, World!\n", "Hello, World!\n\n", false},
		{"CRLF normalization", "Hello, World!\n", "Hello, World!\r\n", true},
		{"extra spaces", "Hello, World!\n", "Hello, World! \n", false},
		{"empty output", "", "", true},
		{"unexpected output", "", "unexpected", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check := task.Check{
				Name:  "exact",
				Type:  task.CheckStdoutExact,
				Value: tt.want,
			}
			result := execution.Result{Stdout: tt.got}
			outcome := EvaluateCheck(check, t.TempDir(), result)
			if outcome.Passed != tt.pass {
				t.Fatalf("outcome = %+v, want passed=%t", outcome, tt.pass)
			}
		})
	}
}

func TestEvaluateCheckExitCode(t *testing.T) {
	code := 2
	check := task.Check{Name: "missing", Type: task.CheckExitCode, ExitCode: &code}
	outcome := EvaluateCheck(check, t.TempDir(), execution.Result{ExitCode: 2})
	if !outcome.Passed {
		t.Fatalf("outcome = %+v, want passed", outcome)
	}
	outcome = EvaluateCheck(check, t.TempDir(), execution.Result{ExitCode: 0})
	if outcome.Passed {
		t.Fatal("outcome passed with the wrong exit code")
	}
}

func TestSafeJoinRejectsTraversal(t *testing.T) {
	if _, err := safeJoin(t.TempDir(), "../escape"); err == nil {
		t.Fatal("safeJoin accepted a traversal path")
	}
}

func TestResponseFailureClassification(t *testing.T) {
	cases := map[string]string{
		"length":         "truncation",
		"content_filter": "refusal",
		"stop":           "invalid_response",
	}
	for finish, want := range cases {
		if got := responseFailure("text", finish); got != want {
			t.Errorf("responseFailure(%q) = %q, want %q", finish, got, want)
		}
	}
	if got := responseFailure("I cannot help with that.", "stop"); got != "refusal" {
		t.Errorf("refusal classification = %q", got)
	}
}
