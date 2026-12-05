package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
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
	"regexp"
	"strconv"
	"strings"

	"tetra_language/compiler"
	"tetra_language/internal/outputformat"
	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/controller"
)

const (
	characterizationSchemaV1 = "tetra.compiler.full-v1-characterization.v1"
	negativeFixtureSchemaV1  = "tetra.compiler.full-v1-negative-fixtures.v1"
	finalAggregateSchemaV1   = "tetra.compiler.full-v1-aggregate.v1"
	characterizationTaskID   = "V1-035"
	finalAggregateTaskID     = "V1-087"

	featureLedgerLocator       = "docs/contracts/compiler/full-v1-feature-ledger.v1.json"
	featureLedgerSHA256        = "5690027833de2ae83877d65b0a70084de0a6bc2e3ac7295ac66be9ef6a2606b1"
	generatedManifestLocator   = "docs/generated/manifest.json"
	featureLedgerSchemaV1      = "tetra.compiler.full-v1-feature-ledger.v1"
	featureLedgerDomainV1      = "tetra.compiler.full-v1-feature-ledger.v1"
	featureLedgerRowDomainV1   = "tetra.compiler.full-v1-feature-ledger-row.v1"
	featureLedgerClaimPolicy   = "ENUMERATION_ONLY_OPEN_UNTIL_ACCEPTED_EVIDENCE"
	featureCommandRegistryHash = "64ca8dfd361e2cb99f635ff7021b50e106a516ec1ad7f286b7afa1645ef96034"

	characterizationCaseCount = 172
	forbiddenFinalPassRuleID  = "V1-035.R001"

	preActorVerdict       = "PRE_ACTOR_CHARACTERIZED_NOT_PROMOTABLE"
	characterizedState    = "CHARACTERIZED_REACHABLE"
	plannedState          = "PLANNED_SUCCESSOR_PENDING"
	evidenceNotAccepted   = "NOT_ACCEPTED"
	negativeFixtureStatus = "ALL_MUTATIONS_REJECTED"

	characterizationRootDomain = "tetra.compiler.full-v1-characterization.root.v1"
	negativeFixtureRootDomain  = "tetra.compiler.full-v1-negative-fixtures.root.v1"
	finalAggregateRootDomain   = "tetra.compiler.full-v1-aggregate.root.v1"
)

var (
	fullSHA256Pattern      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fullGitSHA1Pattern     = regexp.MustCompile(`^[0-9a-f]{40}$`)
	authorityFilenameRegex = regexp.MustCompile(`^v1-authority-manifest\.v([1-9][0-9]*)\.json$`)
)

type authorityManifestRowV1 struct {
	BytesU64 string `json:"bytes_u64"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
}

type authorityManifestV1 struct {
	Active           bool                     `json:"active"`
	ContentRowCount  int                      `json:"content_row_count"`
	ContentRows      []authorityManifestRowV1 `json:"content_rows"`
	Generation       string                   `json:"generation"`
	GenerationSHA256 string                   `json:"generation_sha256"`
	ManifestVersion  int                      `json:"manifest_version"`
	Schema           string                   `json:"schema"`
	SourceRowCount   int                      `json:"source_row_count"`
	SourceRows       []authorityManifestRowV1 `json:"source_rows"`
}

type roadmapTaskV1 struct {
	ID                         string   `json:"id"`
	ExecutionEpoch             int      `json:"execution_epoch"`
	UnifiedBarrier             int      `json:"unified_barrier"`
	Lane                       string   `json:"lane"`
	LaneRank                   int      `json:"lane_rank"`
	HardPredecessors           []string `json:"hard_predecessors"`
	UnifiedHardPredecessors    []string `json:"unified_hard_predecessors"`
	Decisions                  []string `json:"decisions"`
	IOContractID               string   `json:"io_contract_id"`
	EvidenceContractID         string   `json:"evidence_contract_id"`
	ImplementationPredecessors []struct {
		TaskID          string `json:"task_id"`
		Phase           string `json:"phase"`
		RequiredOutcome string `json:"required_outcome"`
	} `json:"implementation_predecessors"`
	AuthoredTaskDetail struct {
		Focused     []string `json:"focused"`
		Integration []string `json:"integration"`
		Done        string   `json:"done"`
		Forbidden   string   `json:"forbidden"`
	} `json:"authored_task_detail"`
}

type roadmapTaskGraphV1 struct {
	Schema     string          `json:"schema"`
	Generation string          `json:"generation"`
	TaskCount  int             `json:"task_count"`
	Tasks      []roadmapTaskV1 `json:"tasks"`
}

type proofContractRefV1 struct {
	TaskID                     string `json:"task_id"`
	TaskSemanticSHA256         string `json:"task_semantic_sha256"`
	ProofContractSHA256        string `json:"proof_contract_sha256"`
	ExpandedCaseCount          int    `json:"expanded_case_count"`
	ExpandedCaseManifestSHA256 string `json:"expanded_case_manifest_sha256"`
}

type taskIOCommandV1 struct {
	Class          string   `json:"class"`
	Argv           []string `json:"argv"`
	ID             string   `json:"id"`
	ExecutionPhase string   `json:"execution_phase"`
}

type taskIOPathV1 struct {
	Locator     string  `json:"locator"`
	Kind        string  `json:"kind"`
	Role        string  `json:"role"`
	Access      string  `json:"access"`
	OutputOwner *string `json:"output_owner"`
}

type taskIOContractV1 struct {
	ID                     string             `json:"id"`
	TaskID                 string             `json:"task_id"`
	Paths                  []taskIOPathV1     `json:"paths"`
	Locks                  []string           `json:"locks"`
	Commands               []taskIOCommandV1  `json:"commands"`
	GeneratedOutputs       []string           `json:"generated_outputs"`
	DeclaredOutputLocators []string           `json:"declared_output_locators"`
	ProofContractRef       proofContractRefV1 `json:"proof_contract_ref"`
	NegativeTests          []string           `json:"negative_tests"`
}

type roadmapTaskIOV1 struct {
	Schema     string             `json:"schema"`
	Generation string             `json:"generation"`
	TaskCount  int                `json:"task_count"`
	Tasks      []taskIOContractV1 `json:"tasks"`
}

type featureLedgerV1 struct {
	Schema                       string               `json:"schema"`
	SchemaVersion                int                  `json:"schema_version"`
	DecisionID                   string               `json:"decision_id"`
	SourceRegistry               string               `json:"source_registry"`
	SourceRegistrySHA256         string               `json:"source_registry_sha256"`
	TaskGraph                    string               `json:"task_graph"`
	TaskGraphSHA256              string               `json:"task_graph_sha256"`
	TaskIO                       string               `json:"task_io"`
	TaskIOSHA256                 string               `json:"task_io_sha256"`
	ManifestFeatureID            string               `json:"manifest_feature_id"`
	ClaimPolicy                  string               `json:"claim_policy"`
	RowCount                     int                  `json:"row_count"`
	MandatoryRowCount            int                  `json:"mandatory_row_count"`
	MandatoryCoveredRowCount     int                  `json:"mandatory_covered_row_count"`
	MandatoryEnumerationCoverage int                  `json:"mandatory_enumeration_coverage_bps"`
	ImplementationPassCount      int                  `json:"implementation_pass_count"`
	CommandCount                 int                  `json:"command_count"`
	CommandRegistrySHA256        string               `json:"command_registry_sha256"`
	Rows                         []featureLedgerRowV1 `json:"rows"`
	RowsSHA256                   string               `json:"rows_sha256"`
	ScopeNonclaims               []string             `json:"scope_nonclaims"`
	Nonclaims                    []string             `json:"nonclaims"`
	LedgerID                     string               `json:"ledger_id"`
}

type featureLedgerRowV1 struct {
	Ordinal           int                                 `json:"ordinal"`
	ScopeRowID        string                              `json:"scope_row_id"`
	Area              string                              `json:"area"`
	Requirement       string                              `json:"requirement"`
	Mandatory         bool                                `json:"mandatory"`
	Owner             string                              `json:"owner"`
	SourcePath        string                              `json:"source_path"`
	SourceAnchor      string                              `json:"source_anchor"`
	Commands          []compiler.FullV1FeatureGateCommand `json:"commands"`
	Artifacts         []string                            `json:"artifacts"`
	TargetTier        string                              `json:"target_tier"`
	ResidualNonclaims []string                            `json:"residual_nonclaims"`
	Implementation    string                              `json:"implementation_state"`
	SuccessorTask     string                              `json:"successor_task"`
	RowID             string                              `json:"row_id"`
}

type authorityBindingV1 struct {
	ManifestLocator            string `json:"manifest_locator"`
	ManifestSHA256             string `json:"manifest_sha256"`
	ManifestVersion            int    `json:"manifest_version"`
	Generation                 string `json:"generation"`
	GenerationSHA256           string `json:"generation_sha256"`
	TaskGraphSHA256            string `json:"task_graph_sha256"`
	TaskIOSHA256               string `json:"task_io_sha256"`
	ProofModulesSHA256         string `json:"proof_modules_sha256"`
	ProofCasesSHA256           string `json:"proof_cases_sha256"`
	TaskSemanticSHA256         string `json:"task_semantic_sha256"`
	ProofContractSHA256        string `json:"proof_contract_sha256"`
	ExpandedCaseCount          int    `json:"expanded_case_count"`
	ExpandedCaseManifestSHA256 string `json:"expanded_case_manifest_sha256"`
}

type authorityContractSetV1 struct {
	ManifestLocator     string
	TaskGraphLocator    string
	TaskIOLocator       string
	ProofModulesLocator string
	ProofCasesLocator   string
}

type digestBindingV1 struct {
	ID         string `json:"id"`
	Locator    string `json:"locator"`
	Kind       string `json:"kind"`
	DigestRule string `json:"digest_rule"`
	BytesU64   string `json:"bytes_u64"`
	SHA256     string `json:"sha256"`
}

type rowCharacterizationV1 struct {
	Ordinal                   int      `json:"ordinal"`
	ScopeRowID                string   `json:"scope_row_id"`
	LedgerRowID               string   `json:"ledger_row_id"`
	Area                      string   `json:"area"`
	Requirement               string   `json:"requirement"`
	Mandatory                 bool     `json:"mandatory"`
	Owner                     string   `json:"owner"`
	SourcePath                string   `json:"source_path"`
	SourceAnchor              string   `json:"source_anchor"`
	CommandIDs                []string `json:"command_ids"`
	ArtifactLocators          []string `json:"artifact_locators"`
	TargetTier                string   `json:"target_tier"`
	ResidualNonclaims         []string `json:"residual_nonclaims"`
	SuccessorTask             string   `json:"successor_task"`
	LedgerImplementationState string   `json:"ledger_implementation_state"`
	EvidenceState             string   `json:"evidence_state"`
	CharacterizationState     string   `json:"characterization_state"`
	Gaps                      []string `json:"gaps"`
}

type compilerCharacterizationV1 struct {
	Schema                    string                  `json:"schema"`
	TaskID                    string                  `json:"task_id"`
	Authority                 authorityBindingV1      `json:"authority"`
	LedgerSHA256              string                  `json:"ledger_sha256"`
	LedgerID                  string                  `json:"ledger_id"`
	CommandRegistrySHA256     string                  `json:"command_registry_sha256"`
	Bindings                  []digestBindingV1       `json:"bindings"`
	RowCount                  int                     `json:"row_count"`
	MandatoryRowCount         int                     `json:"mandatory_row_count"`
	CharacterizedRowCount     int                     `json:"characterized_row_count"`
	PlannedRowCount           int                     `json:"planned_row_count"`
	Rows                      []rowCharacterizationV1 `json:"rows"`
	Verdict                   string                  `json:"verdict"`
	PromotionEligible         bool                    `json:"promotion_eligible"`
	RequiredFinalSuccessor    string                  `json:"required_final_successor"`
	ForbiddenRuleObservations map[string]bool         `json:"forbidden_rule_observations"`
	Nonclaims                 []string                `json:"nonclaims"`
	RootSHA256                string                  `json:"root_sha256"`
}

type negativeFixtureCaseV1 struct {
	Ordinal            int    `json:"ordinal"`
	ID                 string `json:"id"`
	Rejected           bool   `json:"rejected"`
	ObservedDiagnostic string `json:"observed_diagnostic"`
}

type negativeFixtureResultV1 struct {
	Schema        string                  `json:"schema"`
	TaskID        string                  `json:"task_id"`
	Status        string                  `json:"status"`
	CaseCount     int                     `json:"case_count"`
	RejectedCount int                     `json:"rejected_count"`
	Cases         []negativeFixtureCaseV1 `json:"cases"`
	RootSHA256    string                  `json:"root_sha256"`
}

type evidenceEnvelopeHeaderV1 struct {
	Schema              string `json:"schema"`
	TaskID              string `json:"task_id"`
	Verdict             string `json:"verdict"`
	SourceCommit        string `json:"source_commit"`
	SourceWorktreeClean bool   `json:"source_worktree_clean"`
	EnvelopeRootSHA256  string `json:"envelope_root_sha256"`
}

type predecessorEvidenceBindingV1 struct {
	TaskID       string `json:"task_id"`
	Locator      string `json:"locator"`
	SHA256       string `json:"sha256"`
	BytesU64     string `json:"bytes_u64"`
	SourceCommit string `json:"source_commit"`
	Verdict      string `json:"verdict"`
}

type finalCompilerRowV1 struct {
	Ordinal     int    `json:"ordinal"`
	ScopeRowID  string `json:"scope_row_id"`
	Area        string `json:"area"`
	Requirement string `json:"requirement"`
	Mandatory   bool   `json:"mandatory"`
	State       string `json:"state"`
}

type finalCompilerAggregateV1 struct {
	Schema                     string                         `json:"schema"`
	TaskID                     string                         `json:"task_id"`
	SourceCommit               string                         `json:"source_commit"`
	SourceTreeSHA256           string                         `json:"source_tree_sha256"`
	SourceWorktreeClean        bool                           `json:"source_worktree_clean"`
	Authority                  authorityBindingV1             `json:"authority"`
	Bindings                   []digestBindingV1              `json:"bindings"`
	PredecessorEvidence        []predecessorEvidenceBindingV1 `json:"predecessor_evidence"`
	RowCount                   int                            `json:"row_count"`
	CompilerRowCount           int                            `json:"compiler_row_count"`
	MandatoryCompilerRowCount  int                            `json:"mandatory_compiler_row_count"`
	MandatoryCompilerPassCount int                            `json:"mandatory_compiler_pass_count"`
	Rows                       []finalCompilerRowV1           `json:"rows"`
	Verdict                    string                         `json:"verdict"`
	PromotionEligible          bool                           `json:"promotion_eligible"`
	Nonclaims                  []string                       `json:"nonclaims"`
	RootSHA256                 string                         `json:"root_sha256"`
}

type compilerSnapshot struct {
	root              string
	Authority         authorityBindingV1
	Ledger            featureLedgerV1
	LedgerSHA256      string
	GeneratedManifest compiler.Manifest
	Bindings          []digestBindingV1
}

type bindingSpec struct {
	ID      string
	Locator string
	Kind    string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(arguments []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate-full-v1-compiler", flag.ContinueOnError)
	flags.SetOutput(stderr)
	negativeFixtures := flags.Bool(
		"negative-fixtures",
		false,
		"run the closed semantic mutation corpus",
	)
	requireFinal := flags.Bool(
		"require-final",
		false,
		"require post-Actor and post-Surface compiler closure",
	)
	out := flags.String("out", "", "write the final aggregate to this new path")
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "FULLV1001: positional arguments are forbidden")
		return 2
	}
	if *negativeFixtures && (*requireFinal || *out != "") {
		fmt.Fprintln(stderr, "FULLV1002: negative fixtures cannot be combined with final output")
		return 2
	}
	if *requireFinal != (*out != "") {
		fmt.Fprintln(stderr, "FULLV1003: --require-final and --out must be used together")
		return 2
	}

	root, err := findRepositoryRoot()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	snapshot, err := loadCompilerSnapshot(root)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *negativeFixtures {
		result, err := runNegativeFixtures(snapshot)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := outputformat.WriteStructured(stdout, outputformat.JSON, result); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	if *requireFinal {
		aggregate, err := buildFinalAggregate(root, snapshot)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := writeStructuredFileExclusive(*out, aggregate); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}

	report, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := validatePreActorCharacterization(snapshot, report); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := outputformat.WriteStructured(stdout, outputformat.JSON, report); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func findRepositoryRoot() (string, error) {
	current, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("FULLV1004: get current directory: %w", err)
	}
	for {
		if regularFile(filepath.Join(current, "go.mod")) &&
			regularFile(filepath.Join(current, filepath.FromSlash(featureLedgerLocator))) {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", errors.New("FULLV1005: repository root was not found")
		}
		current = parent
	}
}

func regularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func loadCompilerSnapshot(root string) (compilerSnapshot, error) {
	return loadCompilerSnapshotUsing(root, loadAndValidateGeneratedManifest)
}

func loadCompilerSnapshotUsing(
	root string,
	loadManifest func(string) (compiler.Manifest, error),
) (compilerSnapshot, error) {
	authority, contracts, err := loadAndValidateAuthority(root)
	if err != nil {
		return compilerSnapshot{}, err
	}
	if err := validateActiveTaskContracts(root, &authority, contracts); err != nil {
		return compilerSnapshot{}, err
	}
	ledger, ledgerSHA256, err := loadAndValidateFeatureLedger(root)
	if err != nil {
		return compilerSnapshot{}, err
	}
	manifest, err := loadManifest(root)
	if err != nil {
		return compilerSnapshot{}, err
	}
	bindings, err := collectCompilerBindings(root, contracts)
	if err != nil {
		return compilerSnapshot{}, err
	}
	return compilerSnapshot{
		root:              root,
		Authority:         authority,
		Ledger:            ledger,
		LedgerSHA256:      ledgerSHA256,
		GeneratedManifest: manifest,
		Bindings:          bindings,
	}, nil
}

func loadAndValidateAuthority(
	root string,
) (authorityBindingV1, authorityContractSetV1, error) {
	highest, err := highestAuthorityManifestVersion(root)
	if err != nil {
		return authorityBindingV1{}, authorityContractSetV1{}, err
	}
	contracts := authorityContractSetV1{
		ManifestLocator: fmt.Sprintf(
			"docs/contracts/release/v1-authority-manifest.v%d.json",
			highest,
		),
		TaskGraphLocator: fmt.Sprintf(
			"docs/contracts/release/v1-roadmap-task-graph.v%d.json",
			highest,
		),
		TaskIOLocator: fmt.Sprintf(
			"docs/contracts/release/v1-roadmap-task-io.v%d.json",
			highest,
		),
		ProofModulesLocator: fmt.Sprintf(
			"docs/contracts/release/v1-roadmap-proof-modules.v%d.json",
			highest,
		),
		ProofCasesLocator: fmt.Sprintf(
			"docs/contracts/release/v1-roadmap-proof-cases.v%d.json",
			highest,
		),
	}
	manifestPath := filepath.Join(root, filepath.FromSlash(contracts.ManifestLocator))
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return authorityBindingV1{}, authorityContractSetV1{},
			fmt.Errorf("FULLV1011: read authority manifest: %w", err)
	}
	manifestDigest := bytesSHA256(raw)
	var manifest authorityManifestV1
	if err := strictjson.DecodeExtensible(raw, &manifest, strictjson.DefaultLimits()); err != nil {
		return authorityBindingV1{}, authorityContractSetV1{},
			fmt.Errorf("FULLV1013: decode authority manifest: %w", err)
	}
	expectedSchema := fmt.Sprintf("tetra.v1.authority-manifest.v%d", highest)
	expectedGeneration := fmt.Sprintf("product-orchestration-v%d", highest)
	if !manifest.Active || manifest.ManifestVersion != highest ||
		manifest.Schema != expectedSchema || manifest.Generation != expectedGeneration ||
		!fullSHA256Pattern.MatchString(manifest.GenerationSHA256) {
		return authorityBindingV1{}, authorityContractSetV1{},
			errors.New("FULLV1014: active authority identity mismatch")
	}
	if manifest.ContentRowCount != len(manifest.ContentRows) ||
		manifest.SourceRowCount != len(manifest.SourceRows) ||
		manifest.ContentRowCount < 4 || manifest.SourceRowCount == 0 {
		return authorityBindingV1{}, authorityContractSetV1{},
			errors.New("FULLV1015: active authority row count mismatch")
	}
	if err := validateAuthorityRows(root, manifest.ContentRows, "content"); err != nil {
		return authorityBindingV1{}, authorityContractSetV1{}, err
	}
	if err := validateAuthorityRows(root, manifest.SourceRows, "source"); err != nil {
		return authorityBindingV1{}, authorityContractSetV1{}, err
	}

	content := make(map[string]string, len(manifest.ContentRows))
	for _, row := range manifest.ContentRows {
		content[row.Path] = row.SHA256
	}
	requiredContent := []string{
		contracts.TaskGraphLocator,
		contracts.TaskIOLocator,
		contracts.ProofModulesLocator,
		contracts.ProofCasesLocator,
	}
	for _, locator := range requiredContent {
		if !fullSHA256Pattern.MatchString(content[locator]) {
			return authorityBindingV1{}, authorityContractSetV1{}, fmt.Errorf(
				"FULLV1016: authority does not bind %s",
				locator,
			)
		}
	}
	return authorityBindingV1{
		ManifestLocator:    contracts.ManifestLocator,
		ManifestSHA256:     manifestDigest,
		ManifestVersion:    manifest.ManifestVersion,
		Generation:         manifest.Generation,
		GenerationSHA256:   manifest.GenerationSHA256,
		TaskGraphSHA256:    content[contracts.TaskGraphLocator],
		TaskIOSHA256:       content[contracts.TaskIOLocator],
		ProofModulesSHA256: content[contracts.ProofModulesLocator],
		ProofCasesSHA256:   content[contracts.ProofCasesLocator],
	}, contracts, nil
}

func highestAuthorityManifestVersion(root string) (int, error) {
	directory := filepath.Join(root, "docs", "contracts", "release")
	entries, err := os.ReadDir(directory)
	if err != nil {
		return 0, fmt.Errorf("FULLV1017: read authority directory: %w", err)
	}
	highest := 0
	for _, entry := range entries {
		match := authorityFilenameRegex.FindStringSubmatch(entry.Name())
		if len(match) != 2 || entry.IsDir() {
			continue
		}
		version, err := strconv.Atoi(match[1])
		if err != nil {
			return 0, fmt.Errorf("FULLV1018: parse authority version: %w", err)
		}
		if version > highest {
			highest = version
		}
	}
	if highest == 0 {
		return 0, errors.New("FULLV1019: no authority manifest was found")
	}
	return highest, nil
}

func validateAuthorityRows(root string, rows []authorityManifestRowV1, class string) error {
	seen := make(map[string]bool, len(rows))
	for index, row := range rows {
		if !safeRepositoryLocator(row.Path) || seen[row.Path] ||
			!fullSHA256Pattern.MatchString(row.SHA256) {
			return fmt.Errorf("FULLV1020: authority %s row %d is invalid", class, index)
		}
		seen[row.Path] = true
		digest, size, err := controller.DigestOutputPath(
			filepath.Join(root, filepath.FromSlash(row.Path)),
			"file",
		)
		if err != nil {
			return fmt.Errorf("FULLV1021: digest authority %s row %s: %w", class, row.Path, err)
		}
		if digest != row.SHA256 || strconv.FormatUint(size, 10) != row.BytesU64 {
			return fmt.Errorf("FULLV1022: authority %s row %s is stale", class, row.Path)
		}
	}
	return nil
}

func safeRepositoryLocator(locator string) bool {
	if locator == "" || filepath.IsAbs(locator) || strings.Contains(locator, "\\") {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(locator)))
	return clean == locator && clean != "." && clean != ".." &&
		!strings.HasPrefix(clean, "../")
}

func validateActiveTaskContracts(
	root string,
	authority *authorityBindingV1,
	contracts authorityContractSetV1,
) error {
	if authority == nil {
		return errors.New("FULLV1029: active authority binding is missing")
	}
	graphRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(contracts.TaskGraphLocator)))
	if err != nil {
		return fmt.Errorf("FULLV1030: read active task graph: %w", err)
	}
	var graph roadmapTaskGraphV1
	if err := strictjson.DecodeExtensible(graphRaw, &graph, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("FULLV1031: decode active task graph: %w", err)
	}
	if graph.Schema != fmt.Sprintf(
		"tetra.v1.roadmap.task-graph.v%d",
		authority.ManifestVersion,
	) || graph.Generation != authority.Generation || graph.TaskCount != 140 ||
		len(graph.Tasks) != graph.TaskCount {
		return errors.New("FULLV1032: active task graph identity mismatch")
	}
	var task *roadmapTaskV1
	for index := range graph.Tasks {
		if graph.Tasks[index].ID == characterizationTaskID {
			if task != nil {
				return errors.New("FULLV1033: duplicate V1-035 task")
			}
			task = &graph.Tasks[index]
		}
	}
	if task == nil {
		return errors.New("FULLV1034: V1-035 task is absent")
	}
	expectedPredecessors := []string{"V1-031", "V1-032", "V1-033", "V1-034"}
	expectedDecisions := []string{
		"TD-003", "TD-003-S", "TD-005", "TD-005-L", "TD-005-W", "TD-005-RS",
		"TD-005-SF", "TD-005-D", "TD-006", "TD-008", "TD-008-SP1",
		"TD-008-TB", "TD-009",
	}
	if task.ExecutionEpoch != 1 || task.UnifiedBarrier != 25 ||
		task.Lane != "compiler" || task.LaneRank != 31 ||
		task.IOContractID != "IO-V1-035" || task.EvidenceContractID != "EV-V1-035" ||
		!reflect.DeepEqual(task.HardPredecessors, expectedPredecessors) ||
		!reflect.DeepEqual(task.UnifiedHardPredecessors, expectedPredecessors) ||
		!reflect.DeepEqual(task.Decisions, expectedDecisions) ||
		len(task.ImplementationPredecessors) != len(expectedPredecessors) {
		return errors.New("FULLV1035: V1-035 task contract drift")
	}
	for index, predecessor := range task.ImplementationPredecessors {
		if predecessor.TaskID != expectedPredecessors[index] ||
			predecessor.Phase != "implementation" ||
			predecessor.RequiredOutcome != "IMPLEMENTATION_DONE" {
			return errors.New("FULLV1036: V1-035 predecessor contract drift")
		}
	}
	if !reflect.DeepEqual(task.AuthoredTaskDetail.Focused, []string{
		"go test -buildvcs=false ./tools/cmd/validate-full-v1-compiler -count=1",
		"go run -buildvcs=false ./tools/cmd/validate-full-v1-compiler --negative-fixtures",
	}) || !reflect.DeepEqual(task.AuthoredTaskDetail.Integration, []string{
		"go test -buildvcs=false ./compiler/... ./tools/cmd/verify-docs -count=1",
	}) || task.AuthoredTaskDetail.Forbidden !=
		"Do not emit the final compiler PASS here or interpret characterized/planned as success." {
		return errors.New("FULLV1037: V1-035 authored detail drift")
	}

	taskIORaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(contracts.TaskIOLocator)))
	if err != nil {
		return fmt.Errorf("FULLV1038: read active task I/O: %w", err)
	}
	var taskIO roadmapTaskIOV1
	if err := strictjson.DecodeExtensible(taskIORaw, &taskIO, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("FULLV1039: decode active task I/O: %w", err)
	}
	if taskIO.Schema != fmt.Sprintf(
		"tetra.v1.roadmap.task-io.v%d",
		authority.ManifestVersion,
	) || taskIO.Generation != authority.Generation || taskIO.TaskCount != 140 ||
		len(taskIO.Tasks) != taskIO.TaskCount {
		return errors.New("FULLV1040: active task I/O identity mismatch")
	}
	var contract *taskIOContractV1
	for index := range taskIO.Tasks {
		if taskIO.Tasks[index].TaskID == characterizationTaskID {
			if contract != nil {
				return errors.New("FULLV1041: duplicate V1-035 task I/O")
			}
			contract = &taskIO.Tasks[index]
		}
	}
	if contract == nil || contract.ID != "IO-V1-035" {
		return errors.New("FULLV1042: V1-035 task I/O is absent")
	}
	if err := validateCharacterizationTaskIO(*contract); err != nil {
		return err
	}
	authority.TaskSemanticSHA256 = contract.ProofContractRef.TaskSemanticSHA256
	authority.ProofContractSHA256 = contract.ProofContractRef.ProofContractSHA256
	authority.ExpandedCaseCount = contract.ProofContractRef.ExpandedCaseCount
	authority.ExpandedCaseManifestSHA256 =
		contract.ProofContractRef.ExpandedCaseManifestSHA256
	return nil
}

func validateCharacterizationTaskIO(contract taskIOContractV1) error {
	expectedOutputs := []string{
		generatedManifestLocator,
		"reports/v1_0/compiler/pre-actor-characterization.json",
		"tools/cmd/validate-full-v1-compiler",
		"tools/cmd/validate-full-v1-compiler/main.go",
	}
	if !reflect.DeepEqual(contract.Locks, []string{"lane:compiler"}) ||
		!reflect.DeepEqual(contract.GeneratedOutputs, []string{
			"reports/v1_0/compiler/pre-actor-characterization.json",
		}) || !reflect.DeepEqual(contract.DeclaredOutputLocators, expectedOutputs) {
		return errors.New("FULLV1043: V1-035 output or lock contract drift")
	}
	proof := contract.ProofContractRef
	if proof.TaskID != characterizationTaskID ||
		!fullSHA256Pattern.MatchString(proof.TaskSemanticSHA256) ||
		!fullSHA256Pattern.MatchString(proof.ProofContractSHA256) ||
		proof.ExpandedCaseCount != characterizationCaseCount ||
		!fullSHA256Pattern.MatchString(proof.ExpandedCaseManifestSHA256) {
		return errors.New("FULLV1044: V1-035 proof contract drift")
	}
	if !reflect.DeepEqual(contract.NegativeTests, []string{
		"Do not emit the final compiler PASS here or interpret characterized/planned as success.",
	}) {
		return errors.New("FULLV1045: V1-035 negative contract drift")
	}
	expectedCommands := map[string]struct {
		class string
		phase string
		argv  []string
	}{
		"V1-035.tdd.0": {
			class: "tdd", phase: "implementation",
			argv: []string{
				"go", "test", "-buildvcs=false",
				"./tools/cmd/validate-full-v1-compiler", "-count=1",
			},
		},
		"V1-035.tdd.1": {
			class: "tdd", phase: "evidence",
			argv: []string{
				"go", "run", "-buildvcs=false",
				"./tools/cmd/validate-full-v1-compiler", "--negative-fixtures",
			},
		},
		"V1-035.integration.0": {
			class: "integration", phase: "evidence",
			argv: []string{
				"go", "test", "-buildvcs=false", "./compiler/...",
				"./tools/cmd/verify-docs", "-count=1",
			},
		},
	}
	for id, expected := range expectedCommands {
		found := false
		for _, command := range contract.Commands {
			if command.ID != id {
				continue
			}
			found = true
			if command.Class != expected.class || command.ExecutionPhase != expected.phase ||
				!reflect.DeepEqual(command.Argv, expected.argv) {
				return fmt.Errorf("FULLV1046: command %s drift", id)
			}
		}
		if !found {
			return fmt.Errorf("FULLV1047: command %s is absent", id)
		}
	}
	pathByLocator := make(map[string]taskIOPathV1, len(contract.Paths))
	for _, path := range contract.Paths {
		pathByLocator[path.Locator] = path
	}
	mainPath, ok := pathByLocator["tools/cmd/validate-full-v1-compiler/main.go"]
	if !ok || mainPath.Kind != "file" || mainPath.Role != "new" ||
		mainPath.Access != "write" || mainPath.OutputOwner == nil ||
		*mainPath.OutputOwner != characterizationTaskID {
		return errors.New("FULLV1048: validator source ownership drift")
	}
	reportPath, ok := pathByLocator["reports/v1_0/compiler/pre-actor-characterization.json"]
	if !ok || reportPath.Access != "write" || reportPath.OutputOwner == nil ||
		*reportPath.OutputOwner != characterizationTaskID {
		return errors.New("FULLV1049: characterization evidence ownership drift")
	}
	return nil
}

func loadAndValidateFeatureLedger(root string) (featureLedgerV1, string, error) {
	path := filepath.Join(root, filepath.FromSlash(featureLedgerLocator))
	raw, err := os.ReadFile(path)
	if err != nil {
		return featureLedgerV1{}, "", fmt.Errorf("FULLV1050: read feature ledger: %w", err)
	}
	digest := bytesSHA256(raw)
	if digest != featureLedgerSHA256 {
		return featureLedgerV1{}, "", errors.New("FULLV1051: feature ledger exact-byte digest mismatch")
	}
	var ledger featureLedgerV1
	if err := strictjson.Decode(raw, &ledger, strictjson.DefaultLimits()); err != nil {
		return featureLedgerV1{}, "", fmt.Errorf("FULLV1052: decode feature ledger: %w", err)
	}
	if err := validateFeatureLedger(root, ledger); err != nil {
		return featureLedgerV1{}, "", err
	}
	return ledger, digest, nil
}

func validateFeatureLedger(root string, ledger featureLedgerV1) error {
	if ledger.Schema != featureLedgerSchemaV1 || ledger.SchemaVersion != 1 ||
		ledger.DecisionID != "A0" || ledger.ManifestFeatureID !=
		"compiler.full-v1-feature-ledger" || ledger.ClaimPolicy != featureLedgerClaimPolicy {
		return errors.New("FULLV1053: feature ledger identity mismatch")
	}
	if ledger.RowCount != 28 || ledger.RowCount != len(ledger.Rows) ||
		ledger.MandatoryRowCount != 26 ||
		ledger.MandatoryCoveredRowCount != ledger.MandatoryRowCount ||
		ledger.MandatoryEnumerationCoverage != 10000 ||
		ledger.ImplementationPassCount != 0 || ledger.CommandCount != 31 ||
		ledger.CommandRegistrySHA256 != featureCommandRegistryHash {
		return errors.New("FULLV1054: feature ledger count or registry mismatch")
	}
	for _, binding := range []struct {
		locator string
		sha256  string
	}{
		{ledger.SourceRegistry, ledger.SourceRegistrySHA256},
		{ledger.TaskGraph, ledger.TaskGraphSHA256},
		{ledger.TaskIO, ledger.TaskIOSHA256},
	} {
		if !safeRepositoryLocator(binding.locator) || !fullSHA256Pattern.MatchString(binding.sha256) {
			return errors.New("FULLV1055: feature ledger source binding is invalid")
		}
		digest, _, err := controller.DigestOutputPath(
			filepath.Join(root, filepath.FromSlash(binding.locator)),
			"file",
		)
		if err != nil {
			return fmt.Errorf("FULLV1056: digest feature ledger source: %w", err)
		}
		if digest != binding.sha256 {
			return fmt.Errorf("FULLV1057: feature ledger source %s is stale", binding.locator)
		}
	}
	commands := compiler.FullV1FeatureGateCommands()
	if len(commands) != ledger.CommandCount ||
		featureLedgerHash(featureLedgerDomainV1+".commands", commands) !=
			ledger.CommandRegistrySHA256 {
		return errors.New("FULLV1058: live command registry differs from the ledger")
	}
	commandByID := make(map[string]compiler.FullV1FeatureGateCommand, len(commands))
	for index, command := range commands {
		if command.ID == "" || commandByID[command.ID].ID != "" ||
			(index > 0 && commands[index-1].ID >= command.ID) || len(command.Argv) == 0 {
			return errors.New("FULLV1059: live command registry is not closed and ordered")
		}
		if err := validateCommandEnvironment(command); err != nil {
			return err
		}
		commandByID[command.ID] = command
	}
	seenRows := make(map[string]bool, len(ledger.Rows))
	usedCommands := make(map[string]bool, len(commands))
	sourceByPath := make(map[string]string)
	mandatoryCount := 0
	for index, row := range ledger.Rows {
		if row.Ordinal != index+1 || row.ScopeRowID == "" || seenRows[row.ScopeRowID] {
			return fmt.Errorf("FULLV1060: feature row %d identity mismatch", index+1)
		}
		seenRows[row.ScopeRowID] = true
		if row.Implementation != "OPEN" {
			return fmt.Errorf("FULLV1061: feature row %s is not OPEN", row.ScopeRowID)
		}
		mandatory := row.Requirement != "experimental" && row.Requirement != "planned"
		if row.Mandatory != mandatory {
			return fmt.Errorf("FULLV1062: feature row %s mandatory status drift", row.ScopeRowID)
		}
		if mandatory {
			mandatoryCount++
		}
		if row.Owner == "" || row.SourcePath == "" || row.SourceAnchor == "" ||
			len(row.Commands) == 0 || len(row.Artifacts) == 0 || row.TargetTier == "" ||
			len(row.ResidualNonclaims) == 0 ||
			row.SuccessorTask != expectedSuccessorTask(row.ScopeRowID) {
			return fmt.Errorf("FULLV1063: feature row %s has a missing or stale binding", row.ScopeRowID)
		}
		for _, command := range row.Commands {
			live, ok := commandByID[command.ID]
			if !ok || !reflect.DeepEqual(command, live) {
				return fmt.Errorf("FULLV1064: feature row %s command drift", row.ScopeRowID)
			}
			usedCommands[command.ID] = true
		}
		withoutID := row
		withoutID.RowID = ""
		if row.RowID != featureLedgerHash(featureLedgerRowDomainV1, withoutID) {
			return fmt.Errorf("FULLV1065: feature row %s digest mismatch", row.ScopeRowID)
		}
		if _, ok := sourceByPath[row.SourcePath]; !ok {
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(row.SourcePath)))
			if err != nil {
				return fmt.Errorf("FULLV1066: read feature source %s: %w", row.SourcePath, err)
			}
			sourceByPath[row.SourcePath] = string(raw)
		}
		if !strings.Contains(sourceByPath[row.SourcePath], row.SourceAnchor) {
			return fmt.Errorf("FULLV1067: feature row %s source anchor is absent", row.ScopeRowID)
		}
	}
	if mandatoryCount != ledger.MandatoryRowCount || len(usedCommands) != len(commands) {
		return errors.New("FULLV1068: feature ledger coverage is incomplete")
	}
	if ledger.RowsSHA256 != featureLedgerHash(featureLedgerDomainV1+".rows", ledger.Rows) {
		return errors.New("FULLV1069: feature ledger row-set digest mismatch")
	}
	withoutID := ledger
	withoutID.LedgerID = ""
	if ledger.LedgerID != featureLedgerHash(featureLedgerDomainV1, withoutID) {
		return errors.New("FULLV1070: feature ledger identity digest mismatch")
	}
	return nil
}

func validateCommandEnvironment(command compiler.FullV1FeatureGateCommand) error {
	seen := make(map[string]bool, len(command.EnvironmentRefs))
	joined := strings.Join(command.Argv, "\x00")
	for _, name := range command.EnvironmentRefs {
		if name == "" || seen[name] || !strings.Contains(joined, "${"+name+"}") {
			return fmt.Errorf("FULLV1071: command %s environment binding is invalid", command.ID)
		}
		seen[name] = true
	}
	for _, argument := range command.Argv {
		for remainder := argument; strings.Contains(remainder, "${"); {
			start := strings.Index(remainder, "${")
			end := strings.Index(remainder[start+2:], "}")
			if end < 0 {
				return fmt.Errorf("FULLV1072: command %s has an invalid placeholder", command.ID)
			}
			name := remainder[start+2 : start+2+end]
			if !seen[name] {
				return fmt.Errorf("FULLV1073: command %s has an undeclared placeholder", command.ID)
			}
			remainder = remainder[start+3+end:]
		}
	}
	return nil
}

func expectedSuccessorTask(rowID string) string {
	switch rowID {
	case "flow-syntax", "parser-diagnostics", "capsule-metadata", "formatter":
		return "V1-031"
	case "callable-level0", "callable-level1", "callable-level2",
		"generic-functions", "protocol-conformance", "core-type-contracts":
		return "V1-032"
	case "ownership-markers", "resource-lifetime", "actor-task-transfer",
		"lifetime-ssa", "safety-checks", "effects-capabilities",
		"privacy-consent-budget":
		return "V1-033"
	case "async-functions", "task-runtime", "actors-runtime", "runtime-abi":
		return "V1-034"
	case "native-actor-platform":
		return "V1-086"
	case "ui-metadata":
		return "V1-054"
	case "cli-commands", "json-reports":
		return "V1-090"
	case "lsp":
		return "V1-091"
	case "eco-local":
		return "V1-092"
	case "docs-manifest":
		return "V1-094"
	default:
		return ""
	}
}

func featureLedgerHash(domain string, value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	frame := make([]byte, 0, len(domain)+9+len(payload))
	frame = append(frame, domain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	frame = append(frame, width[:]...)
	frame = append(frame, payload...)
	return bytesSHA256(frame)
}

func loadAndValidateGeneratedManifest(root string) (compiler.Manifest, error) {
	manifest, err := compiler.GetManifest()
	if err != nil {
		return compiler.Manifest{}, fmt.Errorf("FULLV1080: derive compiler manifest: %w", err)
	}
	expected, err := outputformat.MarshalStructured(outputformat.JSON, manifest)
	if err != nil {
		return compiler.Manifest{}, fmt.Errorf("FULLV1081: encode compiler manifest: %w", err)
	}
	expected, err = strictjson.Canonicalize(expected)
	if err != nil {
		return compiler.Manifest{}, fmt.Errorf("FULLV1081: canonicalize compiler manifest: %w", err)
	}
	observed, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(generatedManifestLocator)))
	if err != nil {
		return compiler.Manifest{}, fmt.Errorf("FULLV1082: read generated manifest: %w", err)
	}
	if !bytes.Equal(observed, expected) {
		return compiler.Manifest{}, errors.New("FULLV1083: generated manifest is stale")
	}
	return validateGeneratedManifestBoundaries(manifest)
}

func validateGeneratedManifestBoundaries(manifest compiler.Manifest) (compiler.Manifest, error) {
	ledgerBoundary := false
	fullV1Boundary := false
	for _, feature := range manifest.Features {
		switch feature.ID {
		case "compiler.full-v1-feature-ledger":
			ledgerBoundary = string(feature.Status) == "experimental" &&
				strings.Contains(feature.Scope, featureLedgerLocator) &&
				containsString(feature.Docs, "docs/spec/flow/v1_scope.md")
		case "language.full-v1-guarantees":
			fullV1Boundary = string(feature.Status) == "planned"
		}
	}
	if !ledgerBoundary || !fullV1Boundary {
		return compiler.Manifest{}, errors.New("FULLV1084: generated manifest promotes the open ledger")
	}
	return manifest, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func collectCompilerBindings(
	root string,
	contracts authorityContractSetV1,
) ([]digestBindingV1, error) {
	specs := []bindingSpec{
		{ID: "compiler-tree", Locator: "compiler", Kind: "directory"},
		{ID: "semantics-tree", Locator: "compiler/internal/semantics", Kind: "directory"},
		{ID: "lowering-tree", Locator: "compiler/internal/lower", Kind: "directory"},
		{ID: "runtime-abi-tree", Locator: "compiler/internal/runtimeabi", Kind: "directory"},
		{ID: "tobj-tree", Locator: "compiler/internal/format/tobj", Kind: "directory"},
		{ID: "linker-tree", Locator: "compiler/internal/linker", Kind: "directory"},
		{ID: "physical-abi-tree", Locator: "compiler/internal/physicalabi", Kind: "directory"},
		{ID: "plir-tree", Locator: "compiler/internal/plir", Kind: "directory"},
		{ID: "call-abi-tree", Locator: "compiler/internal/callabi", Kind: "directory"},
		{ID: "t4-interface-tree", Locator: "compiler/internal/t4iface", Kind: "directory"},
		{ID: "release-derivation-tree", Locator: "compiler/internal/releasederive", Kind: "directory"},
		{ID: "release-descriptor-tree", Locator: "compiler/internal/releasecontract", Kind: "directory"},
		{
			ID:      "generated-release-descriptor-leaves",
			Locator: "compiler/internal/lower/release_descriptor_leaves.go", Kind: "file",
		},
		{
			ID:      "object-contract-registry",
			Locator: "compiler/internal/format/tobj/contract_digests_v1.go", Kind: "file",
		},
		{ID: "compiler-feature-registry", Locator: "compiler/compiler_facade.go", Kind: "file"},
		{ID: "generated-manifest", Locator: generatedManifestLocator, Kind: "file"},
		{ID: "full-v1-feature-ledger", Locator: featureLedgerLocator, Kind: "file"},
		{ID: "active-authority-manifest", Locator: contracts.ManifestLocator, Kind: "file"},
		{ID: "active-task-graph", Locator: contracts.TaskGraphLocator, Kind: "file"},
		{ID: "active-task-io", Locator: contracts.TaskIOLocator, Kind: "file"},
		{ID: "active-proof-modules", Locator: contracts.ProofModulesLocator, Kind: "file"},
		{ID: "active-proof-cases", Locator: contracts.ProofCasesLocator, Kind: "file"},
	}
	bindings := make([]digestBindingV1, 0, len(specs))
	seen := make(map[string]bool, len(specs))
	for _, spec := range specs {
		if seen[spec.ID] || !safeRepositoryLocator(spec.Locator) {
			return nil, fmt.Errorf("FULLV1090: invalid duplicate binding %s", spec.ID)
		}
		seen[spec.ID] = true
		digest, size, err := controller.DigestOutputPath(
			filepath.Join(root, filepath.FromSlash(spec.Locator)),
			spec.Kind,
		)
		if err != nil {
			return nil, fmt.Errorf("FULLV1091: digest %s: %w", spec.Locator, err)
		}
		rule := "sha256-exact-bytes"
		kind := "FILE"
		if spec.Kind == "directory" {
			rule = "canonical-tree-sha256"
			kind = "TREE"
		}
		bindings = append(bindings, digestBindingV1{
			ID: spec.ID, Locator: spec.Locator, Kind: kind, DigestRule: rule,
			BytesU64: strconv.FormatUint(size, 10), SHA256: digest,
		})
	}
	return bindings, nil
}

func buildPreActorCharacterization(
	snapshot compilerSnapshot,
) (compilerCharacterizationV1, error) {
	rows := make([]rowCharacterizationV1, 0, len(snapshot.Ledger.Rows))
	characterizedCount := 0
	plannedCount := 0
	for _, source := range snapshot.Ledger.Rows {
		commandIDs := make([]string, len(source.Commands))
		for index, command := range source.Commands {
			commandIDs[index] = command.ID
		}
		state := plannedState
		gaps := []string{
			"SUCCESSOR_IMPLEMENTATION_PENDING",
			"ACCEPTED_SUCCESSOR_EVIDENCE_PENDING",
			"LEDGER_ROW_REMAINS_OPEN",
		}
		if preActorSuccessor(source.SuccessorTask) {
			state = characterizedState
			gaps = []string{
				"ACCEPTED_SUCCESSOR_EVIDENCE_PENDING",
				"FINAL_ACTOR_SURFACE_INTEGRATION_PENDING",
				"LEDGER_ROW_REMAINS_OPEN",
			}
			characterizedCount++
		} else {
			plannedCount++
		}
		if !source.Mandatory {
			gaps = append(gaps, "NONMANDATORY_SCOPE_NOT_PROMOTED")
		}
		rows = append(rows, rowCharacterizationV1{
			Ordinal: source.Ordinal, ScopeRowID: source.ScopeRowID,
			LedgerRowID: source.RowID, Area: source.Area,
			Requirement: source.Requirement, Mandatory: source.Mandatory,
			Owner: source.Owner, SourcePath: source.SourcePath,
			SourceAnchor: source.SourceAnchor, CommandIDs: commandIDs,
			ArtifactLocators:          append([]string(nil), source.Artifacts...),
			TargetTier:                source.TargetTier,
			ResidualNonclaims:         append([]string(nil), source.ResidualNonclaims...),
			SuccessorTask:             source.SuccessorTask,
			LedgerImplementationState: source.Implementation,
			EvidenceState:             evidenceNotAccepted,
			CharacterizationState:     state,
			Gaps:                      gaps,
		})
	}
	report := compilerCharacterizationV1{
		Schema: characterizationSchemaV1, TaskID: characterizationTaskID,
		Authority: snapshot.Authority, LedgerSHA256: snapshot.LedgerSHA256,
		LedgerID:              snapshot.Ledger.LedgerID,
		CommandRegistrySHA256: snapshot.Ledger.CommandRegistrySHA256,
		Bindings:              cloneBindings(snapshot.Bindings),
		RowCount:              len(rows), MandatoryRowCount: snapshot.Ledger.MandatoryRowCount,
		CharacterizedRowCount: characterizedCount, PlannedRowCount: plannedCount,
		Rows: rows, Verdict: preActorVerdict, PromotionEligible: false,
		RequiredFinalSuccessor:    finalAggregateTaskID,
		ForbiddenRuleObservations: map[string]bool{forbiddenFinalPassRuleID: false},
		Nonclaims: []string{
			"This record characterizes the pre-Actor compiler boundary only.",
			"No row has accepted evidence or final compiler success in this record.",
			"Only V1-087 may regenerate the post-Actor and post-Surface compiler aggregate.",
		},
	}
	if report.RowCount != 28 || report.CharacterizedRowCount != 21 ||
		report.PlannedRowCount != 7 {
		return compilerCharacterizationV1{}, errors.New(
			"FULLV1100: characterization row partition mismatch",
		)
	}
	if err := sealCharacterization(&report); err != nil {
		return compilerCharacterizationV1{}, err
	}
	return report, nil
}

func preActorSuccessor(taskID string) bool {
	switch taskID {
	case "V1-031", "V1-032", "V1-033", "V1-034":
		return true
	default:
		return false
	}
}

func cloneBindings(values []digestBindingV1) []digestBindingV1 {
	return append([]digestBindingV1(nil), values...)
}

func sealCharacterization(value *compilerCharacterizationV1) error {
	value.RootSHA256 = ""
	digest, err := canonicalDomainHash(characterizationRootDomain, *value)
	if err != nil {
		return fmt.Errorf("FULLV1101: seal characterization: %w", err)
	}
	value.RootSHA256 = digest
	return nil
}

func validatePreActorCharacterization(
	snapshot compilerSnapshot,
	report compilerCharacterizationV1,
) error {
	if report.Schema != characterizationSchemaV1 || report.TaskID != characterizationTaskID ||
		report.Verdict != preActorVerdict || report.RequiredFinalSuccessor != finalAggregateTaskID {
		return errors.New("FULLV1110: characterization identity mismatch")
	}
	if report.PromotionEligible {
		return errors.New("FULLV1111: pre-Actor characterization attempted promotion")
	}
	if len(report.ForbiddenRuleObservations) != 1 ||
		report.ForbiddenRuleObservations[forbiddenFinalPassRuleID] {
		return errors.New("FULLV1112: forbidden final observation is present")
	}
	if report.Authority != snapshot.Authority || report.LedgerSHA256 != snapshot.LedgerSHA256 ||
		report.LedgerID != snapshot.Ledger.LedgerID ||
		report.CommandRegistrySHA256 != snapshot.Ledger.CommandRegistrySHA256 {
		return errors.New("FULLV1113: characterization authority or ledger binding is stale")
	}
	if len(report.Bindings) != len(snapshot.Bindings) {
		return errors.New("FULLV1114: characterization binding set is incomplete")
	}
	for index, binding := range report.Bindings {
		if binding != snapshot.Bindings[index] || !fullSHA256Pattern.MatchString(binding.SHA256) {
			return fmt.Errorf("FULLV1115: characterization binding %d is stale", index)
		}
	}
	if report.RowCount != len(report.Rows) || report.RowCount != 28 ||
		report.MandatoryRowCount != 26 || report.CharacterizedRowCount != 21 ||
		report.PlannedRowCount != 7 ||
		report.CharacterizedRowCount+report.PlannedRowCount != report.RowCount {
		return errors.New("FULLV1116: characterization row counts are invalid")
	}
	seen := make(map[string]bool, len(report.Rows))
	for index, row := range report.Rows {
		if row.Ordinal != index+1 || row.ScopeRowID == "" || seen[row.ScopeRowID] {
			return fmt.Errorf("FULLV1117: characterization row %d identity mismatch", index+1)
		}
		seen[row.ScopeRowID] = true
		if row.LedgerImplementationState != "OPEN" {
			return fmt.Errorf("FULLV1118: characterization row %s is not OPEN", row.ScopeRowID)
		}
		if row.EvidenceState != evidenceNotAccepted {
			return fmt.Errorf("FULLV1119: characterization row %s claims evidence", row.ScopeRowID)
		}
		if len(row.Gaps) == 0 {
			return fmt.Errorf("FULLV1120: characterization row %s hides its gaps", row.ScopeRowID)
		}
		if row.SuccessorTask != expectedSuccessorTask(row.ScopeRowID) {
			return fmt.Errorf("FULLV1121: characterization row %s successor drift", row.ScopeRowID)
		}
		expectedState := plannedState
		if preActorSuccessor(row.SuccessorTask) {
			expectedState = characterizedState
		}
		if row.CharacterizationState != expectedState {
			return fmt.Errorf("FULLV1122: characterization row %s state drift", row.ScopeRowID)
		}
	}
	if !fullSHA256Pattern.MatchString(report.RootSHA256) {
		return errors.New("FULLV1123: characterization root is malformed")
	}
	declaredRoot := report.RootSHA256
	report.RootSHA256 = ""
	computedRoot, err := canonicalDomainHash(characterizationRootDomain, report)
	if err != nil {
		return fmt.Errorf("FULLV1124: compute characterization root: %w", err)
	}
	if declaredRoot != computedRoot {
		return errors.New("FULLV1125: characterization root digest mismatch")
	}
	expected, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		return err
	}
	report.RootSHA256 = declaredRoot
	if !reflect.DeepEqual(report, expected) {
		return errors.New("FULLV1126: characterization differs from the live closed projection")
	}
	return nil
}

func runNegativeFixtures(snapshot compilerSnapshot) (negativeFixtureResultV1, error) {
	valid, err := buildPreActorCharacterization(snapshot)
	if err != nil {
		return negativeFixtureResultV1{}, err
	}
	type mutationV1 struct {
		id     string
		reseal bool
		apply  func(*compilerCharacterizationV1) error
	}
	mutations := []mutationV1{
		{id: "missing-row", reseal: true, apply: func(value *compilerCharacterizationV1) error {
			value.Rows = value.Rows[1:]
			return nil
		}},
		{id: "duplicate-row", reseal: true, apply: func(value *compilerCharacterizationV1) error {
			value.Rows[1].ScopeRowID = value.Rows[0].ScopeRowID
			return nil
		}},
		{id: "docs-only-green", reseal: true, apply: func(value *compilerCharacterizationV1) error {
			value.Rows[0].LedgerImplementationState = "GREEN_WITHOUT_EVIDENCE"
			return nil
		}},
		{
			id: "accepted-evidence-without-receipt", reseal: true,
			apply: func(value *compilerCharacterizationV1) error {
				value.Rows[0].EvidenceState = "ACCEPTED_WITHOUT_RECEIPT"
				return nil
			},
		},
		{id: "missing-gap", reseal: true, apply: func(value *compilerCharacterizationV1) error {
			value.Rows[0].Gaps = nil
			return nil
		}},
		{id: "successor-drift", reseal: true, apply: func(value *compilerCharacterizationV1) error {
			value.Rows[0].SuccessorTask = finalAggregateTaskID
			return nil
		}},
		{
			id: "stale-semantics-digest", reseal: true,
			apply: func(value *compilerCharacterizationV1) error {
				return mutateBindingDigest(value, "semantics-tree")
			},
		},
		{
			id: "stale-generated-manifest", reseal: true,
			apply: func(value *compilerCharacterizationV1) error {
				return mutateBindingDigest(value, "generated-manifest")
			},
		},
		{
			id: "missing-component-binding", reseal: true,
			apply: func(value *compilerCharacterizationV1) error {
				value.Bindings = value.Bindings[1:]
				return nil
			},
		},
		{id: "promotion-forgery", reseal: true, apply: func(value *compilerCharacterizationV1) error {
			value.PromotionEligible = true
			return nil
		}},
		{
			id: "forbidden-final-observation", reseal: true,
			apply: func(value *compilerCharacterizationV1) error {
				value.ForbiddenRuleObservations[forbiddenFinalPassRuleID] = true
				return nil
			},
		},
		{id: "root-digest-forgery", apply: func(value *compilerCharacterizationV1) error {
			value.RootSHA256 = strings.Repeat("f", 64)
			return nil
		}},
	}
	result := negativeFixtureResultV1{
		Schema: negativeFixtureSchemaV1, TaskID: characterizationTaskID,
		Status: negativeFixtureStatus, CaseCount: len(mutations),
		Cases: make([]negativeFixtureCaseV1, 0, len(mutations)),
	}
	for index, mutation := range mutations {
		candidate, err := cloneCharacterization(valid)
		if err != nil {
			return negativeFixtureResultV1{}, err
		}
		if err := mutation.apply(&candidate); err != nil {
			return negativeFixtureResultV1{}, err
		}
		if mutation.reseal {
			if err := sealCharacterization(&candidate); err != nil {
				return negativeFixtureResultV1{}, err
			}
		}
		observed := validatePreActorCharacterization(snapshot, candidate)
		if observed == nil {
			return negativeFixtureResultV1{}, fmt.Errorf(
				"FULLV1130: negative fixture %s was accepted",
				mutation.id,
			)
		}
		result.RejectedCount++
		result.Cases = append(result.Cases, negativeFixtureCaseV1{
			Ordinal: index + 1, ID: mutation.id, Rejected: true,
			ObservedDiagnostic: observed.Error(),
		})
	}
	result.RootSHA256 = ""
	rootDigest, err := canonicalDomainHash(negativeFixtureRootDomain, result)
	if err != nil {
		return negativeFixtureResultV1{}, fmt.Errorf("FULLV1131: seal negative fixtures: %w", err)
	}
	result.RootSHA256 = rootDigest
	return result, nil
}

func mutateBindingDigest(value *compilerCharacterizationV1, id string) error {
	for index := range value.Bindings {
		if value.Bindings[index].ID == id {
			value.Bindings[index].SHA256 = strings.Repeat("0", 64)
			return nil
		}
	}
	return fmt.Errorf("FULLV1132: mutation binding %s is absent", id)
}

func cloneCharacterization(
	value compilerCharacterizationV1,
) (compilerCharacterizationV1, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return compilerCharacterizationV1{}, err
	}
	var clone compilerCharacterizationV1
	if err := strictjson.Decode(raw, &clone, strictjson.DefaultLimits()); err != nil {
		return compilerCharacterizationV1{}, err
	}
	return clone, nil
}

func validateFinalEligibility(report compilerCharacterizationV1) error {
	if report.Schema != characterizationSchemaV1 || report.TaskID != characterizationTaskID {
		return errors.New("FULLV1140: final eligibility input identity mismatch")
	}
	if !report.PromotionEligible || report.Verdict == preActorVerdict {
		return errors.New("FULLV1141: pre-Actor characterization is not final-eligible")
	}
	for _, row := range report.Rows {
		if row.Mandatory && row.Area != "tooling" && row.EvidenceState != "ACCEPTED" {
			return fmt.Errorf("FULLV1142: mandatory compiler row %s lacks evidence", row.ScopeRowID)
		}
	}
	return nil
}

func buildFinalAggregate(
	root string,
	snapshot compilerSnapshot,
) (finalCompilerAggregateV1, error) {
	prerequisiteSpecs := []struct {
		taskID  string
		locator string
	}{
		{characterizationTaskID, "reports/v1_0/compiler/pre-actor-characterization.json"},
		{"V1-054", "reports/v1_0/surface/pre-actor-readiness.json"},
		{"V1-086", "reports/v1_0/actors/final-readiness.json"},
	}
	predecessors := make([]predecessorEvidenceBindingV1, 0, len(prerequisiteSpecs))
	for _, spec := range prerequisiteSpecs {
		binding, err := loadPredecessorEvidence(root, spec.taskID, spec.locator)
		if err != nil {
			return finalCompilerAggregateV1{}, err
		}
		predecessors = append(predecessors, binding)
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return finalCompilerAggregateV1{}, fmt.Errorf("FULLV1150: locate git: %w", err)
	}
	gitPath, err = filepath.Abs(gitPath)
	if err != nil {
		return finalCompilerAggregateV1{}, fmt.Errorf("FULLV1151: resolve git: %w", err)
	}
	commit, tree, err := controller.InspectCleanGitSource(context.Background(), gitPath, root)
	if err != nil {
		return finalCompilerAggregateV1{}, fmt.Errorf("FULLV1152: final source is not clean: %w", err)
	}
	if commit == predecessors[0].SourceCommit {
		return finalCompilerAggregateV1{}, errors.New(
			"FULLV1153: final compiler source reuses pre-Actor source",
		)
	}
	for _, predecessor := range predecessors {
		if err := requireGitAncestor(gitPath, root, predecessor.SourceCommit, commit); err != nil {
			return finalCompilerAggregateV1{}, err
		}
	}

	rows := make([]finalCompilerRowV1, 0, len(snapshot.Ledger.Rows))
	compilerRows := 0
	mandatoryRows := 0
	mandatorySucceeded := 0
	for _, source := range snapshot.Ledger.Rows {
		state := "OUTSIDE_COMPILER_AGGREGATE_SUCCESSOR_PENDING"
		if source.Area != "tooling" {
			compilerRows++
			if source.Mandatory {
				mandatoryRows++
				mandatorySucceeded++
				state = "PASS"
			} else {
				state = "NONMANDATORY_NOT_PROMOTED"
			}
		}
		rows = append(rows, finalCompilerRowV1{
			Ordinal: source.Ordinal, ScopeRowID: source.ScopeRowID, Area: source.Area,
			Requirement: source.Requirement, Mandatory: source.Mandatory, State: state,
		})
	}
	if compilerRows != 22 || mandatoryRows != 20 || mandatorySucceeded != mandatoryRows {
		return finalCompilerAggregateV1{}, errors.New("FULLV1154: final compiler row partition mismatch")
	}
	aggregate := finalCompilerAggregateV1{
		Schema: finalAggregateSchemaV1, TaskID: finalAggregateTaskID,
		SourceCommit: commit, SourceTreeSHA256: tree, SourceWorktreeClean: true,
		Authority: snapshot.Authority, Bindings: cloneBindings(snapshot.Bindings),
		PredecessorEvidence: predecessors, RowCount: len(rows),
		CompilerRowCount: compilerRows, MandatoryCompilerRowCount: mandatoryRows,
		MandatoryCompilerPassCount: mandatorySucceeded, Rows: rows,
		Verdict: "PASS", PromotionEligible: true,
		Nonclaims: []string{
			"This aggregate proves the compiler contract only.",
			"Tooling, Memory, Kernel, release and publication gates remain separate.",
		},
	}
	aggregate.RootSHA256 = ""
	digest, err := canonicalDomainHash(finalAggregateRootDomain, aggregate)
	if err != nil {
		return finalCompilerAggregateV1{}, fmt.Errorf("FULLV1155: seal final aggregate: %w", err)
	}
	aggregate.RootSHA256 = digest
	return aggregate, nil
}

func loadPredecessorEvidence(
	root, taskID, locator string,
) (predecessorEvidenceBindingV1, error) {
	path := filepath.Join(root, filepath.FromSlash(locator))
	raw, err := os.ReadFile(path)
	if err != nil {
		return predecessorEvidenceBindingV1{}, fmt.Errorf(
			"FULLV1160: required %s evidence is unavailable: %w",
			taskID,
			err,
		)
	}
	if err := strictjson.Validate(raw, strictjson.DefaultLimits()); err != nil {
		return predecessorEvidenceBindingV1{}, fmt.Errorf(
			"FULLV1161: required %s evidence is invalid: %w",
			taskID,
			err,
		)
	}
	var header evidenceEnvelopeHeaderV1
	if err := strictjson.DecodeExtensible(
		raw, &header, strictjson.DefaultLimits(),
	); err != nil {
		return predecessorEvidenceBindingV1{}, fmt.Errorf(
			"FULLV1162: decode %s evidence: %w", taskID, err,
		)
	}
	if header.Schema != "tetra.release.evidence-envelope.v1" ||
		header.TaskID != taskID || header.Verdict != "PASS" ||
		!header.SourceWorktreeClean || !fullGitSHA1Pattern.MatchString(header.SourceCommit) ||
		!fullSHA256Pattern.MatchString(header.EnvelopeRootSHA256) {
		return predecessorEvidenceBindingV1{}, fmt.Errorf(
			"FULLV1163: required %s evidence is not an accepted clean envelope",
			taskID,
		)
	}
	return predecessorEvidenceBindingV1{
		TaskID: taskID, Locator: locator, SHA256: bytesSHA256(raw),
		BytesU64:     strconv.FormatUint(uint64(len(raw)), 10),
		SourceCommit: header.SourceCommit, Verdict: header.Verdict,
	}, nil
}

func requireGitAncestor(gitPath, root, ancestor, descendant string) error {
	command := exec.Command(
		gitPath,
		"-c", "core.hooksPath=/dev/null",
		"merge-base", "--is-ancestor", ancestor, descendant,
	)
	command.Dir = root
	command.Env = []string{
		"HOME=/nonexistent", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_ATTR_NOSYSTEM=1", "LC_ALL=C", "TZ=UTC",
	}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf(
			"FULLV1164: evidence source %s is not an ancestor of %s: %w: %s",
			ancestor,
			descendant,
			err,
			strings.TrimSpace(string(output)),
		)
	}
	return nil
}

func writeStructuredFileExclusive(path string, value any) error {
	if path == "" {
		return errors.New("FULLV1170: output path is empty")
	}
	raw, err := outputformat.MarshalStructured(outputformat.JSON, value)
	if err != nil {
		return fmt.Errorf("FULLV1171: encode final aggregate: %w", err)
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("FULLV1172: create output directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("FULLV1173: create new final aggregate: %w", err)
	}
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(path)
		}
	}()
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		return fmt.Errorf("FULLV1174: write final aggregate: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("FULLV1175: sync final aggregate: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("FULLV1176: close final aggregate: %w", err)
	}
	remove = false
	return nil
}

func canonicalDomainHash(domain string, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	canonicalRaw, err := canonical.Canonicalize(raw)
	if err != nil {
		return "", err
	}
	frame := make([]byte, 0, len(domain)+9+len(canonicalRaw))
	frame = append(frame, domain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(canonicalRaw)))
	frame = append(frame, width[:]...)
	frame = append(frame, canonicalRaw...)
	return bytesSHA256(frame), nil
}

func bytesSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
