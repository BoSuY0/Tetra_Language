package validation

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

func islandCollectionInstructionV12(kind ir.IRInstrKind) ir.IRInstr {
	return ir.IRInstr{
		Kind:                      kind,
		ArgSlots:                  1,
		CollectionStride:          24,
		CollectionSlotOffsets:     []uint32{0},
		CollectionValueOffsets:    []uint32{0},
		CollectionTokenOffsets:    []uint32{8},
		CollectionLiveOffsets:     []uint32{16},
		CollectionIslandLeavesV12: []bool{true},
	}
}

func islandCollectionLifetimeFunctionV12(includeTake bool) ir.IRFunc {
	put := islandCollectionInstructionV12(ir.IRCollectionPutV1)
	put.CollectionValueLocals = []int{3}
	put.CollectionTokenLocals = []int{0}
	put.CollectionPutEmptyOnly = true
	makeCollection := islandCollectionInstructionV12(ir.IRCollectionMakeV1)
	makeCollection.CollectionIslandLeavesV12 = nil
	take := islandCollectionInstructionV12(ir.IRCollectionTakeV1)
	take.CollectionTokenLocals = []int{4}
	instrs := []ir.IRInstr{
		{Kind: ir.IRConstI32, Imm: 64},
		{Kind: ir.IRIslandNew},
		{Kind: ir.IRStoreLocal, Local: 0},
		{Kind: ir.IRConstI32, Imm: 1},
		makeCollection,
		{Kind: ir.IRStoreLocal, Local: 2},
		{Kind: ir.IRStoreLocal, Local: 1},
		{Kind: ir.IRLoadLocal, Local: 1},
		{Kind: ir.IRLoadLocal, Local: 2},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRLoadLocal, Local: 0},
		{Kind: ir.IRStoreLocal, Local: 3},
		put,
	}
	if includeTake {
		instrs = append(instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
			take,
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 4},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 4},
			ir.IRInstr{Kind: ir.IRIslandFree},
		)
	}
	instrs = append(instrs,
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
		ir.IRInstr{Kind: ir.IRReturn},
	)
	return ir.IRFunc{Name: "collection", LocalSlots: 6, Instrs: instrs}
}

func validateIslandCollectionLifetimeFunctionV12(fn ir.IRFunc) error {
	return validateIslandCollectionLifetimeFunctionWithCallsV12(
		fn,
		islandCallLifetimesV2{},
	)
}

func validateIslandCollectionLifetimeFunctionWithCallsV12(
	fn ir.IRFunc,
	calls islandCallLifetimesV2,
) error {
	state := islandLifetimeState{locals: make([]string, fn.LocalSlots), freed: map[string]bool{}}
	for state.idx >= 0 && state.idx < len(fn.Instrs) {
		next, err := stepExplicitIslandLifetimeState(
			fn,
			state,
			nil,
			nil,
			nil,
			calls,
		)
		if err != nil {
			return err
		}
		if len(next) == 0 {
			return nil
		}
		if len(next) != 1 {
			return fmt.Errorf("test IR produced %d successor states", len(next))
		}
		state = next[0]
	}
	return nil
}

func TestIslandCollectionLifetimeValidationV12(t *testing.T) {
	if err := validateIslandCollectionLifetimeFunctionV12(
		islandCollectionLifetimeFunctionV12(true),
	); err != nil {
		t.Fatal(err)
	}

	withoutTake := islandCollectionLifetimeFunctionV12(false)
	if err := validateIslandCollectionLifetimeFunctionV12(withoutTake); err == nil ||
		!strings.Contains(err.Error(), "live Island collection authority") {
		t.Fatalf("missing take check = %v", err)
	}

	wrongValue := islandCollectionLifetimeFunctionV12(true)
	wrongValue.Instrs[12].CollectionValueLocals[0] = 5
	if err := validateIslandCollectionLifetimeFunctionV12(wrongValue); err == nil ||
		!strings.Contains(err.Error(), "invalid Island collection put authority") {
		t.Fatalf("wrong value-local check = %v", err)
	}

	missingFact := islandCollectionLifetimeFunctionV12(true)
	missingFact.Instrs[16].CollectionIslandLeavesV12 = nil
	if err := validateIslandCollectionLifetimeFunctionV12(missingFact); err == nil ||
		!strings.Contains(err.Error(), "live Island collection authority") {
		t.Fatalf("missing take fact check = %v", err)
	}
}

func TestIslandCollectionTakeRebindsAuthorityV12(t *testing.T) {
	calls := islandCallLifetimesV2{
		functions: map[string]ir.IRFunc{},
		plans:     map[string]allocplan.FunctionPlan{},
		guarded:   newIslandConditionalLifetimesV2(),
	}
	fn := islandCollectionLifetimeFunctionV12(true)
	fn.NativeIslandCapabilityV2 = true
	birth := conditionalIslandFixtureRefV2(
		calls, fn.Name, "source", "produce", "new", 1,
	)
	put := conditionalIslandFixtureRefV2(
		calls, fn.Name, "source", "transfer", "put", 2,
	)
	produce := conditionalIslandFixtureRefV2(
		calls, fn.Name, "taken", "produce", "take", 3,
	)
	drop := conditionalIslandFixtureRefV2(
		calls, fn.Name, "taken", "drop", "drop", 4,
	)
	fn.Instrs[1].Pos = frontend.Position{File: "conditional.tetra", Line: 1, Col: 1}
	fn.Instrs[1].ReleasePlan = birth
	fn.Instrs[12].Pos = frontend.Position{File: "conditional.tetra", Line: 2, Col: 1}
	fn.Instrs[12].ReleaseTransferPlan = put
	fn.Instrs[16].Pos = frontend.Position{File: "conditional.tetra", Line: 3, Col: 1}
	fn.Instrs[16].ReleaseProducePlan = produce
	fn.Instrs[19].Pos = frontend.Position{File: "conditional.tetra", Line: 4, Col: 1}
	fn.Instrs[19].ReleasePlan = drop
	if err := validateIslandCollectionLifetimeFunctionWithCallsV12(fn, calls); err != nil {
		t.Fatal(err)
	}

	fn.Instrs[16].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
	if err := validateIslandCollectionLifetimeFunctionWithCallsV12(fn, calls); err == nil ||
		!strings.Contains(err.Error(), "invalid Island drop authority") {
		t.Fatalf("missing take authority check = %v", err)
	}
}

func TestIslandCollectionPutRejectsLiveSliceV12(t *testing.T) {
	instr := islandCollectionInstructionV12(ir.IRCollectionPutV1)
	instr.CollectionValueLocals = []int{1}
	instr.CollectionTokenLocals = []int{0}
	instr.CollectionPutEmptyOnly = true
	tag := explicitIslandHandleTag("collection", 1)
	_, _, _, handled, err := stepIslandCollectionStateV12(
		ir.IRFunc{Name: "collection"},
		12,
		instr,
		[]string{
			islandCollectionIdentityTagV12("collection", 4),
			"",
			islandI32ConstTag(0),
		},
		[]string{tag, tag, explicitIslandSliceTag("view", tag)},
		map[string]string{},
		map[string]bool{},
		islandCallLifetimesV2{},
	)
	if !handled || err == nil || !strings.Contains(err.Error(), "has live slice") {
		t.Fatalf("live slice check = handled %v, error %v", handled, err)
	}
}
