package buildreports

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestBuildAllocationCallGraphReportClassifiesAndSortsExactEdges(t *testing.T) {
	program := &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name: "main.frame",
			Instrs: []ir.IRInstr{
				{Kind: ir.IRCall, Name: "surface.present"},
				{Kind: ir.IRCall, Name: "main.layout"},
				{Kind: ir.IRCall, Name: "main.view"},
				{Kind: ir.IRCall, Name: "main.layout"},
			},
		},
		{Name: "main.view"},
		{Name: "main.layout"},
	}}
	report := BuildAllocationCallGraphReport(program, "linux-x64")
	if report.SchemaVersion != 1 || report.Kind != "allocation_call_graph" || report.Target != "linux-x64" {
		t.Fatalf("report envelope = %#v", report.ReportEnvelope)
	}
	want := []AllocationCallGraphFunction{
		{Function: "main.frame", InternalCalls: []string{"main.layout", "main.view"}, ExternalCalls: []string{"surface.present"}},
		{Function: "main.layout"},
		{Function: "main.view"},
	}
	if !reflect.DeepEqual(report.Functions, want) {
		t.Fatalf("call graph = %#v, want %#v", report.Functions, want)
	}
	if err := ValidateAllocationCallGraphReport(program, report); err != nil {
		t.Fatalf("ValidateAllocationCallGraphReport: %v", err)
	}
	report.Functions[0].InternalCalls = append(report.Functions[0].InternalCalls, "forged.edge")
	if err := ValidateAllocationCallGraphReport(program, report); err == nil {
		t.Fatal("forged allocation call edge was accepted")
	}
}
