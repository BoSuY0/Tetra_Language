package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	ProductImplementationStageSchema = "tetra.v1.product-implementation-stage.v1"
	ProductStageReceiptFilename      = ".tetra-product-stage-receipt.v1.json"
)

type ProductTaskOptions struct {
	RepoRoot       string
	TaskID         string
	GraphPath      string
	TaskIOPath     string
	ProofPath      string
	PrivateStage   string
	InvocationArgv []string
}

type ProductImplementationStageReceiptV1 struct {
	Schema                 string                   `json:"schema"`
	TaskID                 string                   `json:"task_id"`
	GraphSHA256            string                   `json:"graph_sha256"`
	TaskIOSHA256           string                   `json:"task_io_sha256"`
	ProofRegistrySHA256    string                   `json:"proof_registry_sha256"`
	ImplementationProducer string                   `json:"implementation_producer"`
	Argv                   []string                 `json:"argv"`
	Outputs                []EvidenceOutputDigestV1 `json:"outputs"`
	StageRootSHA256        string                   `json:"stage_root_sha256"`
}

type productTaskContract struct {
	taskID, producerID string
	outputs            []bootstrapOutputContract
}

type productGraphRegistry struct {
	Schema string `json:"schema"`
	Tasks  []struct {
		ID string `json:"id"`
	} `json:"tasks"`
}

type productProofRegistry struct {
	Schema         string `json:"schema"`
	ProofContracts []struct {
		TaskID string `json:"task_id"`
	} `json:"proof_contracts"`
}

type productTaskIORegistry struct {
	Schema string `json:"schema"`
	Tasks  []struct {
		TaskID string `json:"task_id"`
		Paths  []struct {
			Locator           string   `json:"locator"`
			Kind              string   `json:"kind"`
			Access            string   `json:"access"`
			Producer          string   `json:"producer"`
			ProducerClosure   []string `json:"producer_closure"`
			OutputOwner       string   `json:"output_owner"`
			AvailabilityPhase string   `json:"availability_phase"`
		} `json:"paths"`
		Commands []struct {
			ID             string `json:"id"`
			Class          string `json:"class"`
			ExecutionPhase string `json:"execution_phase"`
			Shell          bool   `json:"shell"`
		} `json:"commands"`
		CommandOutputEdges []struct {
			Locator             string `json:"locator"`
			ProducerCommandID   string `json:"producer_command_id"`
			PublicationBoundary string `json:"publication_boundary"`
		} `json:"command_output_edges"`
	} `json:"tasks"`
}

func ExecuteProductTask(_ context.Context, options ProductTaskOptions) (ProductImplementationStageReceiptV1, error) {
	repo, err := cleanAbsoluteDirectory(options.RepoRoot)
	if err != nil {
		return ProductImplementationStageReceiptV1{}, fmt.Errorf("repository root: %w", err)
	}
	stage, err := cleanAbsolutePath(options.PrivateStage)
	if err != nil {
		return ProductImplementationStageReceiptV1{}, fmt.Errorf("private stage: %w", err)
	}
	if pathWithin(repo, stage) {
		return ProductImplementationStageReceiptV1{}, errors.New("private stage must be outside source repository")
	}
	if err := rejectSymlinkAncestors(stage); err != nil {
		return ProductImplementationStageReceiptV1{}, fmt.Errorf("private stage: %w", err)
	}

	graphBytes, graphDigest, err := readProductAuthority(repo, options.GraphPath, "task graph")
	if err != nil {
		return ProductImplementationStageReceiptV1{}, err
	}
	taskIOBytes, taskIODigest, err := readProductAuthority(repo, options.TaskIOPath, "task-I/O")
	if err != nil {
		return ProductImplementationStageReceiptV1{}, err
	}
	proofBytes, proofDigest, err := readProductAuthority(repo, options.ProofPath, "proof registry")
	if err != nil {
		return ProductImplementationStageReceiptV1{}, err
	}
	contract, err := loadProductTaskContract(options.TaskID, graphBytes, taskIOBytes, proofBytes)
	if err != nil {
		return ProductImplementationStageReceiptV1{}, err
	}
	for _, output := range contract.outputs {
		source := filepath.Join(repo, filepath.FromSlash(output.locator))
		if _, _, err := digestOutput(source, output.kind); err != nil {
			return ProductImplementationStageReceiptV1{}, fmt.Errorf("preflight %s: %w", output.locator, err)
		}
	}
	if _, err := os.Lstat(stage); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return ProductImplementationStageReceiptV1{}, fmt.Errorf("private stage already exists: %s", stage)
		}
		return ProductImplementationStageReceiptV1{}, err
	}
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return ProductImplementationStageReceiptV1{}, err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(stage)
		}
	}()
	outputs := make([]EvidenceOutputDigestV1, 0, len(contract.outputs))
	for _, output := range contract.outputs {
		source := filepath.Join(repo, filepath.FromSlash(output.locator))
		destination := filepath.Join(stage, filepath.FromSlash(output.locator))
		digest, size, err := copyAndDigestOutput(source, destination, output.kind)
		if err != nil {
			return ProductImplementationStageReceiptV1{}, fmt.Errorf("stage %s: %w", output.locator, err)
		}
		outputs = append(outputs, EvidenceOutputDigestV1{
			Locator: output.locator, Kind: evidenceOutputKind(output.kind),
			BytesU64: strconv.FormatUint(size, 10), SHA256: digest,
		})
	}
	receipt := ProductImplementationStageReceiptV1{
		Schema: ProductImplementationStageSchema, TaskID: contract.taskID,
		GraphSHA256: graphDigest, TaskIOSHA256: taskIODigest, ProofRegistrySHA256: proofDigest,
		ImplementationProducer: contract.producerID, Argv: append([]string(nil), options.InvocationArgv...),
		Outputs: outputs, StageRootSHA256: strings.Repeat("0", 64),
	}
	root, err := productStageReceiptRoot(receipt)
	if err != nil {
		return ProductImplementationStageReceiptV1{}, err
	}
	receipt.StageRootSHA256 = root
	if err := writeCanonicalAtomic(filepath.Join(stage, ProductStageReceiptFilename), receipt, 0o600); err != nil {
		return ProductImplementationStageReceiptV1{}, err
	}
	complete = true
	return receipt, nil
}

func readProductAuthority(repo, path, label string) ([]byte, string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(repo, filepath.FromSlash(path))
	}
	clean, err := cleanAbsolutePath(path)
	if err != nil || !pathWithin(repo, clean) {
		return nil, "", fmt.Errorf("%s must be a repository-local regular file", label)
	}
	if err := rejectSymlinkAncestors(clean); err != nil {
		return nil, "", fmt.Errorf("%s: %w", label, err)
	}
	info, err := os.Lstat(clean)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, "", fmt.Errorf("%s must be a repository-local regular file", label)
	}
	input, err := os.ReadFile(clean)
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", label, err)
	}
	if _, err := canonical.Canonicalize(input); err != nil {
		return nil, "", fmt.Errorf("decode %s: %w", label, err)
	}
	digest := sha256.Sum256(input)
	return input, hex.EncodeToString(digest[:]), nil
}

func loadProductTaskContract(taskID string, graphBytes, taskIOBytes, proofBytes []byte) (productTaskContract, error) {
	if !validProductTaskID(taskID) {
		return productTaskContract{}, fmt.Errorf("unsupported product task %q", taskID)
	}
	var graph productGraphRegistry
	if err := strictjson.DecodeExtensible(graphBytes, &graph, strictjson.DefaultLimits()); err != nil ||
		!versionedSchema(graph.Schema, "tetra.v1.roadmap.task-graph.v") {
		return productTaskContract{}, errors.New("task graph schema identity is invalid")
	}
	if countGraphTask(graph.Tasks, taskID) != 1 {
		return productTaskContract{}, fmt.Errorf("product task %q is absent or duplicated in task graph", taskID)
	}
	var proof productProofRegistry
	if err := strictjson.DecodeExtensible(proofBytes, &proof, strictjson.DefaultLimits()); err != nil ||
		!versionedSchema(proof.Schema, "tetra.v1.roadmap.proof-registry.v") {
		return productTaskContract{}, errors.New("proof registry schema identity is invalid")
	}
	if countProofTask(proof.ProofContracts, taskID) != 1 {
		return productTaskContract{}, fmt.Errorf("product task %q is absent or duplicated in proof registry", taskID)
	}
	var registry productTaskIORegistry
	if err := strictjson.DecodeExtensible(taskIOBytes, &registry, strictjson.DefaultLimits()); err != nil ||
		!versionedSchema(registry.Schema, "tetra.v1.roadmap.task-io.v") {
		return productTaskContract{}, errors.New("task-I/O schema identity is invalid")
	}
	var matching []int
	for index := range registry.Tasks {
		if registry.Tasks[index].TaskID == taskID {
			matching = append(matching, index)
		}
	}
	if len(matching) != 1 {
		return productTaskContract{}, fmt.Errorf("product task %q is absent or duplicated in task-I/O", taskID)
	}
	row := registry.Tasks[matching[0]]
	contract := productTaskContract{taskID: taskID}
	for _, command := range row.Commands {
		if command.Class != "implementation_producer" {
			continue
		}
		if contract.producerID != "" || command.ID != taskID+".implementation_producer.0" || command.ExecutionPhase != "implementation" || command.Shell {
			return productTaskContract{}, errors.New("implementation producer command contract is invalid")
		}
		contract.producerID = command.ID
	}
	if contract.producerID == "" {
		return productTaskContract{}, errors.New("implementation producer command is absent")
	}
	pathByLocator := make(map[string]bootstrapOutputContract)
	for _, path := range row.Paths {
		if (path.Access != "write" && path.Access != "read_write") ||
			path.AvailabilityPhase != "implementation" ||
			(path.Producer != taskID && !containsString(path.ProducerClosure, taskID)) ||
			path.OutputOwner != taskID {
			continue
		}
		if err := validateRepositoryLocator(path.Locator); err != nil {
			return productTaskContract{}, fmt.Errorf("output %q: %w", path.Locator, err)
		}
		if path.Kind != "file" && path.Kind != "directory" {
			return productTaskContract{}, fmt.Errorf("output %q has unsupported kind %q", path.Locator, path.Kind)
		}
		if _, exists := pathByLocator[path.Locator]; exists {
			return productTaskContract{}, fmt.Errorf("duplicate implementation output %q", path.Locator)
		}
		pathByLocator[path.Locator] = bootstrapOutputContract{locator: path.Locator, kind: path.Kind}
	}
	seen := make(map[string]bool)
	for _, edge := range row.CommandOutputEdges {
		if edge.ProducerCommandID != contract.producerID {
			continue
		}
		if edge.PublicationBoundary != "PRIVATE_STAGE_BEFORE_INTEGRATION" || seen[edge.Locator] {
			return productTaskContract{}, errors.New("implementation output edge contract is invalid")
		}
		output, exists := pathByLocator[edge.Locator]
		if !exists {
			return productTaskContract{}, fmt.Errorf("implementation output edge %q lacks a task-owned writable path", edge.Locator)
		}
		seen[edge.Locator] = true
		contract.outputs = append(contract.outputs, output)
	}
	if len(contract.outputs) == 0 {
		return productTaskContract{}, errors.New("implementation producer has no declared outputs")
	}
	sort.Slice(contract.outputs, func(i, j int) bool { return contract.outputs[i].locator < contract.outputs[j].locator })
	return contract, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func countGraphTask(tasks []struct {
	ID string `json:"id"`
}, taskID string) int {
	count := 0
	for _, task := range tasks {
		if task.ID == taskID {
			count++
		}
	}
	return count
}

func countProofTask(tasks []struct {
	TaskID string `json:"task_id"`
}, taskID string) int {
	count := 0
	for _, task := range tasks {
		if task.TaskID == taskID {
			count++
		}
	}
	return count
}

func validProductTaskID(value string) bool {
	if !strings.HasPrefix(value, "V1-") || len(value) < 5 || len(value) > 32 {
		return false
	}
	for _, ch := range value[3:] {
		if (ch < '0' || ch > '9') && (ch < 'A' || ch > 'Z') {
			return false
		}
	}
	return true
}

func versionedSchema(value, prefix string) bool {
	if !strings.HasPrefix(value, prefix) || len(value) == len(prefix) {
		return false
	}
	for _, ch := range value[len(prefix):] {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func productStageReceiptRoot(receipt ProductImplementationStageReceiptV1) (string, error) {
	receipt.StageRootSHA256 = strings.Repeat("0", 64)
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("tetra-product-implementation-stage-v1\x00"), jcs...))
	return hex.EncodeToString(digest[:]), nil
}
