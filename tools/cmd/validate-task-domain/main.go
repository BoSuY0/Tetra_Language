package main

import (
	"bytes"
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

const domainVerdictSchema = "tetra.v1.domain-verdict-receipt.v1"

const taskDomainAuthorityDocumentMaxBytes = 64 * 1024 * 1024

func canonicalizeTaskDomainAuthorityDocument(raw []byte) ([]byte, error) {
	return canonical.CanonicalizeBounded(raw, taskDomainAuthorityDocumentMaxBytes)
}

type Options struct {
	RepoRoot, TaskID, ContractPath, ProofCasesPath, RawRoot, Out string
}

type ArtifactObservation struct {
	Locator string `json:"locator"`
	Kind    string `json:"kind"`
	SHA256  string `json:"sha256"`
}

type DomainVerdict struct {
	Schema                     string                `json:"schema"`
	TaskID                     string                `json:"task_id"`
	ContractSHA256             string                `json:"contract_sha256"`
	ProofCasesSHA256           string                `json:"proof_cases_sha256"`
	RawEvidenceRootSHA256      string                `json:"raw_evidence_root_sha256"`
	EvidenceEnvelopeRootSHA256 string                `json:"evidence_envelope_root_sha256"`
	ValidatedArtifactCount     int                   `json:"validated_artifact_count"`
	ArtifactObservations       []ArtifactObservation `json:"artifact_observations"`
	RequiredClaimIDs           []string              `json:"required_claim_ids"`
	ProducerVerdictIgnored     bool                  `json:"producer_verdict_ignored"`
	Verdict                    string                `json:"verdict"`
	VerdictRootSHA256          string                `json:"verdict_root_sha256"`
}

type domainRegistry struct {
	Schema    string `json:"schema"`
	Contracts []struct {
		TaskID            string   `json:"task_id"`
		EvidenceArtifact  string   `json:"evidence_artifact"`
		GeneratedOutputs  []string `json:"generated_outputs"`
		EnvelopeSchema    string   `json:"envelope_schema"`
		ValidatorDispatch struct {
			ArtifactContracts []struct {
				Locator             string  `json:"locator"`
				ContentContractKind string  `json:"content_contract_kind"`
				SchemaID            *string `json:"schema_id"`
				PredicateModuleID   string  `json:"predicate_module_id"`
			} `json:"artifact_contracts"`
			PassPredicate struct {
				RequiredClaimIDs       []string `json:"required_claim_ids"`
				ProofContractSHA256    string   `json:"proof_contract_sha256"`
				ProducerVerdictVisible bool     `json:"producer_verdict_visible"`
			} `json:"pass_predicate"`
		} `json:"validator_dispatch"`
		ProofContractRef struct {
			TaskSemanticSHA256         string `json:"task_semantic_sha256"`
			ProofContractSHA256        string `json:"proof_contract_sha256"`
			ExpandedCaseCount          int    `json:"expanded_case_count"`
			ExpandedCaseManifestSHA256 string `json:"expanded_case_manifest_sha256"`
		} `json:"proof_contract_ref"`
	} `json:"contracts"`
}

type domainContract struct {
	taskID, evidenceArtifact, envelopeSchema, validationReceipt string
	taskSemanticSHA256, proofContractSHA256, caseManifestSHA256 string
	caseCount                                                   int
	requiredClaimIDs                                            []string
	artifacts                                                   []struct {
		locator, kind, schemaID, predicateModuleID string
	}
}

type proofCaseRegistry struct {
	Schema            string `json:"schema"`
	TaskCaseManifests []struct {
		TaskID                     string `json:"task_id"`
		TaskSemanticSHA256         string `json:"task_semantic_sha256"`
		ExpandedCaseCount          int    `json:"expanded_case_count"`
		ExpandedCaseManifestSHA256 string `json:"expanded_case_manifest_sha256"`
		Cases                      []struct {
			CaseID string `json:"case_id"`
		} `json:"cases"`
	} `json:"task_case_manifests"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-task-domain", flag.ContinueOnError)
	flags.SetOutput(stderr)
	taskID := flags.String("task", "", "product task ID")
	contract := flags.String("contract", "", "evidence contract registry")
	proofCases := flags.String("proof-cases", "", "expanded proof cases")
	rawRoot := flags.String("raw-root", "", "immutable raw evidence root")
	out := flags.String("out", "", "scheduler-owned domain verdict")
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 || *taskID == "" || *contract == "" || *proofCases == "" || *rawRoot == "" || *out == "" {
		fmt.Fprintln(stderr, "usage: validate-task-domain --task ID --contract PATH --proof-cases PATH --raw-root ABS --out ABS")
		return 2
	}
	repo, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 23
	}
	verdict, err := ValidateTaskDomain(context.Background(), Options{
		RepoRoot: repo, TaskID: *taskID, ContractPath: *contract,
		ProofCasesPath: *proofCases, RawRoot: *rawRoot, Out: *out,
	})
	if err != nil {
		fmt.Fprintln(stderr, "TASK_DOMAIN_RULE_REJECTED:", err)
		return 23
	}
	raw, err := canonicalJSON(verdict)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 23
	}
	if _, err := stdout.Write(append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 23
	}
	return 0
}

func ValidateTaskDomain(_ context.Context, options Options) (DomainVerdict, error) {
	repo, err := absoluteDirectory(options.RepoRoot)
	if err != nil {
		return DomainVerdict{}, err
	}
	contractPath, err := repositoryFile(repo, options.ContractPath)
	if err != nil {
		return DomainVerdict{}, fmt.Errorf("contract: %w", err)
	}
	proofPath, err := repositoryFile(repo, options.ProofCasesPath)
	if err != nil {
		return DomainVerdict{}, fmt.Errorf("proof cases: %w", err)
	}
	contractRaw, err := os.ReadFile(contractPath)
	if err != nil {
		return DomainVerdict{}, err
	}
	proofRaw, err := os.ReadFile(proofPath)
	if err != nil {
		return DomainVerdict{}, err
	}
	if _, err := canonicalizeTaskDomainAuthorityDocument(contractRaw); err != nil {
		return DomainVerdict{}, fmt.Errorf("contract strict JSON: %w", err)
	}
	if _, err := canonicalizeTaskDomainAuthorityDocument(proofRaw); err != nil {
		return DomainVerdict{}, fmt.Errorf("proof cases strict JSON: %w", err)
	}
	contract, err := loadDomainContract(contractRaw, options.TaskID)
	if err != nil {
		return DomainVerdict{}, err
	}
	if err := validateProofCases(proofRaw, contract); err != nil {
		return DomainVerdict{}, err
	}
	rawRoot, err := absoluteDirectory(options.RawRoot)
	if err != nil {
		return DomainVerdict{}, fmt.Errorf("raw root: %w", err)
	}
	out, err := filepath.Abs(options.Out)
	if err != nil {
		return DomainVerdict{}, err
	}
	out = filepath.Clean(out)
	if pathInside(repo, out) {
		return DomainVerdict{}, errors.New("scheduler-owned domain verdict must be outside the repository")
	}
	if pathInside(rawRoot, out) {
		return DomainVerdict{}, errors.New("domain verdict output may not be inside raw evidence")
	}
	if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return DomainVerdict{}, errors.New("domain verdict output already exists")
		}
		return DomainVerdict{}, err
	}
	rawRootSHA256, _, err := controller.DigestOutputPath(rawRoot, "directory")
	if err != nil {
		return DomainVerdict{}, err
	}
	evidencePath, err := repositoryPath(repo, contract.evidenceArtifact)
	if err != nil {
		return DomainVerdict{}, err
	}
	evidenceRaw, err := os.ReadFile(evidencePath)
	if err != nil {
		return DomainVerdict{}, err
	}
	document, err := envelope.Validate(evidenceRaw)
	if err != nil {
		return DomainVerdict{}, fmt.Errorf("evidence envelope: %w", err)
	}
	if document.Schema != contract.envelopeSchema || document.TaskID != options.TaskID ||
		document.RawEvidenceRootSHA256 != rawRootSHA256 {
		return DomainVerdict{}, errors.New("evidence task or raw-root digest mismatch")
	}
	if !hasBinding(document.SchemaBindings, "evidence-contract-registry", sha256Hex(contractRaw)) ||
		!hasBinding(document.DecisionBindings, "task-semantic-sha256", contract.taskSemanticSHA256) ||
		!hasBinding(document.ABIBindings, "proof-contract-sha256", contract.proofContractSHA256) {
		return DomainVerdict{}, errors.New("evidence contract, task semantic or proof binding mismatch")
	}
	outputs := make(map[string]envelope.OutputDigest, len(document.Outputs))
	for _, output := range document.Outputs {
		outputs[output.Locator] = output
	}
	observations := make([]ArtifactObservation, 0, len(contract.artifacts))
	for _, artifact := range contract.artifacts {
		path, err := repositoryPath(repo, artifact.locator)
		if err != nil {
			return DomainVerdict{}, err
		}
		if artifact.locator == contract.evidenceArtifact {
			digest := sha256Hex(evidenceRaw)
			observations = append(observations, ArtifactObservation{artifact.locator, "EVIDENCE_ENVELOPE", digest})
			continue
		}
		digestKind, envelopeKind, err := artifactKinds(artifact.kind)
		if err != nil {
			return DomainVerdict{}, err
		}
		digest, size, err := controller.DigestOutputPath(path, digestKind)
		if err != nil {
			return DomainVerdict{}, err
		}
		captured, exists := outputs[artifact.locator]
		if !exists || captured.Kind != envelopeKind || captured.SHA256 != digest || captured.BytesU64 != strconv.FormatUint(size, 10) {
			return DomainVerdict{}, fmt.Errorf("artifact %s digest differs from captured output", artifact.locator)
		}
		if artifact.kind == "JSON" {
			raw, err := os.ReadFile(path)
			if err != nil {
				return DomainVerdict{}, err
			}
			jcs, err := canonical.Canonicalize(raw)
			if err != nil || !bytes.Equal(raw, jcs) {
				return DomainVerdict{}, fmt.Errorf("artifact %s is not strict canonical JSON", artifact.locator)
			}
			if artifact.locator == contract.validationReceipt {
				if _, err := validationreceipt.Validate(raw, validationreceipt.Binding{
					TaskID: contract.taskID, EvidenceArtifact: contract.evidenceArtifact,
					SourceCommit: document.SourceCommit, SourceTreeSHA256: document.SourceTreeSHA256,
					RawEvidenceRootSHA256:  rawRootSHA256,
					EvidenceContractSHA256: sha256Hex(contractRaw),
				}); err != nil {
					return DomainVerdict{}, fmt.Errorf("artifact %s: %w", artifact.locator, err)
				}
			}
		}
		observations = append(observations, ArtifactObservation{artifact.locator, artifact.kind, digest})
	}
	sort.Slice(observations, func(i, j int) bool { return observations[i].Locator < observations[j].Locator })
	verdict := DomainVerdict{
		Schema: domainVerdictSchema, TaskID: options.TaskID,
		ContractSHA256: sha256Hex(contractRaw), ProofCasesSHA256: sha256Hex(proofRaw),
		RawEvidenceRootSHA256: rawRootSHA256, EvidenceEnvelopeRootSHA256: document.EnvelopeRootSHA256,
		ValidatedArtifactCount: len(observations), ArtifactObservations: observations,
		RequiredClaimIDs:       append([]string(nil), contract.requiredClaimIDs...),
		ProducerVerdictIgnored: true, Verdict: "PASS", VerdictRootSHA256: strings.Repeat("0", 64),
	}
	root, err := domainVerdictRoot(verdict)
	if err != nil {
		return DomainVerdict{}, err
	}
	verdict.VerdictRootSHA256 = root
	raw, err := canonicalJSON(verdict)
	if err != nil {
		return DomainVerdict{}, err
	}
	if err := writeExclusive(out, raw); err != nil {
		return DomainVerdict{}, err
	}
	return verdict, nil
}

func loadDomainContract(raw []byte, taskID string) (domainContract, error) {
	registry, err := decodeDomainRegistry(raw)
	if err != nil {
		return domainContract{}, err
	}
	return registry.bind(taskID)
}

func decodeDomainRegistry(raw []byte) (domainRegistry, error) {
	var registry domainRegistry
	if err := strictjson.DecodeExtensible(raw, &registry, strictjson.DefaultLimits()); err != nil ||
		!strings.HasPrefix(registry.Schema, "tetra.v1.roadmap.evidence-contracts.v") {
		return domainRegistry{}, errors.New("evidence contract registry identity is invalid")
	}
	return registry, nil
}

func (registry domainRegistry) bind(taskID string) (domainContract, error) {
	var matches []int
	for index := range registry.Contracts {
		if registry.Contracts[index].TaskID == taskID {
			matches = append(matches, index)
		}
	}
	if len(matches) != 1 {
		return domainContract{}, errors.New("task evidence contract is absent or duplicated")
	}
	row := registry.Contracts[matches[0]]
	if row.ValidatorDispatch.PassPredicate.ProducerVerdictVisible ||
		row.ValidatorDispatch.PassPredicate.ProofContractSHA256 != row.ProofContractRef.ProofContractSHA256 ||
		!lowerHexSHA256(row.ProofContractRef.TaskSemanticSHA256) ||
		!lowerHexSHA256(row.ProofContractRef.ProofContractSHA256) ||
		!lowerHexSHA256(row.ProofContractRef.ExpandedCaseManifestSHA256) ||
		row.ProofContractRef.ExpandedCaseCount < 1 ||
		row.EnvelopeSchema == "" ||
		!validRepositoryLocator(row.EvidenceArtifact) {
		return domainContract{}, errors.New("task domain contract is invalid")
	}
	result := domainContract{
		taskID: taskID, evidenceArtifact: row.EvidenceArtifact, envelopeSchema: row.EnvelopeSchema,
		taskSemanticSHA256:  row.ProofContractRef.TaskSemanticSHA256,
		proofContractSHA256: row.ProofContractRef.ProofContractSHA256,
		caseCount:           row.ProofContractRef.ExpandedCaseCount,
		caseManifestSHA256:  row.ProofContractRef.ExpandedCaseManifestSHA256,
		requiredClaimIDs:    append([]string(nil), row.ValidatorDispatch.PassPredicate.RequiredClaimIDs...),
	}
	if len(result.requiredClaimIDs) == 0 {
		return domainContract{}, errors.New("task domain contract has no required claims")
	}
	claimSeen := map[string]bool{}
	for _, claimID := range result.requiredClaimIDs {
		if claimID == "" || claimSeen[claimID] {
			return domainContract{}, errors.New("required claims must be nonempty and unique")
		}
		claimSeen[claimID] = true
	}
	seen := map[string]bool{}
	expectedReceipt, err := validationreceipt.ExpectedLocator(taskID, row.EvidenceArtifact)
	if err != nil {
		return domainContract{}, err
	}
	for _, artifact := range row.ValidatorDispatch.ArtifactContracts {
		if !validArtifactLocator(artifact.Locator) || seen[artifact.Locator] {
			return domainContract{}, errors.New("artifact contract locator is invalid or duplicated")
		}
		seen[artifact.Locator] = true
		schemaID := ""
		if artifact.SchemaID != nil {
			schemaID = *artifact.SchemaID
		}
		result.artifacts = append(result.artifacts, struct {
			locator, kind, schemaID, predicateModuleID string
		}{artifact.Locator, artifact.ContentContractKind, schemaID, artifact.PredicateModuleID})
		if artifact.Locator == expectedReceipt {
			expectedSchemaID, err := validationreceipt.ExpectedSchemaID(taskID, expectedReceipt)
			if err != nil {
				return domainContract{}, err
			}
			if artifact.ContentContractKind != "JSON" || schemaID != expectedSchemaID ||
				artifact.PredicateModuleID != "DECLARED_JSON_OUTPUT_V1" {
				return domainContract{}, errors.New("validation-only receipt contract is invalid")
			}
			result.validationReceipt = expectedReceipt
		}
	}
	if !seen[result.evidenceArtifact] {
		return domainContract{}, errors.New("evidence artifact is absent from artifact contracts")
	}
	generated := map[string]bool{}
	for _, locator := range row.GeneratedOutputs {
		if !validArtifactLocator(locator) || generated[locator] {
			return domainContract{}, errors.New("generated output is invalid or duplicated")
		}
		generated[locator] = true
	}
	if !generated[result.evidenceArtifact] {
		return domainContract{}, errors.New("evidence artifact is absent from generated outputs")
	}
	if seen[expectedReceipt] != generated[expectedReceipt] {
		return domainContract{}, errors.New(
			"validation-only receipt artifact and generated output differ",
		)
	}
	return result, nil
}

func validateProofCases(raw []byte, contract domainContract) error {
	var registry proofCaseRegistry
	if err := strictjson.DecodeExtensible(raw, &registry, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("proof case registry strict JSON: %w", err)
	}
	if !strings.HasPrefix(registry.Schema, "tetra.v1.roadmap.proof-case-manifest.v") &&
		!strings.HasPrefix(registry.Schema, "tetra.v1.roadmap.proof-cases.v") {
		return errors.New("proof case registry identity is invalid")
	}
	var matches []int
	for index := range registry.TaskCaseManifests {
		if registry.TaskCaseManifests[index].TaskID == contract.taskID {
			matches = append(matches, index)
		}
	}
	if len(matches) != 1 {
		return errors.New("task proof case manifest is absent or duplicated")
	}
	row := registry.TaskCaseManifests[matches[0]]
	if row.TaskSemanticSHA256 != contract.taskSemanticSHA256 ||
		row.ExpandedCaseCount != contract.caseCount ||
		row.ExpandedCaseManifestSHA256 != contract.caseManifestSHA256 ||
		len(row.Cases) != contract.caseCount {
		return errors.New("proof case manifest binding mismatch")
	}
	seen := map[string]bool{}
	for _, proofCase := range row.Cases {
		if proofCase.CaseID == "" || seen[proofCase.CaseID] || !strings.HasPrefix(proofCase.CaseID, contract.taskID+".") {
			return errors.New("proof case identity is invalid or duplicated")
		}
		seen[proofCase.CaseID] = true
	}
	return nil
}

func domainVerdictRoot(verdict DomainVerdict) (string, error) {
	verdict.VerdictRootSHA256 = strings.Repeat("0", 64)
	raw, err := canonicalJSON(verdict)
	if err != nil {
		return "", err
	}
	return sha256Hex(append([]byte("tetra-domain-verdict-receipt-v1\x00"), raw...)), nil
}

func hasBinding(bindings []envelope.DigestBinding, id, digest string) bool {
	for _, binding := range bindings {
		if binding.ID == id && binding.SHA256 == digest {
			return true
		}
	}
	return false
}

func artifactKinds(kind string) (string, string, error) {
	switch kind {
	case "BYTES", "JSON", "EVIDENCE_ENVELOPE":
		return "file", "FILE", nil
	case "TREE":
		return "directory", "TREE", nil
	default:
		return "", "", fmt.Errorf("unsupported artifact content kind %q", kind)
	}
}

func absoluteDirectory(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	absolute = filepath.Clean(absolute)
	info, err := os.Lstat(absolute)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("path is not a non-symlink directory")
	}
	return absolute, nil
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

func canonicalJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(raw)
}

func writeExclusive(path string, raw []byte) error {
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
