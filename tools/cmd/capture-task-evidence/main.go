package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/controller"
	"tetra_language/tools/internal/validationreceipt"
)

type Options struct {
	RepoRoot, GitPath, TaskID, ContractPath, RawRoot, Out string
	Argv                                                  []string
}

type evidenceContractRegistry struct {
	Schema    string `json:"schema"`
	Contracts []struct {
		TaskID        string `json:"task_id"`
		EvidenceClass string `json:"evidence_class"`
		Producer      struct {
			SourcePackage   string `json:"source_package"`
			BinaryName      string `json:"binary_name"`
			CommandID       string `json:"command_id"`
			ProcessIdentity string `json:"process_identity"`
			Writes          string `json:"writes"`
		} `json:"producer"`
		EvidenceArtifact  string   `json:"evidence_artifact"`
		GeneratedOutputs  []string `json:"generated_outputs"`
		ValidatorDispatch struct {
			ArtifactContracts []struct {
				Locator             string  `json:"locator"`
				ContentContractKind string  `json:"content_contract_kind"`
				SchemaID            *string `json:"schema_id"`
				PredicateModuleID   string  `json:"predicate_module_id"`
			} `json:"artifact_contracts"`
		} `json:"validator_dispatch"`
		TaskSpecificRequirements []struct {
			ArtifactValidators []struct {
				Locator string `json:"locator"`
			} `json:"artifact_validators"`
			OrderedCommandIDs []string `json:"ordered_command_ids"`
		} `json:"task_specific_requirements"`
		EnvelopeSchema    string `json:"envelope_schema"`
		PromotionEligible bool   `json:"promotion_eligible"`
		ProofContractRef  struct {
			TaskSemanticSHA256  string `json:"task_semantic_sha256"`
			ProofContractSHA256 string `json:"proof_contract_sha256"`
		} `json:"proof_contract_ref"`
	} `json:"contracts"`
}

type boundContract struct {
	taskID, evidenceClass, producerIdentity, evidenceArtifact string
	taskSemanticSHA256, proofContractSHA256                   string
	validationReceipt                                         string
	privateReceipts                                           []struct {
		locator, schemaID string
	}
	artifacts []struct {
		locator, kind, schemaID, predicateModuleID string
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("capture-task-evidence", flag.ContinueOnError)
	flags.SetOutput(stderr)
	taskID := flags.String("task", "", "product task ID")
	contractPath := flags.String("contract", "", "evidence contract registry")
	rawRoot := flags.String("raw-root", "", "external immutable raw evidence root")
	out := flags.String("out", "", "declared evidence artifact")
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 || *taskID == "" || *contractPath == "" || *rawRoot == "" || *out == "" {
		fmt.Fprintln(stderr, "usage: capture-task-evidence --task ID --contract PATH --raw-root ABS --out PATH")
		return 2
	}
	repo, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	document, err := Capture(context.Background(), Options{
		RepoRoot: repo, GitPath: "/usr/bin/git", TaskID: *taskID, ContractPath: *contractPath,
		RawRoot: *rawRoot, Out: *out, Argv: append([]string{"capture-task-evidence"}, argv...),
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw, err := json.Marshal(document)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := stdout.Write(append(jcs, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func Capture(ctx context.Context, options Options) (envelope.Document, error) {
	repo, err := filepath.Abs(options.RepoRoot)
	if err != nil {
		return envelope.Document{}, err
	}
	repo = filepath.Clean(repo)
	if info, err := os.Lstat(repo); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return envelope.Document{}, errors.New("repository root must be a non-symlink directory")
	}
	contractPath, err := repositoryFile(repo, options.ContractPath)
	if err != nil {
		return envelope.Document{}, fmt.Errorf("evidence contract: %w", err)
	}
	contractBytes, err := os.ReadFile(contractPath)
	if err != nil {
		return envelope.Document{}, err
	}
	if _, err := canonical.Canonicalize(contractBytes); err != nil {
		return envelope.Document{}, fmt.Errorf("evidence contract strict JSON: %w", err)
	}
	contract, err := loadContract(contractBytes, options.TaskID)
	if err != nil {
		return envelope.Document{}, err
	}
	out, err := repositoryPath(repo, options.Out)
	if err != nil || out != filepath.Join(repo, filepath.FromSlash(contract.evidenceArtifact)) {
		return envelope.Document{}, errors.New("output does not equal the declared evidence artifact")
	}
	if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return envelope.Document{}, errors.New("declared evidence artifact already exists")
		}
		return envelope.Document{}, err
	}
	rawRoot, err := filepath.Abs(options.RawRoot)
	if err != nil {
		return envelope.Document{}, err
	}
	rawRoot = filepath.Clean(rawRoot)
	if pathInside(repo, rawRoot) {
		return envelope.Document{}, errors.New("raw evidence root must be outside the repository")
	}
	rawInfo, err := os.Lstat(rawRoot)
	if err != nil || !rawInfo.IsDir() || rawInfo.Mode()&os.ModeSymlink != 0 {
		return envelope.Document{}, errors.New("raw evidence root must be a non-symlink directory")
	}
	commit, sourceTree, err := controller.InspectCleanGitSource(ctx, options.GitPath, repo)
	if err != nil {
		return envelope.Document{}, err
	}
	rawDigest, _, err := controller.DigestOutputPath(rawRoot, "directory")
	if err != nil {
		return envelope.Document{}, fmt.Errorf("raw evidence root: %w", err)
	}
	contractDigest := sha256Hex(contractBytes)
	createdReceiptPaths := make([]string, 0, 1+len(contract.privateReceipts))
	defer func() {
		for _, path := range createdReceiptPaths {
			_ = os.Remove(path)
		}
	}()
	if contract.validationReceipt != "" {
		receiptRaw, err := validationreceipt.Seal(validationreceipt.Binding{
			TaskID: contract.taskID, EvidenceArtifact: contract.evidenceArtifact,
			SourceCommit: commit, SourceTreeSHA256: sourceTree,
			RawEvidenceRootSHA256:  rawDigest,
			EvidenceContractSHA256: contractDigest,
		})
		if err != nil {
			return envelope.Document{}, err
		}
		receiptPath, err := repositoryPath(repo, contract.validationReceipt)
		if err != nil {
			return envelope.Document{}, err
		}
		if _, err := os.Lstat(receiptPath); !errors.Is(err, fs.ErrNotExist) {
			if err == nil {
				return envelope.Document{}, errors.New("validation-only receipt already exists")
			}
			return envelope.Document{}, err
		}
		createdReceiptPaths = append(createdReceiptPaths, receiptPath)
		if err := writeEvidenceArtifact(receiptPath, receiptRaw); err != nil {
			return envelope.Document{}, fmt.Errorf(
				"write validation-only receipt: %w", err,
			)
		}
	}
	for _, privateReceipt := range contract.privateReceipts {
		receiptPath, err := repositoryPath(repo, privateReceipt.locator)
		if err != nil {
			return envelope.Document{}, err
		}
		if _, err := os.Lstat(receiptPath); !errors.Is(err, fs.ErrNotExist) {
			if err == nil {
				return envelope.Document{}, errors.New("private raw evidence receipt already exists")
			}
			return envelope.Document{}, err
		}
		receiptRaw, err := validationreceipt.SealPrivate(
			validationreceipt.PrivateBinding{
				TaskID: contract.taskID, EvidenceArtifact: contract.evidenceArtifact,
				ReceiptLocator: privateReceipt.locator, SchemaID: privateReceipt.schemaID,
				SourceCommit: commit, SourceTreeSHA256: sourceTree,
				RawEvidenceRootSHA256:  rawDigest,
				EvidenceContractSHA256: contractDigest,
			},
			rawRoot,
		)
		if err != nil {
			return envelope.Document{}, err
		}
		createdReceiptPaths = append(createdReceiptPaths, receiptPath)
		if err := writeEvidenceArtifact(receiptPath, receiptRaw); err != nil {
			return envelope.Document{}, fmt.Errorf(
				"write private raw evidence receipt: %w", err,
			)
		}
	}
	outputs := make([]envelope.OutputDigest, 0, len(contract.artifacts))
	for _, artifact := range contract.artifacts {
		if artifact.locator == contract.evidenceArtifact {
			continue
		}
		path, err := repositoryPath(repo, artifact.locator)
		if err != nil {
			return envelope.Document{}, fmt.Errorf("artifact %s: %w", artifact.locator, err)
		}
		digestKind, envelopeKind, err := artifactKinds(artifact.kind)
		if err != nil {
			return envelope.Document{}, fmt.Errorf("artifact %s: %w", artifact.locator, err)
		}
		digest, size, err := controller.DigestOutputPath(path, digestKind)
		if err != nil {
			return envelope.Document{}, fmt.Errorf("artifact %s: %w", artifact.locator, err)
		}
		outputs = append(outputs, envelope.OutputDigest{
			Locator: artifact.locator, Kind: envelopeKind,
			BytesU64: strconv.FormatUint(size, 10), SHA256: digest,
		})
	}
	if len(outputs) == 0 {
		return envelope.Document{}, errors.New("evidence contract has no independently capturable implementation output")
	}
	sort.Slice(outputs, func(i, j int) bool { return outputs[i].Locator < outputs[j].Locator })
	parentEvidence, err := parentEvidenceDigests(rawRoot)
	if err != nil {
		return envelope.Document{}, err
	}
	schemaPath := filepath.Join(repo, "docs/contracts/release/evidence-envelope.v1.schema.json")
	schemaBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		return envelope.Document{}, err
	}
	executable, err := os.Executable()
	if err != nil {
		return envelope.Document{}, err
	}
	executableBytes, err := os.ReadFile(executable)
	if err != nil {
		return envelope.Document{}, err
	}
	scopedRoot, err := scopedInputRoot(commit, sourceTree, rawDigest, contractDigest, contract)
	if err != nil {
		return envelope.Document{}, err
	}
	document := envelope.Document{
		Schema: envelope.SchemaID, TaskID: options.TaskID,
		RunID:        strings.ToLower(options.TaskID) + "-" + rawDigest[:24],
		SourceCommit: commit, SourceTreeSHA256: sourceTree, SourceWorktreeClean: true,
		ScopedInputRootSHA256: scopedRoot, ProducerIdentity: contract.producerIdentity,
		Argv:                append([]string(nil), options.Argv...),
		EnvironmentBindings: []envelope.DigestBinding{{ID: "raw-evidence-root", SHA256: rawDigest}},
		DecisionBindings:    []envelope.DigestBinding{{ID: "task-semantic-sha256", SHA256: contract.taskSemanticSHA256}},
		ABIBindings:         []envelope.DigestBinding{{ID: "proof-contract-sha256", SHA256: contract.proofContractSHA256}},
		SchemaBindings: []envelope.DigestBinding{
			{ID: "evidence-contract-registry", SHA256: contractDigest},
			{ID: "evidence-envelope-schema", SHA256: sha256Hex(schemaBytes)},
		},
		ToolchainBindings: []envelope.DigestBinding{{ID: "capture-task-evidence-executable", SHA256: sha256Hex(executableBytes)}},
		ProfileBindings:   []envelope.DigestBinding{{ID: "evidence-class:" + contract.evidenceClass, SHA256: sha256Hex([]byte(contract.evidenceClass))}},
		Outputs:           outputs, ParentEvidenceSHA256: parentEvidence, RawEvidenceRootSHA256: rawDigest,
		Verdict: "PASS",
		Nonclaims: []string{
			"PRODUCER_VERDICT_IS_NOT_INDEPENDENT_ACCEPTANCE",
			"NO_RELEASE_OR_PROMOTION_AUTHORITY",
		},
		EnvelopeRootSHA256: strings.Repeat("0", 64),
	}
	raw, err := envelope.SealRoot(document)
	if err != nil {
		return envelope.Document{}, err
	}
	if err := writeEvidenceArtifact(out, raw); err != nil {
		return envelope.Document{}, err
	}
	validated, err := envelope.Validate(raw)
	if err == nil {
		createdReceiptPaths = nil
	}
	return validated, err
}

func loadContract(raw []byte, taskID string) (boundContract, error) {
	registry, err := decodeEvidenceContractRegistry(raw)
	if err != nil {
		return boundContract{}, err
	}
	return registry.bind(taskID)
}

func decodeEvidenceContractRegistry(raw []byte) (evidenceContractRegistry, error) {
	var registry evidenceContractRegistry
	if err := strictjson.DecodeExtensible(raw, &registry, strictjson.DefaultLimits()); err != nil ||
		!strings.HasPrefix(registry.Schema, "tetra.v1.roadmap.evidence-contracts.v") {
		return evidenceContractRegistry{}, errors.New("evidence contract registry identity is invalid")
	}
	return registry, nil
}

func (registry evidenceContractRegistry) bind(taskID string) (boundContract, error) {
	var matches []int
	for index := range registry.Contracts {
		if registry.Contracts[index].TaskID == taskID {
			matches = append(matches, index)
		}
	}
	if len(matches) != 1 {
		return boundContract{}, errors.New("task evidence contract is absent or duplicated")
	}
	row := registry.Contracts[matches[0]]
	if row.EnvelopeSchema != envelope.SchemaID ||
		row.Producer.SourcePackage != "tools/cmd/capture-task-evidence" ||
		row.Producer.BinaryName != "capture-task-evidence" ||
		row.Producer.CommandID != taskID+".producer.0" ||
		row.Producer.Writes != row.EvidenceArtifact ||
		row.Producer.ProcessIdentity == "" ||
		!lowerHexSHA256(row.ProofContractRef.TaskSemanticSHA256) ||
		!lowerHexSHA256(row.ProofContractRef.ProofContractSHA256) {
		return boundContract{}, errors.New("task evidence producer contract is invalid")
	}
	if !validRepositoryLocator(row.EvidenceArtifact) {
		return boundContract{}, errors.New("evidence artifact locator is invalid")
	}
	result := boundContract{
		taskID: taskID, evidenceClass: row.EvidenceClass, producerIdentity: row.Producer.ProcessIdentity,
		evidenceArtifact: row.EvidenceArtifact, taskSemanticSHA256: row.ProofContractRef.TaskSemanticSHA256,
		proofContractSHA256: row.ProofContractRef.ProofContractSHA256,
	}
	seen := map[string]bool{}
	for _, artifact := range row.ValidatorDispatch.ArtifactContracts {
		if !validArtifactLocator(artifact.Locator) || seen[artifact.Locator] {
			return boundContract{}, errors.New("artifact contract locator is invalid or duplicated")
		}
		seen[artifact.Locator] = true
		schemaID := ""
		if artifact.SchemaID != nil {
			schemaID = *artifact.SchemaID
		}
		result.artifacts = append(result.artifacts, struct {
			locator, kind, schemaID, predicateModuleID string
		}{artifact.Locator, artifact.ContentContractKind, schemaID, artifact.PredicateModuleID})
	}
	if !seen[row.EvidenceArtifact] {
		return boundContract{}, errors.New("evidence artifact is absent from validator dispatch")
	}
	generated := map[string]bool{}
	for _, locator := range row.GeneratedOutputs {
		if !validArtifactLocator(locator) || generated[locator] {
			return boundContract{}, errors.New("generated output is invalid or duplicated")
		}
		generated[locator] = true
	}
	if !generated[row.EvidenceArtifact] {
		return boundContract{}, errors.New("evidence artifact is absent from generated outputs")
	}
	commandOwners := map[string][]string{}
	for _, requirement := range row.TaskSpecificRequirements {
		for _, validator := range requirement.ArtifactValidators {
			if !validArtifactLocator(validator.Locator) {
				return boundContract{}, errors.New("task-specific artifact locator is invalid")
			}
			if _, exists := commandOwners[validator.Locator]; exists {
				return boundContract{}, errors.New("task-specific artifact locator is duplicated")
			}
			commandOwners[validator.Locator] = append(
				[]string(nil), requirement.OrderedCommandIDs...,
			)
		}
	}
	expectedReceipt, err := validationreceipt.ExpectedLocator(taskID, row.EvidenceArtifact)
	if err != nil {
		return boundContract{}, err
	}
	if seen[expectedReceipt] != generated[expectedReceipt] {
		return boundContract{}, errors.New(
			"validation-only receipt artifact and generated output differ",
		)
	}
	if generated[expectedReceipt] {
		for _, artifact := range result.artifacts {
			if artifact.locator != expectedReceipt {
				continue
			}
			expectedSchemaID, err := validationreceipt.ExpectedSchemaID(taskID, expectedReceipt)
			if err != nil {
				return boundContract{}, err
			}
			if artifact.kind != "JSON" || artifact.schemaID != expectedSchemaID ||
				artifact.predicateModuleID != "DECLARED_JSON_OUTPUT_V1" {
				return boundContract{}, errors.New("validation-only receipt contract is invalid")
			}
			result.validationReceipt = expectedReceipt
			break
		}
		if result.validationReceipt == "" {
			return boundContract{}, errors.New("validation-only receipt is absent from validator dispatch")
		}
	}
	for locator := range generated {
		if locator == row.EvidenceArtifact || !strings.HasSuffix(locator, "-private.json") {
			continue
		}
		owners := commandOwners[locator]
		if len(owners) != 1 || owners[0] != taskID+".producer.0" {
			continue
		}
		var matched bool
		for _, artifact := range result.artifacts {
			if artifact.locator != locator {
				continue
			}
			expectedSchemaID, err := validationreceipt.ExpectedSchemaID(taskID, locator)
			if err != nil {
				return boundContract{}, err
			}
			if artifact.kind != "JSON" || artifact.schemaID != expectedSchemaID ||
				artifact.predicateModuleID != "DECLARED_JSON_OUTPUT_V1" {
				return boundContract{}, errors.New("private raw evidence receipt contract is invalid")
			}
			result.privateReceipts = append(result.privateReceipts, struct {
				locator, schemaID string
			}{locator, expectedSchemaID})
			matched = true
			break
		}
		if !matched {
			return boundContract{}, errors.New(
				"private raw evidence receipt is absent from validator dispatch",
			)
		}
	}
	sort.Slice(result.privateReceipts, func(i, j int) bool {
		return result.privateReceipts[i].locator < result.privateReceipts[j].locator
	})
	return result, nil
}

func parentEvidenceDigests(rawRoot string) ([]string, error) {
	var values []string
	err := filepath.WalkDir(rawRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink is forbidden in raw evidence: %s", path)
		}
		if entry.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var identity struct {
			Schema string `json:"schema"`
		}
		if strictjson.DecodeExtensible(raw, &identity, strictjson.DefaultLimits()) != nil ||
			identity.Schema != envelope.SchemaID {
			return nil
		}
		if _, err := envelope.Validate(raw); err != nil {
			return fmt.Errorf("predecessor evidence %s: %w", path, err)
		}
		values = append(values, sha256Hex(raw))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(values)
	for index := 1; index < len(values); index++ {
		if values[index-1] == values[index] {
			return nil, errors.New("duplicate predecessor evidence bytes")
		}
	}
	return values, nil
}

func scopedInputRoot(commit, sourceTree, rawDigest, contractDigest string, contract boundContract) (string, error) {
	value := struct {
		SourceCommit       string `json:"source_commit"`
		SourceTreeSHA256   string `json:"source_tree_sha256"`
		RawRootSHA256      string `json:"raw_root_sha256"`
		ContractSHA256     string `json:"contract_sha256"`
		TaskSemanticSHA256 string `json:"task_semantic_sha256"`
		ProofSHA256        string `json:"proof_contract_sha256"`
	}{commit, sourceTree, rawDigest, contractDigest, contract.taskSemanticSHA256, contract.proofContractSHA256}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	return sha256Hex(append([]byte("tetra-product-scoped-input-v1\x00"), jcs...)), nil
}

func artifactKinds(kind string) (string, string, error) {
	switch kind {
	case "BYTES", "JSON", "EVIDENCE_ENVELOPE":
		return "file", "FILE", nil
	case "TREE":
		return "directory", "TREE", nil
	default:
		return "", "", fmt.Errorf("unsupported content contract kind %q", kind)
	}
}

func repositoryFile(repo, value string) (string, error) {
	path, err := repositoryPath(repo, value)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("path is not a regular repository file")
	}
	return path, nil
}

func repositoryPath(repo, value string) (string, error) {
	path := value
	if !filepath.IsAbs(path) {
		path = filepath.Join(repo, filepath.FromSlash(value))
	}
	path = filepath.Clean(path)
	if !pathInside(repo, path) {
		return "", errors.New("path escapes repository root")
	}
	return path, nil
}

func pathInside(root, path string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func validRepositoryLocator(value string) bool {
	if value == "" || filepath.IsAbs(value) || strings.Contains(value, "\\") || strings.ContainsRune(value, 0) {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
	return clean == value && clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func validArtifactLocator(value string) bool {
	if validRepositoryLocator(value) {
		return true
	}
	const prefix = "publication-effect://"
	if !strings.HasPrefix(value, prefix) || strings.Contains(value, "\\") || strings.ContainsRune(value, 0) {
		return false
	}
	suffix := strings.TrimPrefix(value, prefix)
	return suffix != "" && !strings.Contains(suffix, "//") && !strings.Contains(suffix, "/../") &&
		!strings.HasPrefix(suffix, "../") && !strings.HasSuffix(suffix, "/..")
}

func lowerHexSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func sha256Hex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func writeEvidenceArtifact(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}
