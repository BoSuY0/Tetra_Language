package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

type reconcileFixture struct {
	t       *testing.T
	root    string
	dir     string
	tasks   map[string]any
	reports map[string]any
	graph   map[string]any
}

func reconcileRoot(t *testing.T) string {
	t.Helper()
	root := releasefixture.Root(t, "lineage", "actors")
	releasefixture.Copy(t, repoRoot(t), root,
		actorDefaultTaskRegistry, actorDefaultReportRegistry,
		"docs/contracts/actors/actor-capability-manifest.v1.json",
		"docs/architecture/actor_runtime_v1.md",
		"docs/architecture/actor_runtime_integrated_v1.md",
		"docs/architecture/actor_distribution_v1.md",
		"docs/architecture/actor_language_api_v1.md",
		"docs/architecture/actor_relations_supervision_v1.md",
		"docs/architecture/actor_wire_v1.md",
		"docs/architecture/actor_task_composite_layout_v1.md",
		"docs/architecture/surface_text_editing_v1.md",
		"docs/architecture/security_privacy_v1.md",
		"docs/contracts/security/privacy-token-abi.v1.json",
		"docs/contracts/security/privacy-purpose-registry.v1.json",
	)
	return root
}

func newReconcileFixture(t *testing.T) *reconcileFixture {
	t.Helper()
	root := reconcileRoot(t)
	return &reconcileFixture{
		t:       t,
		root:    root,
		dir:     t.TempDir(),
		tasks:   readJSONMap(t, filepath.Join(root, actorDefaultTaskRegistry)),
		reports: readJSONMap(t, filepath.Join(root, actorDefaultReportRegistry)),
	}
}

func readJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (fixture *reconcileFixture) write(name string, value any) string {
	fixture.t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		fixture.t.Fatal(err)
	}
	path := filepath.Join(fixture.dir, name)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		fixture.t.Fatal(err)
	}
	return path
}

func (fixture *reconcileFixture) run() reconcileSummary {
	fixture.t.Helper()
	options := reconcileOptions{
		Root: fixture.root,
		ManifestPath: filepath.Join(
			fixture.root,
			"docs/contracts/actors/actor-capability-manifest.v1.json",
		),
		TaskRegistryPath:   fixture.write("tasks.json", fixture.tasks),
		ReportRegistryPath: fixture.write("reports.json", fixture.reports),
	}
	if fixture.graph != nil {
		options.GraphPath = fixture.write("graph.json", fixture.graph)
	}
	summary, err := reconcileActorContracts(options)
	if err != nil {
		fixture.t.Fatalf("reconcile load: %v", err)
	}
	return summary
}

func (fixture *reconcileFixture) rows() []any {
	return fixture.reports["rows"].([]any)
}

func (fixture *reconcileFixture) row(index int) map[string]any {
	return fixture.rows()[index].(map[string]any)
}

func (fixture *reconcileFixture) setRows(rows []any) {
	fixture.reports["rows"] = rows
}

// renumber keeps index/id consecutive so a test isolates the row-set defect.
func (fixture *reconcileFixture) renumber() {
	for index := range fixture.rows() {
		row := fixture.row(index)
		row["index"] = index + 1
		row["id"] = "ACTOR-REPORT-" + twoDigits(index+1)
	}
}

func twoDigits(value int) string {
	return string([]byte{byte('0' + value/10), byte('0' + value%10)})
}

func (fixture *reconcileFixture) taskList() []any {
	return fixture.tasks["tasks"].([]any)
}

func requireReconcileIssue(t *testing.T, summary reconcileSummary, code, fragment string) {
	t.Helper()
	if summary.Verdict != "FAIL" {
		t.Fatalf("verdict = %s, want FAIL", summary.Verdict)
	}
	for _, issue := range summary.Issues {
		if strings.HasPrefix(issue, code+": ") && strings.Contains(issue, fragment) {
			return
		}
	}
	t.Fatalf("missing %s issue containing %q; issues:\n%s", code, fragment,
		strings.Join(summary.Issues, "\n"))
}

func TestReconcileAcceptsRepository(t *testing.T) {
	summary := newReconcileFixture(t).run()
	if summary.Verdict != "PASS" || len(summary.Issues) != 0 {
		t.Fatalf("verdict %s, issues:\n%s", summary.Verdict, strings.Join(summary.Issues, "\n"))
	}
	if len(summary.ExpectedReportRows) != 15 || summary.TerminalRowIndex != 9 {
		t.Fatalf("rows %d terminal %d", len(summary.ExpectedReportRows), summary.TerminalRowIndex)
	}
	if got := summary.ExpectedReportRows[8]; got != "reports/v1_0/actors/actor-terminal-proof.json" {
		t.Fatalf("row 9 = %s", got)
	}
	const pinned = "3f6406cb4cab115bcfee358b6d8170484fde0dae21578c331035ea166f733209"
	if summary.ExpectedOrderSHA256 != pinned || summary.GovernanceTaskID != "V1-060" {
		t.Fatalf("order %s governance %s", summary.ExpectedOrderSHA256, summary.GovernanceTaskID)
	}
	if len(summary.ActorLaneTaskIDs) != 45 || len(summary.MandatoryCapabilityIDs) != 14 {
		t.Fatalf("actor tasks %d capabilities %d", len(summary.ActorLaneTaskIDs),
			len(summary.MandatoryCapabilityIDs))
	}
}

func TestReconcileDefaultsFindNewestGraph(t *testing.T) {
	root := reconcileRoot(t)
	summary, err := reconcileActorContracts(reconcileOptions{
		Root:         root,
		ManifestPath: filepath.Join(root, "docs/contracts/actors/actor-capability-manifest.v1.json"),
	})
	if err != nil || summary.Verdict != "PASS" {
		t.Fatalf("err %v verdict %s issues %v", err, summary.Verdict, summary.Issues)
	}
	newest, err := newestRoadmapTaskGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range summary.Sources {
		if source.Label == "task_graph" && source.Locator != repositoryLocator(root, newest) {
			t.Fatalf("graph source %s, newest %s", source.Locator, newest)
		}
	}
}

func TestReconcileRejectsOmittedRow(t *testing.T) {
	fixture := newReconcileFixture(t)
	rows := fixture.rows()
	fixture.setRows(append(append([]any{}, rows[:4]...), rows[5:]...))
	fixture.renumber()
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconRowOmitted, "actor-runtime-integrated.json")
	requireReconcileIssue(t, summary, reconReportHeader, "exactly 15 rows")
}

func TestReconcileRejectsDuplicatedRow(t *testing.T) {
	fixture := newReconcileFixture(t)
	copyRow := map[string]any{}
	for key, value := range fixture.row(4) {
		copyRow[key] = value
	}
	fixture.rows()[5] = copyRow
	fixture.renumber()
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconRowDuplicated, "actor-runtime-integrated.json")
	requireReconcileIssue(t, summary, reconRowOmitted, "actor-scheduler-linux-x64.json")
}

func TestReconcileRejectsReorderedRows(t *testing.T) {
	fixture := newReconcileFixture(t)
	rows := fixture.rows()
	rows[1], rows[2] = rows[2], rows[1]
	fixture.renumber()
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconRowReordered, "graph-frozen order")
}

func TestReconcileRejectsSubstitutedRow(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.row(3)["locator"] = "reports/v1_0/actors/actor-mailbox-memory-v0.json"
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconRowSubstituted, "actor-mailbox-memory-v0.json")
	requireReconcileIssue(t, summary, reconRowOmitted, "actor-mailbox-memory.json")
}

func TestReconcileRejectsTerminalProofOutsideRowNine(t *testing.T) {
	fixture := newReconcileFixture(t)
	rows := fixture.rows()
	rows[8], rows[9] = rows[9], rows[8]
	fixture.renumber()
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconTerminalMisplaced, "is at row 10")
	requireReconcileIssue(t, summary, reconTerminalPromotable, "terminal row 9")
}

func TestReconcileRejectsPromotableTerminalProof(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.row(8)["role"] = "PRODUCT_CANDIDATE"
	fixture.row(8)["evidence_class"] = "PRODUCT_CANDIDATE"
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconTerminalPromotable, "terminal row 9")

	fixture = newReconcileFixture(t)
	fixture.reports["terminal_rule"].(map[string]any)["synthetic_full_mask_is_promotion_evidence"] =
		true
	requireReconcileIssue(t, fixture.run(), reconTerminalPromotable, "synthetic promotion false")
}

func TestReconcileRejectsDuplicateTaskID(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.tasks["tasks"] = append(fixture.taskList(), fixture.taskList()[3])
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconTaskDuplicate, "more than once")
}

func TestReconcileRejectsMissingTask(t *testing.T) {
	fixture := newReconcileFixture(t)
	tasks := fixture.taskList()
	missing := tasks[len(tasks)-1].(map[string]any)["id"].(string)
	fixture.tasks["tasks"] = tasks[:len(tasks)-1]
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconTaskMissing, missing)
	requireReconcileIssue(t, summary, reconTaskHeader, "task_count")
}

func TestReconcileRejectsMissingOwnerOrProducer(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.taskList()[1].(map[string]any)["owner_task_id"] = ""
	requireReconcileIssue(t, fixture.run(), reconTaskFieldMissing, "missing owner_task_id")

	fixture = newReconcileFixture(t)
	fixture.row(2)["producer_command_id"] = ""
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconTaskFieldMissing, "missing producer_command_id")
	requireReconcileIssue(t, summary, reconReportProducer, "task I/O producers")

	fixture = newReconcileFixture(t)
	fixture.row(2)["owner_task_id"] = ""
	requireReconcileIssue(t, fixture.run(), reconReportProducer, "is not a task registry task")
}

func TestReconcileRejectsFoundationOnlySubstitution(t *testing.T) {
	fixture := newReconcileFixture(t)
	capabilities := fixture.tasks["mandatory_capabilities"].([]any)
	capabilities[0].(map[string]any)["id"] = "actor_runtime_foundation_linux_x64"
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconCapabilitySubst, "actor_runtime_foundation_linux_x64")
	requireReconcileIssue(t, summary, reconCapability, "production_multithreaded_scheduler")
}

func TestReconcileRejectsFourteenRowProjection(t *testing.T) {
	fixture := newReconcileFixture(t)
	fixture.setRows(fixture.rows()[:14])
	fixture.reports["row_count"] = 14
	fixture.reports["compatibility"].(map[string]any)["fourteen_row_projection"] = true
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconReportHeader, "row_count 14 with 14 rows")
	requireReconcileIssue(t, summary, reconReportHeader, "fourteen-row projection")
	requireReconcileIssue(t, summary, reconRowOmitted, "surface-text-filesystem-app.json")
	requireReconcileIssue(t, summary, reconRowOrderDigest, "listed rows digest")
}

// The expected rows come from graph text: reordering the graph text alone makes
// the unchanged registry fail.
func TestReconcileDerivesRowsFromGraphText(t *testing.T) {
	fixture := newReconcileFixture(t)
	newest, err := newestRoadmapTaskGraph(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	fixture.graph = readJSONMap(t, newest)
	const first = "2:reports/v1_0/actors/actor-cluster-membership.json"
	const second = "3:reports/v1_0/actors/actor-distributed-runtime-v2.json"
	edited := false
	for _, entry := range fixture.graph["tasks"].([]any) {
		task := entry.(map[string]any)
		if task["id"] != "V1-060" {
			continue
		}
		steps := task["authored_task_detail"].(map[string]any)["implement"].([]any)
		for index, step := range steps {
			text := step.(string)
			if strings.Contains(text, first) && strings.Contains(text, second) {
				text = strings.Replace(text, first, "@@", 1)
				text = strings.Replace(text, second, "3:"+first[2:], 1)
				steps[index] = strings.Replace(text, "@@", "2:"+second[2:], 1)
				edited = true
			}
		}
	}
	if !edited {
		t.Fatal("graph V1-060 row text not found")
	}
	summary := fixture.run()
	requireReconcileIssue(t, summary, reconRowReordered, "graph-frozen order")
	requireReconcileIssue(t, summary, reconRowOrderDigest, "graph row order digests")
}

func TestReconcileRejectsUnparseableGraphText(t *testing.T) {
	fixture := newReconcileFixture(t)
	newest, err := newestRoadmapTaskGraph(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	fixture.graph = readJSONMap(t, newest)
	for _, entry := range fixture.graph["tasks"].([]any) {
		task := entry.(map[string]any)
		if task["id"] == "V1-060" {
			task["authored_task_detail"].(map[string]any)["implement"] = []any{"none"}
		}
	}
	requireReconcileIssue(t, fixture.run(), reconGraphAuthority, "does not name the report rows")
}

func TestReconcileSummaryRefusesReportsDirectory(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "reports", "v1_0", "summary.json")
	if err := writeReconcileSummary(root, target, reconcileSummary{}); err == nil {
		t.Fatal("summary under reports/ was accepted")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("summary file exists: %v", err)
	}
	allowed := filepath.Join(root, "summary.json")
	summary := newReconcileFixture(t).run()
	if err := writeReconcileSummary(root, allowed, summary); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(allowed)
	if err := writeReconcileSummary(root, allowed, summary); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(allowed)
	if string(first) != string(second) || !strings.HasSuffix(string(first), "}\n") {
		t.Fatal("summary JSON is not deterministic")
	}
}
