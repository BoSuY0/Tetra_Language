package command

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/evidenceenvelope"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	canonicalClaimGuardPath = "docs/contracts/actors/actor-claim-guard.v1.json"
	claimGuardSchema        = "tetra.actor.claim-guard.v1"
	claimGuardID            = "ACTOR-V1-P00-CLAIM-GUARD"
	claimStateBlocked       = "BLOCKED"
	claimStateReady         = "READY"
	blockedFinalVerdict     = "NEAR_READY_WITH_BLOCKERS"
	requiredFinalVerdict    = "TETRA_V1_NATIVE_ACTOR_PLATFORM_LINUX_X64_PROD_STABLE"

	claimContentEvidenceEnvelope     = "EVIDENCE_ENVELOPE"
	claimContentArtifactHashManifest = "ARTIFACT_HASH_MANIFEST"
	acceptedEvidenceStatus           = "EVIDENCE_ACCEPTED"
	actorArtifactHashesLocator       = "reports/v1_0/actors/artifact-hashes.json"
	actorFinalReadinessLocator       = "reports/v1_0/actors/final-readiness.json"
	claimNegativeFixtureCount        = 15
	maxClaimContractBytes            = 1 << 20
	maxClaimReportBytes              = 64 << 20
)

type claimAuthorityBinding struct {
	ID       string `json:"id"`
	Locator  string `json:"locator"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}

type requiredClaimReport struct {
	Index              int    `json:"index"`
	ID                 string `json:"id"`
	Locator            string `json:"locator"`
	OwnerTaskID        string `json:"owner_task_id"`
	ProducerCommandID  string `json:"producer_command_id"`
	ProducerIdentity   string `json:"producer_identity"`
	ValidatorCommandID string `json:"validator_command_id"`
	ContentKind        string `json:"content_kind"`
	SchemaID           string `json:"schema_id"`
}

type claimPromotionRules struct {
	ExactReportSetRequired            bool   `json:"exact_report_set_required"`
	EvidenceAcceptedRequired          bool   `json:"evidence_accepted_required"`
	SameSourceCommitRequired          bool   `json:"same_source_commit_required"`
	SameSourceTreeRequired            bool   `json:"same_source_tree_required"`
	CleanSourceWorktreeRequired       bool   `json:"clean_source_worktree_required"`
	ExactFinalVerdictRequired         bool   `json:"exact_final_verdict_required"`
	DocsArePromotionEvidence          bool   `json:"docs_are_promotion_evidence"`
	ManifestStatusIsPromotionEvidence bool   `json:"manifest_status_is_promotion_evidence"`
	FoundationEvidenceIsFinalEvidence bool   `json:"foundation_evidence_is_final_evidence"`
	CompatibilityFallbackAllowed      bool   `json:"compatibility_fallback_allowed"`
	StaleEvidenceRestampAllowed       bool   `json:"stale_evidence_restamp_allowed"`
	AcceptanceState                   string `json:"acceptance_state"`
}

type claimBaseline struct {
	State                string   `json:"state"`
	PromotionEligible    bool     `json:"promotion_eligible"`
	CurrentReportCount   int      `json:"current_report_count"`
	ObservedFinalVerdict string   `json:"observed_final_verdict"`
	Blockers             []string `json:"blockers"`
}

type claimGuardContract struct {
	Schema               string                  `json:"schema"`
	ContractID           string                  `json:"contract_id"`
	Version              int                     `json:"version"`
	TaskID               string                  `json:"task_id"`
	ProgramID            string                  `json:"program_id"`
	Target               string                  `json:"target"`
	AuthorityGeneration  string                  `json:"authority_generation"`
	TaskSemanticSHA256   string                  `json:"task_semantic_sha256"`
	ProofContractSHA256  string                  `json:"proof_contract_sha256"`
	AuthorityBindings    []claimAuthorityBinding `json:"authority_bindings"`
	RequiredReportCount  int                     `json:"required_report_count"`
	RequiredReports      []requiredClaimReport   `json:"required_reports"`
	RequiredFinalVerdict string                  `json:"required_final_verdict"`
	BlockedFinalVerdict  string                  `json:"blocked_final_verdict"`
	PromotionRules       claimPromotionRules     `json:"promotion_rules"`
	Baseline             claimBaseline           `json:"baseline"`
	ResidualNonclaims    []string                `json:"residual_nonclaims"`
}

type acceptedClaimReport struct {
	EnvelopeSHA256      string `json:"envelope_sha256"`
	DomainVerdictSHA256 string `json:"domain_verdict_sha256"`
	SealVerdictSHA256   string `json:"seal_verdict_sha256"`
	Status              string `json:"status"`
}

type claimReportObservation struct {
	Envelope envelope.Document
	Raw      []byte
}

type claimSnapshot struct {
	CandidateCommit      string
	CandidateTreeSHA256  string
	ObservedFinalVerdict string
	Reports              map[string]claimReportObservation
	Accepted             map[string]acceptedClaimReport
	ManifestStatusHints  map[string]string
}

type claimState struct {
	State                string   `json:"state"`
	PromotionEligible    bool     `json:"promotion_eligible"`
	CurrentReportCount   int      `json:"current_report_count"`
	ObservedFinalVerdict string   `json:"observed_final_verdict"`
	Blockers             []string `json:"blockers"`
}

func main() {
	os.Exit(runActorClaimGuard(os.Args[1:], os.Stdout, os.Stderr))
}

func runActorClaimGuard(argv []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-actor-claim-state", flag.ContinueOnError)
	flags.SetOutput(stderr)
	negativeFixtures := flags.Bool(
		"negative-fixtures",
		false,
		"run the closed in-memory anti-overclaim mutation corpus",
	)
	contractPath := flags.String(
		"contract",
		canonicalClaimGuardPath,
		"canonical Actor claim guard contract",
	)
	if err := flags.Parse(argv); err != nil || flags.NArg() != 0 {
		return 2
	}
	root, err := actorClaimRepositoryRoot()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if clean, ok := claimRepositoryLocator(*contractPath); !ok || clean != canonicalClaimGuardPath {
		fmt.Fprintln(stderr, "contract path must be the canonical V1-061 output")
		return 1
	}
	contract, err := loadAndValidateClaimGuard(root, *contractPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	snapshot, err := loadCurrentClaimSnapshot(root, contract)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	state, err := evaluateClaimState(contract, snapshot)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	negativeCount := 0
	if *negativeFixtures {
		negativeCount, err = runClaimNegativeFixtures(contract)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	result := struct {
		Schema               string   `json:"schema"`
		Status               string   `json:"status"`
		AuthorityGeneration  string   `json:"authority_generation"`
		ClaimState           string   `json:"claim_state"`
		PromotionEligible    bool     `json:"promotion_eligible"`
		CurrentReportCount   int      `json:"current_report_count"`
		RequiredReportCount  int      `json:"required_report_count"`
		ObservedFinalVerdict string   `json:"observed_final_verdict"`
		RequiredFinalVerdict string   `json:"required_final_verdict"`
		Blockers             []string `json:"blockers"`
		NegativeFixtureCount int      `json:"negative_fixture_count"`
		ResidualNonclaims    []string `json:"residual_nonclaims"`
	}{
		Schema: "tetra.actor.claim-state-validation.v1", Status: "PASS",
		AuthorityGeneration: contract.AuthorityGeneration,
		ClaimState:          state.State, PromotionEligible: state.PromotionEligible,
		CurrentReportCount:   state.CurrentReportCount,
		RequiredReportCount:  contract.RequiredReportCount,
		ObservedFinalVerdict: state.ObservedFinalVerdict,
		RequiredFinalVerdict: contract.RequiredFinalVerdict,
		Blockers:             state.Blockers, NegativeFixtureCount: negativeCount,
		ResidualNonclaims: contract.ResidualNonclaims,
	}
	raw, err := json.Marshal(result)
	if err == nil {
		raw, err = canonical.Canonicalize(raw)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if _, err := stdout.Write(append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func expectedClaimGuard() claimGuardContract {
	reports := []requiredClaimReport{
		claimReport(
			1,
			"ACTOR-FINAL-REPORT-01",
			"actor-runtime-integrated.json",
			"V1-068",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			2,
			"ACTOR-FINAL-REPORT-02",
			"actor-scheduler-linux-x64.json",
			"V1-064S",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			3,
			"ACTOR-FINAL-REPORT-03",
			"actor-mailbox-memory.json",
			"V1-065",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			4,
			"ACTOR-FINAL-REPORT-04",
			"actor-structured-concurrency.json",
			"V1-066E",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			5,
			"ACTOR-FINAL-REPORT-05",
			"actor-supervision.json",
			"V1-068F",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			6,
			"ACTOR-FINAL-REPORT-06",
			"actor-cluster-membership.json",
			"V1-071",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			7,
			"ACTOR-FINAL-REPORT-07",
			"actor-distributed-runtime-v2.json",
			"V1-069B",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			8,
			"ACTOR-FINAL-REPORT-08",
			"actor-transport-security.json",
			"V1-073",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			9,
			"ACTOR-FINAL-REPORT-09",
			"actor-broker-deployment.json",
			"V1-074",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			10,
			"ACTOR-FINAL-REPORT-10",
			"surface-native-host.json",
			"V1-075",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			11,
			"ACTOR-FINAL-REPORT-11",
			"surface-text-filesystem-app.json",
			"V1-079",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			12,
			"ACTOR-FINAL-REPORT-12",
			"flagship-native-app.json",
			"V1-080",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			13,
			"ACTOR-FINAL-REPORT-13",
			"benchmark-rust-c-parity.json",
			"V1-082",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			14,
			"ACTOR-FINAL-REPORT-14",
			"runtime-stress-invariants.json",
			"V1-084",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
		claimReport(
			15,
			"ACTOR-FINAL-REPORT-15",
			"artifact-hashes.json",
			"V1-086",
			claimContentArtifactHashManifest,
			"tetra.release-artifact-hashes.v1alpha1",
		),
		claimReport(
			16,
			"ACTOR-FINAL-REPORT-16",
			"final-readiness.json",
			"V1-086",
			claimContentEvidenceEnvelope,
			envelope.SchemaID,
		),
	}
	return claimGuardContract{
		Schema: claimGuardSchema, ContractID: claimGuardID, Version: 1,
		TaskID: "V1-061", ProgramID: "ACTOR-P00", Target: "linux-x64",
		AuthorityGeneration: "product-orchestration-v46",
		TaskSemanticSHA256:  "987561cd23a97f01a226bf85d6e71d3af05750161e4018dd83717b29e09758e2",
		ProofContractSHA256: "b2f00982593a29f16115b7d77a1231ce65e9e3bb366e49bd2d8a6c87a83829df",
		AuthorityBindings: []claimAuthorityBinding{
			{
				"authority-manifest",
				"docs/contracts/release/v1-authority-manifest.v46.json",
				"4964",
				"bf0b04e66b9343c6575a669de7a699b3b9de0820fe87ee68e5a5efd170c82726",
			},
			{
				"external-capabilities",
				"docs/contracts/release/v1-external-capabilities.v45.json",
				"29315",
				"86f8aabe992b4fe1552ae3d85768ef600234d61f7d9b539330c716214b4c1e8d",
			},
			{
				"evidence-contracts",
				"docs/contracts/release/v1-roadmap-evidence-contracts.v45.json",
				"4673202",
				"c5d94794fd034fec34d373b64cc6e2a05d6fb77081f8b75bf0992b4db98de5a2",
			},
			{
				"proof-cases",
				"docs/contracts/release/v1-roadmap-proof-cases.v46.json",
				"57867892",
				"8623caee875b3d67900203cb56eb52497f507b70934113503a477800964eaae5",
			},
			{
				"proof-modules",
				"docs/contracts/release/v1-roadmap-proof-modules.v46.json",
				"10347149",
				"e8f34ec5c16e3427fb33856cc81c84f9d4556840ebda274794926110d26d2573",
			},
			{
				"task-graph",
				"docs/contracts/release/v1-roadmap-task-graph.v46.json",
				"916198",
				"8836c4aadd99c2fa2b4e033b954b298e43cf6eb6958c05d59e743880f2705eac",
			},
			{
				"task-io",
				"docs/contracts/release/v1-roadmap-task-io.v46.json",
				"4773982",
				"41d21578340a2a5496e140cad9f80d149fad447e4cb874d55e9076cb4ea230d0",
			},
		},
		RequiredReportCount: len(reports), RequiredReports: reports,
		RequiredFinalVerdict: requiredFinalVerdict,
		BlockedFinalVerdict:  blockedFinalVerdict,
		PromotionRules: claimPromotionRules{
			ExactReportSetRequired: true, EvidenceAcceptedRequired: true,
			SameSourceCommitRequired: true, SameSourceTreeRequired: true,
			CleanSourceWorktreeRequired: true, ExactFinalVerdictRequired: true,
			DocsArePromotionEvidence: false, ManifestStatusIsPromotionEvidence: false,
			FoundationEvidenceIsFinalEvidence: false,
			CompatibilityFallbackAllowed:      false, StaleEvidenceRestampAllowed: false,
			AcceptanceState: acceptedEvidenceStatus,
		},
		Baseline: baselineForReports(reports),
		ResidualNonclaims: []string{
			"P00 is anti-overclaim evidence, not production Actor readiness.",
			"Foundation evidence, documentation, manifest status and producer verdicts cannot promote the Actor platform.",
			"No non-Linux distributed Actor, exactly-once delivery or distributed zero-copy claim is admitted.",
		},
	}
}

func claimReport(index int, id, name, owner, kind, schema string) requiredClaimReport {
	return requiredClaimReport{
		Index: index, ID: id, Locator: "reports/v1_0/actors/" + name,
		OwnerTaskID: owner, ProducerCommandID: owner + ".producer.0",
		ProducerIdentity:   owner + "/producer",
		ValidatorCommandID: owner + ".domain_validator.0",
		ContentKind:        kind, SchemaID: schema,
	}
}

func baselineForReports(reports []requiredClaimReport) claimBaseline {
	blockers := make([]string, 0, len(reports)+1)
	for _, report := range reports {
		blockers = append(blockers, "FINAL_REPORT_MISSING:"+report.Locator)
	}
	blockers = append(blockers, "FINAL_VERDICT_ABSENT")
	return claimBaseline{
		State: claimStateBlocked, PromotionEligible: false, CurrentReportCount: 0,
		ObservedFinalVerdict: "ABSENT", Blockers: blockers,
	}
}

func loadAndValidateClaimGuard(root, relative string) (claimGuardContract, error) {
	clean, ok := claimRepositoryLocator(relative)
	if !ok || clean != canonicalClaimGuardPath {
		return claimGuardContract{}, errors.New("claim guard locator is not canonical")
	}
	raw, err := readClaimRegular(
		filepath.Join(root, filepath.FromSlash(clean)),
		maxClaimContractBytes,
	)
	if err != nil {
		return claimGuardContract{}, fmt.Errorf("claim guard: %w", err)
	}
	var contract claimGuardContract
	if err := strictjson.Decode(raw, &contract, strictjson.DefaultLimits()); err != nil {
		return claimGuardContract{}, fmt.Errorf("claim guard decode: %w", err)
	}
	if err := validateClaimGuardShape(contract); err != nil {
		return claimGuardContract{}, err
	}
	if !reflect.DeepEqual(contract, expectedClaimGuard()) {
		return claimGuardContract{}, errors.New(
			"claim guard differs from the frozen V1-061 contract",
		)
	}
	if err := validateClaimAuthorityBindings(root, contract.AuthorityBindings); err != nil {
		return claimGuardContract{}, err
	}
	return contract, nil
}

func validateClaimGuardShape(contract claimGuardContract) error {
	if contract.Schema != claimGuardSchema || contract.ContractID != claimGuardID ||
		contract.Version != 1 || contract.TaskID != "V1-061" || contract.ProgramID != "ACTOR-P00" ||
		contract.Target != "linux-x64" || contract.AuthorityGeneration != "product-orchestration-v46" {
		return errors.New("claim guard identity is invalid")
	}
	if contract.TaskSemanticSHA256 != "987561cd23a97f01a226bf85d6e71d3af05750161e4018dd83717b29e09758e2" ||
		contract.ProofContractSHA256 != "b2f00982593a29f16115b7d77a1231ce65e9e3bb366e49bd2d8a6c87a83829df" {
		return errors.New("claim guard proof identity is invalid")
	}
	if contract.RequiredFinalVerdict != requiredFinalVerdict {
		return errors.New("required_final_verdict differs from the frozen Actor verdict")
	}
	if contract.BlockedFinalVerdict != blockedFinalVerdict {
		return errors.New("blocked_final_verdict differs from the frozen Actor verdict")
	}
	if contract.RequiredReportCount != 16 || len(contract.RequiredReports) != 16 {
		return errors.New("required report count must be exactly sixteen")
	}
	seen := make(map[string]bool, len(contract.RequiredReports))
	for index, report := range contract.RequiredReports {
		if report.Index != index+1 || report.ID == "" || report.OwnerTaskID == "" ||
			report.ProducerCommandID != report.OwnerTaskID+".producer.0" ||
			report.ProducerIdentity != report.OwnerTaskID+"/producer" ||
			report.ValidatorCommandID != report.OwnerTaskID+".domain_validator.0" {
			return fmt.Errorf("required report row %d identity is invalid", index+1)
		}
		if clean, ok := claimRepositoryLocator(report.Locator); !ok || clean != report.Locator ||
			!strings.HasPrefix(clean, "reports/v1_0/actors/") || seen[clean] {
			return fmt.Errorf("required report row %d locator is invalid", index+1)
		}
		seen[report.Locator] = true
		if report.ContentKind == claimContentEvidenceEnvelope {
			if report.SchemaID != envelope.SchemaID {
				return fmt.Errorf("required report row %d evidence schema is invalid", index+1)
			}
		} else if report.Locator != actorArtifactHashesLocator ||
			report.ContentKind != claimContentArtifactHashManifest ||
			report.SchemaID != "tetra.release-artifact-hashes.v1alpha1" {
			return fmt.Errorf("required report row %d content kind is invalid", index+1)
		}
	}
	rules := contract.PromotionRules
	if !rules.ExactReportSetRequired || !rules.EvidenceAcceptedRequired ||
		!rules.SameSourceCommitRequired || !rules.SameSourceTreeRequired ||
		!rules.CleanSourceWorktreeRequired || !rules.ExactFinalVerdictRequired ||
		rules.DocsArePromotionEvidence || rules.ManifestStatusIsPromotionEvidence ||
		rules.FoundationEvidenceIsFinalEvidence || rules.CompatibilityFallbackAllowed ||
		rules.StaleEvidenceRestampAllowed || rules.AcceptanceState != acceptedEvidenceStatus {
		return errors.New("claim promotion rules are not fail closed")
	}
	wantBaseline := baselineForReports(contract.RequiredReports)
	if !reflect.DeepEqual(contract.Baseline, wantBaseline) {
		return errors.New("claim guard baseline is not the exact blocked current state")
	}
	if !reflect.DeepEqual(contract.AuthorityBindings, expectedClaimGuard().AuthorityBindings) {
		return errors.New("claim guard authority bindings are invalid")
	}
	if len(contract.ResidualNonclaims) != 3 {
		return errors.New("claim guard residual nonclaims are incomplete")
	}
	return nil
}

func validateClaimAuthorityBindings(root string, bindings []claimAuthorityBinding) error {
	// The roadmap was archived as a unit. Never mix a partial live generation with
	// archived files. Both sources must satisfy the same frozen byte counts and hashes.
	const archive = "711bae935a75e9f8e82f914c86c8b5ea8112d513"
	_, dirErr := os.Lstat(filepath.Join(root, "docs", "contracts", "release"))
	for _, binding := range bindings {
		clean, ok := claimRepositoryLocator(binding.Locator)
		if !ok || clean != binding.Locator || !validClaimSHA256(binding.SHA256) {
			return fmt.Errorf("authority binding %s is invalid", binding.ID)
		}
		var raw []byte
		var err error
		if errors.Is(dirErr, os.ErrNotExist) {
			cmd := exec.Command("git", "--no-replace-objects", "cat-file", "blob", archive+":"+clean)
			cmd.Dir = root
			raw, err = cmd.Output()
		} else {
			raw, err = readClaimRegular(filepath.Join(root, filepath.FromSlash(clean)), maxClaimReportBytes)
		}
		if err != nil {
			return fmt.Errorf("authority binding %s: %w", binding.ID, err)
		}
		wantBytes, err := strconv.ParseUint(binding.BytesU64, 10, 64)
		if err != nil || strconv.FormatUint(wantBytes, 10) != binding.BytesU64 ||
			uint64(len(raw)) != wantBytes {
			return fmt.Errorf("authority binding %s byte identity mismatch", binding.ID)
		}
		if digestClaimBytes(raw) != binding.SHA256 {
			return fmt.Errorf("authority binding %s digest mismatch", binding.ID)
		}
	}
	return nil
}

func evaluateClaimState(contract claimGuardContract, snapshot claimSnapshot) (claimState, error) {
	if err := validateClaimGuardShape(contract); err != nil {
		return claimState{}, err
	}
	if snapshot.Reports == nil {
		snapshot.Reports = map[string]claimReportObservation{}
	}
	if snapshot.Accepted == nil {
		snapshot.Accepted = map[string]acceptedClaimReport{}
	}
	declared := make(map[string]requiredClaimReport, len(contract.RequiredReports))
	parsed := make(map[string]envelope.Document, len(contract.RequiredReports))
	countedReports := make(map[string]bool, len(contract.RequiredReports))
	blockers := make([]string, 0, len(contract.RequiredReports)+4)
	currentCount := 0
	for _, report := range contract.RequiredReports {
		declared[report.Locator] = report
		observation, exists := snapshot.Reports[report.Locator]
		if !exists || len(observation.Raw) == 0 {
			blockers = append(blockers, "FINAL_REPORT_MISSING:"+report.Locator)
			continue
		}
		valid := true
		if report.ContentKind == claimContentEvidenceEnvelope {
			document, err := envelope.Validate(observation.Raw)
			if err != nil {
				blockers = append(blockers, "FINAL_REPORT_INVALID:"+report.Locator)
				valid = false
			} else {
				parsed[report.Locator] = document
				switch {
				case document.TaskID != report.OwnerTaskID:
					blockers = append(blockers, "FINAL_REPORT_OWNER_MISMATCH:"+report.Locator)
					valid = false
				case document.ProducerIdentity != report.ProducerIdentity:
					blockers = append(blockers, "FINAL_REPORT_PRODUCER_MISMATCH:"+report.Locator)
					valid = false
				case document.Verdict != "PASS":
					blockers = append(blockers, "FINAL_REPORT_REJECTED:"+report.Locator)
					valid = false
				case snapshot.CandidateCommit == "" || snapshot.CandidateTreeSHA256 == "":
					blockers = append(blockers, "FINAL_REPORT_CANDIDATE_IDENTITY_ABSENT:"+report.Locator)
					valid = false
				case document.SourceCommit != snapshot.CandidateCommit ||
					document.SourceTreeSHA256 != snapshot.CandidateTreeSHA256:
					blockers = append(blockers, "FINAL_REPORT_STALE:"+report.Locator)
					valid = false
				}
			}
		} else if err := validateActorArtifactHashManifest(observation.Raw); err != nil {
			blockers = append(blockers, "FINAL_REPORT_INVALID:"+report.Locator)
			valid = false
		}
		if valid {
			acceptance, accepted := snapshot.Accepted[report.Locator]
			switch {
			case !accepted || acceptance.Status != acceptedEvidenceStatus ||
				!validClaimSHA256(acceptance.DomainVerdictSHA256) ||
				!validClaimSHA256(acceptance.SealVerdictSHA256):
				blockers = append(blockers, "FINAL_REPORT_NOT_EVIDENCE_ACCEPTED:"+report.Locator)
				valid = false
			case acceptance.EnvelopeSHA256 != digestClaimBytes(observation.Raw):
				blockers = append(
					blockers,
					"FINAL_REPORT_ACCEPTANCE_DIGEST_MISMATCH:"+report.Locator,
				)
				valid = false
			}
		}
		if valid {
			countedReports[report.Locator] = true
			currentCount++
		}
	}
	extraReports := make([]string, 0)
	for locator := range snapshot.Reports {
		if _, ok := declared[locator]; !ok {
			extraReports = append(extraReports, locator)
		}
	}
	sort.Strings(extraReports)
	for _, locator := range extraReports {
		blockers = append(blockers, "UNDECLARED_FINAL_REPORT:"+locator)
	}
	extraAccepted := make([]string, 0)
	for locator := range snapshot.Accepted {
		if _, ok := declared[locator]; !ok {
			extraAccepted = append(extraAccepted, locator)
		}
	}
	sort.Strings(extraAccepted)
	for _, locator := range extraAccepted {
		blockers = append(blockers, "UNDECLARED_ACCEPTANCE:"+locator)
	}
	artifact, artifactPresent := snapshot.Reports[actorArtifactHashesLocator]
	finalDocument, finalPresent := parsed[actorFinalReadinessLocator]
	if artifactPresent && finalPresent &&
		!finalReadinessBindsArtifact(finalDocument, artifact.Raw) {
		blockers = append(
			blockers,
			"FINAL_REPORT_ARTIFACT_HASH_BINDING_MISMATCH:"+actorArtifactHashesLocator,
		)
		if countedReports[actorArtifactHashesLocator] {
			delete(countedReports, actorArtifactHashesLocator)
			currentCount--
		}
	}
	observed := snapshot.ObservedFinalVerdict
	switch {
	case observed == "":
		blockers = append(blockers, "FINAL_VERDICT_ABSENT")
		observed = "ABSENT"
	case observed != contract.RequiredFinalVerdict:
		blockers = append(blockers, "FINAL_VERDICT_MISMATCH")
	}
	if len(blockers) == 0 && currentCount == contract.RequiredReportCount {
		return claimState{
			State: claimStateReady, PromotionEligible: true,
			CurrentReportCount: currentCount, ObservedFinalVerdict: observed,
			Blockers: []string{},
		}, nil
	}
	return claimState{
		State: claimStateBlocked, PromotionEligible: false,
		CurrentReportCount: currentCount, ObservedFinalVerdict: observed,
		Blockers: blockers,
	}, nil
}

func finalReadinessBindsArtifact(document envelope.Document, raw []byte) bool {
	wantDigest := digestClaimBytes(raw)
	wantBytes := strconv.Itoa(len(raw))
	for _, output := range document.Outputs {
		if output.Locator == actorArtifactHashesLocator {
			return output.Kind == "FILE" && output.SHA256 == wantDigest &&
				output.BytesU64 == wantBytes
		}
	}
	return false
}

func validateActorArtifactHashManifest(raw []byte) error {
	if err := strictjson.Validate(raw, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if _, err := canonical.Canonicalize(raw); err != nil {
		return err
	}
	var value struct {
		Schema    string            `json:"schema"`
		Root      string            `json:"root"`
		Artifacts []json.RawMessage `json:"artifacts"`
	}
	if err := strictjson.DecodeExtensible(raw, &value, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if value.Schema != "tetra.release-artifact-hashes.v1alpha1" ||
		value.Root != "reports/v1_0/actors" || value.Artifacts == nil {
		return errors.New("Actor artifact hash manifest identity is invalid")
	}
	return nil
}

func loadCurrentClaimSnapshot(root string, contract claimGuardContract) (claimSnapshot, error) {
	snapshot := claimSnapshot{
		Reports:  make(map[string]claimReportObservation),
		Accepted: make(map[string]acceptedClaimReport),
	}
	for _, report := range contract.RequiredReports {
		path := filepath.Join(root, filepath.FromSlash(report.Locator))
		raw, err := readClaimRegular(path, maxClaimReportBytes)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return claimSnapshot{}, fmt.Errorf("%s: %w", report.Locator, err)
		}
		snapshot.Reports[report.Locator] = claimReportObservation{Raw: raw}
	}
	return snapshot, nil
}

func runClaimNegativeFixtures(contract claimGuardContract) (int, error) {
	base, err := syntheticReadyClaimSnapshot(contract)
	if err != nil {
		return 0, err
	}
	type fixture struct {
		name string
		want string
		edit func(*claimSnapshot) error
	}
	first := contract.RequiredReports[0].Locator
	second := contract.RequiredReports[1].Locator
	third := contract.RequiredReports[2].Locator
	fixtures := []fixture{
		{"missing-report", "FINAL_REPORT_MISSING:" + first, func(value *claimSnapshot) error {
			delete(value.Reports, first)
			delete(value.Accepted, first)
			return nil
		}},
		{
			"forged-owner",
			"FINAL_REPORT_OWNER_MISMATCH:" + first,
			mutateSyntheticEnvelope(
				first,
				func(value *envelope.Document) { value.TaskID = "V1-060" },
			),
		},
		{
			"foundation-substitution",
			"FINAL_REPORT_OWNER_MISMATCH:" + first,
			mutateSyntheticEnvelope(
				first,
				func(value *envelope.Document) { value.TaskID = "V1-000" },
			),
		},
		{
			"stale-commit",
			"FINAL_REPORT_STALE:" + second,
			mutateSyntheticEnvelope(
				second,
				func(value *envelope.Document) { value.SourceCommit = strings.Repeat("c", 40) },
			),
		},
		{
			"stale-tree",
			"FINAL_REPORT_STALE:" + second,
			mutateSyntheticEnvelope(
				second,
				func(value *envelope.Document) { value.SourceTreeSHA256 = strings.Repeat("c", 64) },
			),
		},
		{
			"producer-alias",
			"FINAL_REPORT_PRODUCER_MISMATCH:" + third,
			mutateSyntheticEnvelope(
				third,
				func(value *envelope.Document) { value.ProducerIdentity = "V1-060/producer" },
			),
		},
		{
			"producer-rejection",
			"FINAL_REPORT_REJECTED:" + third,
			mutateSyntheticEnvelope(
				third,
				func(value *envelope.Document) { value.Verdict = "REJECTED_FAIL_CLOSED" },
			),
		},
		{
			"unaccepted",
			"FINAL_REPORT_NOT_EVIDENCE_ACCEPTED:" + third,
			func(value *claimSnapshot) error { delete(value.Accepted, third); return nil },
		},
		{
			"acceptance-digest",
			"FINAL_REPORT_ACCEPTANCE_DIGEST_MISMATCH:" + third,
			func(value *claimSnapshot) error {
				row := value.Accepted[third]
				row.EnvelopeSHA256 = strings.Repeat("f", 64)
				value.Accepted[third] = row
				return nil
			},
		},
		{
			"verdict-absent",
			"FINAL_VERDICT_ABSENT",
			func(value *claimSnapshot) error { value.ObservedFinalVerdict = ""; return nil },
		},
		{
			"verdict-substitute",
			"FINAL_VERDICT_MISMATCH",
			func(value *claimSnapshot) error { value.ObservedFinalVerdict = blockedFinalVerdict; return nil },
		},
		{
			"artifact-substitute",
			"FINAL_REPORT_ARTIFACT_HASH_BINDING_MISMATCH:" + actorArtifactHashesLocator,
			func(value *claimSnapshot) error {
				row := value.Reports[actorArtifactHashesLocator]
				row.Raw = []byte(
					`{"artifacts":[],"root":"reports/v1_0/actors","schema":"tetra.release-artifact-hashes.v1alpha1","variant":"forged"}`,
				)
				value.Reports[actorArtifactHashesLocator] = row
				accepted := value.Accepted[actorArtifactHashesLocator]
				accepted.EnvelopeSHA256 = digestClaimBytes(row.Raw)
				value.Accepted[actorArtifactHashesLocator] = accepted
				return nil
			},
		},
		{
			"extra-report",
			"UNDECLARED_FINAL_REPORT:reports/v1_0/actors/foundation-only.json",
			func(value *claimSnapshot) error {
				value.Reports["reports/v1_0/actors/foundation-only.json"] = claimReportObservation{
					Raw: []byte(`{}`),
				}
				return nil
			},
		},
		{
			"extra-acceptance",
			"UNDECLARED_ACCEPTANCE:reports/v1_0/actors/extra.json",
			func(value *claimSnapshot) error {
				value.Accepted["reports/v1_0/actors/extra.json"] = acceptedClaimReport{
					EnvelopeSHA256:      strings.Repeat("a", 64),
					DomainVerdictSHA256: strings.Repeat("b", 64),
					SealVerdictSHA256:   strings.Repeat("c", 64),
					Status:              acceptedEvidenceStatus,
				}
				return nil
			},
		},
		{"dirty-envelope", "FINAL_REPORT_INVALID:" + second, func(value *claimSnapshot) error {
			row := value.Reports[second]
			row.Raw = []byte(strings.Replace(
				string(row.Raw),
				`"source_worktree_clean":true`,
				`"source_worktree_clean":false`,
				1,
			))
			value.Reports[second] = row
			accepted := value.Accepted[second]
			accepted.EnvelopeSHA256 = digestClaimBytes(row.Raw)
			value.Accepted[second] = accepted
			return nil
		}},
	}
	if len(fixtures) != claimNegativeFixtureCount {
		return 0, errors.New("negative fixture corpus cardinality drift")
	}
	for _, current := range fixtures {
		candidate := cloneClaimSnapshot(base)
		if err := current.edit(&candidate); err != nil {
			return 0, fmt.Errorf("negative fixture %s: %w", current.name, err)
		}
		state, err := evaluateClaimState(contract, candidate)
		if err != nil {
			return 0, fmt.Errorf("negative fixture %s: %w", current.name, err)
		}
		if state.PromotionEligible || !claimStringSetContains(state.Blockers, current.want) {
			return 0, fmt.Errorf(
				"negative fixture %s was not rejected as %s",
				current.name,
				current.want,
			)
		}
	}
	return len(fixtures), nil
}

func mutateSyntheticEnvelope(
	locator string,
	mutation func(*envelope.Document),
) func(*claimSnapshot) error {
	return func(snapshot *claimSnapshot) error {
		observation, ok := snapshot.Reports[locator]
		if !ok {
			return errors.New("fixture report is absent")
		}
		document, err := envelope.Validate(observation.Raw)
		if err != nil {
			return err
		}
		mutation(&document)
		raw, err := envelope.SealRoot(document)
		if err != nil {
			return err
		}
		observation.Raw = raw
		observation.Envelope = document
		snapshot.Reports[locator] = observation
		accepted := snapshot.Accepted[locator]
		accepted.EnvelopeSHA256 = digestClaimBytes(raw)
		snapshot.Accepted[locator] = accepted
		return nil
	}
}

func syntheticReadyClaimSnapshot(contract claimGuardContract) (claimSnapshot, error) {
	commit := strings.Repeat("a", 40)
	tree := strings.Repeat("b", 64)
	result := claimSnapshot{
		CandidateCommit: commit, CandidateTreeSHA256: tree,
		ObservedFinalVerdict: contract.RequiredFinalVerdict,
		Reports: make(
			map[string]claimReportObservation,
			len(contract.RequiredReports),
		),
		Accepted: make(map[string]acceptedClaimReport, len(contract.RequiredReports)),
	}
	artifactRaw := []byte(
		`{"artifacts":[],"root":"reports/v1_0/actors","schema":"tetra.release-artifact-hashes.v1alpha1"}`,
	)
	for _, report := range contract.RequiredReports {
		var raw []byte
		var document envelope.Document
		if report.ContentKind == claimContentArtifactHashManifest {
			raw = append([]byte(nil), artifactRaw...)
		} else {
			document = syntheticClaimEnvelope(report, commit, tree)
			if report.Locator == actorFinalReadinessLocator {
				document.Outputs = []envelope.OutputDigest{{
					Locator: actorArtifactHashesLocator, Kind: "FILE",
					BytesU64: strconv.Itoa(len(artifactRaw)), SHA256: digestClaimBytes(artifactRaw),
				}}
			}
			var err error
			raw, err = envelope.SealRoot(document)
			if err != nil {
				return claimSnapshot{}, err
			}
		}
		result.Reports[report.Locator] = claimReportObservation{Envelope: document, Raw: raw}
		result.Accepted[report.Locator] = acceptedClaimReport{
			EnvelopeSHA256:      digestClaimBytes(raw),
			DomainVerdictSHA256: strings.Repeat("d", 64),
			SealVerdictSHA256:   strings.Repeat("e", 64), Status: acceptedEvidenceStatus,
		}
	}
	return result, nil
}

func syntheticClaimEnvelope(report requiredClaimReport, commit, tree string) envelope.Document {
	return envelope.Document{
		Schema: envelope.SchemaID, TaskID: report.OwnerTaskID,
		RunID:        strings.ToLower(report.OwnerTaskID) + "-negative-fixture",
		SourceCommit: commit, SourceTreeSHA256: tree, SourceWorktreeClean: true,
		ScopedInputRootSHA256: strings.Repeat("1", 64),
		ProducerIdentity:      report.ProducerIdentity,
		Argv:                  []string{"capture-task-evidence", "--task", report.OwnerTaskID},
		EnvironmentBindings: []envelope.DigestBinding{
			{ID: "raw-evidence-root", SHA256: strings.Repeat("2", 64)},
		},
		DecisionBindings: []envelope.DigestBinding{
			{ID: "task-semantic-sha256", SHA256: strings.Repeat("3", 64)},
		},
		ABIBindings: []envelope.DigestBinding{
			{ID: "proof-contract-sha256", SHA256: strings.Repeat("4", 64)},
		},
		SchemaBindings: []envelope.DigestBinding{
			{ID: "evidence-contract-registry", SHA256: strings.Repeat("5", 64)},
		},
		ToolchainBindings: []envelope.DigestBinding{
			{ID: "capture-task-evidence-executable", SHA256: strings.Repeat("6", 64)},
		},
		ProfileBindings: []envelope.DigestBinding{
			{ID: "evidence-class:technical", SHA256: strings.Repeat("7", 64)},
		},
		Outputs: []envelope.OutputDigest{{
			Locator: "fixture/" + strings.ToLower(report.ID) + ".json",
			Kind:    "FILE", BytesU64: "1", SHA256: strings.Repeat("8", 64),
		}},
		ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: strings.Repeat("9", 64),
		Verdict: "PASS", Nonclaims: []string{"NO_RELEASE_OR_PROMOTION_AUTHORITY"},
		EnvelopeRootSHA256: strings.Repeat("0", 64),
	}
}

func cloneClaimSnapshot(source claimSnapshot) claimSnapshot {
	result := claimSnapshot{
		CandidateCommit:      source.CandidateCommit,
		CandidateTreeSHA256:  source.CandidateTreeSHA256,
		ObservedFinalVerdict: source.ObservedFinalVerdict,
		Reports:              make(map[string]claimReportObservation, len(source.Reports)),
		Accepted:             make(map[string]acceptedClaimReport, len(source.Accepted)),
		ManifestStatusHints:  make(map[string]string, len(source.ManifestStatusHints)),
	}
	for key, value := range source.Reports {
		value.Raw = append([]byte(nil), value.Raw...)
		result.Reports[key] = value
	}
	for key, value := range source.Accepted {
		result.Accepted[key] = value
	}
	for key, value := range source.ManifestStatusHints {
		result.ManifestStatusHints[key] = value
	}
	return result
}

func actorClaimRepositoryRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(filepath.Join(root, "go.work"))
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("cwd is not the Tetra repository root")
	}
	return root, nil
}

func readClaimRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 0 ||
		info.Size() > limit {
		return nil, errors.New("path is not a bounded regular non-symlink file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != info.Size() {
		return nil, errors.New("file changed while being read")
	}
	return raw, nil
}

func claimRepositoryLocator(value string) (string, bool) {
	if value == "" || filepath.IsAbs(value) || strings.Contains(value, "\\") ||
		strings.ContainsRune(value, 0) {
		return "", false
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(value)))
	return clean, clean == value && clean != "." && clean != ".." &&
		!strings.HasPrefix(clean, "../")
}

func validClaimSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, current := range value {
		if (current < '0' || current > '9') && (current < 'a' || current > 'f') {
			return false
		}
	}
	return true
}

func digestClaimBytes(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func claimStringSetContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
