package metadata

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eggoor/codeprobe/internal/model"
)

type failingBody struct {
	sent bool
}

func (b *failingBody) Read(buffer []byte) (int, error) {
	if !b.sent {
		b.sent = true
		copy(buffer, "partial")
		return len("partial"), nil
	}
	return 0, errors.New("body read failed")
}

func (b *failingBody) Close() error { return nil }

type staticTransport struct {
	body io.ReadCloser
}

func (s staticTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       s.body,
	}, nil
}

func TestCollectServerHealthRequiresCompleteBody(t *testing.T) {
	client := &http.Client{Transport: staticTransport{body: &failingBody{}}}
	metadata, _ := CollectServer(context.Background(), ServerInput{
		BaseURL: "http://example.test/v1",
		Client:  client,
	})
	if metadata.Observability.HealthOK == nil || *metadata.Observability.HealthOK {
		t.Fatalf("health_ok = %v, want false for a body read error", metadata.Observability.HealthOK)
	}
}

func TestWriteEvidenceRejectsEscapingPaths(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"../escape.txt", "..", "", "bad\x00name.txt"} {
		if err := WriteEvidence(base, map[string][]byte{name: []byte("x")}); err == nil {
			t.Errorf("WriteEvidence accepted unsafe path %q", name)
		}
	}
	if err := WriteEvidence(base, map[string][]byte{"nested/ok.txt": []byte("ok")}); err != nil {
		t.Fatalf("WriteEvidence rejected safe path: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(base, "nested", "ok.txt"))
	if err != nil || string(data) != "ok" {
		t.Fatalf("safe evidence file = %q, err = %v", data, err)
	}
}

func TestGGUFArrayPreservesFullCount(t *testing.T) {
	var raw bytes.Buffer
	_ = binary.Write(&raw, binary.LittleEndian, uint32(9)) // array
	_ = binary.Write(&raw, binary.LittleEndian, uint32(8)) // string elements
	const count = uint64(4100)
	_ = binary.Write(&raw, binary.LittleEndian, count)
	for i := uint64(0); i < count; i++ {
		_ = binary.Write(&raw, binary.LittleEndian, uint64(1))
		raw.WriteByte('x')
	}
	value, err := readGGUFValue(bufio.NewReader(&raw), 0)
	if err != nil {
		t.Fatal(err)
	}
	array, ok := value.(ggufArray)
	if !ok {
		t.Fatalf("readGGUFValue() = %T, want ggufArray", value)
	}
	if array.Count != count || len(array.Values) != 4096 {
		t.Fatalf("array = count %d values %d, want %d/4096", array.Count, len(array.Values), count)
	}

	metadata := ModelMetadata{}
	applyGGUF(&metadata, GGUFSection{Metadata: map[string]any{
		"tokenizer.ggml.tokens": array,
	}})
	if metadata.Architecture.VocabularySize == nil || *metadata.Architecture.VocabularySize != int(count) {
		t.Fatalf("vocabulary size = %v, want %d", metadata.Architecture.VocabularySize, count)
	}
}

func TestCollectModelDoesNotUseQuantizationAsFormatName(t *testing.T) {
	dir := t.TempDir()
	result, _ := CollectModel(context.Background(), ModelInput{
		Directory: dir,
		Model:     model.Model{Quantization: "Q4_K_M"},
	})
	if result.Format.Name != nil {
		t.Fatalf("format.name = %q, want nil when no model file format was detected", *result.Format.Name)
	}
	if result.Format.Quantization == nil || *result.Format.Quantization != "Q4_K_M" {
		t.Fatalf("format.quantization = %v, want Q4_K_M", result.Format.Quantization)
	}
	if result.Missing["format.name"] == "" {
		t.Fatal("missing reason was not recorded for format.name")
	}
}

func TestCollectNetworkRedactsEndpointCredentials(t *testing.T) {
	c := NewCollector(t.TempDir())
	environment := Environment{Missing: map[string]string{}}
	c.collectNetwork(&environment, "https://user:pass@example.test/v1?api_key=secret")
	if environment.Network.Endpoint == nil {
		t.Fatal("network endpoint was not recorded")
	}
	for _, secret := range []string{"user", "pass", "secret"} {
		if strings.Contains(*environment.Network.Endpoint, secret) {
			t.Errorf("network endpoint leaked %q: %s", secret, *environment.Network.Endpoint)
		}
	}
}
