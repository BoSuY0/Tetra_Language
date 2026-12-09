package command

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
)

// The V1-060 reconciler cross-checks the Actor task registry, the Actor report
// registry, the capability manifest and the roadmap task graph (plus the task
// I/O contract the graph names). The expected report rows, counts and the
// terminal-proof rule come from the graph's governance task text, never from
// the registry bytes themselves.

const (
	actorReportRegistrySchemaV1   = "tetra.actor.report_registry.v1"
	actorTaskRegistrySchemaV1     = "tetra.actor.v1_task_registry.v1"
	actorReportOrderDomainV1      = "tetra.v1.actor-report-registry-order.v1\x00"
	actorReconcileSummarySchemaV1 = "tetra.actor.contract_reconciliation_summary.v1"
	actorGovernanceLane           = "actor-governance"
	actorGovernanceProgramID      = "ACTOR-GOVERNANCE"
	actorBlockedCapabilityStatus  = "BLOCKED_UNTIL_OWNER_EVIDENCE"
	actorTaskLanePrefix           = "actor-"
	actorDefaultTaskRegistry      = "docs/contracts/actors/actor-v1-task-registry.json"
	actorDefaultReportRegistry    = "docs/contracts/actors/actor-report-registry.v1.json"
	actorRoadmapReleaseDir        = "docs/contracts/release"
)

// Stable reconciliation diagnostic codes.
const (
	reconSourceLoad         = "ACTRECON001"
	reconGraphAuthority     = "ACTRECON002"
	reconDigestBinding      = "ACTRECON003"
	reconReportHeader       = "ACTRECON010"
	reconRowOmitted         = "ACTRECON011"
	reconRowDuplicated      = "ACTRECON012"
	reconRowReordered       = "ACTRECON013"
	reconRowSubstituted     = "ACTRECON014"
	reconRowSequence        = "ACTRECON015"
	reconRowOrderDigest     = "ACTRECON016"
	reconTerminalMisplaced  = "ACTRECON020"
	reconTerminalPromotable = "ACTRECON021"
	reconRowRole            = "ACTRECON022"
	reconTaskHeader         = "ACTRECON030"
	reconTaskMissing        = "ACTRECON031"
	reconTaskDuplicate      = "ACTRECON032"
	reconTaskUnknown        = "ACTRECON033"
	reconTaskFieldMissing   = "ACTRECON034"
	reconTaskGraphDrift     = "ACTRECON035"
	reconTaskCommand        = "ACTRECON036"
	reconProgram            = "ACTRECON040"
	reconCapability         = "ACTRECON050"
	reconCapabilitySubst    = "ACTRECON051"
	reconReportProducer     = "ACTRECON060"
	reconReconciledContract = "ACTRECON070"
)

type reconcileOptions struct {
	Root               string
	ManifestPath       string
	TaskRegistryPath   string
	ReportRegistryPath string
	GraphPath          string
}

type reconcileBoundSource struct {
	Locator string `json:"locator"`
	SHA256  string `json:"sha256"`
}

type actorReportRegistry struct {
	Compatibility   actorReportCompatibility   `json:"compatibility"`
	OrderDomain     string                     `json:"order_domain"`
	OrderSHA256     string                     `json:"order_sha256"`
	RegistryID      string                     `json:"registry_id"`
	RowCount        int                        `json:"row_count"`
	RowSetAuthority actorReportRowSetAuthority `json:"row_set_authority"`
	Rows            []actorReportRow           `json:"rows"`
	Schema          string                     `json:"schema"`
	Target          string                     `json:"target"`
	TerminalRule    actorTerminalRule          `json:"terminal_rule"`
}

type actorReportCompatibility struct {
	FourteenRowProjection *bool `json:"fourteen_row_projection"`
	HiddenSupportRegistry *bool `json:"hidden_support_registry"`
}

type actorReportRowSetAuthority struct {
	ArchitectureSources          []reconcileBoundSource `json:"architecture_sources"`
	EvidenceContracts            reconcileBoundSource   `json:"evidence_contracts"`
	GeneratedRegistryIsAuthority *bool                  `json:"generated_registry_is_authority"`
	TaskGraph                    reconcileBoundSource   `json:"task_graph"`
	TaskIO                       reconcileBoundSource   `json:"task_io"`
}

type actorReportRow struct {
	ContractEvidenceClass string   `json:"contract_evidence_class"`
	DAGConsumerTaskIDs    []string `json:"dag_consumer_task_ids"`
	EvidenceClass         string   `json:"evidence_class"`
	ID                    string   `json:"id"`
	Index                 int      `json:"index"`
	Locator               string   `json:"locator"`
	OwnerTaskID           string   `json:"owner_task_id"`
	ProducerCommandID     string   `json:"producer_command_id"`
	Role                  string   `json:"role"`
	SchemaID              string   `json:"schema_id"`
	ValidatorCommandID    string   `json:"validator_command_id"`
}

type actorTerminalRule struct {
	EvidenceClass                 string   `json:"evidence_class"`
	Index                         int      `json:"index"`
	Locator                       string   `json:"locator"`
	OwnerTaskID                   string   `json:"owner_task_id"`
	PromotionRequiresRealFullMask []string `json:"promotion_requires_matching_real_full_mask_tasks"`
	Role                          string   `json:"role"`
	SyntheticFullMaskPromotes     *bool    `json:"synthetic_full_mask_is_promotion_evidence"`
}

// boundSourceMap maps an authority label to its pinned source.
type boundSourceMap = map[string]reconcileBoundSource

type actorTaskRegistry struct {
	Authority                boundSourceMap             `json:"authority"`
	DecisionIDs              []string                   `json:"decision_ids"`
	FinalReportCount         int                        `json:"final_report_count"`
	GovernanceTaskCount      int                        `json:"governance_task_count"`
	GovernanceTaskID         string                     `json:"governance_task_id"`
	MandatoryCapabilities    []actorMandatoryCapability `json:"mandatory_capabilities"`
	MandatoryCapabilityCount int                        `json:"mandatory_capability_count"`
	Nonclaims                []string                   `json:"nonclaims"`
	ProgramCount             int                        `json:"program_count"`
	ProgramTaskCount         int                        `json:"program_task_count"`
	Programs                 []actorRegistryProgram     `json:"programs"`
	ReconciledContracts      actorReconciledContracts   `json:"reconciled_contracts"`
	RegistryID               string                     `json:"registry_id"`
	RequiredFinalReports     []actorRegistryReport      `json:"required_final_reports"`
	Schema                   string                     `json:"schema"`
	SourceBindings           []reconcileBoundSource     `json:"source_bindings"`
	Target                   string                     `json:"target"`
	TaskCount                int                        `json:"task_count"`
	Tasks                    []actorRegistryTask        `json:"tasks"`
	P15ReportCount           int                        `json:"typed_p15_intermediate_report_count"`
	P15Reports               []actorRegistryReport      `json:"typed_p15_intermediate_reports"`
}

type actorMandatoryCapability struct {
	DAGConsumerTaskIDs []string `json:"dag_consumer_task_ids"`
	ID                 string   `json:"id"`
	OwnerTaskID        string   `json:"owner_task_id"`
	ProducerCommandID  string   `json:"producer_command_id"`
	ReportLocator      string   `json:"report_locator"`
	SchemaID           string   `json:"schema_id"`
	Status             string   `json:"status"`
	ValidatorCommandID string   `json:"validator_command_id"`
}

type actorRegistryProgram struct {
	ID             string   `json:"id"`
	RoadmapTaskIDs []string `json:"roadmap_task_ids"`
}

type actorRegistryReport struct {
	DAGConsumerClaimID string   `json:"dag_consumer_claim_id,omitempty"`
	DAGConsumerTaskIDs []string `json:"dag_consumer_task_ids"`
	ID                 string   `json:"id"`
	Index              int      `json:"index"`
	Locator            string   `json:"locator"`
	OwnerTaskID        string   `json:"owner_task_id"`
	ProducerCommandID  string   `json:"producer_command_id"`
	SchemaID           string   `json:"schema_id"`
	ValidatorCommandID string   `json:"validator_command_id"`
}

type actorReconciledContracts struct {
	ActorReferenceABI       actorReferenceABIContract    `json:"actor_reference_abi"`
	Distribution            actorDecisionAuthority       `json:"distribution"`
	NumericalLimits         actorNumericalLimitsContract `json:"numerical_limits"`
	RelationsAndSupervision actorDecisionAuthority       `json:"relations_and_supervision"`
	TextAuthority           actorDecisionAuthority       `json:"text_authority"`
}

type actorReferenceABIContract struct {
	AlignmentBytes        int      `json:"alignment_bytes"`
	AuthorityLocator      string   `json:"authority_locator"`
	AuthoritySHA256       string   `json:"authority_sha256"`
	DecisionID            string   `json:"decision_id"`
	Fields                []string `json:"fields"`
	Kind                  string   `json:"kind"`
	LegacyOneSlotAccepted *bool    `json:"legacy_one_slot_accepted"`
	SizeBytes             int      `json:"size_bytes"`
	SlotCount             int      `json:"slot_count"`
}

type actorDecisionAuthority struct {
	AuthorityLocator string `json:"authority_locator"`
	AuthoritySHA256  string `json:"authority_sha256"`
	DecisionID       string `json:"decision_id"`
}

type actorNumericalLimitsContract struct {
	AuthorityLocators             []string `json:"authority_locators"`
	BlankOrInferredValuesAccepted *bool    `json:"blank_or_inferred_values_accepted"`
	DecisionFamily                string   `json:"decision_family"`
}

type actorRegistryTask struct {
	DAGConsumerTaskIDs              []string          `json:"dag_consumer_task_ids"`
	EvidenceContractID              string            `json:"evidence_contract_id"`
	EvidenceOutputLocators          []string          `json:"evidence_output_locators"`
	EvidenceProducerCommandID       string            `json:"evidence_producer_command_id"`
	EvidenceSchemaID                string            `json:"evidence_schema_id"`
	ID                              string            `json:"id"`
	ImplementationProducerCommandID string            `json:"implementation_producer_command_id"`
	OwnerTaskID                     string            `json:"owner_task_id"`
	ProgramID                       string            `json:"program_id"`
	SchedulerKey                    actorSchedulerKey `json:"scheduler_key"`
	Title                           string            `json:"title"`
	ValidatorCommandID              string            `json:"validator_command_id"`
}

type actorSchedulerKey struct {
	ExecutionEpoch int `json:"execution_epoch"`
	LaneRank       int `json:"lane_rank"`
	UnifiedBarrier int `json:"unified_barrier"`
}

type reconcileGraph struct {
	Schema          string               `json:"schema"`
	Generation      string               `json:"generation"`
	TaskIOAuthority string               `json:"task_io_authority"`
	Tasks           []reconcileGraphTask `json:"tasks"`
}

type reconcileGraphTask struct {
	ID                 string               `json:"id"`
	Lane               string               `json:"lane"`
	Title              string               `json:"title"`
	EvidenceContractID string               `json:"evidence_contract_id"`
	ExecutionEpoch     int                  `json:"execution_epoch"`
	LaneRank           int                  `json:"lane_rank"`
	UnifiedBarrier     int                  `json:"unified_barrier"`
	NextTasks          []reconcileGraphNext `json:"next_tasks"`
	Decisions          []string             `json:"decisions"`
	AuthoredTaskDetail reconcileGraphDetail `json:"authored_task_detail"`
}

type reconcileGraphNext struct {
	Task string `json:"task"`
}

type reconcileGraphDetail struct {
	Artifact  string   `json:"artifact"`
	Files     []string `json:"files"`
	Implement []string `json:"implement"`
}

type reconcileTaskIO struct {
	Schema     string                `json:"schema"`
	Generation string                `json:"generation"`
	Tasks      []reconcileTaskIOTask `json:"tasks"`
}

type reconcileTaskIOTask struct {
	TaskID             string                  `json:"task_id"`
	Commands           []reconcileTaskIOCmd    `json:"commands"`
	CommandOutputEdges []reconcileTaskIOOutput `json:"command_output_edges"`
}

type reconcileTaskIOCmd struct {
	ID string `json:"id"`
}

type reconcileTaskIOOutput struct {
	Locator           string `json:"locator"`
	ProducerCommandID string `json:"producer_command_id"`
}

// reconcileExpectation is derived only from the graph's governance task text.
type reconcileExpectation struct {
	RowLocators       []string
	TerminalIndex     int
	TerminalRole      string
	TerminalClass     string
	OtherRole         string
	ProgramCount      int
	CapabilityCount   int
	FinalReportCount  int
	IntermediateCount int
	// TerminalRuleTaskID names the graph task whose text fixes the terminal
	// owner and the real full-mask tasks that alone may promote the row.
	TerminalRuleTaskID string
	TerminalOwner      string
	FullMaskTasks      []string
}

type reconcileSourceDigest struct {
	Label   string `json:"label"`
	Locator string `json:"locator"`
	SHA256  string `json:"sha256"`
}

type reconcileSummaryRow struct {
	Index       int    `json:"index"`
	Locator     string `json:"locator"`
	OwnerTaskID string `json:"owner_task_id"`
	Role        string `json:"role"`
	Class       string `json:"evidence_class"`
}

type reconcileSummary struct {
	Schema                 string                  `json:"schema"`
	Verdict                string                  `json:"verdict"`
	GraphGeneration        string                  `json:"graph_generation"`
	GovernanceTaskID       string                  `json:"governance_task_id"`
	Sources                []reconcileSourceDigest `json:"sources"`
	ActorLaneTaskIDs       []string                `json:"actor_lane_task_ids"`
	RegistryTaskCount      int                     `json:"registry_task_count"`
	ExpectedReportRows     []string                `json:"expected_report_rows"`
	ReportRows             []reconcileSummaryRow   `json:"report_rows"`
	TerminalRowIndex       int                     `json:"terminal_row_index"`
	MandatoryCapabilityIDs []string                `json:"mandatory_capability_ids"`
	ExpectedOrderSHA256    string                  `json:"expected_order_sha256"`
	Issues                 []string                `json:"issues"`
	Nonclaims              []string                `json:"nonclaims"`
}

type reconcileIssues struct {
	list []string
}

func (issues *reconcileIssues) add(code, format string, args ...any) {
	issues.list = append(issues.list, code+": "+fmt.Sprintf(format, args...))
}

type reconcileContext struct {
	root      string
	manifest  actorCapabilityManifest
	tasks     actorTaskRegistry
	reports   actorReportRegistry
	graph     reconcileGraph
	taskIO    reconcileTaskIO
	expect    reconcileExpectation
	govTask   *reconcileGraphTask
	graphByID map[string]*reconcileGraphTask
	regByID   map[string]*actorRegistryTask
	readers   map[string][]string
	cmdOwner  map[string]string
	edges     map[string][]string
	issues    reconcileIssues
	sources   []reconcileSourceDigest
}

// reconcileActorContracts returns the summary and its issues; an error means a
// source could not be loaded at all.
func reconcileActorContracts(options reconcileOptions) (reconcileSummary, error) {
	ctx, err := loadReconcileContext(options)
	if err != nil {
		return reconcileSummary{}, err
	}
	ctx.run()
	return ctx.summary(), nil
}

func loadReconcileContext(options reconcileOptions) (*reconcileContext, error) {
	root := options.Root
	if root == "" {
		root = "."
	}
	ctx := &reconcileContext{root: root}
	taskPath := defaultPath(options.TaskRegistryPath, root, actorDefaultTaskRegistry)
	reportPath := defaultPath(options.ReportRegistryPath, root, actorDefaultReportRegistry)
	graphPath := options.GraphPath
	if graphPath == "" {
		newest, err := newestRoadmapTaskGraph(root)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", reconSourceLoad, err)
		}
		graphPath = newest
	}
	loads := []struct {
		label  string
		path   string
		out    any
		closed bool
	}{
		{"capability_manifest", options.ManifestPath, &ctx.manifest, true},
		{"task_registry", taskPath, &ctx.tasks, true},
		{"report_registry", reportPath, &ctx.reports, true},
		{"task_graph", graphPath, &ctx.graph, false},
	}
	for _, load := range loads {
		if err := ctx.loadSource(load.label, load.path, load.out, load.closed); err != nil {
			return nil, err
		}
	}
	if err := validateRelativeSlashPath(ctx.graph.TaskIOAuthority); err != nil ||
		ctx.graph.TaskIOAuthority == "" {
		return nil, fmt.Errorf(
			"%s: graph task_io_authority %q is not a repository locator",
			reconGraphAuthority,
			ctx.graph.TaskIOAuthority,
		)
	}
	taskIOPath := filepath.Join(root, filepath.FromSlash(ctx.graph.TaskIOAuthority))
	if err := ctx.loadSource("task_io", taskIOPath, &ctx.taskIO, false); err != nil {
		return nil, err
	}
	return ctx, nil
}

func defaultPath(value, root, relative string) string {
	if value != "" {
		return value
	}
	return filepath.Join(root, filepath.FromSlash(relative))
}

func (ctx *reconcileContext) loadSource(label, path string, out any, closed bool) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s: %s: %v", reconSourceLoad, label, err)
	}
	if closed {
		err = decodeStrictActorCapabilities(raw, out)
	} else {
		err = strictjson.DecodeExtensible(raw, out, strictjson.DefaultLimits())
	}
	if err != nil {
		return fmt.Errorf("%s: %s: %v", reconSourceLoad, label, err)
	}
	ctx.sources = append(ctx.sources, reconcileSourceDigest{
		Label:   label,
		Locator: repositoryLocator(ctx.root, path),
		SHA256:  sha256Hex(raw),
	})
	return nil
}

var roadmapTaskGraphName = regexp.MustCompile(`^v1-roadmap-task-graph\.v([0-9]+)\.json$`)

// newestRoadmapTaskGraph lists the release directory (no recursive walk) and
// picks the task graph with the highest numeric version.
func newestRoadmapTaskGraph(root string) (string, error) {
	dir := filepath.Join(root, filepath.FromSlash(actorRoadmapReleaseDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	best, bestVersion := "", -1
	for _, entry := range entries {
		match := roadmapTaskGraphName.FindStringSubmatch(entry.Name())
		if match == nil || entry.IsDir() {
			continue
		}
		version, err := strconv.Atoi(match[1])
		if err == nil && version > bestVersion {
			best, bestVersion = entry.Name(), version
		}
	}
	if best == "" {
		return "", fmt.Errorf("no roadmap task graph under %s", actorRoadmapReleaseDir)
	}
	return filepath.Join(dir, best), nil
}

func repositoryLocator(root, path string) string {
	absRoot, errRoot := filepath.Abs(root)
	absPath, errPath := filepath.Abs(path)
	if errRoot == nil && errPath == nil {
		if rel, err := filepath.Rel(absRoot, absPath); err == nil &&
			!strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(path)
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func actorReportOrderDigest(locators []string) string {
	hash := sha256.New()
	hash.Write([]byte(actorReportOrderDomainV1))
	for index, locator := range locators {
		if index != 0 {
			hash.Write([]byte{0})
		}
		hash.Write([]byte(locator))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func (ctx *reconcileContext) summary() reconcileSummary {
	summary := reconcileSummary{
		Schema:              actorReconcileSummarySchemaV1,
		Verdict:             "PASS",
		GraphGeneration:     ctx.graph.Generation,
		Sources:             ctx.sources,
		ActorLaneTaskIDs:    ctx.actorLaneTaskIDs(),
		RegistryTaskCount:   len(ctx.tasks.Tasks),
		ExpectedReportRows:  ctx.expect.RowLocators,
		TerminalRowIndex:    ctx.expect.TerminalIndex,
		ExpectedOrderSHA256: actorReportOrderDigest(ctx.expect.RowLocators),
		Issues:              ctx.issues.list,
		Nonclaims: []string{
			"This summary is not the V1-060 evidence envelope and seals nothing.",
			"Reconciliation does not implement or promote any blocked capability.",
		},
	}
	if ctx.govTask != nil {
		summary.GovernanceTaskID = ctx.govTask.ID
	}
	for _, row := range ctx.reports.Rows {
		summary.ReportRows = append(summary.ReportRows, reconcileSummaryRow{
			Index:       row.Index,
			Locator:     row.Locator,
			OwnerTaskID: row.OwnerTaskID,
			Role:        row.Role,
			Class:       row.EvidenceClass,
		})
	}
	for _, capability := range ctx.tasks.MandatoryCapabilities {
		summary.MandatoryCapabilityIDs = append(summary.MandatoryCapabilityIDs, capability.ID)
	}
	if len(summary.Issues) > 0 {
		summary.Verdict = "FAIL"
	} else {
		summary.Issues = []string{}
	}
	return summary
}

func (ctx *reconcileContext) actorLaneTaskIDs() []string {
	var ids []string
	for index := range ctx.graph.Tasks {
		task := &ctx.graph.Tasks[index]
		if strings.HasPrefix(task.Lane, actorTaskLanePrefix) {
			ids = append(ids, task.ID)
		}
	}
	return ids
}

// writeReconcileSummary writes deterministic JSON and refuses release report
// locations: the summary is not the V1-060 evidence envelope.
func writeReconcileSummary(root, path string, summary reconcileSummary) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(filepath.Join(absRoot, "reports"), absPath); err == nil &&
		rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("--out must not write under reports/")
	}
	raw, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func sortedUnique(values []string) ([]string, bool) {
	out := append([]string(nil), values...)
	sort.Strings(out)
	unique := true
	for index := 1; index < len(out); index++ {
		if out[index] == out[index-1] {
			unique = false
		}
	}
	return out, unique
}

func equalStrings(left, right []string) bool {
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
