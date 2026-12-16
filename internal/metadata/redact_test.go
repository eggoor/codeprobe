package metadata

import (
	"strings"
	"testing"
)

func TestRedactionRemovesSecrets(t *testing.T) {
	cases := []string{
		"Authorization: Bearer sk-abcdefghijklmnop",
		"api_key=super-secret-value",
		"password: hunter2",
	}
	for _, value := range cases {
		redacted := RedactString(value)
		if redacted == value {
			t.Errorf("RedactString(%q) did not change the value", value)
		}
		for _, secret := range []string{"sk-abcdefghijklmnop", "super-secret-value", "hunter2"} {
			if strings.Contains(redacted, secret) {
				t.Errorf("RedactString(%q) leaked %q: %q", value, secret, redacted)
			}
		}
	}
}

func TestRedactionRemovesSecretsInMixedCase(t *testing.T) {
	cases := map[string]string{
		"API_KEY=MixedCaseSecret":       "MixedCaseSecret",
		"Authorization: Bearer AbCdEf":  "AbCdEf",
		"ToKeN: another-secret":         "another-secret",
		"SECRET:case-insensitive-value": "case-insensitive-value",
	}
	for value, secret := range cases {
		redacted := string(redactBytes([]byte(value)))
		if strings.Contains(redacted, secret) {
			t.Errorf("redactBytes(%q) leaked %q: %q", value, secret, redacted)
		}
	}
}

func TestRedactURLHidesCredentialsAndQuerySecrets(t *testing.T) {
	redacted := redactURL("https://user:pass@example.test:8443/v1?api_key=secret&model=x")
	for _, secret := range []string{"user", "pass", "secret"} {
		if strings.Contains(redacted, secret) {
			t.Errorf("redactURL leaked %q: %s", secret, redacted)
		}
	}
	if !strings.Contains(redacted, "model=x") {
		t.Errorf("redactURL removed a non-secret query parameter: %s", redacted)
	}
}
