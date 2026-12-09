package memoryfacts

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"tetra_language/compiler/runtime/runtimeabi"
)

func TestBuildReportFromGraphDeterministicProjection(t *testing.T) {
	graph := NewGraph("program")
	addReportFact(t, graph, "fact:z", "z", "site:z")
	addReportFact(t, graph, "fact:a", "a", "site:a")

	report := BuildReportFromGraph(graph)
	if err := ValidateReportProjection(graph, report); err != nil {
		t.Fatalf("ValidateReportProjection: %v", err)
	}
	if got, want := report.Rows[0].SourceFactID, FactID("fact:a"); got != want {
		t.Fatalf("first report row source_fact_id = %q, want %q", got, want)
	}
	if got, want := report.Rows[1].SourceFactID, FactID("fact:z"); got != want {
		t.Fatalf("second report row source_fact_id = %q, want %q", got, want)
	}

	reordered := NewGraph("program")
	addReportFact(t, reordered, "fact:a", "a", "site:a")
	addReportFact(t, reordered, "fact:z", "z", "site:z")
	reorderedReport := BuildReportFromGraph(reordered)
	if !reflect.DeepEqual(report, reorderedReport) {
		t.Fatalf(
			"report projection depends on insertion order:\n%#v\n%#v",
			report,
			reorderedReport,
		)
	}
}

func TestMemoryReportJSONMutationDoesNotMutateGraphOrSnapshot(t *testing.T) {
	graph := NewGraph("program")
	addReportFact(t, graph, "fact:a", "a", "site:a")
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatal(err)
	}

	raw, err := json.Marshal(BuildReportFromGraph(graph))
	if err != nil {
		t.Fatal(err)
	}
	var report Report
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	report.Rows[0].Claim = "mutated"
	report.Rows[0].SourceFactID = "fact:mutated"

	if fact, ok := graph.Fact("fact:a"); !ok || fact.Claim != ClaimOwned {
		t.Fatalf("graph fact changed after report mutation: %#v ok=%v", fact, ok)
	}
	if fact, ok := snapshot.Fact("fact:a"); !ok || fact.Claim != ClaimOwned {
		t.Fatalf("snapshot fact changed after report mutation: %#v ok=%v", fact, ok)
	}
	if err := ValidateReportProjection(graph, BuildReportFromGraph(graph)); err != nil {
		t.Fatalf("fresh report projection after mutation: %v", err)
	}
}

func addReportFact(
	t *testing.T,
	graph *Graph,
	id FactID,
	valueID string,
	siteID string,
) {
	t.Helper()
	if _, err := graph.AddFact(Fact{
		ID:              id,
		FunctionID:      "main",
		ValueID:         valueID,
		SiteID:          siteID,
		SourceStage:     StagePLIR,
		ProvenanceClass: ProvenanceSafeKnown,
		UnsafeClass:     UnsafeSafe,
		Claim:           ClaimOwned,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryReportV2ProjectsExactDomainBudgets(t *testing.T) {
	report := budgetReportV2Fixture(t)
	if err := ValidateReport(report); err != nil {
		t.Fatalf("ValidateReport: %v", err)
	}
	if got, want := report.SchemaVersion, ReportSchemaV2; got != want {
		t.Fatalf("schema_version = %q, want %q", got, want)
	}
	wantIDs := []string{"domain:island:zero", "domain:process", "domain:task:worker"}
	if len(report.DomainSummaries) != len(wantIDs) {
		t.Fatalf("domain_summaries = %+v, want ids %v", report.DomainSummaries, wantIDs)
	}
	for index, want := range wantIDs {
		if got := report.DomainSummaries[index].DomainID; got != want {
			t.Fatalf("domain_summaries[%d].domain_id = %q, want %q", index, got, want)
		}
	}
	if got, want := report.BudgetRollup.FiniteBudgetBytesSum,
		runtimeabi.MemoryTaskBudgetBytesV2; got != want {
		t.Fatalf("finite budget rollup = %d, want %d", got, want)
	}
	if got := report.BudgetRollup.UnlimitedDomainCount; got != 1 {
		t.Fatalf("unlimited domain count = %d, want 1", got)
	}
}

func TestMemoryReportV2CanonicalRoundTrip(t *testing.T) {
	report := budgetReportV2Fixture(t)
	raw, err := MarshalReportCanonical(report)
	if err != nil {
		t.Fatalf("MarshalReportCanonical: %v", err)
	}
	if !bytes.HasSuffix(raw, []byte{'\n'}) || bytes.Count(raw, []byte{'\n'}) != 1 {
		t.Fatalf("canonical report framing = %q", raw)
	}
	if !bytes.HasPrefix(raw, []byte(`{"budget_rollup":`)) {
		t.Fatalf("canonical top-level key order = %s", raw)
	}
	if err := ValidateReportJSON(raw); err != nil {
		t.Fatalf("ValidateReportJSON canonical report: %v", err)
	}

	indented, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	indented = append(indented, '\n')
	if err := ValidateReportJSON(indented); err == nil ||
		!strings.Contains(err.Error(), "canonical") {
		t.Fatalf("noncanonical report error = %v, want canonical rejection", err)
	}
}

func TestMemoryReportV2DoesNotSynthesizeMissingProducerBudget(t *testing.T) {
	graph := NewGraph("program")
	if _, err := graph.AddFact(Fact{
		ID: "fact:missing-budget", FunctionID: "main", SiteID: "site:missing-budget",
		SourceStage: StagePLIR, ProvenanceClass: ProvenanceSafeKnown,
		UnsafeClass: UnsafeSafe, Claim: ClaimOwned,
		DomainKind: DomainTask, DomainID: "domain:task:worker", DomainOwnerID: "worker",
	}); err != nil {
		t.Fatal(err)
	}
	report := BuildReportFromGraph(graph)
	if len(report.Rows) != 1 || report.Rows[0].BudgetBytes != nil ||
		report.Rows[0].BudgetMode != "" {
		t.Fatalf("missing producer budget was synthesized: %+v", report.Rows)
	}
	if err := ValidateReport(report); err == nil ||
		!strings.Contains(err.Error(), "requires budget") {
		t.Fatalf("ValidateReport error = %v, want missing budget rejection", err)
	}
}

func TestMemoryReportV2RequiresExactTopLevelArrays(t *testing.T) {
	report := budgetReportV2Fixture(t)
	report.Rows = nil
	if err := ValidateReport(report); err == nil ||
		!strings.Contains(err.Error(), "rows must be a present JSON array") {
		t.Fatalf("nil rows error = %v", err)
	}
	report = budgetReportV2Fixture(t)
	report.DomainSummaries = nil
	if err := ValidateReport(report); err == nil ||
		!strings.Contains(err.Error(), "domain_summaries must be a present JSON array") {
		t.Fatalf("nil domain_summaries error = %v", err)
	}
	empty := BuildReportFromGraph(nil)
	if empty.Rows == nil || empty.DomainSummaries == nil {
		t.Fatalf("empty report arrays are nil: %+v", empty)
	}
}

func TestMemoryReportV2RejectsClosedBudgetMutationCorpus(t *testing.T) {
	for _, test := range []struct {
		name string
		want string
		edit func(*Report)
	}{
		{
			name: "missing row budget",
			want: "requires budget_bytes",
			edit: func(report *Report) { report.Rows[2].BudgetBytes = nil },
		},
		{
			name: "budget without domain",
			want: "domain_id absent forbids budget",
			edit: func(report *Report) {
				report.Rows[0].DomainID = ""
				report.Rows[0].DomainKind = ""
				report.Rows[0].DomainOwnerID = ""
			},
		},
		{
			name: "process finite",
			want: "process budget",
			edit: func(report *Report) { report.Rows[1].BudgetMode = ReportBudgetFinite },
		},
		{
			name: "task unlimited",
			want: "nonprocess budget_mode",
			edit: func(report *Report) { report.Rows[2].BudgetMode = ReportBudgetUnlimited },
		},
		{
			name: "task wrong exact budget",
			want: "MemoryDomainSlotV2",
			edit: func(report *Report) { *report.Rows[2].BudgetBytes = 7 },
		},
		{
			name: "unknown domain kind",
			want: "unknown domain_kind",
			edit: func(report *Report) {
				report.Rows[2].DomainKind = DomainKind("mystery")
				report.Rows[2].DomainID = "domain:mystery:worker"
			},
		},
		{
			name: "domain owner mismatch",
			want: "domain_id and domain_owner_id mismatch",
			edit: func(report *Report) { report.Rows[2].DomainOwnerID = "other" },
		},
		{
			name: "finite zero non Island",
			want: "finite zero",
			edit: func(report *Report) { *report.Rows[2].BudgetBytes = 0 },
		},
		{
			name: "outside exact JSON range",
			want: "exact JSON integer range",
			edit: func(report *Report) { *report.Rows[2].BudgetBytes = reportMaxExactJSONInt + 1 },
		},
		{
			name: "summary drift",
			want: "domain_summaries",
			edit: func(report *Report) { report.DomainSummaries[0].RowCount++ },
		},
		{
			name: "rollup drift",
			want: "budget_rollup",
			edit: func(report *Report) { report.BudgetRollup.FiniteBudgetBytesSum++ },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := cloneReportV2(t, budgetReportV2Fixture(t))
			test.edit(&report)
			err := ValidateReport(report)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ValidateReport error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestMemoryReportV2RejectsNoncanonicalAndStaleJSONCorpus(t *testing.T) {
	report := budgetReportV2Fixture(t)
	raw, err := MarshalReportCanonical(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		raw  []byte
	}{
		{
			name: "stale v1 schema",
			raw:  bytes.Replace(raw, []byte(ReportSchemaV2), []byte("tetra.memory-report.v1"), 1),
		},
		{
			name: "duplicate key",
			raw:  bytes.Replace(raw, []byte(`{"budget_rollup":`), []byte(`{"budget_rollup":{},"budget_rollup":`), 1),
		},
		{
			name: "fraction",
			raw:  bytes.Replace(raw, []byte(`"finite_budget_bytes_sum":16777216`), []byte(`"finite_budget_bytes_sum":16777216.0`), 1),
		},
		{
			name: "exponent",
			raw:  bytes.Replace(raw, []byte(`"finite_budget_bytes_sum":16777216`), []byte(`"finite_budget_bytes_sum":1.6777216e7`), 1),
		},
		{
			name: "negative",
			raw:  bytes.Replace(raw, []byte(`"finite_budget_bytes_sum":16777216`), []byte(`"finite_budget_bytes_sum":-1`), 1),
		},
		{
			name: "overflow",
			raw:  bytes.Replace(raw, []byte(`"finite_budget_bytes_sum":16777216`), []byte(`"finite_budget_bytes_sum":18446744073709551616`), 1),
		},
		{
			name: "unknown field",
			raw:  bytes.Replace(raw, []byte(`{"budget_rollup":`), []byte(`{"added":true,"budget_rollup":`), 1),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateReportJSON(test.raw); err == nil {
				t.Fatal("ValidateReportJSON accepted forbidden report")
			}
		})
	}
}

func budgetReportV2Fixture(t *testing.T) Report {
	t.Helper()
	graph := NewGraph("program")
	for _, fact := range []Fact{
		{
			ID: "fact:island", FunctionID: "main", SiteID: "site:island",
			SourceStage: StagePLIR, ProvenanceClass: ProvenanceSafeKnown,
			UnsafeClass: UnsafeSafe, Claim: ClaimOwned,
			DomainKind: DomainIsland, DomainID: "domain:island:zero",
			DomainOwnerID: "zero", IslandID: "island:zero", Epoch: 1, BaseID: "base:zero",
			BudgetMode: ReportBudgetFinite, BudgetBytes: reportV2Uint64(0),
		},
		{
			ID: "fact:process", FunctionID: "main", SiteID: "site:process",
			SourceStage: StagePLIR, ProvenanceClass: ProvenanceSafeKnown,
			UnsafeClass: UnsafeSafe, Claim: ClaimOwned,
			DomainKind: DomainProcess, DomainID: "domain:process", DomainOwnerID: "current",
			BudgetMode: ReportBudgetUnlimited, BudgetBytes: reportV2Uint64(0),
		},
		{
			ID: "fact:task", FunctionID: "main", SiteID: "site:task",
			SourceStage: StagePLIR, ProvenanceClass: ProvenanceSafeKnown,
			UnsafeClass: UnsafeSafe, Claim: ClaimOwned,
			DomainKind: DomainTask, DomainID: "domain:task:worker", DomainOwnerID: "worker",
			BudgetMode:  ReportBudgetFinite,
			BudgetBytes: reportV2Uint64(runtimeabi.MemoryTaskBudgetBytesV2),
		},
	} {
		if _, err := graph.AddFact(fact); err != nil {
			t.Fatalf("AddFact(%s): %v", fact.ID, err)
		}
	}
	return BuildReportFromGraph(graph)
}

func reportV2Uint64(value uint64) *uint64 {
	return &value
}

func cloneReportV2(t *testing.T, report Report) Report {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var cloned Report
	if err := json.Unmarshal(raw, &cloned); err != nil {
		t.Fatal(err)
	}
	return cloned
}
