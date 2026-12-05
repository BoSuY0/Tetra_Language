package opt

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memoryfacts"
)

func TestManagerOmitsReportFactsAndStillValidates(t *testing.T) {
	program := func() *ir.IRProgram {
		return &ir.IRProgram{MainIndex: 0, MainName: "main", Funcs: []ir.IRFunc{{
			Name: "main", ReturnSlots: 1, Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 40}, {Kind: ir.IRConstI32, Imm: 2},
				{Kind: ir.IRAddI32}, {Kind: ir.IRReturn},
			},
		}}}
	}
	graph := memoryfacts.NewGraph("optimizer-reports")
	id, err := graph.AddFact(memoryfacts.Fact{
		ID: "main:loop:proof", FunctionID: "main", SiteID: "loop",
		SourceStage: memoryfacts.StagePLIR, Claim: memoryfacts.ClaimLenStable,
		ProvenanceClass: memoryfacts.ProvenanceSafeKnown, UnsafeClass: memoryfacts.UnsafeSafe,
		CostClass: memoryfacts.CostConservativeFallback,
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	invalidate := p17ContractTestPass("invalidate-proof")
	invalidate.Run = func(ctx *PassContext) error {
		ctx.InvalidateProof(id, "proof was invalidated")
		return nil
	}
	withReport, withoutReport := program(), program()
	full := Options{MemoryFacts: snapshot, OmitDumps: true}
	lean := full
	lean.OmitReports = true
	report, err := NewManager().RunWithOptions(withReport, full, BasicScalarPass(), invalidate)
	if err != nil {
		t.Fatal(err)
	}
	minimal, err := NewManager().RunWithOptions(withoutReport, lean, BasicScalarPass(), invalidate)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(withReport, withoutReport) || len(withoutReport.Funcs[0].Instrs) != 2 {
		t.Fatal("suppressing reports changed or skipped the scalar rewrite")
	}
	if len(report.Passes) != 2 || len(report.MemoryDelta.Add) == 0 ||
		len(minimal.Passes) != 0 || len(minimal.MemoryDelta.Add) != 0 ||
		!reflect.DeepEqual(report.MemoryDelta.Invalidate, minimal.MemoryDelta.Invalidate) ||
		len(minimal.MemoryDelta.Invalidate) != 1 {
		t.Fatal("suppressing reports removed a proof change or kept report facts")
	}
	broken := p17ContractTestPass("change-answer")
	broken.Run = func(ctx *PassContext) error {
		ctx.Program.Funcs[0].Instrs[0].Imm = 99
		return nil
	}
	if _, err := NewManager().RunWithOptions(program(), lean, broken); err == nil ||
		!strings.Contains(err.Error(), "translation validation failed") {
		t.Fatalf("invalid rewrite accepted without reports: %v", err)
	}
}
