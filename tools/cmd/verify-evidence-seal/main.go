package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/controller"
)

const (
	domainVerdictSchema = "tetra.v1.domain-verdict-receipt.v1"
	sealVerdictSchema   = "tetra.v1.evidence-seal-verdict.v1"
)

type Options struct {
	RepoRoot, TaskID, ContractPath, EvidencePath, DomainVerdictPath string
}

type artifactObservationWire struct {
	Locator string `json:"locator"`
	Kind    string `json:"kind"`
	SHA256  string `json:"sha256"`
}

type domainVerdictWire struct {
	Schema                     string                    `json:"schema"`
	TaskID                     string                    `json:"task_id"`
	ContractSHA256             string                    `json:"contract_sha256"`
	ProofCasesSHA256           string                    `json:"proof_cases_sha256"`
	RawEvidenceRootSHA256      string                    `json:"raw_evidence_root_sha256"`
	EvidenceEnvelopeRootSHA256 string                    `json:"evidence_envelope_root_sha256"`
	ValidatedArtifactCount     int                       `json:"validated_artifact_count"`
	ArtifactObservations       []artifactObservationWire `json:"artifact_observations"`
	RequiredClaimIDs           []string                  `json:"required_claim_ids"`
	ProducerVerdictIgnored     bool                      `json:"producer_verdict_ignored"`
	Verdict                    string                    `json:"verdict"`
	VerdictRootSHA256          string                    `json:"verdict_root_sha256"`
}

type SealVerdict struct {
	Schema                     string                    `json:"schema"`
	TaskID                     string                    `json:"task_id"`
	ContractSHA256             string                    `json:"contract_sha256"`
	EvidenceSHA256             string                    `json:"evidence_sha256"`
	EvidenceEnvelopeRootSHA256 string                    `json:"evidence_envelope_root_sha256"`
	DomainVerdictSHA256        string                    `json:"domain_verdict_sha256"`
	DomainVerdictRootSHA256    string                    `json:"domain_verdict_root_sha256"`
	ArtifactObservations       []artifactObservationWire `json:"artifact_observations"`
	ArtifactRootSHA256         string                    `json:"artifact_root_sha256"`
	RequiredClaimIDs           []string                  `json:"required_claim_ids"`
	ProducerVerdictIgnored     bool                      `json:"producer_verdict_ignored"`
	Verdict                    string                    `json:"verdict"`
	SealRootSHA256             string                    `json:"seal_root_sha256"`
}

type sealContractRegistry struct {
	Schema    string `json:"schema"`
	Contracts []struct {
		TaskID           string `json:"task_id"`
		EvidenceArtifact string `json:"evidence_artifact"`
		EnvelopeSchema   string `json:"envelope_schema"`
		SealVerifier     struct {
			SourcePackage      string `json:"source_package"`
			BinaryName         string `json:"binary_name"`
			CommandID          string `json:"command_id"`
			ProcessIdentity    string `json:"process_identity"`
			CandidateExecution bool   `json:"candidate_execution"`
			Writes             string `json:"writes"`
		} `json:"seal_verifier"`
		ValidatorDispatch struct {
			ArtifactContracts []struct {
				Locator             string `json:"locator"`
				ContentContractKind string `json:"content_contract_kind"`
			} `json:"artifact_contracts"`
			PassPredicate struct {
				RequiredClaimIDs       []string `json:"required_claim_ids"`
				ProofContractSHA256    string   `json:"proof_contract_sha256"`
				ProducerVerdictVisible bool     `json:"producer_verdict_visible"`
			} `json:"pass_predicate"`
		} `json:"validator_dispatch"`
		ProofContractRef struct {
			TaskSemanticSHA256  string `json:"task_semantic_sha256"`
			ProofContractSHA256 string `json:"proof_contract_sha256"`
		} `json:"proof_contract_ref"`
	} `json:"contracts"`
}

type sealContract struct {
	taskID              string
	evidenceArtifact    string
	envelopeSchema      string
	taskSemanticSHA256  string
	proofContractSHA256 string
	requiredClaimIDs    []string
	artifacts           []struct{ locator, kind string }
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("verify-evidence-seal", flag.ContinueOnError)
	flags.SetOutput(stderr)
	taskID := flags.String("task", "", "product task ID")
	contract := flags.String("contract", "", "evidence contract registry")
	evidencePath := flags.String("evidence", "", "declared evidence envelope artifact")
	domainVerdict := flags.String("domain-verdict", "", "scheduler-owned domain verdict")
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 || *taskID == "" || *contract == "" || *evidencePath == "" || *domainVerdict == "" {
		fmt.Fprintln(stderr, "usage: verify-evidence-seal --task ID --contract PATH --evidence PATH --domain-verdict PATH")
		return 2
	}
	repo, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 23
	}
	verdict, err := Verify(Options{
		RepoRoot: repo, TaskID: *taskID, ContractPath: *contract,
		EvidencePath: *evidencePath, DomainVerdictPath: *domainVerdict,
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

func Verify(options Options) (SealVerdict, error) {
	repo, err := absoluteDirectory(options.RepoRoot)
	if err != nil {
		return SealVerdict{}, err
	}
	contractPath, err := repositoryFile(repo, options.ContractPath)
	if err != nil {
		return SealVerdict{}, err
	}
	evidencePath, err := repositoryFile(repo, options.EvidencePath)
	if err != nil {
		return SealVerdict{}, err
	}
	domainPath, err := schedulerOwnedFile(repo, options.DomainVerdictPath)
	if err != nil {
		return SealVerdict{}, err
	}
	contractRaw, err := os.ReadFile(contractPath)
	if err != nil {
		return SealVerdict{}, err
	}
	evidenceRaw, err := os.ReadFile(evidencePath)
	if err != nil {
		return SealVerdict{}, err
	}
	domainRaw, err := os.ReadFile(domainPath)
	if err != nil {
		return SealVerdict{}, err
	}
	if _, err := canonical.Canonicalize(contractRaw); err != nil {
		return SealVerdict{}, fmt.Errorf("contract strict JSON: %w", err)
	}
	domainJCS, err := canonical.Canonicalize(domainRaw)
	if err != nil || !bytes.Equal(domainRaw, domainJCS) {
		return SealVerdict{}, errors.New("domain verdict is not strict canonical JSON")
	}
	contract, err := loadSealContract(contractRaw, options.TaskID)
	if err != nil {
		return SealVerdict{}, err
	}
	expectedEvidencePath, err := repositoryPath(repo, contract.evidenceArtifact)
	if err != nil || expectedEvidencePath != evidencePath {
		return SealVerdict{}, errors.New("evidence artifact does not equal contract locator")
	}
	document, err := envelope.Validate(evidenceRaw)
	if err != nil {
		return SealVerdict{}, err
	}
	if document.Schema != contract.envelopeSchema || document.TaskID != options.TaskID ||
		!hasBinding(document.SchemaBindings, "evidence-contract-registry", sha256Hex(contractRaw)) ||
		!hasBinding(document.DecisionBindings, "task-semantic-sha256", contract.taskSemanticSHA256) ||
		!hasBinding(document.ABIBindings, "proof-contract-sha256", contract.proofContractSHA256) {
		return SealVerdict{}, errors.New("evidence identity or authority binding mismatch")
	}
	var domain domainVerdictWire
	if err := strictjson.Decode(domainRaw, &domain, strictjson.DefaultLimits()); err != nil {
		return SealVerdict{}, err
	}
	if domain.Schema != domainVerdictSchema || domain.TaskID != options.TaskID ||
		domain.ContractSHA256 != sha256Hex(contractRaw) ||
		domain.EvidenceEnvelopeRootSHA256 != document.EnvelopeRootSHA256 ||
		!domain.ProducerVerdictIgnored || domain.Verdict != "PASS" ||
		!reflect.DeepEqual(domain.RequiredClaimIDs, contract.requiredClaimIDs) {
		return SealVerdict{}, errors.New("domain verdict identity, claims or claim-blind state mismatch")
	}
	wantDomainRoot := domain.VerdictRootSHA256
	domain.VerdictRootSHA256 = strings.Repeat("0", 64)
	domainRootRaw, err := canonicalJSON(domain)
	if err != nil || sha256Hex(append([]byte("tetra-domain-verdict-receipt-v1\x00"), domainRootRaw...)) != wantDomainRoot {
		return SealVerdict{}, errors.New("domain verdict root mismatch")
	}
	domain.VerdictRootSHA256 = wantDomainRoot
	outputs := make(map[string]envelope.OutputDigest, len(document.Outputs))
	for _, output := range document.Outputs {
		outputs[output.Locator] = output
	}
	observations := make([]artifactObservationWire, 0, len(contract.artifacts))
	for _, artifact := range contract.artifacts {
		path, err := repositoryPath(repo, artifact.locator)
		if err != nil {
			return SealVerdict{}, err
		}
		if artifact.locator == contract.evidenceArtifact {
			observations = append(observations, artifactObservationWire{
				Locator: artifact.locator, Kind: "EVIDENCE_ENVELOPE", SHA256: sha256Hex(evidenceRaw),
			})
			continue
		}
		digestKind, envelopeKind, err := artifactKinds(artifact.kind)
		if err != nil {
			return SealVerdict{}, err
		}
		digest, size, err := controller.DigestOutputPath(path, digestKind)
		if err != nil {
			return SealVerdict{}, err
		}
		captured, exists := outputs[artifact.locator]
		if !exists || captured.Kind != envelopeKind || captured.SHA256 != digest || captured.BytesU64 != strconv.FormatUint(size, 10) {
			return SealVerdict{}, fmt.Errorf("artifact %s differs from evidence digest", artifact.locator)
		}
		observations = append(observations, artifactObservationWire{artifact.locator, artifact.kind, digest})
	}
	sort.Slice(observations, func(i, j int) bool { return observations[i].Locator < observations[j].Locator })
	if domain.ValidatedArtifactCount != len(observations) || !reflect.DeepEqual(domain.ArtifactObservations, observations) {
		return SealVerdict{}, errors.New("domain artifact observations differ from independent rehash")
	}
	artifactRootRaw, err := canonicalJSON(observations)
	if err != nil {
		return SealVerdict{}, err
	}
	verdict := SealVerdict{
		Schema: sealVerdictSchema, TaskID: options.TaskID, ContractSHA256: sha256Hex(contractRaw),
		EvidenceSHA256: sha256Hex(evidenceRaw), EvidenceEnvelopeRootSHA256: document.EnvelopeRootSHA256,
		DomainVerdictSHA256: sha256Hex(domainRaw), DomainVerdictRootSHA256: wantDomainRoot,
		ArtifactObservations:   observations,
		ArtifactRootSHA256:     sha256Hex(append([]byte("tetra-evidence-artifact-set-v1\x00"), artifactRootRaw...)),
		RequiredClaimIDs:       append([]string(nil), contract.requiredClaimIDs...),
		ProducerVerdictIgnored: true, Verdict: "PASS", SealRootSHA256: strings.Repeat("0", 64),
	}
	rootRaw, err := canonicalJSON(verdict)
	if err != nil {
		return SealVerdict{}, err
	}
	verdict.SealRootSHA256 = sha256Hex(append([]byte("tetra-evidence-seal-verdict-v1\x00"), rootRaw...))
	return verdict, nil
}

func loadSealContract(raw []byte, taskID string) (sealContract, error) {
	registry, err := decodeSealContractRegistry(raw)
	if err != nil {
		return sealContract{}, err
	}
	return registry.contract(taskID)
}

func decodeSealContractRegistry(raw []byte) (sealContractRegistry, error) {
	var registry sealContractRegistry
	if err := strictjson.DecodeExtensible(raw, &registry, strictjson.DefaultLimits()); err != nil ||
		!strings.HasPrefix(registry.Schema, "tetra.v1.roadmap.evidence-contracts.v") {
		return sealContractRegistry{}, errors.New("evidence contract registry identity is invalid")
	}
	return registry, nil
}

func (registry sealContractRegistry) contract(taskID string) (sealContract, error) {
	var matches []int
	for index := range registry.Contracts {
		if registry.Contracts[index].TaskID == taskID {
			matches = append(matches, index)
		}
	}
	if len(matches) != 1 {
		return sealContract{}, errors.New("task evidence contract is absent or duplicated")
	}
	row := registry.Contracts[matches[0]]
	if row.SealVerifier.SourcePackage != "tools/cmd/verify-evidence-seal" ||
		row.SealVerifier.BinaryName != "verify-evidence-seal" ||
		row.SealVerifier.CommandID != taskID+".seal_verifier.0" ||
		row.SealVerifier.ProcessIdentity == "" || row.SealVerifier.CandidateExecution ||
		row.SealVerifier.Writes != "append-only-seal-verdict" ||
		row.ValidatorDispatch.PassPredicate.ProducerVerdictVisible ||
		row.ValidatorDispatch.PassPredicate.ProofContractSHA256 != row.ProofContractRef.ProofContractSHA256 ||
		row.EnvelopeSchema == "" ||
		!lowerHexSHA256(row.ProofContractRef.TaskSemanticSHA256) ||
		!lowerHexSHA256(row.ProofContractRef.ProofContractSHA256) ||
		!validRepositoryLocator(row.EvidenceArtifact) {
		return sealContract{}, errors.New("seal verifier contract is invalid")
	}
	result := sealContract{
		taskID: taskID, evidenceArtifact: row.EvidenceArtifact, envelopeSchema: row.EnvelopeSchema,
		taskSemanticSHA256:  row.ProofContractRef.TaskSemanticSHA256,
		proofContractSHA256: row.ProofContractRef.ProofContractSHA256,
		requiredClaimIDs:    append([]string(nil), row.ValidatorDispatch.PassPredicate.RequiredClaimIDs...),
	}
	if len(result.requiredClaimIDs) == 0 {
		return sealContract{}, errors.New("seal contract has no required claims")
	}
	claims := map[string]bool{}
	for _, claimID := range result.requiredClaimIDs {
		if claimID == "" || claims[claimID] {
			return sealContract{}, errors.New("required claim identity is empty or duplicated")
		}
		claims[claimID] = true
	}
	seen := map[string]bool{}
	for _, artifact := range row.ValidatorDispatch.ArtifactContracts {
		if !validArtifactLocator(artifact.Locator) || seen[artifact.Locator] {
			return sealContract{}, errors.New("artifact contract locator is invalid or duplicated")
		}
		seen[artifact.Locator] = true
		result.artifacts = append(result.artifacts, struct{ locator, kind string }{artifact.Locator, artifact.ContentContractKind})
	}
	if !seen[result.evidenceArtifact] {
		return sealContract{}, errors.New("evidence artifact is absent from seal contract")
	}
	return result, nil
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

func schedulerOwnedFile(repo, value string) (string, error) {
	path, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	path = filepath.Clean(path)
	if pathInside(repo, path) {
		return "", errors.New("scheduler-owned domain verdict must be outside the repository")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("scheduler-owned domain verdict is not a regular non-symlink file")
	}
	return path, nil
}

func repositoryPath(repo, value string) (string, error) {
	path := value
	if !filepath.IsAbs(path) {
		path = filepath.Join(repo, filepath.FromSlash(value))
	}
	path = filepath.Clean(path)
	relative, err := filepath.Rel(repo, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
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
