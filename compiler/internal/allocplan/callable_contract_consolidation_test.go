package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestCallableContractConsolidationAllocationConsumesFact(t *testing.T) {
	contractDigest, err := semantics.FunctionContractDigest(
		"make_callback",
		semantics.FuncSig{
			Public:              true,
			ReturnType:          "i32",
			ReturnSlots:         1,
			ReturnRegionParam:   semantics.SummaryParamNone,
			ReturnResourceParam: semantics.SummaryParamNone,
		},
	)
	if err != nil {
		t.Fatalf("FunctionContractDigest: %v", err)
	}
	prog := &plir.Program{Funcs: []plir.Function{{
		Name:   "make_callback",
		Module: "app",
		Summary: &plir.FunctionSummary{
			ContractSchema: semantics.FunctionContractSchemaV3,
			ContractDigest: contractDigest,
			ReturnType:     "i32",
		},
		Values: []plir.Value{{
			ID:     "xs",
			Kind:   plir.ValueAllocIntent,
			Type:   "[]u8",
			Source: "callable-contract-test",
			Alloc: &plir.AllocIntent{
				ElementType:      "u8",
				ElementSize:      1,
				LengthExpr:       "4",
				LengthConstKnown: true,
				LengthConst:      4,
				Builtin:          "core.make_u8",
			},
			Provenance: plir.Provenance{Kind: plir.ProvenanceAllocation, Root: "xs"},
			Escape:     plir.EscapeNoEscape,
		}},
	}}}
	plan, err := buildPlanFromProgram(prog, Options{EnableStackLowering: true})
	if err != nil {
		t.Fatalf("buildPlanFromProgram: %v", err)
	}
	alloc := findAllocation(t, plan, "make_callback", "xs")
	if len(alloc.SourceFactIDs) == 0 {
		t.Fatalf("allocation did not consume memory facts: %+v", alloc)
	}
	if alloc.PlanDigest == "" {
		t.Fatalf("allocation PlanDigest is empty: %+v", alloc)
	}
}
