package results

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// RunDir identifies a created benchmark run directory.
type RunDir struct {
	Path         string    `json:"path"`
	RelativePath string    `json:"relative_path"`
	ModelName    string    `json:"model_name"`
	Started      time.Time `json:"started"`
	Timestamp    string    `json:"timestamp"`
	DirName      string    `json:"directory_name"`
}

// Create atomically creates results/<model>/<timestamp>/ and its standard
// subdirectories. It never overwrites an existing run.
func Create(resultsRoot, modelName string, started time.Time) (*RunDir, error) {
	if strings.TrimSpace(modelName) == "" {
		return nil, fmt.Errorf("model name is required")
	}
	if err := validatePathSegment(modelName); err != nil {
		return nil, fmt.Errorf("invalid model name: %w", err)
	}
	if started.IsZero() {
		started = time.Now().UTC()
	}
	started = started.UTC()

	root, err := filepath.Abs(resultsRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve results root: %w", err)
	}
	modelDir := filepath.Join(root, modelName)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return nil, fmt.Errorf("create model results directory: %w", err)
	}

	base := started.Truncate(time.Second)
	var (
		runPath            string
		selected           time.Time
		dirName            string
		selectedFractional bool
	)

	tryCandidate := func(timestamp time.Time, fractional bool) (bool, error) {
		candidateName := formatRunDirectoryName(timestamp, fractional)
		candidatePath := filepath.Join(modelDir, candidateName)
		err := os.Mkdir(candidatePath, 0o755)
		if err == nil {
			runPath = candidatePath
			selected = timestamp
			dirName = candidateName
			selectedFractional = fractional
			return true, nil
		}
		if os.IsExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("create run directory %q: %w", candidatePath, err)
	}

	created, err := tryCandidate(base, false)
	if err != nil {
		return nil, err
	}
	if !created {
		for micros := 1; micros <= 999999; micros++ {
			candidate := base.Add(time.Duration(micros) * time.Microsecond)
			created, err = tryCandidate(candidate, true)
			if err != nil {
				return nil, err
			}
			if created {
				break
			}
		}
	}
	if runPath == "" {
		return nil, fmt.Errorf("could not allocate a unique run directory under %s", modelDir)
	}

	subdirectories := []string{
		"testee",
		"examiner",
		"tasks",
		filepath.Join("raw", "commands"),
		filepath.Join("raw", "server"),
		filepath.Join("raw", "model"),
	}
	for _, subdirectory := range subdirectories {
		if err := os.MkdirAll(filepath.Join(runPath, subdirectory), 0o755); err != nil {
			_ = os.RemoveAll(runPath)
			return nil, fmt.Errorf("create run subdirectory %q: %w", subdirectory, err)
		}
	}

	absolute, err := filepath.Abs(runPath)
	if err != nil {
		_ = os.RemoveAll(runPath)
		return nil, fmt.Errorf("resolve run path: %w", err)
	}
	relative, err := filepath.Rel(filepath.Dir(root), absolute)
	if err != nil {
		_ = os.RemoveAll(runPath)
		return nil, fmt.Errorf("resolve relative run path: %w", err)
	}
	relative = filepath.ToSlash(relative)
	timestampFormat := "2006-01-02T15:04:05Z"
	if selectedFractional {
		timestampFormat = "2006-01-02T15:04:05.000000Z"
	}
	return &RunDir{
		Path:         absolute,
		RelativePath: relative,
		ModelName:    modelName,
		Started:      selected,
		Timestamp:    selected.UTC().Format(timestampFormat),
		DirName:      dirName,
	}, nil
}

func formatRunDirectoryName(timestamp time.Time, fractional bool) string {
	var value string
	if fractional {
		value = timestamp.Format("2006-01-02T15:04:05.000000Z")
	} else {
		value = timestamp.Format("2006-01-02T15:04:05Z")
	}
	if runtime.GOOS == "windows" {
		value = strings.ReplaceAll(value, ":", "-")
	}
	return value
}

// WriteJSON atomically writes an indented JSON artifact.
func (r *RunDir) WriteJSON(relativePath string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", relativePath, err)
	}
	data = append(data, '\n')
	if !json.Valid(data) {
		return fmt.Errorf("encode %s: produced invalid JSON", relativePath)
	}
	return r.WriteFile(relativePath, data)
}

// WriteText atomically writes UTF-8 text.
func (r *RunDir) WriteText(relativePath, value string) error {
	return r.WriteFile(relativePath, []byte(value))
}

// WriteFile atomically writes bytes below the run directory.
func (r *RunDir) WriteFile(relativePath string, data []byte) error {
	path, err := r.Resolve(relativePath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create parent directory for %s: %w", relativePath, err)
	}

	temporary, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", relativePath, err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()

	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write %s: %w", relativePath, err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync %s: %w", relativePath, err)
	}
	if err := temporary.Chmod(0o644); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("chmod %s: %w", relativePath, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close %s: %w", relativePath, err)
	}

	if err := os.Rename(temporaryPath, path); err != nil {
		// Windows does not replace an existing destination atomically.
		if runtime.GOOS == "windows" {
			if removeErr := os.Remove(path); removeErr == nil || os.IsNotExist(removeErr) {
				if renameErr := os.Rename(temporaryPath, path); renameErr == nil {
					return nil
				}
			}
		}
		return fmt.Errorf("replace %s: %w", relativePath, err)
	}
	return nil
}

// Resolve converts a relative artifact path into a safe absolute path.
func (r *RunDir) Resolve(relativePath string) (string, error) {
	if strings.TrimSpace(relativePath) == "" {
		return "", fmt.Errorf("artifact path is empty")
	}
	if filepath.IsAbs(relativePath) || path.IsAbs(relativePath) {
		return "", fmt.Errorf("artifact path %q must be relative", relativePath)
	}
	cleaned := path.Clean(filepath.ToSlash(relativePath))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("artifact path %q escapes the run directory", relativePath)
	}
	if strings.Contains(cleaned, "\x00") {
		return "", fmt.Errorf("artifact path contains a NUL byte")
	}
	converted := filepath.FromSlash(cleaned)
	absolute := filepath.Join(r.Path, converted)
	relative, err := filepath.Rel(r.Path, absolute)
	if err != nil {
		return "", fmt.Errorf("check artifact path %q: %w", relativePath, err)
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("artifact path %q escapes the run directory", relativePath)
	}
	return absolute, nil
}

// TaskDir returns (and creates) tasks/<taskID>/.
func (r *RunDir) TaskDir(taskID string) (string, error) {
	if err := validatePathSegment(taskID); err != nil {
		return "", fmt.Errorf("invalid task ID: %w", err)
	}
	relative := path.Join("tasks", taskID)
	absolute, err := r.Resolve(relative)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absolute, 0o755); err != nil {
		return "", fmt.Errorf("create task directory: %w", err)
	}
	return absolute, nil
}

// WriteTaskJSON writes tasks/<taskID>/<name> atomically.
func (r *RunDir) WriteTaskJSON(taskID, name string, value any) error {
	if err := validatePathSegment(taskID); err != nil {
		return fmt.Errorf("invalid task ID: %w", err)
	}
	return r.WriteJSON(path.Join("tasks", taskID, name), value)
}

// ReadRunRecord loads and parses run.json from a run directory.
func ReadRunRecord(runPath string) (RunRecord, error) {
	data, err := os.ReadFile(filepath.Join(runPath, "run.json"))
	if err != nil {
		return RunRecord{}, fmt.Errorf("read run.json: %w", err)
	}
	var record RunRecord
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&record); err != nil {
		return RunRecord{}, fmt.Errorf("decode run.json: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return RunRecord{}, fmt.Errorf("decode run.json: trailing data")
		}
		return RunRecord{}, fmt.Errorf("decode run.json: trailing data: %w", err)
	}
	return record, nil
}

func validatePathSegment(value string) error {
	if value == "" || value == "." || value == ".." {
		return fmt.Errorf("path segment is empty or reserved")
	}
	if strings.ContainsAny(value, `/\`) || strings.ContainsRune(value, '\x00') {
		return fmt.Errorf("path segment %q contains a separator", value)
	}
	if strings.Contains(value, ":") {
		return fmt.Errorf("path segment %q contains a reserved character", value)
	}
	return nil
}
