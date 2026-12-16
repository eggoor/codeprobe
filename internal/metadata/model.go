package metadata

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eggoor/codeprobe/internal/model"
)

// ModelInput configures testee model metadata collection.
type ModelInput struct {
	Directory string
	Model     model.Model
	BaseURL   string
	APIKey    string
	Client    *http.Client
}

// CollectModel gathers model identity, file hashes, format details, and
// server-reported information. Model blobs are never copied.
func CollectModel(ctx context.Context, input ModelInput) (ModelMetadata, map[string][]byte) {
	now := time.Now().UTC()
	metadata := ModelMetadata{
		SchemaVersion:  1,
		CollectedAtUTC: now.Format(time.RFC3339Nano),
		Missing:        make(map[string]string),
		Evidence:       []string{},
	}
	raw := make(map[string][]byte)

	directory := input.Directory
	metadata.Identity.DirectoryName = stringPointer(input.Model.Name)
	metadata.Identity.Provider = optionalString(input.Model.Provider)
	metadata.Identity.APIModelID = optionalString(input.Model.ModelID)
	metadata.Identity.RepositoryURL = optionalString(input.Model.Repository)
	metadata.Identity.License = optionalString(input.Model.License)
	metadata.Identity.Revision = optionalString(input.Model.Revision)
	metadata.Identity.Quantization = optionalString(input.Model.Quantization)
	metadata.Identity.DisplayName = optionalString(firstNonEmpty(input.Model.Description, input.Model.Name))
	metadata.Identity.APIAlias = optionalString(input.Model.ModelID)
	if input.Model.Provider != "" || input.Model.ModelID != "" {
		metadata.Identity.AliasNote = stringPointer(
			"the API model ID is used for requests; the directory name identifies the registered model")
	}

	if info, err := os.Stat(directory); err != nil || !info.IsDir() {
		metadata.Missing["files"] = "model registration directory is missing or not a directory: " + errorText(err)
	} else {
		files, fileEvidence, err := hashModelFiles(directory)
		if err != nil {
			metadata.Missing["files"] = "model file hashing failed: " + err.Error()
		} else {
			metadata.Files.Paths = files
			var total int64
			for _, file := range files {
				total += file.Bytes
			}
			metadata.Files.TotalBlobBytes = total
			metadata.Files.ManifestSHA256 = stringPointer(manifestHash(files))
			metadata.Size.WeightsBytes = int64Pointer(total)
			metadata.Memory.WeightsBytes = int64Pointer(total)
		}
		raw["files.txt"] = fileEvidence
		metadata.Evidence = append(metadata.Evidence, "raw/model/files.txt")
	}

	for _, name := range []string{"model.json", "config.json", "params.json", "tokenizer_config.json", "generation_config.json"} {
		filePath := filepath.Join(directory, name)
		data, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}
		raw[name+".txt"] = redactBytes(data)
		metadata.Evidence = append(metadata.Evidence, "raw/model/"+name+".txt")
		switch name {
		case "model.json":
			// Already represented by the registry config; the raw copy is evidence.
		case "config.json", "params.json":
			parseModelConfig(&metadata, data)
		case "generation_config.json":
			parseGenerationConfig(&metadata, data)
		case "tokenizer_config.json":
			parseTokenizerConfig(&metadata, data)
		}
	}

	if directory != "" {
		gguf, ggufEvidence, found := parseGGUFFiles(directory)
		if found {
			applyGGUF(&metadata, gguf)
			raw["gguf_metadata.txt"] = ggufEvidence
			metadata.Evidence = append(metadata.Evidence, "raw/model/gguf_metadata.txt")
		}
		safetensors, stEvidence, found := parseSafetensorsFiles(directory)
		if found {
			applySafetensors(&metadata, safetensors)
			raw["safetensors_metadata.txt"] = stEvidence
			metadata.Evidence = append(metadata.Evidence, "raw/model/safetensors_metadata.txt")
		}
	}

	// Server-reported model list.
	entries, evidence := ProbeServerModelList(ctx, input.Client, input.BaseURL, input.APIKey)
	if evidence != nil {
		raw["server_models.txt"] = evidence
		metadata.Evidence = append(metadata.Evidence, "raw/model/server_models.txt")
	}
	if len(entries) > 0 {
		metadata.Provenance.ServerModelList = map[string]any{}
		for _, entry := range entries {
			id := stringValue(map[string]any(entry), "id")
			if id == "" {
				continue
			}
			metadata.Provenance.ServerModelList[id] = map[string]any(entry)
		}
	}
	if input.Model.ModelID != "" {
		matched := false
		for _, entry := range entries {
			if id := stringValue(map[string]any(entry), "id"); id == input.Model.ModelID {
				matched = true
				break
			}
		}
		if len(entries) > 0 && !matched {
			metadata.Identity.AliasNote = stringPointer(
				"the configured API model ID did not appear in GET /models; the server may alias it")
		}
	} else if len(entries) == 0 {
		metadata.Missing["provenance.server_model_list"] = "inference server did not return a model list"
	}

	if input.Model.Sampling != nil {
		metadata.Sampling.ModelOverrides = map[string]any{}
		if input.Model.Sampling.Temperature != nil {
			metadata.Sampling.ModelOverrides["temperature"] = *input.Model.Sampling.Temperature
		}
		if input.Model.Sampling.TopP != nil {
			metadata.Sampling.ModelOverrides["top_p"] = *input.Model.Sampling.TopP
		}
		if input.Model.Sampling.TopK != nil {
			metadata.Sampling.ModelOverrides["top_k"] = *input.Model.Sampling.TopK
		}
		if input.Model.Sampling.MaxTokens != nil {
			metadata.Sampling.ModelOverrides["max_tokens"] = *input.Model.Sampling.MaxTokens
		}
		if input.Model.Sampling.Seed != nil {
			metadata.Sampling.ModelOverrides["seed"] = *input.Model.Sampling.Seed
		}
		if len(input.Model.Sampling.Stop) > 0 {
			metadata.Sampling.ModelOverrides["stop"] = input.Model.Sampling.Stop
		}
	}
	metadata.Sampling.Source = "model.json plus the effective per-request settings recorded in run.json"
	metadata.Capabilities.Streaming = boolPointer(true)
	metadata.Capabilities.Notes = append(metadata.Capabilities.Notes,
		"streaming is verified by the benchmark; other capabilities are not exercised")

	// Fill remaining unknowns explicitly.
	if metadata.Identity.License == nil {
		metadata.Missing["identity.license"] = "no license is declared in models/<name>/model.json"
	}
	if metadata.Identity.RepositoryURL == nil {
		metadata.Missing["identity.repository_url"] = "no repository URL is declared in models/<name>/model.json"
	}
	if metadata.Identity.Revision == nil {
		metadata.Missing["identity.revision"] = "no model revision is declared; the artifact is identified by file hashes"
	}
	if metadata.Format.Name == nil {
		metadata.Missing["format.name"] = "model format could not be determined from GGUF, safetensors, or config files"
	}
	if metadata.Format.Quantization == nil {
		if metadata.Identity.Quantization != nil {
			metadata.Format.Quantization = metadata.Identity.Quantization
		} else {
			metadata.Missing["format.quantization"] = "quantization was not declared and could not be parsed from the model files"
		}
	}
	if metadata.Size.ParameterCount == nil {
		metadata.Missing["size.parameter_count"] = "parameter count could not be derived from model metadata"
	}
	if metadata.Size.BiasesBytes == nil {
		metadata.Size.BiasesNote = stringPointer(
			"biases are fused into weight tensors or are not reported separately by the model format")
	}
	if metadata.Architecture.LayerCount == nil {
		metadata.Missing["architecture.layer_count"] = "layer count is not present in the parsed model metadata"
	}
	if metadata.Architecture.NativeContext == nil {
		metadata.Missing["architecture.native_context_window"] = "native context window is not present in the parsed model metadata"
	}
	if metadata.Memory.KVCacheBytes == nil {
		metadata.Missing["memory.kv_cache_bytes_native_context"] = "KV-cache size requires architecture and context values that were not available"
	}

	return metadata, raw
}

func hashModelFiles(directory string) ([]ModelFile, []byte, error) {
	var files []ModelFile
	var evidence strings.Builder
	evidence.WriteString("# model directory: " + directory + "\n")
	evidence.WriteString("# note: file hashes cover every regular file; model blobs are not copied\n\n")

	err := filepath.WalkDir(directory, func(filePath string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			evidence.WriteString(fmt.Sprintf("%s\t%s\n", filePath, "skipped: not a regular file"))
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		hash, err := hashFile(filePath)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(directory, filePath)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		files = append(files, ModelFile{Path: relative, Bytes: info.Size(), SHA256: hash})
		evidence.WriteString(fmt.Sprintf("%s\t%d\t%s\n", relative, info.Size(), hash))
		return nil
	})
	if err != nil {
		return nil, []byte(evidence.String()), err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, []byte(evidence.String()), nil
}

func hashFile(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func manifestHash(files []ModelFile) string {
	var builder strings.Builder
	for _, file := range files {
		builder.WriteString(file.SHA256)
		builder.WriteString("  ")
		builder.WriteString(file.Path)
		builder.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(builder.String()))
	return hex.EncodeToString(sum[:])
}

func parseModelConfig(metadata *ModelMetadata, data []byte) {
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		return
	}
	if name := stringValue(config, "name"); name != "" {
		metadata.Identity.DisplayName = stringPointer(name)
	}
	if author := stringValue(config, "author"); author != "" {
		metadata.Identity.Provider = stringPointer(author)
	}
	if version := stringValue(config, "version"); version != "" {
		metadata.Identity.Version = stringPointer(version)
	}
	if family := stringValue(config, "model_type"); family != "" {
		metadata.Identity.Family = stringPointer(family)
	}
	if len(metadata.Architecture.SpecialTokens) == 0 {
		metadata.Architecture.SpecialTokens = map[string]any{}
	}
	setArchitectureInts(metadata, config)
	if dtype := firstNonEmpty(stringValue(config, "torch_dtype"), stringValue(config, "dtype")); dtype != "" {
		metadata.Format.TensorDTypes = appendUnique(metadata.Format.TensorDTypes, dtype)
	}
	if template := stringValue(config, "chat_template"); template != "" {
		metadata.Architecture.ChatTemplate = stringPointer(template)
	}
}

func parseGenerationConfig(metadata *ModelMetadata, data []byte) {
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		return
	}
	if metadata.Sampling.ServerDefaults == nil {
		metadata.Sampling.ServerDefaults = map[string]any{}
	}
	for _, key := range []string{"temperature", "top_p", "top_k", "min_p", "typical_p", "repetition_penalty", "max_new_tokens", "seed"} {
		if value, ok := config[key]; ok {
			metadata.Sampling.ServerDefaults[key] = value
		}
	}
	if len(metadata.Sampling.ServerDefaults) == 0 {
		metadata.Sampling.ServerDefaults = nil
	}
}

func parseTokenizerConfig(metadata *ModelMetadata, data []byte) {
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		return
	}
	if class := stringValue(config, "tokenizer_class"); class != "" {
		metadata.Architecture.Tokenizer = stringPointer(class)
	}
	if metadata.Architecture.SpecialTokens == nil {
		metadata.Architecture.SpecialTokens = map[string]any{}
	}
	for _, key := range []string{"bos_token", "eos_token", "unk_token", "pad_token", "chat_template"} {
		if value, ok := config[key]; ok {
			metadata.Architecture.SpecialTokens[key] = value
		}
	}
	if template := stringValue(config, "chat_template"); template != "" {
		metadata.Architecture.ChatTemplate = stringPointer(template)
	}
}

func setArchitectureInts(metadata *ModelMetadata, config map[string]any) {
	setInt := func(target **int, keys ...string) {
		for _, key := range keys {
			if value, ok := numberValue(config, key); ok && value > 0 {
				*target = intPointer(int(value))
				return
			}
		}
	}
	setInt(&metadata.Architecture.LayerCount, "num_hidden_layers", "n_layer", "num_layers", "block_count")
	setInt(&metadata.Architecture.HiddenSize, "hidden_size", "n_embd", "dim")
	setInt(&metadata.Architecture.AttentionHeads, "num_attention_heads", "n_head")
	setInt(&metadata.Architecture.KVHeads, "num_key_value_heads", "n_kv_heads")
	setInt(&metadata.Architecture.IntermediateSize, "intermediate_size", "n_inner", "ffn_dim")
	setInt(&metadata.Architecture.VocabularySize, "vocab_size")
	setInt(&metadata.Architecture.NativeContext, "max_position_embeddings", "n_ctx", "context_length", "seq_length")
	setInt(&metadata.Architecture.MaxOutputTokens, "max_output_tokens")
	if value := stringValue(config, "hidden_act"); value != "" {
		metadata.Architecture.Activation = stringPointer(value)
	}
	if value := stringValue(config, "rope_scaling"); value != "" {
		metadata.Architecture.RoPEScaling = stringPointer(value)
	}
	if value, ok := numberValue(config, "sliding_window"); ok && value > 0 {
		metadata.Architecture.SlidingWindow = intPointer(int(value))
	}
	if value, ok := numberValue(config, "num_local_experts"); ok && value > 0 {
		metadata.Architecture.ExpertCount = intPointer(int(value))
	}
	if value, ok := numberValue(config, "num_experts_per_tok"); ok && value > 0 {
		metadata.Architecture.ExpertTopK = intPointer(int(value))
	}
	if metadata.Architecture.KVHeads != nil && metadata.Architecture.AttentionHeads != nil {
		switch {
		case *metadata.Architecture.KVHeads == *metadata.Architecture.AttentionHeads:
			metadata.Architecture.AttentionType = stringPointer("MHA")
		case *metadata.Architecture.KVHeads == 1:
			metadata.Architecture.AttentionType = stringPointer("MQA")
		default:
			metadata.Architecture.AttentionType = stringPointer("GQA")
		}
	}
}

// GGUFSection is the metadata parsed from the first GGUF shard.
type GGUFSection struct {
	Version        uint32
	Metadata       map[string]any
	TensorCount    uint64
	ParameterCount uint64
	Shards         []string
}

// ggufArray keeps the full element count while bounding retained values.
type ggufArray struct {
	Values []any
	Count  uint64
}

func (a ggufArray) String() string {
	return fmt.Sprintf("%v", a.Values)
}

const (
	ggufMaxString = 16 << 20
	ggufMaxArray  = 1 << 20
)

var ggufTypeNames = map[uint32]string{
	0: "F32", 1: "F16", 2: "Q4_0", 3: "Q4_1", 6: "Q5_0", 7: "Q5_1",
	8: "Q8_0", 9: "Q8_1", 10: "Q2_K", 11: "Q3_K", 12: "Q4_K", 13: "Q5_K",
	14: "Q6_K", 15: "Q8_K", 16: "IQ2_XXS", 17: "IQ2_XS", 18: "IQ3_XXS",
	19: "IQ1_S", 20: "IQ4_NL", 21: "IQ3_S", 22: "IQ2_S", 23: "IQ4_XS",
	24: "I8", 25: "I16", 26: "I32", 27: "I64", 28: "F64", 29: "IQ1_M",
	30: "BF16",
}

func parseGGUFFiles(directory string) (GGUFSection, []byte, bool) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return GGUFSection{}, nil, false
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".gguf") {
			names = append(names, entry.Name())
		}
	}
	if len(names) == 0 {
		return GGUFSection{}, nil, false
	}
	sort.Strings(names)
	section := GGUFSection{Metadata: make(map[string]any), Shards: names}
	var evidence strings.Builder
	evidence.WriteString("# GGUF shards (first shard metadata)\n\n")
	for index, name := range names {
		filePath := filepath.Join(directory, name)
		parsed, err := parseGGUFHeader(filePath)
		if err != nil {
			evidence.WriteString(name + ": error: " + err.Error() + "\n")
			continue
		}
		if index == 0 {
			section.Version = parsed.Version
			section.Metadata = parsed.Metadata
			section.TensorCount = parsed.TensorCount
			section.ParameterCount = parsed.ParameterCount
		} else {
			section.ParameterCount += parsed.ParameterCount
			section.TensorCount += parsed.TensorCount
		}
		evidence.WriteString(fmt.Sprintf("%s: version=%d tensors=%d parameters=%d\n",
			name, parsed.Version, parsed.TensorCount, parsed.ParameterCount))
	}
	evidence.WriteString("\n[metadata]\n")
	keys := make([]string, 0, len(section.Metadata))
	for key := range section.Metadata {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		evidence.WriteString(fmt.Sprintf("%s = %v\n", key, section.Metadata[key]))
	}
	return section, []byte(evidence.String()), true
}

type ggufHeader struct {
	Version        uint32
	Metadata       map[string]any
	TensorCount    uint64
	ParameterCount uint64
}

func parseGGUFHeader(filePath string) (ggufHeader, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return ggufHeader{}, err
	}
	defer file.Close()
	reader := bufio.NewReaderSize(io.LimitReader(file, 1<<30), 1<<20)

	var magic [4]byte
	if _, err := io.ReadFull(reader, magic[:]); err != nil {
		return ggufHeader{}, fmt.Errorf("read magic: %w", err)
	}
	if string(magic[:]) != "GGUF" {
		return ggufHeader{}, errors.New("not a GGUF file")
	}
	version, err := readUint32(reader)
	if err != nil {
		return ggufHeader{}, err
	}
	var tensorCount, kvCount uint64
	if version == 1 {
		tensors, err := readUint32(reader)
		if err != nil {
			return ggufHeader{}, err
		}
		values, err := readUint32(reader)
		if err != nil {
			return ggufHeader{}, err
		}
		tensorCount = uint64(tensors)
		kvCount = uint64(values)
	} else {
		tensorCount, err = readUint64(reader)
		if err != nil {
			return ggufHeader{}, err
		}
		kvCount, err = readUint64(reader)
		if err != nil {
			return ggufHeader{}, err
		}
	}
	if kvCount > 1<<20 || tensorCount > 1<<24 {
		return ggufHeader{}, fmt.Errorf("implausible GGUF header counts: tensors=%d kv=%d", tensorCount, kvCount)
	}

	metadata := make(map[string]any, kvCount)
	for i := uint64(0); i < kvCount; i++ {
		key, err := readGGUFString(reader)
		if err != nil {
			return ggufHeader{}, fmt.Errorf("read metadata key %d: %w", i, err)
		}
		value, err := readGGUFValue(reader, 0)
		if err != nil {
			return ggufHeader{}, fmt.Errorf("read metadata %q: %w", key, err)
		}
		metadata[key] = value
	}

	var parameters uint64
	for i := uint64(0); i < tensorCount; i++ {
		if _, err := readGGUFString(reader); err != nil {
			return ggufHeader{}, fmt.Errorf("read tensor name %d: %w", i, err)
		}
		dimensions, err := readUint32(reader)
		if err != nil {
			return ggufHeader{}, err
		}
		if dimensions > 8 {
			return ggufHeader{}, fmt.Errorf("tensor %d has implausible dimension count %d", i, dimensions)
		}
		var elements uint64 = 1
		for d := uint32(0); d < dimensions; d++ {
			dimension, err := readUint64(reader)
			if err != nil {
				return ggufHeader{}, err
			}
			if dimension == 0 {
				elements = 0
			} else if elements > ^uint64(0)/dimension {
				return ggufHeader{}, errors.New("tensor element count overflow")
			} else {
				elements *= dimension
			}
		}
		parameters += elements
		if _, err := readUint32(reader); err != nil { // tensor type
			return ggufHeader{}, err
		}
		if _, err := readUint64(reader); err != nil { // data offset
			return ggufHeader{}, err
		}
	}
	return ggufHeader{
		Version:        version,
		Metadata:       metadata,
		TensorCount:    tensorCount,
		ParameterCount: parameters,
	}, nil
}

func readUint32(reader io.Reader) (uint32, error) {
	var value uint32
	err := binary.Read(reader, binary.LittleEndian, &value)
	return value, err
}

func readUint64(reader io.Reader) (uint64, error) {
	var value uint64
	err := binary.Read(reader, binary.LittleEndian, &value)
	return value, err
}

func readGGUFString(reader io.Reader) (string, error) {
	length, err := readUint64(reader)
	if err != nil {
		return "", err
	}
	if length > ggufMaxString {
		return "", fmt.Errorf("string length %d exceeds limit", length)
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(reader, data); err != nil {
		return "", err
	}
	return string(data), nil
}

func readGGUFValue(reader io.Reader, depth int) (any, error) {
	if depth > 8 {
		return nil, errors.New("metadata nesting is too deep")
	}
	var typeID uint32
	if err := binary.Read(reader, binary.LittleEndian, &typeID); err != nil {
		return nil, err
	}
	switch typeID {
	case 0, 1, 2, 3, 4, 5, 10, 11, 12, 6, 7:
		return readGGUFScalar(reader, typeID)
	case 8:
		return readGGUFString(reader)
	case 9:
		var elementType uint32
		if err := binary.Read(reader, binary.LittleEndian, &elementType); err != nil {
			return nil, err
		}
		var count uint64
		if err := binary.Read(reader, binary.LittleEndian, &count); err != nil {
			return nil, err
		}
		if count > ggufMaxArray {
			return nil, fmt.Errorf("array length %d exceeds limit", count)
		}
		values := make([]any, 0, minUint64(count, 4096))
		for i := uint64(0); i < count; i++ {
			value, err := readGGUFValueWithType(reader, elementType, depth+1)
			if err != nil {
				return nil, err
			}
			if len(values) < 4096 {
				values = append(values, value)
			}
		}
		return ggufArray{Values: values, Count: count}, nil
	default:
		return nil, fmt.Errorf("unsupported GGUF value type %d", typeID)
	}
}

func readGGUFValueWithType(reader io.Reader, typeID uint32, depth int) (any, error) {
	// Arrays encode the element type once, then values without per-element type
	// tags. Reuse the typed decoder by writing a small shim.
	if depth > 8 {
		return nil, errors.New("metadata nesting is too deep")
	}
	switch typeID {
	case 0, 1, 2, 3, 4, 5, 10, 11, 12, 6, 7:
		return readGGUFScalar(reader, typeID)
	case 8:
		return readGGUFString(reader)
	case 9:
		return nil, errors.New("nested arrays are not supported")
	default:
		return nil, fmt.Errorf("unsupported GGUF array element type %d", typeID)
	}
}

func readGGUFScalar(reader io.Reader, typeID uint32) (any, error) {
	switch typeID {
	case 0:
		var v uint8
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 1:
		var v int8
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 2:
		var v uint16
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 3:
		var v int16
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 4:
		var v uint32
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 5:
		var v int32
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 6:
		var v float32
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 7:
		var v uint8
		if err := binary.Read(reader, binary.LittleEndian, &v); err != nil {
			return nil, err
		}
		return v != 0, nil
	case 10:
		var v uint64
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 11:
		var v int64
		return v, binary.Read(reader, binary.LittleEndian, &v)
	case 12:
		var v float64
		return v, binary.Read(reader, binary.LittleEndian, &v)
	default:
		return nil, fmt.Errorf("unsupported scalar type %d", typeID)
	}
}

func applyGGUF(metadata *ModelMetadata, section GGUFSection) {
	values := section.Metadata
	metadata.Format.Name = stringPointer("GGUF")
	metadata.Size.ParameterCount = uint64Pointer(section.ParameterCount)
	params := section.ParameterCount
	_ = params

	architecture := stringValue(values, "general.architecture")
	if architecture != "" {
		metadata.Identity.Family = stringPointer(architecture)
	}
	if name := stringValue(values, "general.name"); name != "" {
		metadata.Identity.DisplayName = stringPointer(name)
	}
	if fileType, ok := numberValue(values, "general.file_type"); ok {
		if quantization := ggufFileType(uint32(fileType)); quantization != "" {
			metadata.Format.Quantization = stringPointer(quantization)
		}
	}
	if quantVersion := stringValue(values, "general.quantization_version"); quantVersion != "" {
		if metadata.Format.MixedPrecision == nil {
			metadata.Format.MixedPrecision = stringPointer("quantization_version=" + quantVersion)
		}
	}
	if metadata.Format.Quantization == nil {
		for _, value := range values {
			if text, ok := value.(string); ok && looksLikeQuantization(text) {
				metadata.Format.Quantization = stringPointer(text)
				break
			}
		}
	}

	setGGUFInt := func(target **int, keys ...string) {
		for _, key := range keys {
			if value, ok := numberValue(values, key); ok && value > 0 {
				*target = intPointer(int(value))
				return
			}
		}
	}
	setGGUFInt(&metadata.Architecture.LayerCount,
		architecture+".block_count", architecture+".num_hidden_layers", "llama.block_count")
	setGGUFInt(&metadata.Architecture.HiddenSize,
		architecture+".embedding_length", architecture+".hidden_size", "llama.embedding_length")
	setGGUFInt(&metadata.Architecture.AttentionHeads,
		architecture+".attention.head_count", "llama.attention.head_count")
	setGGUFInt(&metadata.Architecture.KVHeads,
		architecture+".attention.head_count_kv", "llama.attention.head_count_kv")
	setGGUFInt(&metadata.Architecture.IntermediateSize,
		architecture+".feed_forward_length", "llama.feed_forward_length")
	setGGUFInt(&metadata.Architecture.NativeContext,
		architecture+".context_length", "llama.context_length")
	setGGUFInt(&metadata.Architecture.ExpertCount,
		architecture+".expert_count")
	setGGUFInt(&metadata.Architecture.ExpertTopK,
		architecture+".expert_used_count")
	if metadata.Architecture.VocabularySize == nil {
		switch vocab := values["tokenizer.ggml.tokens"].(type) {
		case ggufArray:
			metadata.Architecture.VocabularySize = intPointer(int(vocab.Count))
		case []any:
			metadata.Architecture.VocabularySize = intPointer(len(vocab))
		}
	}
	if tokenizer := stringValue(values, "tokenizer.ggml.model"); tokenizer != "" {
		metadata.Architecture.Tokenizer = stringPointer(tokenizer)
	}
	if template := stringValue(values, "tokenizer.chat_template"); template != "" {
		metadata.Architecture.ChatTemplate = stringPointer(template)
	}
	if metadata.Architecture.KVHeads != nil && metadata.Architecture.AttentionHeads != nil {
		switch {
		case *metadata.Architecture.KVHeads == *metadata.Architecture.AttentionHeads:
			metadata.Architecture.AttentionType = stringPointer("MHA")
		case *metadata.Architecture.KVHeads == 1:
			metadata.Architecture.AttentionType = stringPointer("MQA")
		default:
			metadata.Architecture.AttentionType = stringPointer("GQA")
		}
	}
	if metadata.Architecture.SpecialTokens == nil {
		metadata.Architecture.SpecialTokens = map[string]any{}
	}
	for key, value := range values {
		if strings.HasPrefix(key, "tokenizer.ggml.") &&
			(strings.Contains(key, "token") || strings.Contains(key, "template")) &&
			!strings.HasSuffix(key, "tokens") {
			if array, ok := value.(ggufArray); ok {
				value = array.Values
			}
			metadata.Architecture.SpecialTokens[key] = value
		}
	}
	if len(metadata.Architecture.SpecialTokens) == 0 {
		metadata.Architecture.SpecialTokens = nil
	}

	if total := metadata.Files.TotalBlobBytes; total > 0 && section.ParameterCount > 0 {
		bits := float64(total) * 8 / float64(section.ParameterCount)
		metadata.Format.BitsPerWeight = &bits
	}
	computeKVCache(metadata)
}

func ggufFileType(value uint32) string {
	names := map[uint32]string{
		0: "F32", 1: "F16", 2: "Q4_0", 3: "Q4_1", 7: "Q8_0", 8: "Q5_0",
		9: "Q5_1", 10: "Q2_K", 11: "Q3_K_S", 12: "Q3_K_M", 13: "Q3_K_L",
		14: "Q4_K_S", 15: "Q4_K_M", 16: "Q5_K_S", 17: "Q5_K_M", 18: "Q6_K",
		19: "IQ2_XXS", 20: "IQ2_XS", 21: "Q2_K_S", 22: "IQ3_XS",
		23: "IQ3_XXS", 24: "IQ1_S", 25: "IQ4_NL", 26: "IQ3_S", 27: "IQ3_M",
		28: "IQ2_S", 29: "IQ2_M", 30: "IQ4_XS", 31: "IQ1_M", 32: "BF16",
	}
	if name, ok := names[value]; ok {
		return name
	}
	return ""
}

func looksLikeQuantization(value string) bool {
	upper := strings.ToUpper(value)
	for _, prefix := range []string{"Q2", "Q3", "Q4", "Q5", "Q6", "Q8", "IQ", "BF16", "F16", "F32", "FP16", "FP32", "4BIT", "8BIT"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

// SafetensorsSection summarizes safetensors shards.
type SafetensorsSection struct {
	Shards         []string
	ParameterCount uint64
	WeightsBytes   int64
	DTypes         []string
}

func parseSafetensorsFiles(directory string) (SafetensorsSection, []byte, bool) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return SafetensorsSection{}, nil, false
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.EqualFold(filepath.Ext(name), ".safetensors") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return SafetensorsSection{}, nil, false
	}
	sort.Strings(names)
	section := SafetensorsSection{Shards: names}
	var evidence strings.Builder
	evidence.WriteString("# safetensors shards\n\n")
	for _, name := range names {
		info, err := os.Stat(filepath.Join(directory, name))
		if err != nil {
			continue
		}
		section.WeightsBytes += info.Size()
		parameters, dtypes, err := parseSafetensorsHeader(filepath.Join(directory, name))
		if err != nil {
			evidence.WriteString(name + ": error: " + err.Error() + "\n")
			continue
		}
		section.ParameterCount += parameters
		for _, dtype := range dtypes {
			section.DTypes = appendUnique(section.DTypes, dtype)
		}
		evidence.WriteString(fmt.Sprintf("%s: bytes=%d parameters=%d dtypes=%s\n",
			name, info.Size(), parameters, strings.Join(dtypes, ",")))
	}
	return section, []byte(evidence.String()), true
}

func parseSafetensorsHeader(filePath string) (uint64, []string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, nil, err
	}
	defer file.Close()
	var headerSize uint64
	if err := binary.Read(file, binary.LittleEndian, &headerSize); err != nil {
		return 0, nil, err
	}
	if headerSize == 0 || headerSize > 128<<20 {
		return 0, nil, fmt.Errorf("implausible safetensors header length %d", headerSize)
	}
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(file, header); err != nil {
		return 0, nil, err
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(header, &payload); err != nil {
		return 0, nil, err
	}
	var parameters uint64
	var dtypes []string
	for name, raw := range payload {
		if name == "__metadata__" {
			continue
		}
		var info struct {
			DType   string  `json:"dtype"`
			Shape   []int64 `json:"shape"`
			Offsets []int64 `json:"data_offsets"`
		}
		if err := json.Unmarshal(raw, &info); err != nil {
			continue
		}
		var elements uint64 = 1
		for _, dimension := range info.Shape {
			if dimension < 0 {
				elements = 0
				break
			}
			if dimension == 0 {
				elements = 0
			} else if elements > ^uint64(0)/uint64(dimension) {
				return 0, nil, errors.New("tensor element count overflow")
			} else {
				elements *= uint64(dimension)
			}
		}
		parameters += elements
		if info.DType != "" {
			dtypes = appendUnique(dtypes, info.DType)
		}
	}
	sort.Strings(dtypes)
	return parameters, dtypes, nil
}

func applySafetensors(metadata *ModelMetadata, section SafetensorsSection) {
	metadata.Format.Name = stringPointer("safetensors")
	metadata.Format.TensorDTypes = appendUnique(metadata.Format.TensorDTypes, section.DTypes...)
	metadata.Size.ParameterCount = uint64Pointer(section.ParameterCount)
	metadata.Size.WeightsBytes = int64Pointer(section.WeightsBytes)
	metadata.Memory.WeightsBytes = int64Pointer(section.WeightsBytes)
	if metadata.Files.TotalBlobBytes > 0 && section.ParameterCount > 0 {
		bits := float64(metadata.Files.TotalBlobBytes) * 8 / float64(section.ParameterCount)
		metadata.Format.BitsPerWeight = &bits
	}
	computeKVCache(metadata)
}

func computeKVCache(metadata *ModelMetadata) {
	layers := metadata.Architecture.LayerCount
	heads := metadata.Architecture.AttentionHeads
	kvHeads := metadata.Architecture.KVHeads
	hidden := metadata.Architecture.HiddenSize
	context := metadata.Architecture.NativeContext
	if layers == nil || heads == nil || hidden == nil || context == nil || *heads <= 0 {
		return
	}
	headDimension := *hidden / *heads
	if headDimension <= 0 {
		return
	}
	kv := *heads
	if kvHeads != nil {
		kv = *kvHeads
	}
	// K and V tensors at FP16 (2 bytes per element).
	bytes := int64(2) * int64(*layers) * int64(kv) * int64(headDimension) * int64(*context) * 2
	metadata.Memory.KVCacheBytes = int64Pointer(bytes)
	metadata.Memory.KVCacheEstimated = true
}

func appendUnique(values []string, additions ...string) []string {
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		seen[value] = true
	}
	for _, value := range additions {
		if value == "" || seen[value] {
			continue
		}
		values = append(values, value)
		seen[value] = true
	}
	sort.Strings(values)
	return values
}

func uint64Pointer(value uint64) *int64 {
	if value > 1<<63-1 {
		return nil
	}
	converted := int64(value)
	return &converted
}

func minUint64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}

var _ = strconv.Itoa
