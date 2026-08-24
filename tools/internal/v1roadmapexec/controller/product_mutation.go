package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	ProductMutationResultSchema = "tetra.v1.product-mutation-run-result.v1"
	pmMaxAuthorityBytes         = 64 * 1024 * 1024
	pmStaleCorpusPath           = "tools/roadmapexec/mutation-corpus"
)

var pmExecutorPaths = []string{
	"tools/cmd/v1-roadmap-exec",
	"tools/internal/v1roadmapexec/controller",
}

type ProductMutationCaseOptions struct {
	RepoRoot                 string
	AuthorityManifestPath    string
	TaskGraphPath            string
	TaskIOPath               string
	ExternalCapabilitiesPath string
	ProofRegistryPath        string
	EvidenceContractsPath    string
	ProofCasesPath           string
	TaskID                   string
	CaseID                   string
	PrivateStage             string
	CapabilityReceiptRoot    string
	RawResult                string
}

type ProductMutationRunResultV1 struct {
	Schema                     string `json:"schema"`
	TaskID                     string `json:"task_id"`
	CaseID                     string `json:"case_id"`
	AuthorityManifestSHA256    string `json:"authority_manifest_sha256"`
	TaskGraphSHA256            string `json:"task_graph_sha256"`
	TaskIOSHA256               string `json:"task_io_sha256"`
	ExternalCapabilitiesSHA256 string `json:"external_capabilities_sha256"`
	ProofRegistrySHA256        string `json:"proof_registry_sha256"`
	EvidenceContractsSHA256    string `json:"evidence_contracts_sha256"`
	ProofCasesSHA256           string `json:"proof_cases_sha256"`
	ProofContractSHA256        string `json:"proof_contract_sha256"`
	CaseManifestSHA256         string `json:"case_manifest_sha256"`
	StageReceiptRootSHA256     string `json:"stage_receipt_root_sha256"`
	CapabilityReceiptSHA256    string `json:"capability_receipt_sha256"`
	SelectorKind               string `json:"selector_kind"`
	SelectorID                 string `json:"selector_id"`
	SelectorSHA256             string `json:"selector_sha256"`
	MutationOperatorID         string `json:"mutation_operator_id"`
	MutationParametersSHA256   string `json:"mutation_parameters_sha256"`
	ExpectedExitClass          string `json:"expected_exit_class"`
	ExpectedExitCode           int    `json:"expected_exit_code"`
	ExpectedDiagnosticCode     string `json:"expected_diagnostic_code"`
	ExpectedVerdict            string `json:"expected_verdict"`
	ObservedExitClass          string `json:"observed_exit_class"`
	ObservedExitCode           int    `json:"observed_exit_code"`
	ObservedDiagnosticCode     string `json:"observed_diagnostic_code"`
	ObservedVerdict            string `json:"observed_verdict"`
	CanonicalStateBeforeSHA256 string `json:"canonical_state_before_sha256"`
	CanonicalStateAfterSHA256  string `json:"canonical_state_after_sha256"`
	PrivateStageBeforeSHA256   string `json:"private_stage_before_sha256"`
	PrivateStageAfterSHA256    string `json:"private_stage_after_sha256"`
	CandidateBeforeSHA256      string `json:"candidate_before_sha256"`
	CandidateAfterSHA256       string `json:"candidate_after_sha256"`
	CanonicalStateUnchanged    bool   `json:"canonical_state_unchanged"`
	PrivateStageUnchanged      bool   `json:"private_stage_unchanged"`
	CandidateDiscarded         bool   `json:"candidate_discarded"`
	Verdict                    string `json:"verdict"`
	ResultRootSHA256           string `json:"result_root_sha256"`
}

type pmContract struct {
	options              ProductMutationCaseOptions
	manifestAuthorityRaw []byte
	graphRaw             []byte
	taskIORaw            []byte
	capabilitiesRaw      []byte
	proofRaw             []byte
	evidenceRaw          []byte
	proofCasesRaw        []byte
	graphSHA             string
	manifestAuthoritySHA string
	taskIOSHA            string
	capabilitiesSHA      string
	proofSHA             string
	evidenceSHA          string
	proofCasesSHA        string
	graphTask            pmGraphTask
	taskIO               pmTaskIO
	proof                pmProofContract
	proofContractRaw     json.RawMessage
	evidence             pmEvidenceContract
	manifest             pmCaseManifest
	manifestRaw          json.RawMessage
	selected             pmProofCase
	capabilities         map[string]pmCapability
	capabilityReceiptSHA string
	domainFixture        *pmFixtureBinding
	outputs              []pmOutput
	stageOutputs         []pmOutput
	baselineOutputs      []EvidenceOutputDigestV1
}

type pmAuthorityManifest struct {
	Schema          string                  `json:"schema"`
	ManifestVersion int                     `json:"manifest_version"`
	Generation      string                  `json:"generation"`
	Active          bool                    `json:"active"`
	ContentRows     []pmAuthorityContentRow `json:"content_rows"`
	ContentRowCount int                     `json:"content_row_count"`
}

type pmAuthorityContentRow struct {
	Path     string `json:"path"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}

type pmGraphRegistry struct {
	Schema string        `json:"schema"`
	Tasks  []pmGraphTask `json:"tasks"`
}

type pmGraphTask struct {
	ID                      string   `json:"id"`
	HardPredecessors        []string `json:"hard_predecessors"`
	UnifiedHardPredecessors []string `json:"unified_hard_predecessors"`
	ExternalRequirements    []string `json:"external_requirements"`
	AuthoredTaskDetail      struct {
		Forbidden string `json:"forbidden"`
	} `json:"authored_task_detail"`
}

type pmTaskIORegistry struct {
	Schema string     `json:"schema"`
	Tasks  []pmTaskIO `json:"tasks"`
}

type pmTaskIO struct {
	TaskID                 string                `json:"task_id"`
	Paths                  []pmPath              `json:"paths"`
	Commands               []pmCommand           `json:"commands"`
	CommandOutputEdges     []pmCommandOutputEdge `json:"command_output_edges"`
	DeclaredOutputLocators []string              `json:"declared_output_locators"`
	ProofContractRef       pmProofRef            `json:"proof_contract_ref"`
}

type pmPath struct {
	Locator           string   `json:"locator"`
	Kind              string   `json:"kind"`
	Access            string   `json:"access"`
	Producer          string   `json:"producer"`
	BaselineProducer  string   `json:"baseline_producer"`
	ProducerClosure   []string `json:"producer_closure"`
	OutputOwner       string   `json:"output_owner"`
	AvailabilityPhase string   `json:"availability_phase"`
	Role              string   `json:"role"`
	DigestRule        string   `json:"digest_rule"`
}

type pmCommand struct {
	ID              string   `json:"id"`
	Class           string   `json:"class"`
	Argv            []string `json:"argv"`
	EnvironmentRefs []string `json:"environment_refs"`
	Shell           bool     `json:"shell"`
	ExpectedExit    []int    `json:"expected_exit"`
	ExecutionPhase  string   `json:"execution_phase"`
}

type pmCommandOutputEdge struct {
	Locator             string `json:"locator"`
	ProducerCommandID   string `json:"producer_command_id"`
	PublicationBoundary string `json:"publication_boundary"`
}

type pmProofRegistry struct {
	Schema         string            `json:"schema"`
	ProofContracts []json.RawMessage `json:"proof_contracts"`
}

type pmProofContract struct {
	Schema                     string              `json:"schema"`
	TaskID                     string              `json:"task_id"`
	TaskSemanticSHA256         string              `json:"task_semantic_sha256"`
	ProofContractSHA256        string              `json:"proof_contract_sha256"`
	ProofProfileSHA256         string              `json:"proof_profile_sha256"`
	ExpandedCaseCount          int                 `json:"expanded_case_count"`
	ExpandedCaseManifestSHA256 string              `json:"expanded_case_manifest_sha256"`
	RunnerBinding              pmRunnerBinding     `json:"runner_binding"`
	UniversalCaseFamilies      []pmUniversalFamily `json:"universal_case_families"`
	DomainFailureCases         []pmDomainFailure   `json:"domain_failure_cases"`
	RollbackProfileBindings    []pmRollbackBinding `json:"rollback_profile_bindings"`
	ForbiddenRules             []pmForbiddenRule   `json:"forbidden_rules"`
}

type pmRunnerBinding struct {
	Mode            string `json:"mode"`
	RunnerBindingID string `json:"runner_binding_id"`
	RunnerCommandID string `json:"runner_command_id"`
}

type pmUniversalFamily struct {
	FamilyID                  string              `json:"family_id"`
	FamilyKind                string              `json:"family_kind"`
	SelectorKind              string              `json:"selector_kind"`
	SelectorIDs               []string            `json:"selector_ids"`
	OperatorBindings          []pmOperatorBinding `json:"operator_bindings"`
	CombinationRule           string              `json:"combination_rule"`
	ExpectedExpandedCaseCount int                 `json:"expected_expanded_case_count"`
}

type pmOperatorBinding struct {
	MutationOperatorID     string          `json:"mutation_operator_id"`
	MutationParameters     json.RawMessage `json:"mutation_parameters"`
	ExpectedExitClass      string          `json:"expected_exit_class"`
	ExpectedExitCode       int             `json:"expected_exit_code"`
	ExpectedDiagnosticCode string          `json:"expected_diagnostic_code"`
	ExpectedVerdict        string          `json:"expected_verdict"`
	FaultPointID           string          `json:"fault_point_id"`
	RollbackProfileID      string          `json:"rollback_profile_id"`
}

type pmDomainFailure struct {
	CaseID                 string           `json:"case_id"`
	MutationOperatorID     string           `json:"mutation_operator_id"`
	MutationParameters     json.RawMessage  `json:"mutation_parameters"`
	ExpectedExitClass      string           `json:"expected_exit_class"`
	ExpectedExitCode       int              `json:"expected_exit_code"`
	ExpectedDiagnosticCode string           `json:"expected_diagnostic_code"`
	ExpectedVerdict        string           `json:"expected_verdict"`
	FaultPointID           string           `json:"fault_point_id"`
	RollbackProfileID      string           `json:"rollback_profile_id"`
	RunnerBindingID        string           `json:"runner_binding_id"`
	StateBeforePredicateID string           `json:"state_before_predicate_id"`
	StateAfterPredicateID  string           `json:"state_after_predicate_id"`
	FixtureBinding         pmFixtureBinding `json:"fixture_binding"`
}

type pmFixtureBinding struct {
	Kind             string `json:"kind"`
	BaselineSHA256   string `json:"baseline_sha256"`
	FaultPointID     string `json:"fault_point_id"`
	GraphAuthorityID string `json:"graph_authority_id"`
	JSONPointer      string `json:"json_pointer"`
}

type pmRollbackBinding struct {
	ProfileID               string   `json:"profile_id"`
	ApplicableFaultPointIDs []string `json:"applicable_fault_point_ids"`
}

type pmForbiddenRule struct {
	RuleID string `json:"rule_id"`
}

type pmEvidenceRegistry struct {
	Schema    string            `json:"schema"`
	Contracts []json.RawMessage `json:"contracts"`
}

type pmEvidenceContract struct {
	TaskID           string `json:"task_id"`
	EnvelopeSchema   string `json:"envelope_schema"`
	EvidenceArtifact string `json:"evidence_artifact"`
	Producer         struct {
		CommandID       string `json:"command_id"`
		ProcessIdentity string `json:"process_identity"`
	} `json:"producer"`
	ProofContractRef  pmProofRef `json:"proof_contract_ref"`
	ValidatorDispatch struct {
		PassPredicate struct {
			ProofContractSHA256 string `json:"proof_contract_sha256"`
		} `json:"pass_predicate"`
	} `json:"validator_dispatch"`
	InvalidationAxes []pmInvalidationAxis `json:"invalidation_axes"`
}

type pmInvalidationAxis struct {
	Axis                string  `json:"axis"`
	Locator             string  `json:"locator"`
	DigestSource        string  `json:"digest_source"`
	NotApplicableReason *string `json:"not_applicable_reason"`
}

type pmCapabilityRegistry struct {
	Schema       string         `json:"schema"`
	Capabilities []pmCapability `json:"capabilities"`
}

type pmCapability struct {
	CapabilityID          string   `json:"capability_id"`
	ProfileInput          string   `json:"profile_input"`
	ProfileProducer       string   `json:"profile_producer"`
	NetworkDestinationSet string   `json:"network_destination_set"`
	CredentialNames       []string `json:"credential_names"`
	AuthorizationClasses  []string `json:"authorization_classes"`
	Consumers             []string `json:"consumers"`
	ReceiptSchema         string   `json:"receipt_schema"`
}

type pmCapabilityReceipt struct {
	Schema               string         `json:"schema"`
	CapabilityID         string         `json:"capability_id"`
	LeaseID              string         `json:"lease_id"`
	AttemptID            string         `json:"attempt_id"`
	Profile              string         `json:"profile"`
	IssuedAt             string         `json:"issued_at"`
	ExpiresAt            string         `json:"expires_at"`
	SingleAttempt        bool           `json:"single_attempt"`
	CredentialNames      []string       `json:"credential_names"`
	AuthorizationClasses []string       `json:"authorization_classes"`
	ReceiptSHA256        string         `json:"receipt_sha256"`
	Fixture              bool           `json:"fixture"`
	Binding              map[string]any `json:"binding"`
}

type pmProofRef struct {
	TaskID                     string `json:"task_id"`
	TaskSemanticSHA256         string `json:"task_semantic_sha256"`
	ProofContractSHA256        string `json:"proof_contract_sha256"`
	ExpandedCaseCount          int    `json:"expanded_case_count"`
	ExpandedCaseManifestSHA256 string `json:"expanded_case_manifest_sha256"`
}

type pmCaseRegistry struct {
	Schema            string            `json:"schema"`
	TaskCaseManifests []json.RawMessage `json:"task_case_manifests"`
}

type pmCaseManifest struct {
	TaskID                     string        `json:"task_id"`
	TaskSemanticSHA256         string        `json:"task_semantic_sha256"`
	ExpandedCaseCount          int           `json:"expanded_case_count"`
	ExpandedCaseManifestSHA256 string        `json:"expanded_case_manifest_sha256"`
	Cases                      []pmProofCase `json:"cases"`
	ExecutionPhase             string        `json:"execution_phase"`
}

type pmProofCase struct {
	CaseID                   string          `json:"case_id"`
	TaskID                   string          `json:"task_id"`
	SourceKind               string          `json:"source_kind"`
	SourceID                 string          `json:"source_id"`
	SelectorKind             string          `json:"selector_kind"`
	SelectorID               string          `json:"selector_id"`
	SelectorSHA256           string          `json:"selector_sha256"`
	MutationOperatorID       string          `json:"mutation_operator_id"`
	MutationParameters       json.RawMessage `json:"mutation_parameters"`
	RunnerBindingID          string          `json:"runner_binding_id"`
	FaultPointID             string          `json:"fault_point_id"`
	ExpectedExitClass        string          `json:"expected_exit_class"`
	ExpectedExitCode         int             `json:"expected_exit_code"`
	ExpectedDiagnosticCode   string          `json:"expected_diagnostic_code"`
	ExpectedVerdict          string          `json:"expected_verdict"`
	RollbackProfileID        string          `json:"rollback_profile_id"`
	StateBeforePredicateID   string          `json:"state_before_predicate_id"`
	StateAfterPredicateID    string          `json:"state_after_predicate_id"`
	EvidenceOutputLocatorIDs []string        `json:"evidence_output_locator_ids"`
	InvalidatedConsumerIDs   []string        `json:"invalidated_consumer_ids"`
}

type pmOutput struct {
	Locator           string
	Kind              string
	AvailabilityPhase string
	ProducerCommandID string
}

type pmObservation struct {
	ExitClass      string
	ExitCode       int
	DiagnosticCode string
	Verdict        string
}

func RunProductMutationCase(
	ctx context.Context,
	options ProductMutationCaseOptions,
) (ProductMutationRunResultV1, error) {
	contract, err := loadPMContract(options)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	stage, rawResult, receipt, stageBefore, canonicalBefore, err := contract.validatePrivateStage(
		ctx,
	)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	candidateParent := filepath.Dir(rawResult)
	candidateRoot, err := os.MkdirTemp(candidateParent, ".tetra-product-mutation-")
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	candidate := filepath.Join(candidateRoot, "stage")
	discarded := false
	defer func() {
		if !discarded {
			_ = os.RemoveAll(candidateRoot)
		}
	}()
	if err := copyTree(stage, candidate); err != nil {
		return ProductMutationRunResultV1{}, fmt.Errorf("clone private stage: %w", err)
	}
	cloneDigest, _, err := digestTree(candidate)
	if err != nil || cloneDigest != stageBefore {
		return ProductMutationRunResultV1{}, errors.New("private candidate clone digest mismatch")
	}
	if err := contract.materializeEvidenceOutputs(candidate); err != nil {
		return ProductMutationRunResultV1{}, err
	}
	candidateBefore, _, err := digestTree(candidate)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	observation, err := contract.mutateAndObserve(ctx, candidate, receipt)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	candidateAfter, _, err := digestTree(candidate)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	if observation.ExitClass != contract.selected.ExpectedExitClass ||
		observation.ExitCode != contract.selected.ExpectedExitCode ||
		observation.DiagnosticCode != contract.selected.ExpectedDiagnosticCode ||
		observation.Verdict != contract.selected.ExpectedVerdict {
		return ProductMutationRunResultV1{}, fmt.Errorf(
			"observed rejection differs: observed %s/%d/%s/%s, expected %s/%d/%s/%s",
			observation.ExitClass,
			observation.ExitCode,
			observation.DiagnosticCode,
			observation.Verdict,
			contract.selected.ExpectedExitClass,
			contract.selected.ExpectedExitCode,
			contract.selected.ExpectedDiagnosticCode,
			contract.selected.ExpectedVerdict,
		)
	}
	canonicalAfter, err := contract.outputStateDigest(contract.options.RepoRoot)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	stageAfter, _, err := digestTree(stage)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	if canonicalBefore != canonicalAfter || stageBefore != stageAfter {
		return ProductMutationRunResultV1{}, errors.New(
			"mutation changed canonical or private-stage state",
		)
	}
	if err := os.RemoveAll(candidateRoot); err != nil {
		return ProductMutationRunResultV1{}, err
	}
	if _, err := os.Lstat(candidateRoot); !errors.Is(err, fs.ErrNotExist) {
		return ProductMutationRunResultV1{}, errors.New("private candidate survived discard")
	}
	discarded = true
	parameters, err := canonical.Canonicalize(contract.selected.MutationParameters)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	result := ProductMutationRunResultV1{
		Schema: ProductMutationResultSchema, TaskID: contract.options.TaskID,
		CaseID:                  contract.selected.CaseID,
		AuthorityManifestSHA256: contract.manifestAuthoritySHA,
		TaskGraphSHA256:         contract.graphSHA,
		TaskIOSHA256:            contract.taskIOSHA, ProofRegistrySHA256: contract.proofSHA,
		ExternalCapabilitiesSHA256: contract.capabilitiesSHA,
		EvidenceContractsSHA256:    contract.evidenceSHA, ProofCasesSHA256: contract.proofCasesSHA,
		ProofContractSHA256:     contract.proof.ProofContractSHA256,
		CaseManifestSHA256:      contract.manifest.ExpandedCaseManifestSHA256,
		StageReceiptRootSHA256:  receipt.StageRootSHA256,
		CapabilityReceiptSHA256: contract.capabilityReceiptSHA,
		SelectorKind:            contract.selected.SelectorKind, SelectorID: contract.selected.SelectorID,
		SelectorSHA256:           contract.selected.SelectorSHA256,
		MutationOperatorID:       contract.selected.MutationOperatorID,
		MutationParametersSHA256: pmSHA256(parameters),
		ExpectedExitClass:        contract.selected.ExpectedExitClass,
		ExpectedExitCode:         contract.selected.ExpectedExitCode,
		ExpectedDiagnosticCode:   contract.selected.ExpectedDiagnosticCode,
		ExpectedVerdict:          contract.selected.ExpectedVerdict,
		ObservedExitClass:        observation.ExitClass, ObservedExitCode: observation.ExitCode,
		ObservedDiagnosticCode: observation.DiagnosticCode, ObservedVerdict: observation.Verdict,
		CanonicalStateBeforeSHA256: canonicalBefore, CanonicalStateAfterSHA256: canonicalAfter,
		PrivateStageBeforeSHA256: stageBefore, PrivateStageAfterSHA256: stageAfter,
		CandidateBeforeSHA256: candidateBefore, CandidateAfterSHA256: candidateAfter,
		CanonicalStateUnchanged: true, PrivateStageUnchanged: true, CandidateDiscarded: true,
		Verdict: "EXPECTED_REJECTION_OBSERVED", ResultRootSHA256: strings.Repeat("0", 64),
	}
	root, err := pmResultRoot(result)
	if err != nil {
		return ProductMutationRunResultV1{}, err
	}
	result.ResultRootSHA256 = root
	if err := writePMExclusive(rawResult, result); err != nil {
		return ProductMutationRunResultV1{}, err
	}
	return result, nil
}

func loadPMContract(options ProductMutationCaseOptions) (pmContract, error) {
	repo, err := cleanAbsoluteDirectory(options.RepoRoot)
	if err != nil {
		return pmContract{}, fmt.Errorf("repository root: %w", err)
	}
	options.RepoRoot = repo
	if !validProductTaskID(options.TaskID) || options.CaseID == "" {
		return pmContract{}, errors.New("product task or case identity is invalid")
	}
	contract := pmContract{options: options, capabilityReceiptSHA: strings.Repeat("0", 64)}
	loads := []struct {
		path, label string
		raw         *[]byte
		digest      *string
	}{
		{
			options.AuthorityManifestPath,
			"authority manifest",
			&contract.manifestAuthorityRaw,
			&contract.manifestAuthoritySHA,
		},
		{options.TaskGraphPath, "task graph", &contract.graphRaw, &contract.graphSHA},
		{options.TaskIOPath, "task-I/O", &contract.taskIORaw, &contract.taskIOSHA},
		{
			options.ExternalCapabilitiesPath,
			"external capabilities",
			&contract.capabilitiesRaw,
			&contract.capabilitiesSHA,
		},
		{options.ProofRegistryPath, "proof registry", &contract.proofRaw, &contract.proofSHA},
		{
			options.EvidenceContractsPath,
			"evidence contracts",
			&contract.evidenceRaw,
			&contract.evidenceSHA,
		},
		{options.ProofCasesPath, "proof cases", &contract.proofCasesRaw, &contract.proofCasesSHA},
	}
	for _, item := range loads {
		raw, digest, loadErr := readPMCanonicalAuthority(repo, item.path, item.label)
		if loadErr != nil {
			return pmContract{}, loadErr
		}
		*item.raw, *item.digest = raw, digest
	}
	if err := contract.decodeAndValidate(); err != nil {
		return pmContract{}, err
	}
	return contract, nil
}

func (contract *pmContract) decodeAndValidate() error {
	if err := contract.validateAuthorityManifest(); err != nil {
		return err
	}
	var graph pmGraphRegistry
	if err := decodePMJSON(contract.graphRaw, &graph); err != nil ||
		!versionedSchema(graph.Schema, "tetra.v1.roadmap.task-graph.v") {
		return errors.New("task graph schema identity is invalid")
	}
	for _, row := range graph.Tasks {
		if row.ID == contract.options.TaskID {
			if contract.graphTask.ID != "" {
				return errors.New("product task is duplicated in task graph")
			}
			contract.graphTask = row
		}
	}
	if contract.graphTask.ID == "" {
		return errors.New("product task is absent from task graph")
	}
	var ioRegistry pmTaskIORegistry
	if err := decodePMJSON(contract.taskIORaw, &ioRegistry); err != nil ||
		!versionedSchema(ioRegistry.Schema, "tetra.v1.roadmap.task-io.v") {
		return errors.New("task-I/O schema identity is invalid")
	}
	for _, row := range ioRegistry.Tasks {
		if row.TaskID == contract.options.TaskID {
			if contract.taskIO.TaskID != "" {
				return errors.New("product task is duplicated in task-I/O")
			}
			contract.taskIO = row
		}
	}
	if contract.taskIO.TaskID == "" {
		return errors.New("product task is absent from task-I/O")
	}
	var capabilityRegistry pmCapabilityRegistry
	if err := decodePMJSON(contract.capabilitiesRaw, &capabilityRegistry); err != nil ||
		!versionedSchema(capabilityRegistry.Schema, "tetra.v1.external-capabilities.v") {
		return errors.New("external capability schema identity is invalid")
	}
	contract.capabilities = make(map[string]pmCapability, len(capabilityRegistry.Capabilities))
	for _, row := range capabilityRegistry.Capabilities {
		if row.CapabilityID == "" {
			return errors.New("external capability identity is invalid")
		}
		if _, duplicate := contract.capabilities[row.CapabilityID]; duplicate {
			return errors.New("external capability is duplicated")
		}
		contract.capabilities[row.CapabilityID] = row
	}
	var proofRegistry pmProofRegistry
	if err := decodePMJSON(contract.proofRaw, &proofRegistry); err != nil ||
		!versionedSchema(proofRegistry.Schema, "tetra.v1.roadmap.proof-registry.v") {
		return errors.New("proof registry schema identity is invalid")
	}
	for _, raw := range proofRegistry.ProofContracts {
		var row pmProofContract
		if err := decodePMJSON(raw, &row); err != nil {
			return err
		}
		if row.TaskID == contract.options.TaskID {
			if contract.proof.TaskID != "" {
				return errors.New("product proof contract is duplicated")
			}
			contract.proof, contract.proofContractRaw = row, append(json.RawMessage(nil), raw...)
		}
	}
	if contract.proof.TaskID == "" {
		return errors.New("product proof contract is absent")
	}
	var evidenceRegistry pmEvidenceRegistry
	if err := decodePMJSON(contract.evidenceRaw, &evidenceRegistry); err != nil ||
		!versionedSchema(evidenceRegistry.Schema, "tetra.v1.roadmap.evidence-contracts.v") {
		return errors.New("evidence contracts schema identity is invalid")
	}
	for _, raw := range evidenceRegistry.Contracts {
		var row pmEvidenceContract
		if err := decodePMJSON(raw, &row); err != nil {
			return err
		}
		if row.TaskID == contract.options.TaskID {
			if contract.evidence.TaskID != "" {
				return errors.New("product evidence contract is duplicated")
			}
			contract.evidence = row
		}
	}
	if contract.evidence.TaskID == "" {
		return errors.New("product evidence contract is absent")
	}
	var caseRegistry pmCaseRegistry
	if err := decodePMJSON(contract.proofCasesRaw, &caseRegistry); err != nil ||
		!versionedSchema(caseRegistry.Schema, "tetra.v1.roadmap.proof-case-manifest.v") {
		return errors.New("proof-case manifest schema identity is invalid")
	}
	for _, raw := range caseRegistry.TaskCaseManifests {
		var row pmCaseManifest
		if err := decodePMJSON(raw, &row); err != nil {
			return err
		}
		if row.TaskID == contract.options.TaskID {
			if contract.manifest.TaskID != "" {
				return errors.New("product proof-case manifest is duplicated")
			}
			contract.manifest, contract.manifestRaw = row, append(json.RawMessage(nil), raw...)
		}
	}
	if contract.manifest.TaskID == "" {
		return errors.New("product proof-case manifest is absent")
	}
	if err := contract.validateProofClosure(); err != nil {
		return err
	}
	if err := contract.validateMutationCommand(); err != nil {
		return err
	}
	return contract.loadOutputs()
}

func (contract *pmContract) validateAuthorityManifest() error {
	var manifest pmAuthorityManifest
	if err := decodePMJSON(contract.manifestAuthorityRaw, &manifest); err != nil ||
		!versionedSchema(manifest.Schema, "tetra.v1.authority-manifest.v") ||
		!manifest.Active || manifest.ManifestVersion < 1 || manifest.Generation == "" ||
		manifest.ContentRowCount != len(manifest.ContentRows) {
		return errors.New("active authority manifest identity is invalid")
	}
	expected := map[string]struct {
		raw    []byte
		digest string
	}{
		contract.options.TaskGraphPath: {contract.graphRaw, contract.graphSHA},
		contract.options.TaskIOPath:    {contract.taskIORaw, contract.taskIOSHA},
		contract.options.ExternalCapabilitiesPath: {
			contract.capabilitiesRaw,
			contract.capabilitiesSHA,
		},
		contract.options.ProofRegistryPath:     {contract.proofRaw, contract.proofSHA},
		contract.options.EvidenceContractsPath: {contract.evidenceRaw, contract.evidenceSHA},
		contract.options.ProofCasesPath:        {contract.proofCasesRaw, contract.proofCasesSHA},
	}
	seen := make(map[string]struct{}, len(manifest.ContentRows))
	for _, row := range manifest.ContentRows {
		if _, duplicate := seen[row.Path]; duplicate {
			return errors.New("active authority manifest content path is duplicated")
		}
		seen[row.Path] = struct{}{}
		item, required := expected[row.Path]
		if !required {
			continue
		}
		if row.SHA256 != item.digest || row.BytesU64 != strconv.Itoa(len(item.raw)) {
			return fmt.Errorf("active authority member binding is invalid: %s", row.Path)
		}
		delete(expected, row.Path)
	}
	if len(expected) != 0 {
		return errors.New("active authority manifest omits a mutation-runner authority")
	}
	return nil
}

func (contract *pmContract) validateProofClosure() error {
	proof := contract.proof
	if proof.Schema != "tetra.v1.roadmap.task-proof-contract.v1" ||
		proof.RunnerBinding.Mode != "IN_TASK" ||
		proof.RunnerBinding.RunnerBindingID != "IN-TASK:"+contract.options.TaskID ||
		proof.RunnerBinding.RunnerCommandID != contract.options.TaskID+".mutation_runner.0" {
		return errors.New("product proof runner binding is invalid")
	}
	if contract.manifest.ExpandedCaseCount != len(contract.manifest.Cases) ||
		proof.ExpandedCaseCount != len(
			contract.manifest.Cases,
		) || len(contract.manifest.Cases) == 0 {
		return errors.New("proof-case count closure is invalid")
	}
	seen := make(map[string]struct{}, len(contract.manifest.Cases))
	for _, item := range contract.manifest.Cases {
		if _, duplicate := seen[item.CaseID]; duplicate || item.TaskID != contract.options.TaskID ||
			!strings.HasPrefix(item.CaseID, contract.options.TaskID+".") ||
			item.RunnerBindingID != proof.RunnerBinding.RunnerBindingID || pmSHA256([]byte(item.SelectorID)) != item.SelectorSHA256 {
			return errors.New("proof case identity is invalid")
		}
		seen[item.CaseID] = struct{}{}
		if item.CaseID == contract.options.CaseID {
			if contract.selected.CaseID != "" {
				return errors.New("selected proof case is duplicated")
			}
			contract.selected = item
		}
	}
	if contract.selected.CaseID == "" {
		return errors.New("selected proof case is absent")
	}
	caseDigest, err := pmCaseManifestDigest(contract.manifestRaw)
	if err != nil || caseDigest != contract.manifest.ExpandedCaseManifestSHA256 ||
		caseDigest != proof.ExpandedCaseManifestSHA256 {
		return errors.New("proof-case manifest digest is invalid")
	}
	proofDigest, err := pmProofContractDigest(contract.proofContractRaw, proof.TaskID)
	if err != nil || proofDigest != proof.ProofContractSHA256 {
		return errors.New("proof contract digest is invalid")
	}
	want := pmProofRef{
		TaskID: proof.TaskID, TaskSemanticSHA256: proof.TaskSemanticSHA256,
		ProofContractSHA256:        proof.ProofContractSHA256,
		ExpandedCaseCount:          proof.ExpandedCaseCount,
		ExpandedCaseManifestSHA256: proof.ExpandedCaseManifestSHA256,
	}
	if contract.taskIO.ProofContractRef != want || contract.evidence.ProofContractRef != want ||
		contract.evidence.ValidatorDispatch.PassPredicate.ProofContractSHA256 != proof.ProofContractSHA256 {
		return errors.New("proof reference closure is invalid")
	}
	return contract.validateSelectedBinding()
}

func (contract *pmContract) validateSelectedBinding() error {
	selected := contract.selected
	if selected.ExpectedVerdict != "REJECTED_FAIL_CLOSED" ||
		selected.StateBeforePredicateID == "" ||
		selected.StateAfterPredicateID == "" {
		return errors.New("selected proof expectation is invalid")
	}
	matches := 0
	switch selected.SourceKind {
	case "UNIVERSAL_FAMILY":
		for _, family := range contract.proof.UniversalCaseFamilies {
			if family.FamilyID != selected.SourceID {
				continue
			}
			if family.SelectorKind != selected.SelectorKind ||
				!pmContains(family.SelectorIDs, selected.SelectorID) ||
				family.CombinationRule != "CARTESIAN_SELECTOR_X_OPERATOR_IN_DECLARED_ORDER" ||
				family.ExpectedExpandedCaseCount != len(
					family.SelectorIDs,
				)*len(
					family.OperatorBindings,
				) {
				return errors.New("selected proof family binding is invalid")
			}
			for _, binding := range family.OperatorBindings {
				if pmCaseBindingEqual(selected, binding) {
					matches++
				}
			}
		}
	case "DOMAIN_FAILURE_CASE":
		for _, domain := range contract.proof.DomainFailureCases {
			if domain.CaseID == selected.SourceID && pmDomainBindingEqual(selected, domain) {
				fixture := domain.FixtureBinding
				contract.domainFixture = &fixture
				matches++
			}
		}
	default:
		return errors.New("selected proof source is invalid")
	}
	if matches != 1 {
		return errors.New("selected proof operator binding is invalid")
	}
	if selected.SourceID == "U09-EXTERNAL-CAPABILITY" {
		capability, ok := contract.capabilities[selected.SelectorID]
		if !ok || !pmContains(contract.graphTask.ExternalRequirements, selected.SelectorID) ||
			!pmContains(
				capability.Consumers,
				contract.options.TaskID,
			) || capability.ReceiptSchema == "" {
			return errors.New("selected external capability binding is invalid")
		}
	}
	rollbackBound := false
	for _, row := range contract.proof.RollbackProfileBindings {
		if row.ProfileID == selected.RollbackProfileID &&
			pmContains(row.ApplicableFaultPointIDs, selected.FaultPointID) {
			rollbackBound = true
		}
	}
	if !rollbackBound {
		return errors.New("selected rollback binding is invalid")
	}
	return nil
}

func (contract *pmContract) validateMutationCommand() error {
	want := []string{
		"${TETRA_ROADMAP_EXEC}", "run-product-mutation-case",
		"--authority-manifest", contract.options.AuthorityManifestPath,
		"--task-graph", contract.options.TaskGraphPath,
		"--task-io", contract.options.TaskIOPath,
		"--external-capabilities", contract.options.ExternalCapabilitiesPath,
		"--proof-registry", contract.options.ProofRegistryPath,
		"--evidence-contracts", contract.options.EvidenceContractsPath,
		"--proof-cases", contract.options.ProofCasesPath,
		"--task", contract.options.TaskID,
		"--case", "${TETRA_FAILURE_CASE_ID}",
		"--private-stage", "${TETRA_PRIVATE_STAGE}",
		"--capability-receipt-root", "${TETRA_CAPABILITY_RECEIPT_ROOT}",
		"--raw-result", "${TETRA_MUTATION_RESULT}",
	}
	wantEnv := []string{
		"TETRA_CAPABILITY_RECEIPT_ROOT",
		"TETRA_FAILURE_CASE_ID",
		"TETRA_MUTATION_RESULT",
		"TETRA_PRIVATE_STAGE",
		"TETRA_ROADMAP_EXEC",
	}
	matches := 0
	for _, command := range contract.taskIO.Commands {
		if command.Class != "mutation_runner" {
			continue
		}
		if command.ID != contract.options.TaskID+".mutation_runner.0" || command.Shell ||
			contract.manifest.ExecutionPhase != "evidence" || command.ExecutionPhase != contract.manifest.ExecutionPhase ||
			len(command.ExpectedExit) != 1 || command.ExpectedExit[0] != 0 ||
			!pmStringsEqual(
				command.Argv,
				want,
			) || !pmStringsEqual(command.EnvironmentRefs, wantEnv) {
			return errors.New("product mutation command binding is invalid")
		}
		matches++
	}
	if matches != 1 {
		return errors.New("product mutation command is absent or duplicated")
	}
	paths := make(map[string]pmPath)
	for _, row := range contract.taskIO.Paths {
		paths[row.Locator] = row
	}
	if _, stale := paths[pmStaleCorpusPath]; stale {
		return errors.New("WK-EXE-05 corpus is not a product runner input")
	}
	for _, locator := range pmExecutorPaths {
		row, ok := paths[locator]
		if !ok || row.Kind != "directory" || row.Access != "read" || row.Producer != "WK-EXE-02" ||
			row.BaselineProducer != "WK-EXE-02" {
			return fmt.Errorf("WK-EXE-02 executor input is invalid: %s", locator)
		}
	}
	capabilityPath, ok := paths[contract.options.ExternalCapabilitiesPath]
	if !ok || capabilityPath.Kind != "file" || capabilityPath.Access != "read" ||
		capabilityPath.Producer != "authority-baseline" || capabilityPath.BaselineProducer != "authority-baseline" {
		return errors.New("external capability authority input is invalid")
	}
	manifestPath, ok := paths[contract.options.AuthorityManifestPath]
	if !ok || manifestPath.Kind != "file" || manifestPath.Access != "read" ||
		manifestPath.Producer != "authority-baseline" || manifestPath.BaselineProducer != "authority-baseline" {
		return errors.New("active authority manifest input is invalid")
	}
	return nil
}

func (contract *pmContract) loadOutputs() error {
	producerID := contract.options.TaskID + ".implementation_producer.0"
	commands := make(map[string]pmCommand, len(contract.taskIO.Commands))
	for _, command := range contract.taskIO.Commands {
		if command.ID == "" {
			return errors.New("output producer command identity is invalid")
		}
		if _, duplicate := commands[command.ID]; duplicate {
			return errors.New("output producer command is duplicated")
		}
		commands[command.ID] = command
	}
	implementation, ok := commands[producerID]
	if !ok || implementation.Class != "implementation_producer" || implementation.Shell ||
		implementation.ExecutionPhase != "implementation" {
		return errors.New("implementation producer is absent or duplicated")
	}
	declared := make(map[string]struct{}, len(contract.taskIO.DeclaredOutputLocators))
	for _, locator := range contract.taskIO.DeclaredOutputLocators {
		if _, duplicate := declared[locator]; duplicate {
			return errors.New("declared output locator is duplicated")
		}
		declared[locator] = struct{}{}
	}
	paths := make(map[string]pmOutput, len(declared))
	for _, row := range contract.taskIO.Paths {
		if _, isDeclared := declared[row.Locator]; !isDeclared {
			continue
		}
		if (row.Access != "write" && row.Access != "read_write") ||
			(row.Producer != contract.options.TaskID && !pmContains(row.ProducerClosure, contract.options.TaskID)) ||
			row.OutputOwner != contract.options.TaskID ||
			(row.AvailabilityPhase != "implementation" && row.AvailabilityPhase != "evidence") ||
			validateRepositoryLocator(
				row.Locator,
			) != nil || (row.Kind != "file" && row.Kind != "directory") {
			return fmt.Errorf("declared product output is invalid: %s", row.Locator)
		}
		if _, duplicate := paths[row.Locator]; duplicate {
			return fmt.Errorf("declared product output is duplicated: %s", row.Locator)
		}
		paths[row.Locator] = pmOutput{
			Locator:           row.Locator,
			Kind:              row.Kind,
			AvailabilityPhase: row.AvailabilityPhase,
		}
	}
	if len(paths) != len(declared) {
		return errors.New("declared product output path closure is incomplete")
	}
	seen := make(map[string]struct{}, len(declared))
	for _, edge := range contract.taskIO.CommandOutputEdges {
		if _, isDeclared := declared[edge.Locator]; !isDeclared {
			continue
		}
		output, ok := paths[edge.Locator]
		command, commandOK := commands[edge.ProducerCommandID]
		if !ok || !commandOK || command.Class == "mutation_runner" ||
			edge.PublicationBoundary != "PRIVATE_STAGE_BEFORE_INTEGRATION" ||
			command.ExecutionPhase != output.AvailabilityPhase {
			return errors.New("declared product output edge is invalid")
		}
		if _, duplicate := seen[edge.Locator]; duplicate {
			return errors.New("declared product output edge is duplicated")
		}
		seen[edge.Locator] = struct{}{}
		output.ProducerCommandID = edge.ProducerCommandID
		contract.outputs = append(contract.outputs, output)
		if edge.ProducerCommandID == producerID {
			contract.stageOutputs = append(contract.stageOutputs, output)
		}
	}
	if len(seen) != len(declared) || len(contract.stageOutputs) == 0 {
		return errors.New("declared product output edge closure is incomplete")
	}
	sort.Slice(
		contract.outputs,
		func(i, j int) bool { return contract.outputs[i].Locator < contract.outputs[j].Locator },
	)
	sort.Slice(
		contract.stageOutputs,
		func(i, j int) bool { return contract.stageOutputs[i].Locator < contract.stageOutputs[j].Locator },
	)
	return nil
}

func (contract *pmContract) validatePrivateStage(
	ctx context.Context,
) (string, string, ProductImplementationStageReceiptV1, string, string, error) {
	stage, err := cleanAbsoluteDirectory(contract.options.PrivateStage)
	if err != nil || pathWithin(contract.options.RepoRoot, stage) {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", errors.New(
			"private stage is invalid",
		)
	}
	rawResult, err := cleanAbsolutePath(contract.options.RawResult)
	if err != nil || pathWithin(contract.options.RepoRoot, rawResult) ||
		pathWithin(stage, rawResult) {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", errors.New(
			"mutation result path is invalid",
		)
	}
	if err := rejectSymlinkAncestors(rawResult); err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	if err := requireAbsent(rawResult); err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	parent, err := cleanAbsoluteDirectory(filepath.Dir(rawResult))
	if err != nil || pathWithin(contract.options.RepoRoot, parent) || pathWithin(stage, parent) {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", errors.New(
			"mutation result parent is invalid",
		)
	}
	receiptPath := filepath.Join(stage, ProductStageReceiptFilename)
	receiptRaw, err := readPMCanonicalPrivateFile(receiptPath)
	if err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	var receipt ProductImplementationStageReceiptV1
	if err := decodePMJSON(receiptRaw, &receipt); err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	wantRoot := receipt.StageRootSHA256
	root, err := productStageReceiptRoot(receipt)
	if err != nil || root != wantRoot || receipt.Schema != ProductImplementationStageSchema || receipt.TaskID != contract.options.TaskID ||
		receipt.GraphSHA256 != contract.graphSHA ||
		receipt.TaskIOSHA256 != contract.taskIOSHA ||
		receipt.ProofRegistrySHA256 != contract.proofSHA ||
		receipt.ImplementationProducer != contract.options.TaskID+".implementation_producer.0" ||
		len(receipt.Outputs) != len(contract.stageOutputs) {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", errors.New(
			"private stage receipt binding is invalid",
		)
	}
	for index, output := range contract.stageOutputs {
		row := receipt.Outputs[index]
		wantKind := "FILE"
		if output.Kind == "directory" {
			wantKind = "TREE"
		}
		if row.Locator != output.Locator || row.Kind != wantKind {
			return "", "", ProductImplementationStageReceiptV1{}, "", "", errors.New(
				"private stage output inventory is invalid",
			)
		}
		stageDigest, stageBytes, digestErr := digestOutput(
			filepath.Join(stage, filepath.FromSlash(output.Locator)),
			output.Kind,
		)
		if digestErr != nil || stageDigest != row.SHA256 ||
			strconv.FormatUint(stageBytes, 10) != row.BytesU64 {
			return "", "", ProductImplementationStageReceiptV1{}, "", "", errors.New(
				"private stage output digest is invalid",
			)
		}
		repoDigest, repoBytes, digestErr := digestOutput(
			filepath.Join(contract.options.RepoRoot, filepath.FromSlash(output.Locator)),
			output.Kind,
		)
		if digestErr != nil || repoDigest != row.SHA256 || repoBytes != stageBytes {
			return "", "", ProductImplementationStageReceiptV1{}, "", "", errors.New(
				"private stage is stale against canonical output",
			)
		}
	}
	contract.baselineOutputs = append([]EvidenceOutputDigestV1(nil), receipt.Outputs...)
	if err := contract.rejectUndeclaredStagePaths(stage); err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	if err := contract.validateEvidenceArtifact(ctx); err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	stageDigest, _, err := digestTree(stage)
	if err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	canonicalDigest, err := contract.outputStateDigest(contract.options.RepoRoot)
	if err != nil {
		return "", "", ProductImplementationStageReceiptV1{}, "", "", err
	}
	return stage, rawResult, receipt, stageDigest, canonicalDigest, nil
}

func (contract *pmContract) validateEvidenceArtifact(ctx context.Context) error {
	evidenceOutputs := make([]pmOutput, 0, len(contract.outputs)-len(contract.stageOutputs))
	stageLocators := make(map[string]struct{}, len(contract.stageOutputs))
	for _, output := range contract.stageOutputs {
		stageLocators[output.Locator] = struct{}{}
	}
	for _, output := range contract.outputs {
		if _, staged := stageLocators[output.Locator]; !staged {
			evidenceOutputs = append(evidenceOutputs, output)
		}
	}
	if len(evidenceOutputs) == 0 {
		return nil
	}
	if contract.evidence.EnvelopeSchema != envelope.SchemaID ||
		validateRepositoryLocator(contract.evidence.EvidenceArtifact) != nil ||
		contract.evidence.Producer.CommandID != contract.options.TaskID+".producer.0" ||
		contract.evidence.Producer.ProcessIdentity == "" {
		return errors.New("product evidence artifact contract is invalid")
	}
	var evidenceArtifact *pmOutput
	for index := range evidenceOutputs {
		output := &evidenceOutputs[index]
		if output.Locator == contract.evidence.EvidenceArtifact {
			if evidenceArtifact != nil || output.Kind != "file" ||
				output.AvailabilityPhase != "evidence" ||
				output.ProducerCommandID != contract.evidence.Producer.CommandID {
				return errors.New("product evidence artifact output binding is invalid")
			}
			evidenceArtifact = output
		}
	}
	if evidenceArtifact == nil {
		return errors.New("product evidence artifact is not a declared evidence output")
	}
	artifactPath := filepath.Join(
		contract.options.RepoRoot,
		filepath.FromSlash(contract.evidence.EvidenceArtifact),
	)
	if err := rejectSymlinkAncestors(artifactPath); err != nil {
		return fmt.Errorf("product evidence artifact: %w", err)
	}
	info, err := os.Lstat(artifactPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 ||
		info.Size() > pmMaxAuthorityBytes {
		return errors.New("product evidence artifact is absent or not a bounded regular file")
	}
	raw, err := os.ReadFile(artifactPath)
	if err != nil {
		return err
	}
	document, err := envelope.Validate(raw)
	if err != nil {
		return fmt.Errorf("product evidence artifact: %w", err)
	}
	commit, sourceTree, err := InspectCleanGitSource(ctx, "/usr/bin/git", contract.options.RepoRoot)
	if err != nil {
		return fmt.Errorf("product evidence source: %w", err)
	}
	if document.TaskID != contract.options.TaskID || document.SourceCommit != commit ||
		document.SourceTreeSHA256 != sourceTree || !document.SourceWorktreeClean ||
		document.ProducerIdentity != contract.evidence.Producer.ProcessIdentity || document.Verdict != "PASS" ||
		!pmHasEnvelopeBinding(
			document.SchemaBindings,
			"evidence-contract-registry",
			contract.evidenceSHA,
		) ||
		!pmHasEnvelopeBinding(
			document.DecisionBindings,
			"task-semantic-sha256",
			contract.proof.TaskSemanticSHA256,
		) ||
		!pmHasEnvelopeBinding(
			document.ABIBindings,
			"proof-contract-sha256",
			contract.proof.ProofContractSHA256,
		) {
		return errors.New("product evidence identity or authority binding is stale")
	}

	documented := make(map[string]envelope.OutputDigest, len(document.Outputs))
	for _, output := range document.Outputs {
		documented[output.Locator] = output
	}
	baselines := make([]EvidenceOutputDigestV1, 0, len(contract.outputs))
	for _, output := range contract.outputs {
		digest, size, digestErr := digestOutput(
			filepath.Join(
				contract.options.RepoRoot,
				filepath.FromSlash(output.Locator),
			),
			output.Kind,
		)
		if digestErr != nil {
			return fmt.Errorf("digest product output %s: %w", output.Locator, digestErr)
		}
		kind := evidenceOutputKind(output.Kind)
		baseline := EvidenceOutputDigestV1{
			Locator: output.Locator, Kind: kind,
			BytesU64: strconv.FormatUint(size, 10), SHA256: digest,
		}
		baselines = append(baselines, baseline)
		if output.Locator == contract.evidence.EvidenceArtifact {
			if _, selfCaptured := documented[output.Locator]; selfCaptured {
				return errors.New("product evidence artifact captures itself")
			}
			continue
		}
		captured, exists := documented[output.Locator]
		if !exists || captured.Kind != kind || captured.BytesU64 != baseline.BytesU64 ||
			captured.SHA256 != baseline.SHA256 {
			return fmt.Errorf("product evidence output binding is stale: %s", output.Locator)
		}
		delete(documented, output.Locator)
	}
	if len(documented) != 0 {
		return errors.New("product evidence captures undeclared outputs")
	}
	contract.baselineOutputs = baselines
	return nil
}

func pmHasEnvelopeBinding(bindings []envelope.DigestBinding, id, digest string) bool {
	for _, binding := range bindings {
		if binding.ID == id && binding.SHA256 == digest {
			return true
		}
	}
	return false
}

func (contract *pmContract) materializeEvidenceOutputs(candidate string) error {
	staged := make(map[string]struct{}, len(contract.stageOutputs))
	for _, output := range contract.stageOutputs {
		staged[output.Locator] = struct{}{}
	}
	for _, output := range contract.outputs {
		if _, exists := staged[output.Locator]; exists {
			continue
		}
		source := filepath.Join(contract.options.RepoRoot, filepath.FromSlash(output.Locator))
		destination := filepath.Join(candidate, filepath.FromSlash(output.Locator))
		if _, _, err := copyAndDigestOutput(source, destination, output.Kind); err != nil {
			return fmt.Errorf("materialize evidence output %s: %w", output.Locator, err)
		}
	}
	return nil
}

func (contract *pmContract) rejectUndeclaredStagePaths(root string) error {
	return contract.rejectUndeclaredPaths(root, contract.stageOutputs)
}

func (contract *pmContract) rejectUndeclaredPaths(root string, outputs []pmOutput) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil || relative == "." {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == ProductStageReceiptFilename || pmPathCovered(relative, outputs) {
			return nil
		}
		return errPMUndeclaredOutput
	})
}

func (contract *pmContract) mutateAndObserve(
	ctx context.Context,
	candidate string,
	receipt ProductImplementationStageReceiptV1,
) (pmObservation, error) {
	if contract.selected.SourceKind == "DOMAIN_FAILURE_CASE" {
		return contract.mutateDomainFixture(candidate)
	}
	switch contract.selected.SourceID {
	case "U01-PREDECESSOR":
		return contract.mutatePredecessor(candidate)
	case "U02-INPUT":
		return contract.mutateInput(candidate)
	case "U03-COMMAND":
		return contract.mutateCommand(ctx, candidate)
	case "U04-OUTPUT", "U04-OUTPUT-EXTRA":
		return contract.mutateOutput(candidate, receipt)
	case "U05-ROLE-INDEPENDENCE":
		return contract.mutateRoleIdentity(candidate)
	case "U06-SEMANTIC-INVALIDATION":
		return contract.mutateInvalidationAxis(candidate)
	case "U07-FORBIDDEN-STATIC-POLICY":
		return contract.mutateStaticPolicy(candidate)
	case "U08-BEFORE-LOCAL-COMMIT", "U08-AFTER-LOCAL-COMMIT", "U08-ROLLBACK-POSTCONDITION":
		return contract.mutateLocalCommit(candidate)
	case "U09-EXTERNAL-CAPABILITY":
		return contract.mutateExternalCapability(candidate)
	default:
		return pmObservation{}, fmt.Errorf(
			"unsupported product mutation family %s",
			contract.selected.SourceID,
		)
	}
}

func (contract *pmContract) mutateOutput(
	candidate string,
	receipt ProductImplementationStageReceiptV1,
) (pmObservation, error) {
	selected := contract.selected
	if selected.SourceID == "U04-OUTPUT-EXTRA" {
		if selected.SelectorKind != "SYNTHETIC_OUTPUT" ||
			selected.MutationOperatorID != "EXTRA_OUTPUT" {
			return pmObservation{}, errors.New("undeclared-output mutation binding is invalid")
		}
		var parameters struct {
			RelativePath string `json:"relative_path"`
		}
		if err := pmDecodeParameters(selected.MutationParameters, &parameters); err != nil ||
			validateRepositoryLocator(
				parameters.RelativePath,
			) != nil || pmPathCovered(parameters.RelativePath, contract.outputs) {
			return pmObservation{}, errors.New("undeclared-output mutation path is invalid")
		}
		target := filepath.Join(candidate, filepath.FromSlash(parameters.RelativePath))
		if !pathWithin(candidate, target) {
			return pmObservation{}, errors.New("undeclared-output mutation escaped candidate")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return pmObservation{}, err
		}
		if err := os.WriteFile(target, []byte("undeclared product proof output\n"), 0o600); err != nil {
			return pmObservation{}, err
		}
		return contract.observeCandidateOutputs(candidate, receipt)
	}
	if selected.SelectorKind != "OUTPUT_LOCATOR" ||
		!pmOutputExists(contract.outputs, selected.SelectorID) {
		return pmObservation{}, errors.New("selected output is not task-owned")
	}
	target := filepath.Join(candidate, filepath.FromSlash(selected.SelectorID))
	switch selected.MutationOperatorID {
	case "OMIT":
		if err := os.RemoveAll(target); err != nil {
			return pmObservation{}, err
		}
	case "BIT_FLIP", "SCHEMA_FIELD_SUBSTITUTE":
		if err := pmMutateOutputBytes(target); err != nil {
			return pmObservation{}, err
		}
	default:
		return pmObservation{}, fmt.Errorf(
			"unsupported output mutation operator %s",
			selected.MutationOperatorID,
		)
	}
	return contract.observeCandidateOutputs(candidate, receipt)
}

func (contract *pmContract) mutatePredecessor(candidate string) (pmObservation, error) {
	selected := contract.selected
	if selected.SelectorKind != "PREDECESSOR_ID" ||
		!pmContains(contract.graphTask.UnifiedHardPredecessors, selected.SelectorID) {
		return pmObservation{}, errors.New("selected predecessor is not graph-bound")
	}
	row, err := pmFindRegistryObject(contract.graphRaw, "tasks", "id", selected.SelectorID)
	if err != nil {
		return pmObservation{}, err
	}
	baseline, err := pmCanonicalDigest(row)
	if err != nil {
		return pmObservation{}, err
	}
	candidateRow := map[string]any{
		"present": true, "task_id": selected.SelectorID,
		"generation_u64": "0", "row_sha256": baseline,
	}
	switch selected.MutationOperatorID {
	case "OMIT":
		candidateRow["present"] = false
	case "STALE_GENERATION":
		candidateRow["generation_u64"] = "1"
	case "DIGEST_SUBSTITUTE":
		candidateRow["row_sha256"] = strings.Repeat("0", 64)
	case "SCHEMA_FIELD_SUBSTITUTE":
		candidateRow["task_id"] = json.Number("1")
	default:
		return pmObservation{}, fmt.Errorf(
			"unsupported predecessor mutation operator %s",
			selected.MutationOperatorID,
		)
	}
	path, err := pmWriteMutationObject(candidate, "predecessor.json", candidateRow)
	if err != nil {
		return pmObservation{}, err
	}
	observed, err := pmReadMutationObject(path)
	if err != nil {
		return pmObservation{}, err
	}
	present, presentOK := observed["present"].(bool)
	taskID, taskOK := observed["task_id"].(string)
	generation, generationOK := observed["generation_u64"].(string)
	digest, digestOK := observed["row_sha256"].(string)
	if !presentOK || !present || !taskOK || taskID != selected.SelectorID ||
		!generationOK || generation != "0" || !digestOK || digest != baseline {
		return pmRejected("PRECONDITION_REJECTED", 21, "TASK_PREDECESSOR_INVALID"), nil
	}
	return pmObservation{}, errors.New("predecessor mutation did not produce a rejection")
}

func (contract *pmContract) mutateInput(candidate string) (pmObservation, error) {
	selected := contract.selected
	if selected.SelectorKind != "INPUT_LOCATOR" {
		return pmObservation{}, errors.New("selected input kind is invalid")
	}
	var input *pmPath
	for index := range contract.taskIO.Paths {
		row := &contract.taskIO.Paths[index]
		if row.Locator == selected.SelectorID &&
			(row.Access == "read" || row.Access == "read_write") {
			if input != nil {
				return pmObservation{}, errors.New("selected input path is duplicated")
			}
			input = row
		}
	}
	if input == nil {
		return pmObservation{}, errors.New("selected input is not task-bound")
	}
	workspace, err := pmMutationWorkspace(candidate, "input")
	if err != nil {
		return pmObservation{}, err
	}
	payload := filepath.Join(workspace, "payload")
	kind := input.Kind
	var baselineDigest string
	var baselineBytes uint64
	if kind == "external" {
		row, findErr := contract.findTaskIOPathObject(selected.SelectorID)
		if findErr != nil {
			return pmObservation{}, findErr
		}
		raw, encodeErr := pmCanonicalBytes(row)
		if encodeErr != nil {
			return pmObservation{}, encodeErr
		}
		if writeErr := os.WriteFile(payload, raw, 0o600); writeErr != nil {
			return pmObservation{}, writeErr
		}
		kind = "file"
		baselineDigest, baselineBytes = pmSHA256(raw), uint64(len(raw))
	} else {
		if validateRepositoryLocator(selected.SelectorID) != nil || (kind != "file" && kind != "directory") {
			return pmObservation{}, errors.New("selected repository input is invalid")
		}
		source := filepath.Join(contract.options.RepoRoot, filepath.FromSlash(selected.SelectorID))
		baselineDigest, baselineBytes, err = copyAndDigestOutput(source, payload, kind)
		if err != nil {
			return pmObservation{}, fmt.Errorf("snapshot selected input: %w", err)
		}
	}
	presentedDigest := baselineDigest
	switch selected.MutationOperatorID {
	case "OMIT":
		if err := os.RemoveAll(payload); err != nil {
			return pmObservation{}, err
		}
	case "BIT_FLIP":
		if err := pmMutateOutputBytes(payload); err != nil {
			return pmObservation{}, err
		}
	case "DIGEST_SUBSTITUTE":
		presentedDigest = strings.Repeat("0", 64)
	default:
		return pmObservation{}, fmt.Errorf(
			"unsupported input mutation operator %s",
			selected.MutationOperatorID,
		)
	}
	bindingPath, err := pmWriteMutationObject(candidate, "input-binding.json", map[string]any{
		"locator": selected.SelectorID, "kind": kind,
		"baseline_sha256": baselineDigest, "baseline_bytes_u64": strconv.FormatUint(baselineBytes, 10),
		"presented_sha256": presentedDigest,
	})
	if err != nil {
		return pmObservation{}, err
	}
	binding, err := pmReadMutationObject(bindingPath)
	if err != nil {
		return pmObservation{}, err
	}
	if _, err := os.Lstat(payload); errors.Is(err, fs.ErrNotExist) {
		return pmRejected("PRECONDITION_REJECTED", 21, "TASK_INPUT_DIGEST_MISMATCH"), nil
	} else if err != nil {
		return pmObservation{}, err
	}
	observedDigest, observedBytes, err := digestOutput(payload, kind)
	if err != nil {
		return pmObservation{}, err
	}
	presented, _ := binding["presented_sha256"].(string)
	if observedDigest != baselineDigest || observedBytes != baselineBytes ||
		presented != baselineDigest {
		return pmRejected("PRECONDITION_REJECTED", 21, "TASK_INPUT_DIGEST_MISMATCH"), nil
	}
	return pmObservation{}, errors.New("input mutation did not produce a rejection")
}

func (contract *pmContract) mutateCommand(
	ctx context.Context,
	candidate string,
) (pmObservation, error) {
	selected := contract.selected
	if selected.SelectorKind != "COMMAND_ID" {
		return pmObservation{}, errors.New("selected command kind is invalid")
	}
	var command *pmCommand
	for index := range contract.taskIO.Commands {
		row := &contract.taskIO.Commands[index]
		if row.ID == selected.SelectorID && row.Class != "mutation_runner" {
			if command != nil {
				return pmObservation{}, errors.New("selected command is duplicated")
			}
			command = row
		}
	}
	if command == nil {
		return pmObservation{}, errors.New("selected command is not task-bound")
	}
	workspace, err := pmMutationWorkspace(candidate, "command")
	if err != nil {
		return pmObservation{}, err
	}
	switch selected.MutationOperatorID {
	case "SCHEMA_FIELD_SUBSTITUTE":
		path := filepath.Join(workspace, "command.json")
		value := map[string]any{
			"id": command.ID, "class": command.Class, "argv": command.Argv,
			"environment_refs": command.EnvironmentRefs, "shell": "TYPE_MISMATCH",
			"expected_exit": command.ExpectedExit, "execution_phase": command.ExecutionPhase,
		}
		if err := pmWriteCanonicalFile(path, value); err != nil {
			return pmObservation{}, err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return pmObservation{}, err
		}
		var observed pmCommand
		if err := strictjson.DecodeExtensible(
			bytes.TrimSuffix(raw, []byte{'\n'}),
			&observed,
			strictjson.DefaultLimits(),
		); err != nil ||
			observed.ID != command.ID {
			return pmRejected("PRODUCER_FAILED", 22, "TASK_COMMAND_FAILED"), nil
		}
	case "TIMEOUT":
		if err := pmRunKilledChild(ctx, true); err != nil {
			return pmObservation{}, err
		}
		return pmRejected("DEADLINE_EXPIRED", 124, "TASK_COMMAND_DEADLINE"), nil
	case "SIGNAL":
		if err := pmRunKilledChild(ctx, false); err != nil {
			return pmObservation{}, err
		}
		return pmRejected("PRODUCER_FAILED", 22, "TASK_COMMAND_FAILED"), nil
	case "DIGEST_SUBSTITUTE":
		rawResult := filepath.Join(workspace, "raw-command-result.json")
		if err := pmWriteCanonicalFile(rawResult, map[string]any{
			"schema": "tetra.v1.raw-command-result.v1", "command_id": command.ID,
			"exit_code": 0, "stdout_sha256": pmSHA256(nil), "stderr_sha256": pmSHA256(nil),
		}); err != nil {
			return pmObservation{}, err
		}
		raw, err := os.ReadFile(rawResult)
		if err != nil {
			return pmObservation{}, err
		}
		actual := pmSHA256(raw)
		binding := filepath.Join(workspace, "raw-command-result-binding.json")
		if err := pmWriteCanonicalFile(binding, map[string]any{
			"command_id": command.ID, "presented_sha256": strings.Repeat("0", 64),
		}); err != nil {
			return pmObservation{}, err
		}
		observed, err := pmReadMutationObject(binding)
		if err != nil {
			return pmObservation{}, err
		}
		presented, _ := observed["presented_sha256"].(string)
		if presented != actual {
			return pmRejected("SEAL_REJECTED", 24, "RAW_COMMAND_RESULT_DIGEST_MISMATCH"), nil
		}
	default:
		return pmObservation{}, fmt.Errorf(
			"unsupported command mutation operator %s",
			selected.MutationOperatorID,
		)
	}
	return pmObservation{}, errors.New("command mutation did not produce a rejection")
}

func pmRunKilledChild(ctx context.Context, deadline bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	command := exec.Command("/usr/bin/sleep", "60")
	command.Stdout = io.Discard
	command.Stderr = io.Discard
	if err := command.Start(); err != nil {
		return fmt.Errorf("start mutation child: %w", err)
	}
	if deadline {
		timer := time.NewTimer(time.Nanosecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			_ = command.Process.Kill()
			_ = command.Wait()
			return ctx.Err()
		case <-timer.C:
		}
	}
	if err := command.Process.Signal(syscall.SIGKILL); err != nil {
		_ = command.Wait()
		return fmt.Errorf("signal mutation child: %w", err)
	}
	err := command.Wait()
	var exitError *exec.ExitError
	if !errors.As(err, &exitError) {
		return errors.New("mutation child did not reject by signal")
	}
	status, ok := exitError.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		return errors.New("mutation child signal observation is invalid")
	}
	return nil
}

func (contract *pmContract) mutateRoleIdentity(candidate string) (pmObservation, error) {
	selected := contract.selected
	if selected.SelectorKind != "ROLE_PAIR" || selected.MutationOperatorID != "ROLE_ALIAS" {
		return pmObservation{}, errors.New("role-alias mutation binding is invalid")
	}
	roles := strings.Split(selected.SelectorID, "|")
	if len(roles) != 2 || roles[0] == "" || roles[1] == "" || roles[0] == roles[1] {
		return pmObservation{}, errors.New("role-pair selector is invalid")
	}
	workspace, err := pmMutationWorkspace(candidate, "role")
	if err != nil {
		return pmObservation{}, err
	}
	left := filepath.Join(workspace, "left.identity")
	right := filepath.Join(workspace, "right.identity")
	if err := os.WriteFile(left, []byte(roles[0]+"\n"), 0o600); err != nil {
		return pmObservation{}, err
	}
	if err := os.WriteFile(right, []byte(roles[1]+"\n"), 0o600); err != nil {
		return pmObservation{}, err
	}
	if err := os.Remove(right); err != nil {
		return pmObservation{}, err
	}
	if err := os.Link(left, right); err != nil {
		return pmObservation{}, fmt.Errorf("create role identity alias: %w", err)
	}
	leftInfo, err := os.Stat(left)
	if err != nil {
		return pmObservation{}, err
	}
	rightInfo, err := os.Stat(right)
	if err != nil {
		return pmObservation{}, err
	}
	if os.SameFile(leftInfo, rightInfo) {
		observation := map[string]any{
			"left_role": roles[0], "right_role": roles[1], "same_file_identity": true,
		}
		if err := os.Remove(right); err != nil {
			return pmObservation{}, err
		}
		if err := os.WriteFile(right, []byte(roles[1]+"\n"), 0o600); err != nil {
			return pmObservation{}, err
		}
		if err := pmWriteCanonicalFile(filepath.Join(workspace, "observation.json"), observation); err != nil {
			return pmObservation{}, err
		}
		return pmRejected("SEAL_REJECTED", 24, "TASK_PROOF_ROLE_ALIAS"), nil
	}
	return pmObservation{}, errors.New("role-alias mutation did not produce a rejection")
}

func (contract *pmContract) mutateInvalidationAxis(candidate string) (pmObservation, error) {
	selected := contract.selected
	if selected.SelectorKind != "INVALIDATION_AXIS" ||
		selected.MutationOperatorID != "DIGEST_SUBSTITUTE" {
		return pmObservation{}, errors.New("invalidation-axis mutation binding is invalid")
	}
	baselineValue, err := contract.axisAuthorityValue(selected.SelectorID)
	if err != nil {
		return pmObservation{}, err
	}
	baseline, err := pmCanonicalDigest(baselineValue)
	if err != nil {
		return pmObservation{}, err
	}
	path, err := pmWriteMutationObject(candidate, "axis-binding.json", map[string]any{
		"axis_id": selected.SelectorID, "presented_sha256": strings.Repeat("0", 64),
	})
	if err != nil {
		return pmObservation{}, err
	}
	observed, err := pmReadMutationObject(path)
	if err != nil {
		return pmObservation{}, err
	}
	currentValue, err := contract.axisAuthorityValue(selected.SelectorID)
	if err != nil {
		return pmObservation{}, err
	}
	current, err := pmCanonicalDigest(currentValue)
	if err != nil {
		return pmObservation{}, err
	}
	presented, _ := observed["presented_sha256"].(string)
	if current != baseline || presented != current {
		return pmRejected("INTEGRATION_REJECTED", 25, "TASK_INVALIDATION_AXIS_DRIFT"), nil
	}
	return pmObservation{}, errors.New("invalidation-axis mutation did not produce a rejection")
}

func (contract *pmContract) axisAuthorityValue(selector string) (any, error) {
	graphRow, err := pmFindRegistryObject(contract.graphRaw, "tasks", "id", contract.options.TaskID)
	if err != nil {
		return nil, err
	}
	ioRow, err := pmFindRegistryObject(
		contract.taskIORaw,
		"tasks",
		"task_id",
		contract.options.TaskID,
	)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(selector, "INVALIDATION:") {
		axis := strings.TrimPrefix(selector, "INVALIDATION:")
		if axis == "" || !pmContainsInvalidationAxis(contract.evidence.InvalidationAxes, axis) {
			return nil, errors.New("selected invalidation axis is not evidence-bound")
		}
		value := map[string]any{"axis": axis, "task_id": contract.options.TaskID}
		if len(contract.evidenceRaw) != 0 {
			row, findErr := pmFindRegistryObject(
				contract.evidenceRaw,
				"contracts",
				"task_id",
				contract.options.TaskID,
			)
			if findErr != nil {
				return nil, findErr
			}
			value["evidence_contract"] = row
		}
		return value, nil
	}
	if !strings.HasPrefix(selector, "SEMANTIC:") {
		return nil, errors.New("selected semantic axis is invalid")
	}
	field := strings.TrimPrefix(selector, "SEMANTIC:")
	semantic := map[string]any{
		"schema": "tetra.v1.roadmap.task-semantic.v1", "task_id": contract.options.TaskID,
		"canonical_unified_graph_row":         graphRow,
		"task_io_base_row":                    pmSemanticIOProjection(ioRow),
		"authored_task_detail":                graphRow["authored_task_detail"],
		"resolved_environment_bindings":       pmCommandEnvironmentProjection(ioRow),
		"resolved_resource_profile":           ioRow["resource_profile"],
		"resolved_network_destination_set":    ioRow["network_destination_set"],
		"resolved_execution_rollback_profile": ioRow["rollback_profile"],
		"output_content_registry_sha256":      contract.manifestAuthoritySHA,
		"resolved_output_content_rows":        contract.outputs,
		"decision_bindings":                   graphRow["decisions"],
		"proof_profile_sha256":                contract.proof.ProofProfileSHA256,
	}
	capabilityRows := make([]pmCapability, 0, len(contract.graphTask.ExternalRequirements))
	for _, capabilityID := range contract.graphTask.ExternalRequirements {
		row, ok := contract.capabilities[capabilityID]
		if !ok {
			return nil, fmt.Errorf("semantic capability row is absent: %s", capabilityID)
		}
		capabilityRows = append(capabilityRows, row)
	}
	semantic["external_capability_rows"] = capabilityRows
	if len(contract.proofRaw) != 0 {
		proofRow, findErr := pmFindRegistryObject(
			contract.proofRaw,
			"proof_contracts",
			"task_id",
			contract.options.TaskID,
		)
		if findErr != nil {
			return nil, findErr
		}
		for _, key := range []string{
			"done_claims", "forbidden_rules", "universal_case_families",
			"domain_failure_cases", "rollback_profile_bindings",
		} {
			semantic[key] = proofRow[key]
		}
	} else {
		semantic["forbidden_rules"] = contract.proof.ForbiddenRules
		semantic["universal_case_families"] = contract.proof.UniversalCaseFamilies
		semantic["domain_failure_cases"] = contract.proof.DomainFailureCases
		semantic["rollback_profile_bindings"] = contract.proof.RollbackProfileBindings
	}
	value, ok := semantic[field]
	if !ok {
		return nil, fmt.Errorf("selected semantic field is unsupported: %s", field)
	}
	return map[string]any{"field": field, "value": value}, nil
}

func pmContainsInvalidationAxis(values []pmInvalidationAxis, target string) bool {
	for _, value := range values {
		if value.Axis == target {
			return true
		}
	}
	return false
}

func pmSemanticIOProjection(row map[string]any) map[string]any {
	projected := make(map[string]any, len(row))
	for key, value := range row {
		switch key {
		case "proof_contract_ref",
			"negative_tests",
			"evidence_requirements",
			"runtime_failure_rollback":
		default:
			projected[key] = value
		}
	}
	return projected
}

func pmCommandEnvironmentProjection(row map[string]any) any {
	commands, _ := row["commands"].([]any)
	result := make([]map[string]any, 0, len(commands))
	for _, raw := range commands {
		command, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		result = append(result, map[string]any{
			"command_id": command["id"], "environment_refs": command["environment_refs"],
		})
	}
	return result
}

func (contract *pmContract) mutateStaticPolicy(candidate string) (pmObservation, error) {
	selected := contract.selected
	if selected.SelectorKind != "FORBIDDEN_RULE_ID" ||
		selected.MutationOperatorID != "SCHEMA_FIELD_SUBSTITUTE" {
		return pmObservation{}, errors.New("static-policy mutation binding is invalid")
	}
	found := false
	for _, rule := range contract.proof.ForbiddenRules {
		if rule.RuleID == selected.SelectorID {
			found = true
		}
	}
	if !found {
		return pmObservation{}, errors.New("selected forbidden rule is absent")
	}
	path, err := pmWriteMutationObject(candidate, "forbidden-observations.json", map[string]any{
		"forbidden_rule_observations": map[string]any{selected.SelectorID: json.Number("1")},
	})
	if err != nil {
		return pmObservation{}, err
	}
	value, err := pmReadMutationObject(path)
	if err != nil {
		return pmObservation{}, err
	}
	observations, ok := value["forbidden_rule_observations"].(map[string]any)
	if ok {
		if _, present := observations[selected.SelectorID]; present {
			return pmRejected("DOMAIN_VALIDATION_REJECTED", 23, "TASK_STATIC_POLICY_REJECTED"), nil
		}
	}
	return pmObservation{}, errors.New("static-policy mutation did not produce a rejection")
}

func (contract *pmContract) mutateDomainFixture(candidate string) (pmObservation, error) {
	selected := contract.selected
	fixture := contract.domainFixture
	if fixture == nil || fixture.Kind != "STATIC_GRAPH_FIXTURE" ||
		selected.MutationOperatorID != "SCHEMA_FIELD_SUBSTITUTE" || fixture.FaultPointID != selected.FaultPointID && selected.FaultPointID != "" {
		return pmObservation{}, errors.New("domain fixture mutation binding is invalid")
	}
	row, err := pmFindRegistryObject(contract.graphRaw, "tasks", "id", contract.options.TaskID)
	if err != nil {
		return pmObservation{}, err
	}
	digest, err := pmCanonicalDigest(row)
	if err != nil || digest != fixture.BaselineSHA256 {
		return pmObservation{}, errors.New("domain fixture baseline digest is invalid")
	}
	mutated := pmDeepCopyObject(row)
	if err := pmSetJSONPointer(mutated, fixture.JSONPointer, json.Number("1")); err != nil {
		return pmObservation{}, err
	}
	path, err := pmWriteMutationObject(candidate, "domain-graph-fixture.json", mutated)
	if err != nil {
		return pmObservation{}, err
	}
	observed, err := pmReadMutationObject(path)
	if err != nil {
		return pmObservation{}, err
	}
	if _, present := pmLookupJSONPointer(observed, fixture.JSONPointer); present {
		return pmRejected("DOMAIN_VALIDATION_REJECTED", 23, "TASK_DOMAIN_RULE_REJECTED"), nil
	}
	return pmObservation{}, errors.New("domain fixture mutation did not produce a rejection")
}

func (contract *pmContract) mutateLocalCommit(candidate string) (pmObservation, error) {
	selected := contract.selected
	workspace, err := pmMutationWorkspace(candidate, "local-commit")
	if err != nil {
		return pmObservation{}, err
	}
	authority := filepath.Join(workspace, "authority")
	if err := pmWriteSync(authority, []byte("prior-authority\n")); err != nil {
		return pmObservation{}, err
	}
	before, err := pmDigestRegularFile(authority)
	if err != nil {
		return pmObservation{}, err
	}
	if selected.SourceID == "U08-ROLLBACK-POSTCONDITION" {
		if selected.SelectorKind != "ROLLBACK_PROFILE_ID" ||
			selected.MutationOperatorID != "ROLLBACK_POSTCONDITION_CORRUPT" {
			return pmObservation{}, errors.New("rollback postcondition mutation binding is invalid")
		}
		if err := pmWriteSync(authority, []byte("corrupt-authority\n")); err != nil {
			return pmObservation{}, err
		}
		after, err := pmDigestRegularFile(authority)
		if err != nil {
			return pmObservation{}, err
		}
		if after != before {
			return pmRejected(
				"RECOVERY_FAILED_FATAL",
				26,
				"TASK_ROLLBACK_POSTCONDITION_FAILED",
			), nil
		}
		return pmObservation{}, errors.New("rollback corruption did not falsify the postcondition")
	}
	if selected.SelectorKind != "COMMIT_FAULT_POINT" ||
		selected.MutationOperatorID != "FAULT_POINT_ABORT" {
		return pmObservation{}, errors.New("local-commit mutation binding is invalid")
	}
	separator := strings.IndexByte(selected.SelectorID, ':')
	if separator <= 0 || separator == len(selected.SelectorID)-1 ||
		!contract.hasNonRunnerCommand(selected.SelectorID[separator+1:]) {
		return pmObservation{}, errors.New("local-commit selector is not command-bound")
	}
	pending := filepath.Join(workspace, "authority.pending")
	if err := pmWriteSync(pending, []byte("candidate-authority\n")); err != nil {
		return pmObservation{}, err
	}
	switch selected.SourceID {
	case "U08-BEFORE-LOCAL-COMMIT":
		if !strings.HasPrefix(selected.SelectorID, "BEFORE_LOCAL_COMMIT:") {
			return pmObservation{}, errors.New("pre-commit selector prefix is invalid")
		}
		if err := os.Remove(pending); err != nil {
			return pmObservation{}, err
		}
	case "U08-AFTER-LOCAL-COMMIT":
		if !strings.HasPrefix(selected.SelectorID, "AFTER_LOCAL_COMMIT:") {
			return pmObservation{}, errors.New("post-commit selector prefix is invalid")
		}
		if err := os.Rename(pending, authority); err != nil {
			return pmObservation{}, err
		}
		rollback := filepath.Join(workspace, "authority.rollback")
		if err := pmWriteSync(rollback, []byte("prior-authority\n")); err != nil {
			return pmObservation{}, err
		}
		if err := os.Rename(rollback, authority); err != nil {
			return pmObservation{}, err
		}
	default:
		return pmObservation{}, errors.New("unsupported local-commit family")
	}
	after, err := pmDigestRegularFile(authority)
	if err != nil {
		return pmObservation{}, err
	}
	if _, err := os.Lstat(pending); !errors.Is(err, fs.ErrNotExist) {
		return pmObservation{}, errors.New("aborted local transaction retained pending state")
	}
	if after == before {
		return pmRejected("PRODUCER_FAILED", 22, "TASK_COMMAND_FAILED"), nil
	}
	return pmObservation{}, errors.New("local transaction rollback changed prior authority")
}

func (contract *pmContract) hasNonRunnerCommand(commandID string) bool {
	for _, command := range contract.taskIO.Commands {
		if command.ID == commandID && command.Class != "mutation_runner" {
			return true
		}
	}
	return false
}

func (contract *pmContract) mutateExternalCapability(candidate string) (pmObservation, error) {
	selected := contract.selected
	if selected.SelectorKind != "CAPABILITY_ID" {
		return pmObservation{}, errors.New("external-capability selector kind is invalid")
	}
	capability, ok := contract.capabilities[selected.SelectorID]
	if !ok || !pmContains(contract.graphTask.ExternalRequirements, selected.SelectorID) ||
		!pmContains(capability.Consumers, contract.options.TaskID) {
		return pmObservation{}, errors.New("external capability is not task-bound")
	}
	receiptRoot, err := cleanAbsoluteDirectory(contract.options.CapabilityReceiptRoot)
	if err != nil || pathWithin(contract.options.RepoRoot, receiptRoot) ||
		pathWithin(candidate, receiptRoot) {
		return pmObservation{}, errors.New("real capability receipt root is invalid")
	}
	receiptPath := filepath.Join(receiptRoot, selected.SelectorID+".json")
	raw, err := readPMCanonicalPrivateFile(receiptPath)
	if err != nil {
		return pmObservation{}, fmt.Errorf("real capability receipt: %w", err)
	}
	var receipt pmCapabilityReceipt
	if err := decodePMJSON(raw, &receipt); err != nil ||
		receipt.Schema != "tetra.external-capability-receipt.v1" ||
		receipt.CapabilityID != selected.SelectorID || receipt.Fixture || !receipt.SingleAttempt ||
		receipt.LeaseID == "" || receipt.AttemptID == "" || receipt.Profile == "" || len(receipt.Binding) == 0 ||
		!pmStringsEqual(receipt.CredentialNames, capability.CredentialNames) ||
		!pmStringsEqual(receipt.AuthorizationClasses, capability.AuthorizationClasses) {
		return pmObservation{}, errors.New("real capability receipt binding is invalid")
	}
	issued, issuedErr := time.Parse(time.RFC3339, receipt.IssuedAt)
	expires, expiresErr := time.Parse(time.RFC3339, receipt.ExpiresAt)
	if issuedErr != nil || expiresErr != nil || !expires.After(issued) ||
		!expires.After(time.Now().UTC()) {
		return pmObservation{}, errors.New("real capability receipt is expired or malformed")
	}
	wantRoot, err := pmCapabilityReceiptRoot(receipt)
	if err != nil || wantRoot != receipt.ReceiptSHA256 {
		return pmObservation{}, errors.New("real capability receipt digest is invalid")
	}
	contract.capabilityReceiptSHA = pmSHA256(raw)
	workspace, err := pmMutationWorkspace(candidate, "external-capability")
	if err != nil {
		return pmObservation{}, err
	}
	candidateReceipt := filepath.Join(workspace, selected.SelectorID+".json")
	if err := os.WriteFile(candidateReceipt, raw, 0o600); err != nil {
		return pmObservation{}, err
	}
	mutated := receipt
	mutated.Binding = pmDeepCopyObject(receipt.Binding)
	switch selected.MutationOperatorID {
	case "OMIT":
		if err := os.Remove(candidateReceipt); err != nil {
			return pmObservation{}, err
		}
	case "EXPIRE":
		mutated.ExpiresAt = issued.Add(-time.Second).Format(time.RFC3339)
	case "DESTINATION_SUBSTITUTE":
		mutated.Binding["destination"] = "https://invalid.example"
	case "REVOKE":
		mutated.Binding["revocation_state"] = "REVOKED"
	case "DIGEST_SUBSTITUTE":
		mutated.ReceiptSHA256 = strings.Repeat("0", 64)
	case "REPLAY":
		mutated.AttemptID += "-replay"
	default:
		return pmObservation{}, fmt.Errorf(
			"unsupported capability mutation operator %s",
			selected.MutationOperatorID,
		)
	}
	if selected.MutationOperatorID != "OMIT" {
		if err := pmWriteCanonicalFile(candidateReceipt, mutated); err != nil {
			return pmObservation{}, err
		}
	}
	if _, err := os.Lstat(candidateReceipt); selected.MutationOperatorID == "OMIT" &&
		errors.Is(err, fs.ErrNotExist) {
		return pmRejected("PRECONDITION_REJECTED", 21, "TASK_CAPABILITY_INVALID"), nil
	}
	candidateRaw, err := readPMCanonicalPrivateFile(candidateReceipt)
	if err != nil {
		return pmObservation{}, err
	}
	if pmSHA256(candidateRaw) != contract.capabilityReceiptSHA {
		return pmRejected("PRECONDITION_REJECTED", 21, "TASK_CAPABILITY_INVALID"), nil
	}
	return pmObservation{}, errors.New("external-capability mutation did not produce a rejection")
}

func pmCapabilityReceiptRoot(receipt pmCapabilityReceipt) (string, error) {
	receipt.ReceiptSHA256 = ""
	raw, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	return pmSHA256(append([]byte("tetra.external-capability-receipt.v1\x00"), raw...)), nil
}

func pmMutationWorkspace(candidate, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\\`) {
		return "", errors.New("mutation workspace identity is invalid")
	}
	root := filepath.Join(candidate, ".tetra-product-mutation-"+name)
	if !pathWithin(candidate, root) {
		return "", errors.New("mutation workspace escaped candidate")
	}
	if err := os.Mkdir(root, 0o700); err != nil {
		return "", err
	}
	return root, nil
}

func pmWriteMutationObject(candidate, name string, value any) (string, error) {
	workspace, err := pmMutationWorkspace(candidate, strings.TrimSuffix(name, filepath.Ext(name)))
	if err != nil {
		return "", err
	}
	path := filepath.Join(workspace, name)
	if err := pmWriteCanonicalFile(path, value); err != nil {
		return "", err
	}
	return path, nil
}

func pmWriteCanonicalFile(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	jcs, err := canonical.CanonicalizeBounded(raw, pmMaxAuthorityBytes)
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(jcs, '\n'), 0o600)
}

func pmReadMutationObject(path string) (map[string]any, error) {
	raw, err := readPMCanonicalPrivateFile(path)
	if err != nil {
		return nil, err
	}
	return decodePMObject(raw)
}

func pmDecodeParameters(raw json.RawMessage, target any) error {
	return strictjson.Decode(raw, target, strictjson.DefaultLimits())
}

func pmFindRegistryObject(raw []byte, arrayKey, idKey, id string) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, errors.New("registry authority bytes are absent")
	}
	var root map[string]json.RawMessage
	if err := decodePMJSON(raw, &root); err != nil {
		return nil, err
	}
	arrayRaw, ok := root[arrayKey]
	if !ok {
		return nil, fmt.Errorf("registry array is absent: %s", arrayKey)
	}
	var rows []json.RawMessage
	if err := strictjson.DecodeExtensible(arrayRaw, &rows, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	var found map[string]any
	for _, rowRaw := range rows {
		row, err := decodePMObject(rowRaw)
		if err != nil {
			return nil, err
		}
		rowID, _ := row[idKey].(string)
		if rowID != id {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("registry identity is duplicated: %s", id)
		}
		found = row
	}
	if found == nil {
		return nil, fmt.Errorf("registry identity is absent: %s", id)
	}
	return found, nil
}

func (contract *pmContract) findTaskIOPathObject(locator string) (map[string]any, error) {
	task, err := pmFindRegistryObject(
		contract.taskIORaw,
		"tasks",
		"task_id",
		contract.options.TaskID,
	)
	if err != nil {
		return nil, err
	}
	paths, ok := task["paths"].([]any)
	if !ok {
		return nil, errors.New("task-I/O path array is invalid")
	}
	var found map[string]any
	for _, value := range paths {
		row, ok := value.(map[string]any)
		if !ok {
			return nil, errors.New("task-I/O path row is invalid")
		}
		if row["locator"] != locator {
			continue
		}
		if found != nil {
			return nil, errors.New("task-I/O path locator is duplicated")
		}
		found = row
	}
	if found == nil {
		return nil, errors.New("task-I/O path locator is absent")
	}
	return found, nil
}

func pmCanonicalBytes(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.CanonicalizeBounded(raw, pmMaxAuthorityBytes)
}

func pmCanonicalDigest(value any) (string, error) {
	raw, err := pmCanonicalBytes(value)
	if err != nil {
		return "", err
	}
	return pmSHA256(raw), nil
}

func pmDeepCopyObject(value map[string]any) map[string]any {
	raw, _ := json.Marshal(value)
	var result map[string]any
	_ = strictjson.DecodeExtensibleUseNumber(raw, &result, strictjson.DefaultLimits())
	return result
}

func pmSetJSONPointer(root map[string]any, pointer string, value any) error {
	parts, err := pmPointerParts(pointer)
	if err != nil || len(parts) == 0 {
		return errors.New("mutation JSON pointer is invalid")
	}
	current := root
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
	return nil
}

func pmLookupJSONPointer(root map[string]any, pointer string) (any, bool) {
	parts, err := pmPointerParts(pointer)
	if err != nil || len(parts) == 0 {
		return nil, false
	}
	var current any = root
	for _, part := range parts {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func pmPointerParts(pointer string) ([]string, error) {
	if pointer == "" || pointer[0] != '/' {
		return nil, errors.New("JSON pointer must be absolute")
	}
	raw := strings.Split(pointer[1:], "/")
	parts := make([]string, len(raw))
	for index, part := range raw {
		part = strings.ReplaceAll(part, "~1", "/")
		part = strings.ReplaceAll(part, "~0", "~")
		if part == "" {
			return nil, errors.New("JSON pointer contains an empty token")
		}
		parts[index] = part
	}
	return parts, nil
}

func pmWriteSync(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	syncErr := file.Sync()
	closeErr := file.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}

func pmDigestRegularFile(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("transaction authority is not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return pmSHA256(raw), nil
}

func (contract *pmContract) observeCandidateOutputs(
	candidate string,
	receipt ProductImplementationStageReceiptV1,
) (pmObservation, error) {
	for _, output := range contract.outputs {
		if _, err := os.Lstat(filepath.Join(candidate, filepath.FromSlash(output.Locator))); errors.Is(
			err,
			fs.ErrNotExist,
		) {
			return pmRejected("DOMAIN_VALIDATION_REJECTED", 23, "TASK_DECLARED_OUTPUT_MISSING"), nil
		} else if err != nil {
			return pmObservation{}, err
		}
	}
	if err := contract.rejectUndeclaredCandidatePaths(candidate); err != nil {
		if errors.Is(err, errPMUndeclaredOutput) {
			return pmRejected("DOMAIN_VALIDATION_REJECTED", 23, "TASK_UNDECLARED_OUTPUT"), nil
		}
		return pmObservation{}, err
	}
	if len(contract.baselineOutputs) == 0 && len(contract.outputs) == len(receipt.Outputs) {
		contract.baselineOutputs = append([]EvidenceOutputDigestV1(nil), receipt.Outputs...)
	}
	if len(contract.baselineOutputs) != len(contract.outputs) {
		return pmObservation{}, errors.New("product output baseline closure is incomplete")
	}
	for index, output := range contract.outputs {
		digest, size, err := digestOutput(
			filepath.Join(candidate, filepath.FromSlash(output.Locator)),
			output.Kind,
		)
		baseline := contract.baselineOutputs[index]
		if baseline.Locator != output.Locator || baseline.Kind != evidenceOutputKind(output.Kind) ||
			err != nil || digest != baseline.SHA256 || strconv.FormatUint(size, 10) != baseline.BytesU64 {
			return pmRejected("DOMAIN_VALIDATION_REJECTED", 23, "TASK_OUTPUT_SCHEMA_INVALID"), nil
		}
	}
	return pmObservation{}, errors.New("mutation did not produce a rejection")
}

var errPMUndeclaredOutput = errors.New("undeclared product output")

func (contract *pmContract) rejectUndeclaredCandidatePaths(root string) error {
	return contract.rejectUndeclaredPaths(root, contract.outputs)
}

func (contract *pmContract) outputStateDigest(root string) (string, error) {
	rows := make([]EvidenceOutputDigestV1, 0, len(contract.outputs))
	for _, output := range contract.outputs {
		digest, size, err := digestOutput(
			filepath.Join(root, filepath.FromSlash(output.Locator)),
			output.Kind,
		)
		if err != nil {
			return "", err
		}
		kind := "FILE"
		if output.Kind == "directory" {
			kind = "TREE"
		}
		rows = append(rows, EvidenceOutputDigestV1{
			Locator: output.Locator, Kind: kind,
			BytesU64: strconv.FormatUint(size, 10), SHA256: digest,
		})
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	return pmSHA256(append([]byte("tetra-product-canonical-output-state-v1\x00"), jcs...)), nil
}

func pmMutateOutputBytes(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	target := path
	if info.IsDir() {
		var files []string
		err = filepath.WalkDir(path, func(current string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !entry.IsDir() {
				entryInfo, statErr := entry.Info()
				if statErr != nil || !entryInfo.Mode().IsRegular() {
					return errors.New("candidate output contains a non-regular file")
				}
				files = append(files, current)
			}
			return nil
		})
		if err != nil {
			return err
		}
		sort.Strings(files)
		if len(files) == 0 {
			target = filepath.Join(path, "__mutation__")
			return os.WriteFile(target, []byte{1}, 0o600)
		}
		target = files[0]
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		raw = []byte{1}
	} else {
		raw[0] ^= 1
	}
	return os.WriteFile(target, raw, info.Mode().Perm())
}

func pmPathCovered(relative string, outputs []pmOutput) bool {
	for _, output := range outputs {
		locator := output.Locator
		if relative == locator || strings.HasPrefix(locator, relative+"/") ||
			(output.Kind == "directory" && strings.HasPrefix(relative, locator+"/")) {
			return true
		}
	}
	return false
}

func pmOutputExists(outputs []pmOutput, locator string) bool {
	for _, output := range outputs {
		if output.Locator == locator {
			return true
		}
	}
	return false
}

func pmRejected(class string, code int, diagnostic string) pmObservation {
	return pmObservation{
		ExitClass: class, ExitCode: code, DiagnosticCode: diagnostic,
		Verdict: "REJECTED_FAIL_CLOSED",
	}
}

func readPMCanonicalAuthority(repo, path, label string) ([]byte, string, error) {
	resolved := path
	if !filepath.IsAbs(resolved) {
		if err := validateRepositoryLocator(filepath.ToSlash(path)); err != nil {
			return nil, "", fmt.Errorf("%s path: %w", label, err)
		}
		resolved = filepath.Join(repo, filepath.FromSlash(path))
	}
	clean, err := cleanAbsolutePath(resolved)
	if err != nil || !pathWithin(repo, clean) {
		return nil, "", fmt.Errorf("%s must be repository-local", label)
	}
	if err := rejectSymlinkAncestors(clean); err != nil {
		return nil, "", err
	}
	info, err := os.Lstat(clean)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 ||
		info.Size() > pmMaxAuthorityBytes {
		return nil, "", fmt.Errorf("%s must be a bounded regular file", label)
	}
	raw, err := os.ReadFile(clean)
	if err != nil {
		return nil, "", err
	}
	if err := validatePMAuthorityBytes(raw); err != nil {
		return nil, "", fmt.Errorf("%s: %w", label, err)
	}
	return raw, pmSHA256(raw), nil
}

func readPMCanonicalPrivateFile(path string) ([]byte, error) {
	if err := rejectSymlinkAncestors(path); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 ||
		info.Size() > pmMaxAuthorityBytes {
		return nil, errors.New("private canonical file is invalid")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return raw, validatePMCanonicalBytes(raw)
}

func validatePMCanonicalBytes(raw []byte) error {
	if len(raw) < 2 || raw[len(raw)-1] != '\n' || raw[len(raw)-2] == '\n' {
		return errors.New("JSON is not singly newline terminated")
	}
	jcs, err := canonical.CanonicalizeBounded(raw[:len(raw)-1], pmMaxAuthorityBytes)
	if err != nil || !bytes.Equal(jcs, raw[:len(raw)-1]) {
		return errors.New("JSON is not canonical")
	}
	return nil
}

func validatePMAuthorityBytes(raw []byte) error {
	if len(raw) == 0 || bytes.ContainsRune(raw, '\r') {
		return errors.New("JSON authority transport is empty or contains CR")
	}
	payload := raw
	newlineTerminated := raw[len(raw)-1] == '\n'
	if newlineTerminated {
		if len(raw) < 2 || raw[len(raw)-2] == '\n' {
			return errors.New("JSON authority transport has multiple terminal LFs")
		}
		payload = raw[:len(raw)-1]
	}
	jcs, err := canonical.CanonicalizeBounded(payload, pmMaxAuthorityBytes)
	if err != nil {
		return fmt.Errorf("JSON authority is not strict: %w", err)
	}
	if !newlineTerminated && !bytes.Equal(payload, jcs) {
		return errors.New("unterminated JSON authority is not canonical")
	}
	return nil
}

func decodePMJSON(raw []byte, target any) error {
	return strictjson.DecodeExtensible(
		bytes.TrimSuffix(raw, []byte{'\n'}),
		target,
		strictjson.DefaultLimits(),
	)
}

func decodePMObject(raw []byte) (map[string]any, error) {
	var value map[string]any
	if err := strictjson.DecodeExtensibleUseNumber(
		bytes.TrimSuffix(raw, []byte{'\n'}),
		&value,
		strictjson.DefaultLimits(),
	); err != nil {
		return nil, err
	}
	return value, nil
}

func pmProofContractDigest(raw json.RawMessage, taskID string) (string, error) {
	value, err := decodePMObject(raw)
	if err != nil {
		return "", err
	}
	delete(value, "proof_contract_sha256")
	return pmTaskDigest("tetra.v1.roadmap.task-proof-contract.v1\x00", taskID, value)
}

func pmCaseManifestDigest(raw json.RawMessage) (string, error) {
	value, err := decodePMObject(raw)
	if err != nil {
		return "", err
	}
	taskID, ok := value["task_id"].(string)
	if !ok {
		return "", errors.New("case manifest task ID is invalid")
	}
	return pmTaskDigest("tetra.v1.roadmap.task-proof-case-manifest.v1\x00", taskID, map[string]any{
		"task_id": taskID, "task_semantic_sha256": value["task_semantic_sha256"], "cases": value["cases"],
	})
}

func pmTaskDigest(domain, taskID string, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.CanonicalizeBounded(raw, pmMaxAuthorityBytes)
	if err != nil {
		return "", err
	}
	task := []byte(taskID)
	preimage := append([]byte(domain), pmU32(uint32(len(task)))...)
	preimage = append(preimage, task...)
	preimage = append(preimage, pmU64(uint64(len(jcs)))...)
	preimage = append(preimage, jcs...)
	return pmSHA256(preimage), nil
}

func pmCaseBindingEqual(item pmProofCase, binding pmOperatorBinding) bool {
	faultPointMatches := item.FaultPointID == binding.FaultPointID ||
		(binding.FaultPointID == "SELECTOR_VALUE" && item.FaultPointID == item.SelectorID)
	return item.MutationOperatorID == binding.MutationOperatorID &&
		pmJSONEqual(item.MutationParameters, binding.MutationParameters) &&
		item.ExpectedExitClass == binding.ExpectedExitClass && item.ExpectedExitCode == binding.ExpectedExitCode &&
		item.ExpectedDiagnosticCode == binding.ExpectedDiagnosticCode && item.ExpectedVerdict == binding.ExpectedVerdict &&
		faultPointMatches && item.RollbackProfileID == binding.RollbackProfileID
}

func pmDomainBindingEqual(item pmProofCase, domain pmDomainFailure) bool {
	faultPoint := domain.FaultPointID
	if faultPoint == "" {
		faultPoint = domain.FixtureBinding.FaultPointID
	}
	return item.MutationOperatorID == domain.MutationOperatorID &&
		pmJSONEqual(item.MutationParameters, domain.MutationParameters) &&
		item.ExpectedExitClass == domain.ExpectedExitClass && item.ExpectedExitCode == domain.ExpectedExitCode &&
		item.ExpectedDiagnosticCode == domain.ExpectedDiagnosticCode && item.ExpectedVerdict == domain.ExpectedVerdict &&
		item.FaultPointID == faultPoint && item.RollbackProfileID == domain.RollbackProfileID &&
		item.RunnerBindingID == domain.RunnerBindingID && item.StateBeforePredicateID == domain.StateBeforePredicateID &&
		item.StateAfterPredicateID == domain.StateAfterPredicateID
}

func pmJSONEqual(left, right json.RawMessage) bool {
	a, errA := canonical.Canonicalize(left)
	b, errB := canonical.Canonicalize(right)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

func pmResultRoot(result ProductMutationRunResultV1) (string, error) {
	result.ResultRootSHA256 = strings.Repeat("0", 64)
	raw, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	return pmSHA256(append([]byte("tetra-product-mutation-run-result-v1\x00"), jcs...)), nil
}

func writePMExclusive(path string, result ProductMutationRunResultV1) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		return err
	}
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := output.Write(append(jcs, '\n'))
	syncErr := output.Sync()
	closeErr := output.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func pmContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func pmStringsEqual(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func pmSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func pmU32(value uint32) []byte {
	result := make([]byte, 4)
	binary.BigEndian.PutUint32(result, value)
	return result
}

func pmU64(value uint64) []byte {
	result := make([]byte, 8)
	binary.BigEndian.PutUint64(result, value)
	return result
}
