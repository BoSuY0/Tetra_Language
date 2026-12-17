package memory100validate

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const (
	functionalClosureSchema     = "tetra.memory.functional-closure.v2"
	functionalTaskID            = "V1-025"
	functionalManifestPath      = "docs/contracts/release/v1-authority-manifest.v61.json"
	functionalManifestSHA       = "723c707f6c518d2ea3920187a1e416482928bc475cb43ad08fe27cc2ecd4eae2"
	functionalGeneration        = "product-orchestration-v61"
	functionalGenerationSHA     = "ce54e2488ed6907ba412fb570fa6512e6849b44d05045927824a3e39be5d7662"
	functionalTelemetrySchema   = "tetra.runtime.memory.v4"
	functionalTelemetryWireSHA  = "5ae596c4784f72e92890609337c6ce392fe086809243ef73a026ad3da3697d65"
	functionalProviderSHA       = "7388830e6fa9f9604bf27fcd935db87bb25f2e93cbc1f536717709b7d8a05c61"
	functionalObservationMarker = "TETRA_MEMORY_FUNCTIONAL_OBSERVATION "
)

var functionalAuthorityFiles = []functionalAuthorityFileExpectation{
	{
		Path:   "docs/contracts/release/v1-roadmap-task-graph.v61.json",
		SHA256: "ef1d32313f31b73961e1c60c58e4533d5f1c779441b41fb39074096a5eab9165",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-task-io.v61.json",
		SHA256: "39a301df86cbe67958f9c1ea478463765200be5115d6e7e6999a13b21ae74af2",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-proof-modules.v61.json",
		SHA256: "ed434be0279804c662dbe9164bc826c5d1f7b5395b039709e4c7d4ee23fcb38a",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-proof-cases.v61.json",
		SHA256: "26b52a5ecbe05f5003536e141c06413c00a601cf6d99ed03e901a49e96ec168e",
	},
	{
		Path:   "docs/contracts/release/v1-roadmap-evidence-contracts.v60.json",
		SHA256: "540eb72ddaa0a11126a93fed7b9cf8c4536f1b50cf69bbd775e05b07846d7dad",
	},
}

type FunctionalClosureReport struct {
	Schema      string                         `json:"schema"`
	TaskID      string                         `json:"task_id"`
	Phase       string                         `json:"phase"`
	Status      string                         `json:"status"`
	Authority   FunctionalClosureAuthority     `json:"authority"`
	Commands    []FunctionalClosureCommand     `json:"commands"`
	Observation functionalTelemetryObservation `json:"telemetry_observation"`
	Rows        []FunctionalClosureRow         `json:"rows"`
	PendingRows []FunctionalClosureRow         `json:"pending_rows"`
	NonClaims   []string                       `json:"non_claims"`
}

type FunctionalClosureAuthority struct {
	ManifestPath     string                            `json:"manifest_path"`
	ManifestSHA256   string                            `json:"manifest_sha256"`
	Generation       string                            `json:"generation"`
	GenerationSHA256 string                            `json:"generation_sha256"`
	Inputs           []FunctionalClosureAuthorityInput `json:"inputs"`
	ProofCaseCount   int                               `json:"proof_case_count"`
}

type FunctionalClosureAuthorityInput struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type FunctionalClosureCommand struct {
	ID       string   `json:"id"`
	Argv     []string `json:"argv"`
	ExitCode int      `json:"exit_code"`
	TestsRun int      `json:"tests_run"`
	Tests    []string `json:"tests"`
}

type FunctionalClosureRow struct {
	ID         string   `json:"id"`
	Class      string   `json:"class"`
	State      string   `json:"state"`
	CommandIDs []string `json:"command_ids,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

type functionalTelemetryObservation struct {
	Schema             string                        `json:"schema"`
	TelemetrySchema    string                        `json:"telemetry_schema"`
	WireSHA256         string                        `json:"wire_sha256"`
	FullProviderSHA256 string                        `json:"full_provider_sha256"`
	Scenarios          []functionalTelemetryScenario `json:"scenarios"`
}

type functionalTelemetryScenario struct {
	Name             string                      `json:"name"`
	SnapshotSHA256   string                      `json:"snapshot_sha256"`
	SnapshotBytes    int                         `json:"snapshot_bytes"`
	SnapshotSequence uint64                      `json:"snapshot_sequence"`
	DirectoryCount   uint32                      `json:"directory_count"`
	RecordCount      uint64                      `json:"record_count"`
	Process          functionalTelemetryCounters `json:"process"`
}

type functionalTelemetryCounters struct {
	RequestedBytes   uint64 `json:"requested_bytes"`
	LiveAllocations  uint64 `json:"live_allocations"`
	AllocSuccess     uint64 `json:"alloc_success"`
	FreeComplete     uint64 `json:"free_complete"`
	RemoteEnqueue    uint64 `json:"remote_enqueue"`
	RemoteDrain      uint64 `json:"remote_drain"`
	RemotePending    uint64 `json:"remote_pending"`
	ReleasedBytes    uint64 `json:"released_bytes"`
	IslandVirtualCap uint64 `json:"debug_island_virtual_cap"`
	IslandMappingCap uint64 `json:"debug_island_mapping_cap"`
}

type functionalAuthorityFileExpectation struct {
	Path   string
	SHA256 string
}

type functionalCommandSpec struct {
	ID            string
	Argv          []string
	RequiredTests []string
	Observation   bool
}

type functionalCommandExecution struct {
	Output   []byte
	ExitCode int
	Err      error
}

type functionalCommandRunner interface {
	Run(root string, argv []string) functionalCommandExecution
}

type functionalExecRunner struct{}

func (functionalExecRunner) Run(root string, argv []string) functionalCommandExecution {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, argv[0], argv[1:]...)
	command.Dir = root
	command.Env = append(os.Environ(), "GOTOOLCHAIN=go1.26.5", "GOEXPERIMENT=nodwarf5",
		"CGO_ENABLED=0", "GOAMD64=v1")
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return functionalCommandExecution{Output: output, ExitCode: 124, Err: ctx.Err()}
	}
	if err == nil {
		return functionalCommandExecution{Output: output, ExitCode: 0}
	}
	exitCode := -1
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exitCode = exitErr.ExitCode()
	}
	return functionalCommandExecution{Output: output, ExitCode: exitCode, Err: err}
}

func ValidateFunctionalMemoryClosure(root string) (FunctionalClosureReport, error) {
	return validateFunctionalMemoryClosure(root, functionalExecRunner{})
}

func MarshalFunctionalClosureReport(report FunctionalClosureReport) ([]byte, error) {
	raw, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func validateFunctionalMemoryClosure(
	root string,
	runner functionalCommandRunner,
) (FunctionalClosureReport, error) {
	root, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		return FunctionalClosureReport{}, err
	}
	authority, err := validateFunctionalAuthority(root)
	if err != nil {
		return FunctionalClosureReport{}, err
	}
	specs := functionalCommandSpecs()
	commands := make([]FunctionalClosureCommand, 0, len(specs))
	var observation functionalTelemetryObservation
	for _, spec := range specs {
		execution := runner.Run(root, spec.Argv)
		if execution.Err != nil || execution.ExitCode != 0 {
			return FunctionalClosureReport{}, fmt.Errorf(
				"%s failed with exit %d: %v: %s",
				spec.ID,
				execution.ExitCode,
				execution.Err,
				strings.TrimSpace(string(execution.Output)),
			)
		}
		tests, parsedObservation, err := validateFunctionalGoTestOutput(
			execution.Output,
			spec.RequiredTests,
			spec.Observation,
		)
		if err != nil {
			return FunctionalClosureReport{}, fmt.Errorf("%s: %w", spec.ID, err)
		}
		if spec.Observation {
			observation = parsedObservation
		}
		commands = append(commands, FunctionalClosureCommand{
			ID:       spec.ID,
			Argv:     append([]string(nil), spec.Argv...),
			ExitCode: execution.ExitCode,
			TestsRun: len(tests),
			Tests:    tests,
		})
	}
	if err := validateFunctionalTelemetryObservation(observation); err != nil {
		return FunctionalClosureReport{}, err
	}
	report := FunctionalClosureReport{
		Schema:      functionalClosureSchema,
		TaskID:      functionalTaskID,
		Phase:       "functional",
		Status:      "pass",
		Authority:   authority,
		Commands:    commands,
		Observation: observation,
		Rows:        functionalPassedRows(),
		PendingRows: functionalPendingRows(),
		NonClaims: []string{
			"This is the functional Memory gate, not numerical Memory closure.",
			"This is not integrated or final Memory closure.",
			"No numerical threshold, release, or publication result is claimed.",
		},
	}
	if err := ValidateFunctionalClosureReport(report); err != nil {
		return FunctionalClosureReport{}, err
	}
	return report, nil
}

func ValidateFunctionalClosureReport(report FunctionalClosureReport) error {
	if report.Schema != functionalClosureSchema || report.TaskID != functionalTaskID ||
		report.Phase != "functional" || report.Status != "pass" {
		return fmt.Errorf("functional Memory closure identity mismatch")
	}
	specs := functionalCommandSpecs()
	if len(report.Commands) != len(specs) {
		return fmt.Errorf("functional Memory closure command set is incomplete")
	}
	for index, spec := range specs {
		command := report.Commands[index]
		if command.ID != spec.ID || !equalFunctionalStrings(command.Argv, spec.Argv) ||
			command.ExitCode != 0 || command.TestsRun != len(command.Tests) ||
			command.TestsRun == 0 {
			return fmt.Errorf("functional Memory closure command %d is invalid", index)
		}
		passed := make(map[string]struct{}, len(command.Tests))
		for _, test := range command.Tests {
			passed[test] = struct{}{}
		}
		for _, required := range spec.RequiredTests {
			if _, ok := passed[required]; !ok {
				return fmt.Errorf(
					"functional Memory closure command %s lacks %s",
					spec.ID,
					required,
				)
			}
		}
	}
	if err := validateFunctionalTelemetryObservation(report.Observation); err != nil {
		return err
	}
	wantPassed := functionalPassedRows()
	if len(report.Rows) != len(wantPassed) {
		return fmt.Errorf("functional Memory closure row set is incomplete")
	}
	for index, row := range report.Rows {
		if row.ID != wantPassed[index].ID || row.Class != "FUNCTIONAL" ||
			row.State != "PASS" || len(row.CommandIDs) == 0 || row.Reason != "" {
			return fmt.Errorf("functional Memory closure row %d is invalid", index)
		}
	}
	wantPending := functionalPendingRows()
	if len(report.PendingRows) != len(wantPending) {
		return fmt.Errorf("functional Memory closure pending set is incomplete")
	}
	for index, row := range report.PendingRows {
		want := wantPending[index]
		if row.ID != want.ID || row.Class != want.Class || row.State != "PENDING" ||
			row.Reason != want.Reason || len(row.CommandIDs) != 0 {
			return fmt.Errorf("functional Memory closure pending row %d is invalid", index)
		}
	}
	if len(report.NonClaims) != 3 {
		return fmt.Errorf("functional Memory closure non-claims are incomplete")
	}
	return nil
}

func functionalCommandSpecs() []functionalCommandSpec {
	return []functionalCommandSpec{
		{
			ID: "functional-mc03-fixed-point",
			Argv: []string{
				"go", "test", "-json", "-buildvcs=false",
				"./compiler/tests/ownership/actor_task",
				"-run", "^TestFlowFixedPointActorTaskBoundedStress(Converges|Deterministic)$",
				"-count=1",
			},
			RequiredTests: []string{
				"TestFlowFixedPointActorTaskBoundedStressConverges",
				"TestFlowFixedPointActorTaskBoundedStressDeterministic",
			},
		},
		{
			ID: "functional-mc13-mc37-memory",
			Argv: []string{
				"go", "test", "-json", "-buildvcs=false",
				"./compiler/tests/memory", "-parallel=2", "-count=1",
			},
			RequiredTests: []string{
				"TestRawOwnershipFrozenTypesAndPublicBuiltins",
				"TestReleaseMetadataPublicLoweringUsesAuthenticatedSnapshotPlan",
				"TestStaleMemoryABIRequirementsUseExactFrozenDigests",
				"TestMemoryLanguageRuntimeOwnerReturnRunsNatively",
				"TestIslandOwnerV1CreateResetDropConservesIdentityAndBytes",
				"TestIslandOwnerV1DebugRetentionAndGovernorBoundaries",
				"TestRegionTransferV2UsesAtomicMemrtCommit",
				"TestRegionTransferV2RejectsBoundariesWithoutPartialMutation",
			},
		},
		{
			ID: "functional-mc40-wire",
			Argv: []string{
				"go", "test", "-json", "-buildvcs=false",
				"./compiler/runtime/runtimeabi", "-run", "^TestMemoryTelemetryV4",
				"-count=1",
			},
			RequiredTests: []string{
				"TestMemoryTelemetryV4SchemaDigestBindsCurrentAuthority",
				"TestMemoryTelemetryV4WireLayoutAndEnumsAreStable",
				"TestMemoryTelemetryV4SnapshotAcceptsExactScopesBudgetsAndCounters",
				"TestMemoryTelemetryV4SnapshotRejectsStaleV3AndWireDrift",
				"TestMemoryTelemetryV4FunctionalInvariantsRejectFabricatedCounts",
			},
		},
		{
			ID: "functional-mc41-runtime-observation",
			Argv: []string{
				"go", "test", "-json", "-buildvcs=false",
				"./compiler/runtime/buildruntime/memrt",
				"-run", "^TestLinuxX64TelemetryFunctionalClosureObservation$",
				"-count=1",
			},
			RequiredTests: []string{"TestLinuxX64TelemetryFunctionalClosureObservation"},
			Observation:   true,
		},
		{
			ID: "functional-mc43-validator-inputs",
			Argv: []string{
				"go", "test", "-json", "-buildvcs=false",
				"./compiler/cmd/validate-memory-report",
				"-run", "^(TestValidateMemoryTelemetrySnapshot|TestMemoryReportV2Validator)",
				"-count=1",
			},
			RequiredTests: []string{
				"TestValidateMemoryTelemetrySnapshotAcceptsCurrentV4",
				"TestValidateMemoryTelemetrySnapshotRejectsStaleV3",
				"TestValidateMemoryTelemetrySnapshotRejectsCounterInvariant",
				"TestMemoryReportV2ValidatorAcceptsCanonicalDomainProjection",
				"TestMemoryReportV2ValidatorRejectsClosedWireMutationCorpus",
				"TestMemoryReportV2ValidatorRejectsNoncanonicalJSON",
			},
		},
		{
			ID: "functional-mc43-report-v2-core",
			Argv: []string{
				"go", "test", "-json", "-buildvcs=false",
				"./compiler/ir/memoryfacts",
				"-run", "^TestMemoryReportV2",
				"-count=1",
			},
			RequiredTests: []string{
				"TestMemoryReportV2ProjectsExactDomainBudgets",
				"TestMemoryReportV2CanonicalRoundTrip",
				"TestMemoryReportV2RejectsClosedBudgetMutationCorpus",
				"TestMemoryReportV2RejectsNoncanonicalAndStaleJSONCorpus",
			},
		},
	}
}

func validateFunctionalGoTestOutput(
	output []byte,
	required []string,
	requireObservation bool,
) ([]string, functionalTelemetryObservation, error) {
	if bytes.Contains(output, []byte("[no tests to run]")) ||
		bytes.Contains(output, []byte("[no test files]")) {
		return nil, functionalTelemetryObservation{},
			fmt.Errorf("go test output contains a zero-test selector")
	}
	tests := make(map[string]struct{})
	var observations []functionalTelemetryObservation
	var observationBuffer strings.Builder
	collectingObservation := false
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var event struct {
			Action string `json:"Action"`
			Test   string `json:"Test"`
			Output string `json:"Output"`
		}
		if err := strictjson.DecodeExtensible(
			scanner.Bytes(), &event, strictjson.DefaultLimits(),
		); err != nil {
			return nil, functionalTelemetryObservation{},
				fmt.Errorf("decode go test JSON: %w", err)
		}
		if event.Action == "pass" && strings.TrimSpace(event.Test) != "" {
			tests[event.Test] = struct{}{}
		}
		markerAt := strings.Index(event.Output, functionalObservationMarker)
		if markerAt >= 0 {
			if collectingObservation {
				return nil, functionalTelemetryObservation{},
					fmt.Errorf("overlapping telemetry observations")
			}
			collectingObservation = true
			observationBuffer.Reset()
			observationBuffer.WriteString(
				event.Output[markerAt+len(functionalObservationMarker):],
			)
		} else if collectingObservation {
			observationBuffer.WriteString(event.Output)
		}
		if collectingObservation && strings.Contains(event.Output, "\n") {
			var observation functionalTelemetryObservation
			raw := strings.TrimSpace(observationBuffer.String())
			if err := strictjson.DecodeExtensible(
				[]byte(raw), &observation, strictjson.DefaultLimits(),
			); err != nil {
				return nil, functionalTelemetryObservation{},
					fmt.Errorf("decode telemetry observation: %w", err)
			}
			observations = append(observations, observation)
			collectingObservation = false
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, functionalTelemetryObservation{}, err
	}
	if collectingObservation {
		return nil, functionalTelemetryObservation{},
			fmt.Errorf("telemetry observation is truncated")
	}
	if len(tests) == 0 {
		return nil, functionalTelemetryObservation{},
			fmt.Errorf("zero-test selector: go test command executed zero tests")
	}
	for _, requiredTest := range required {
		if _, ok := tests[requiredTest]; !ok {
			return nil, functionalTelemetryObservation{},
				fmt.Errorf("required test %s did not pass", requiredTest)
		}
	}
	if requireObservation && len(observations) != 1 {
		return nil, functionalTelemetryObservation{},
			fmt.Errorf("telemetry observation count = %d, want 1", len(observations))
	}
	if !requireObservation && len(observations) != 0 {
		return nil, functionalTelemetryObservation{},
			fmt.Errorf("unexpected telemetry observation")
	}
	out := make([]string, 0, len(tests))
	for test := range tests {
		out = append(out, test)
	}
	sort.Strings(out)
	if requireObservation {
		return out, observations[0], nil
	}
	return out, functionalTelemetryObservation{}, nil
}

func validateFunctionalTelemetryObservation(
	observation functionalTelemetryObservation,
) error {
	if observation.Schema != "tetra.memory.functional-observation.v1" ||
		observation.TelemetrySchema != functionalTelemetrySchema ||
		observation.WireSHA256 != functionalTelemetryWireSHA ||
		observation.FullProviderSHA256 != functionalProviderSHA {
		return fmt.Errorf("functional telemetry observation authority mismatch")
	}
	wantNames := []string{"direct", "remote", "domain", "trim"}
	if len(observation.Scenarios) != len(wantNames) {
		return fmt.Errorf("functional telemetry scenario set is incomplete")
	}
	for index, scenario := range observation.Scenarios {
		if scenario.Name != wantNames[index] || !isFunctionalSHA256(scenario.SnapshotSHA256) ||
			scenario.SnapshotBytes <= 0 || scenario.SnapshotSequence == 0 ||
			scenario.DirectoryCount == 0 ||
			scenario.RecordCount != uint64(scenario.DirectoryCount)*30+6 {
			return fmt.Errorf("functional telemetry scenario %d is malformed", index)
		}
		counters := scenario.Process
		if counters.FreeComplete > ^uint64(0)-counters.LiveAllocations ||
			counters.FreeComplete+counters.LiveAllocations != counters.AllocSuccess ||
			counters.RemoteDrain > ^uint64(0)-counters.RemotePending ||
			counters.RemoteDrain+counters.RemotePending != counters.RemoteEnqueue ||
			counters.IslandVirtualCap != 4*1024*1024*1024 ||
			counters.IslandMappingCap != 4096 {
			return fmt.Errorf("functional telemetry scenario %s violates counters", scenario.Name)
		}
	}
	direct := observation.Scenarios[0].Process
	remote := observation.Scenarios[1].Process
	domain := observation.Scenarios[2]
	trim := observation.Scenarios[3].Process
	if direct.AllocSuccess == 0 || direct.FreeComplete == 0 || direct.LiveAllocations != 0 ||
		remote.RemoteEnqueue == 0 || remote.RemoteDrain == 0 || remote.LiveAllocations == 0 ||
		domain.DirectoryCount < 50 || trim.ReleasedBytes == 0 || trim.LiveAllocations != 0 {
		return fmt.Errorf("functional telemetry scenarios did not execute required transitions")
	}
	return nil
}

func validateFunctionalAuthority(root string) (FunctionalClosureAuthority, error) {
	manifestRaw, manifestSHA, err := readFunctionalAuthorityFile(root, functionalManifestPath)
	if err != nil {
		return FunctionalClosureAuthority{}, err
	}
	if manifestSHA != functionalManifestSHA {
		return FunctionalClosureAuthority{}, fmt.Errorf(
			"active authority manifest sha256 = %s, want %s",
			manifestSHA,
			functionalManifestSHA,
		)
	}
	var manifest struct {
		Schema           string `json:"schema"`
		Generation       string `json:"generation"`
		GenerationSHA256 string `json:"generation_sha256"`
		Active           bool   `json:"active"`
		ContentRows      []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"content_rows"`
	}
	if err := strictjson.DecodeExtensible(
		manifestRaw, &manifest, strictjson.DefaultLimits(),
	); err != nil {
		return FunctionalClosureAuthority{}, err
	}
	if manifest.Schema != "tetra.v1.authority-manifest.v61" || !manifest.Active ||
		manifest.Generation != functionalGeneration ||
		manifest.GenerationSHA256 != functionalGenerationSHA {
		return FunctionalClosureAuthority{}, fmt.Errorf("active authority identity mismatch")
	}
	manifestRows := make(map[string]string, len(manifest.ContentRows))
	for _, row := range manifest.ContentRows {
		manifestRows[row.Path] = row.SHA256
	}
	inputs := make([]FunctionalClosureAuthorityInput, 0, len(functionalAuthorityFiles))
	for _, expected := range functionalAuthorityFiles {
		_, digest, err := readFunctionalAuthorityFile(root, expected.Path)
		if err != nil {
			return FunctionalClosureAuthority{}, err
		}
		if digest != expected.SHA256 || manifestRows[expected.Path] != expected.SHA256 {
			return FunctionalClosureAuthority{}, fmt.Errorf(
				"authority input %s digest mismatch",
				expected.Path,
			)
		}
		inputs = append(inputs, FunctionalClosureAuthorityInput{
			Path: expected.Path, SHA256: digest,
		})
	}
	if err := validateFunctionalTaskGraph(root); err != nil {
		return FunctionalClosureAuthority{}, err
	}
	if err := validateFunctionalTaskIO(root); err != nil {
		return FunctionalClosureAuthority{}, err
	}
	if err := validateFunctionalProofContract(root); err != nil {
		return FunctionalClosureAuthority{}, err
	}
	return FunctionalClosureAuthority{
		ManifestPath:     functionalManifestPath,
		ManifestSHA256:   manifestSHA,
		Generation:       manifest.Generation,
		GenerationSHA256: manifest.GenerationSHA256,
		Inputs:           inputs,
		ProofCaseCount:   166,
	}, nil
}

func validateFunctionalTaskGraph(root string) error {
	raw, _, err := readFunctionalAuthorityFile(
		root,
		"docs/contracts/release/v1-roadmap-task-graph.v61.json",
	)
	if err != nil {
		return err
	}
	var graph struct {
		Tasks []struct {
			ID               string   `json:"id"`
			ExecutionEpoch   int      `json:"execution_epoch"`
			UnifiedBarrier   int      `json:"unified_barrier"`
			LaneRank         int      `json:"lane_rank"`
			HardPredecessors []string `json:"hard_predecessors"`
			AuthoredDetail   struct {
				Done              string   `json:"done"`
				Forbidden         string   `json:"forbidden"`
				ResidualNonclaims []string `json:"residual_nonclaims"`
			} `json:"authored_task_detail"`
		} `json:"tasks"`
	}
	if err := strictjson.DecodeExtensible(raw, &graph, strictjson.DefaultLimits()); err != nil {
		return err
	}
	for _, task := range graph.Tasks {
		if task.ID != functionalTaskID {
			continue
		}
		if task.ExecutionEpoch != 1 || task.UnifiedBarrier != 23 || task.LaneRank != 60 ||
			!equalFunctionalStrings(
				task.HardPredecessors,
				[]string{"V1-021", "V1-022", "V1-023I", "V1-024"},
			) ||
			task.AuthoredDetail.Done != "All functional MEM-MC rows through 44 pass with executed telemetry; only numerical and integrated rows remain explicitly pending." ||
			task.AuthoredDetail.Forbidden != "Do not synthesize counts, accept missing telemetry or mark numerical rows complete." ||
			!equalFunctionalStrings(task.AuthoredDetail.ResidualNonclaims, []string{
				"This is the functional Memory gate, not numerical or final Memory closure.",
			}) {
			return fmt.Errorf("V1-025 task graph contract mismatch")
		}
		return nil
	}
	return fmt.Errorf("V1-025 task graph row is absent")
}

// The v61 manifest authenticates the pre-migration command and file names.
// Only the executed command specs use the current workspace layout.
func validateFunctionalTaskIO(root string) error {
	raw, _, err := readFunctionalAuthorityFile(
		root,
		"docs/contracts/release/v1-roadmap-task-io.v61.json",
	)
	if err != nil {
		return err
	}
	var taskIO struct {
		Tasks []struct {
			ID       string `json:"id"`
			TaskID   string `json:"task_id"`
			Commands []struct {
				ID   string   `json:"id"`
				Argv []string `json:"argv"`
			} `json:"commands"`
			Paths []struct {
				Locator string `json:"locator"`
				Role    string `json:"role"`
			} `json:"paths"`
		} `json:"tasks"`
	}
	if err := strictjson.DecodeExtensible(raw, &taskIO, strictjson.DefaultLimits()); err != nil {
		return err
	}
	for _, task := range taskIO.Tasks {
		if task.TaskID != functionalTaskID || task.ID != "IO-V1-025" {
			continue
		}
		commands := make(map[string][]string, len(task.Commands))
		for _, command := range task.Commands {
			commands[command.ID] = command.Argv
		}
		if !equalFunctionalStrings(commands["V1-025.tdd.0"], []string{
			"go", "test", "-buildvcs=false", "./compiler/cmd/validate-memory-report",
			"./tools/internal/memory100validate", "-count=1",
		}) || !equalFunctionalStrings(commands["V1-025.tdd.1"], []string{
			"go", "run", "-buildvcs=false", "./tools/cmd/validate-memory-closure-v2",
			"--phase", "functional",
		}) {
			return fmt.Errorf("V1-025 focused command contract mismatch")
		}
		paths := make(map[string]string, len(task.Paths))
		for _, path := range task.Paths {
			paths[path.Locator] = path.Role
		}
		if paths["tools/cmd/validate-memory-closure-v2/main.go"] != "new" ||
			paths["reports/v1_0/memory/functional-closure.json"] != "generated" ||
			paths["compiler/cmd/validate-memory-report"] != "existing_modify" ||
			paths["tools/internal/memory100validate"] != "existing_modify" {
			return fmt.Errorf("V1-025 path ownership contract mismatch")
		}
		return nil
	}
	return fmt.Errorf("V1-025 task-I/O row is absent")
}

func validateFunctionalProofContract(root string) error {
	raw, _, err := readFunctionalAuthorityFile(
		root,
		"docs/contracts/release/v1-roadmap-proof-modules.v61.json",
	)
	if err != nil {
		return err
	}
	var registry struct {
		ProofContracts []struct {
			TaskID            string `json:"task_id"`
			ExpandedCaseCount int    `json:"expanded_case_count"`
			ForbiddenRules    []struct {
				RuleID   string `json:"rule_id"`
				RuleKind string `json:"rule_kind"`
				Summary  string `json:"summary"`
			} `json:"forbidden_rules"`
		} `json:"proof_contracts"`
	}
	if err := strictjson.DecodeExtensible(raw, &registry, strictjson.DefaultLimits()); err != nil {
		return err
	}
	for _, proof := range registry.ProofContracts {
		if proof.TaskID != functionalTaskID {
			continue
		}
		if proof.ExpandedCaseCount != 166 || len(proof.ForbiddenRules) != 1 ||
			proof.ForbiddenRules[0].RuleID != "V1-025.R001" ||
			proof.ForbiddenRules[0].RuleKind != "OBSERVATION_ABSENCE" ||
			proof.ForbiddenRules[0].Summary != "Do not synthesize counts, accept missing telemetry or mark numerical rows complete." {
			return fmt.Errorf("V1-025 proof contract mismatch")
		}
		return nil
	}
	return fmt.Errorf("V1-025 proof contract is absent")
}

func readFunctionalAuthorityFile(root string, relative string) ([]byte, string, error) {
	path := filepath.Join(root, filepath.FromSlash(relative))
	raw, err := os.ReadFile(path)
	// The v61 inputs were archived together. Never fill holes in a partial checkout
	// or accept a different generation. The caller checks every frozen digest.
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Lstat(filepath.Join(root, "docs/contracts/release")); os.IsNotExist(statErr) {
			const archive = "711bae935a75e9f8e82f914c86c8b5ea8112d513"
			cmd := exec.Command("git", "--no-replace-objects", "cat-file", "blob", archive+":"+relative)
			cmd.Dir = root
			raw, err = cmd.Output()
			if err != nil {
				return nil, "", fmt.Errorf("read archived %s (full history required): %w", relative, err)
			}
		}
	}
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(raw)
	return raw, hex.EncodeToString(digest[:]), nil
}

func functionalPassedRows() []FunctionalClosureRow {
	ids := []string{
		"MC-03", "MC-13", "MC-14", "MC-15", "MC-16", "MC-17", "MC-18",
		"MC-20", "MC-21", "MC-22", "MC-23", "MC-24", "MC-25", "MC-26",
		"MC-30", "MC-31", "MC-32", "MC-33", "MC-34", "MC-35", "MC-36",
		"MC-37", "MC-40", "MC-41", "MC-42", "MC-43", "MC-44",
	}
	rows := make([]FunctionalClosureRow, 0, len(ids))
	for _, id := range ids {
		commandIDs := []string{"functional-mc13-mc37-memory"}
		switch id {
		case "MC-03":
			commandIDs = []string{"functional-mc03-fixed-point"}
		case "MC-40":
			commandIDs = []string{
				"functional-mc40-wire", "functional-mc41-runtime-observation",
			}
		case "MC-41":
			commandIDs = []string{"functional-mc41-runtime-observation"}
		case "MC-42":
			commandIDs = []string{
				"functional-mc13-mc37-memory", "functional-mc40-wire",
				"functional-mc43-validator-inputs", "functional-mc43-report-v2-core",
			}
		case "MC-43":
			commandIDs = []string{
				"functional-mc43-validator-inputs", "functional-mc43-report-v2-core",
			}
		case "MC-44":
			commandIDs = []string{
				"functional-mc03-fixed-point", "functional-mc13-mc37-memory",
				"functional-mc40-wire", "functional-mc41-runtime-observation",
				"functional-mc43-validator-inputs", "functional-mc43-report-v2-core",
			}
		}
		rows = append(rows, FunctionalClosureRow{
			ID: id, Class: "FUNCTIONAL", State: "PASS", CommandIDs: commandIDs,
		})
	}
	return rows
}

func functionalPendingRows() []FunctionalClosureRow {
	rows := make([]FunctionalClosureRow, 0, 11)
	for _, id := range []string{
		"MC-50", "MC-51", "MC-52", "MC-53", "MC-54", "MC-55", "MC-56", "MC-57",
	} {
		rows = append(rows, FunctionalClosureRow{
			ID: id, Class: "NUMERICAL", State: "PENDING",
			Reason: "NUMERICAL_PHASE_PENDING:V1-026",
		})
	}
	for _, id := range []string{"MC-60", "MC-61", "MC-62"} {
		rows = append(rows, FunctionalClosureRow{
			ID: id, Class: "INTEGRATION", State: "PENDING",
			Reason: "INTEGRATION_PHASE_PENDING:V1-045",
		})
	}
	return rows
}

func equalFunctionalStrings(left []string, right []string) bool {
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

func isFunctionalSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}
