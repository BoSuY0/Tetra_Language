package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestMemoryReportV2ValidatorAcceptsCanonicalDomainProjection(t *testing.T) {
	report := commandReportV2Fixture(t)
	raw, err := memoryfacts.MarshalReportCanonical(report)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "memory-report.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateMemoryReport(path); err != nil {
		t.Fatalf("validateMemoryReport: %v", err)
	}
}

func TestMemoryReportV2ValidatorRejectsClosedWireMutationCorpus(t *testing.T) {
	base := commandReportV2Fixture(t)
	for _, test := range []struct {
		name string
		want string
		edit func(*memoryfacts.Report)
	}{
		{
			name: "stale schema",
			want: "schema_version",
			edit: func(report *memoryfacts.Report) { report.SchemaVersion = "tetra.memory-report.v1" },
		},
		{
			name: "missing budget",
			want: "requires budget_bytes",
			edit: func(report *memoryfacts.Report) { report.Rows[0].BudgetBytes = nil },
		},
		{
			name: "mode mismatch",
			want: "nonprocess budget_mode",
			edit: func(report *memoryfacts.Report) { report.Rows[0].BudgetMode = memoryfacts.ReportBudgetUnlimited },
		},
		{
			name: "finite zero non Island",
			want: "finite zero",
			edit: func(report *memoryfacts.Report) { *report.Rows[0].BudgetBytes = 0 },
		},
		{
			name: "outside exact JSON range",
			want: "exact JSON integer range",
			edit: func(report *memoryfacts.Report) { *report.Rows[0].BudgetBytes = 1 << 53 },
		},
		{
			name: "summary drift",
			want: "domain_summaries",
			edit: func(report *memoryfacts.Report) { report.DomainSummaries[0].RowCount++ },
		},
		{
			name: "rollup drift",
			want: "budget_rollup",
			edit: func(report *memoryfacts.Report) { report.BudgetRollup.FiniteBudgetBytesSum++ },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := cloneCommandReportV2(t, base)
			test.edit(&report)
			raw := marshalUncheckedCanonicalReportV2(t, report)
			path := filepath.Join(t.TempDir(), "memory-report.json")
			if err := os.WriteFile(path, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("validateMemoryReport error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestMemoryReportV2ValidatorRejectsNoncanonicalJSON(t *testing.T) {
	report := commandReportV2Fixture(t)
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	path := filepath.Join(t.TempDir(), "memory-report.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	err = validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "canonical") {
		t.Fatalf("validateMemoryReport error = %v, want canonical rejection", err)
	}
}

func commandReportV2Fixture(t *testing.T) memoryfacts.Report {
	t.Helper()
	graph := memoryfacts.NewGraph("program")
	if _, err := graph.AddFact(memoryfacts.Fact{
		ID: "fact:task", FunctionID: "main", SiteID: "site:task",
		SourceStage:     memoryfacts.StagePLIR,
		ProvenanceClass: memoryfacts.ProvenanceSafeKnown,
		UnsafeClass:     memoryfacts.UnsafeSafe,
		Claim:           memoryfacts.ClaimOwned,
		DomainKind:      memoryfacts.DomainTask,
		DomainID:        "domain:task:worker", DomainOwnerID: "worker",
		BudgetMode:  memoryfacts.ReportBudgetFinite,
		BudgetBytes: commandReportV2Uint64(runtimeabi.MemoryTaskBudgetBytesV2),
	}); err != nil {
		t.Fatal(err)
	}
	report := memoryfacts.BuildReportFromGraph(graph)
	if got := *report.Rows[0].BudgetBytes; got != runtimeabi.MemoryTaskBudgetBytesV2 {
		t.Fatalf("task budget = %d, want %d", got, runtimeabi.MemoryTaskBudgetBytesV2)
	}
	return report
}

func commandReportV2Uint64(value uint64) *uint64 {
	return &value
}

func cloneCommandReportV2(t *testing.T, report memoryfacts.Report) memoryfacts.Report {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var cloned memoryfacts.Report
	if err := json.Unmarshal(raw, &cloned); err != nil {
		t.Fatal(err)
	}
	return cloned
}

func marshalUncheckedCanonicalReportV2(t *testing.T, report memoryfacts.Report) []byte {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var generic any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&generic); err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(generic)
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}
