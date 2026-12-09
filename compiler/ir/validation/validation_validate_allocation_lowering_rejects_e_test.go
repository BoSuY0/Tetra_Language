package validation

import (
	"strings"
	"testing"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/model"
)

func TestValidateAllocationLoweringRejectsExplicitIslandResetWhileSliceLive(
	t *testing.T,
) {
	plan := explicitIslandValidationPlan("bad")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:       "bad",
		LocalSlots: 3,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 64},
			{Kind: ir.IRIslandNew},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRIslandMakeSliceI32, Name: "xs"},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRIslandReset},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRIslandFree},
			{Kind: ir.IRReturn},
		},
	}}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil || !strings.Contains(err.Error(), "reset while live slice") {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want reset while live slice rejection",
			err,
		)
	}
}

func TestValidateAllocationLoweringAcceptsExplicitIslandResetAfterSliceLocalCleared(
	t *testing.T,
) {
	plan := explicitIslandValidationPlan("main")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:       "main",
		LocalSlots: 3,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 64},
			{Kind: ir.IRIslandNew},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRIslandMakeSliceI32, Name: "xs"},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRIslandReset},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRIslandFree},
			{Kind: ir.IRReturn},
		},
	}}}
	if err := ValidateAllocationLowering(plan, prog); err != nil {
		t.Fatalf("ValidateAllocationLowering: %v", err)
	}
}

func TestValidateAllocationLoweringRejectsExplicitIslandUnknownCallReturnedHandle(
	t *testing.T,
) {
	plan := explicitIslandValidationPlan("bad")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:       "bad",
		LocalSlots: 2,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 64},
			{Kind: ir.IRIslandNew},
			{
				Kind:     ir.IRCall,
				Name:     "__unknown_island_identity",
				ArgSlots: 1,
				RetSlots: 1,
			},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRIslandMakeSliceI32, Name: "xs"},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRReturn},
		},
	}}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil || !strings.Contains(err.Error(), "no active island handle operand") {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want unknown-call conservative handle rejection",
			err,
		)
	}
}

func TestValidateAllocationLoweringRejectsReturnedExplicitIslandAllocationThroughCallSummary(
	t *testing.T,
) {
	plan := explicitIslandValidationPlan("bad")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{
		{
			Name:        "identity_slice",
			ParamSlots:  2,
			LocalSlots:  2,
			ReturnSlots: 2,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "bad",
			LocalSlots:  3,
			ReturnSlots: 2,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 64},
				{Kind: ir.IRIslandNew},
				{Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRConstI32, Imm: 4},
				{Kind: ir.IRIslandMakeSliceI32, Name: "xs"},
				{Kind: ir.IRStoreLocal, Local: 2},
				{Kind: ir.IRStoreLocal, Local: 1},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRLoadLocal, Local: 2},
				{Kind: ir.IRCall, Name: "identity_slice", ArgSlots: 2, RetSlots: 2},
				{Kind: ir.IRReturn},
			},
		},
	}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil || !strings.Contains(err.Error(), "escapes via return") {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want call-summary return escape rejection",
			err,
		)
	}
}

func explicitIslandValidationPlan(functionName string) *allocplan.Plan {
	return &allocplan.Plan{Functions: []allocplan.FunctionPlan{{
		Name: functionName,
		Allocations: []allocplan.Allocation{{
			ID:                    "xs",
			SiteID:                "allocsite:" + functionName + ":xs:line_1_1",
			ValueID:               "alloc_intent:xs",
			Builtin:               "core.island_make_i32",
			ElementType:           "i32",
			ElementSize:           4,
			LengthExpr:            "4",
			LengthStatus:          allocplan.LengthStatusNormal,
			ZeroGuardStatus:       "valid_empty_no_metadata_access",
			NegativeGuardStatus:   "reject_before_metadata_access",
			OverflowGuardStatus:   "reject_before_metadata_access",
			ByteSize:              16,
			Escape:                allocplan.EscapeNoEscape,
			Storage:               allocplan.StorageExplicitIsland,
			PlannedStorage:        allocplan.StorageExplicitIsland,
			ActualLoweringStorage: allocplan.StorageExplicitIsland,
			ValidationStatus:      "validated_explicit_island_scope",
			LoweringStatus:        "explicit_island_lowering",
			RegionID:              "island:isl",
			Lifetime:              "island:isl:scope",
			ProofIDs: explicitIslandStorageProofIDs(
				functionName,
				"alloc_intent:xs",
			),
			Reason: "test",
		}},
	}}}
}

func explicitIslandStorageProofIDs(functionName string, valueID string) []string {
	return []string{"proof:storage:" + functionName + ":" + valueID}
}

func TestValidateAllocationLoweringRejectsMissingFunctionTempRegionIR(t *testing.T) {
	plan := functionTempRegionValidationPlan("bad")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:       "bad",
		LocalSlots: 2,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRMakeSliceU8},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRReturn},
		},
	}}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil ||
		!strings.Contains(err.Error(), "no matching IR function-temp region slice") {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want missing function-temp region IR rejection",
			err,
		)
	}
}

func TestValidateAllocationLoweringRejectsReturnedFunctionTempRegionAllocation(
	t *testing.T,
) {
	plan := functionTempRegionValidationPlan("bad")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "bad",
		LocalSlots:  2,
		ReturnSlots: 2,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRRegionEnter},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRRegionMakeSliceU8, Name: "copied"},
			{Kind: ir.IRReturn},
		},
	}}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil || !strings.Contains(err.Error(), "escapes via return") {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want returned region allocation rejection",
			err,
		)
	}
}

func TestValidateAllocationLoweringRejectsFunctionTempRegionResetThatDoesNotDominateBranchReturn(
	t *testing.T,
) {
	plan := functionTempRegionValidationPlan("branchy")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "branchy",
		LocalSlots:  4,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRRegionEnter},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRRegionMakeSliceU8, Name: "copied"},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRRegionReset},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil ||
		!strings.Contains(
			err.Error(),
			"function-temp region reset does not dominate return",
		) {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want branch reset-dominance rejection",
			err,
		)
	}
}

func TestValidateAllocationLoweringRejectsFunctionTempRegionMakeWithoutEnter(
	t *testing.T,
) {
	plan := functionTempRegionValidationPlan("no_enter")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "no_enter",
		LocalSlots:  4,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRRegionMakeSliceU8, Name: "copied"},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRRegionReset},
			{Kind: ir.IRReturn},
		},
	}}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil ||
		!strings.Contains(
			err.Error(),
			"function-temp region enter does not dominate make",
		) {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want missing region-enter rejection",
			err,
		)
	}
}

func TestValidateAllocationLoweringRejectsFunctionTempRegionLoopExitWithoutReset(
	t *testing.T,
) {
	plan := functionTempRegionValidationPlan("loop_exit")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "loop_exit",
		LocalSlots:  4,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRRegionEnter},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRRegionMakeSliceU8, Name: "copied"},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}}}
	err := ValidateAllocationLowering(plan, prog)
	if err == nil ||
		!strings.Contains(
			err.Error(),
			"function-temp region reset does not dominate return",
		) {
		t.Fatalf(
			"ValidateAllocationLowering error = %v, want loop-exit reset-dominance rejection",
			err,
		)
	}
}

func TestValidateAllocationLoweringAcceptsFunctionTempRegionResetAfterLoopExit(
	t *testing.T,
) {
	plan := functionTempRegionValidationPlan("loop_exit")
	prog := &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name:        "loop_exit",
		LocalSlots:  4,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRRegionEnter},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRRegionMakeSliceU8, Name: "copied"},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRRegionReset},
			{Kind: ir.IRReturn},
		},
	}}}
	if err := ValidateAllocationLowering(plan, prog); err != nil {
		t.Fatalf("ValidateAllocationLowering: %v", err)
	}
}
