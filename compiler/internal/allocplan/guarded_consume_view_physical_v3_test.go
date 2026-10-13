package allocplan

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

// This synthetic fixture tests row copying and retention only. It does not
// establish the source-to-physical CFG proof needed to mint a production row.
func guardedConsumeViewRetentionFixtureV3(t *testing.T) (*Plan, *ir.IRProgram) {
	t.Helper()
	sources, err := guardedConsumeViewCFGRowsV3(guardedViewCFGPlanProgramV3(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 {
		t.Fatalf("source rows=%d, want 1", len(sources))
	}
	source := sources[0]
	fn := ir.IRFunc{
		Name: source.Source.Function, LocalSlots: 32, SourceValueBaseLocal: 2,
		ParamScalarKinds: []ir.IRScalarKindV1{ir.IRScalarI32V1},
		LocalScalarKinds: make([]ir.IRScalarKindV1, 32),
		OwnedParams: []ir.IROwnedParam{{
			Local: 3, GuardedRootLocal: 2, GuardedRootDescriptor: "checked-root",
			Guards: []ir.IRIslandResultGuardV2{{Slot: 4, Kind: "optional_present"}},
		}},
		RequiresMemDomain: true, MemoryDomainLocal: 30, AllocatorAuthorityLocal: 31,
		ContractDigest: "contract", CallABIDigest: "call", LogicalCallABIDigest: "logical",
	}
	fn.LocalScalarKinds[30], fn.LocalScalarKinds[31] = ir.IRScalarI64V1, ir.IRScalarI64V1
	row := GuardedConsumeViewPhysicalV3{
		Schema:       GuardedConsumeViewPhysicalSchemaV3,
		SourceDigest: source.Digest, Module: source.Source.Module,
		Function: source.Source.Function, RootDescriptor: "checked-root",
		RootBase: 2, RootSlots: 5,
		RootScalarKinds:       append([]ir.IRScalarKindV1(nil), fn.LocalScalarKinds[2:7]...),
		ParamScalarKinds:      append([]ir.IRScalarKindV1(nil), fn.ParamScalarKinds...),
		SourceValueBaseLocal:  fn.SourceValueBaseLocal,
		OwnedParams:           append([]ir.IROwnedParam(nil), fn.OwnedParams...),
		IslandCapabilityLocal: 3, PatternOwnerLocal: 9,
		RequiresMemDomain:       fn.RequiresMemDomain,
		MemoryDomainLocal:       fn.MemoryDomainLocal,
		AllocatorAuthorityLocal: fn.AllocatorAuthorityLocal,
		ContractDigest:          fn.ContractDigest, CallABIDigest: fn.CallABIDigest,
		LogicalCallABIDigest: fn.LogicalCallABIDigest,
		HiddenScalarKinds:    [2]ir.IRScalarKindV1{ir.IRScalarI64V1, ir.IRScalarI64V1},
		Entry: GuardedConsumeViewPhysicalEntryV3{
			OptionalGuardOperation: source.Source.PatternAlias.OptionalGuardOperation,
			CaseTestOperation:      source.Source.PatternAlias.CaseTestOperation,
			PresentLoadIndex:       0, PresentBranchIndex: 1,
			TagLoadIndex: 2, HeldBranchIndex: 3, OwnerLoadIndex: 4,
			OwnerStoreIndex: 5,
		},
	}
	for index, origin := range source.Source.Views {
		fn.Instrs = append(fn.Instrs, ir.IRInstr{
			Kind: ir.IRIslandMakeSliceU8, Name: origin.Name,
			Pos: guardedConsumeViewTestPosV3(t, origin.Source),
		})
		row.Views = append(row.Views, GuardedConsumeViewPhysicalOriginV3{
			Name: origin.Name, SourceOperation: origin.Operation,
			Source: origin.Source, AllocationID: origin.Name, MakeIndex: index,
			ViewBase: 12 + index*2, TokenLocal: 20 + index,
			LengthStoreIndex: index, PointerStoreIndex: index,
			TokenStoreIndex: index,
		})
	}
	for index, origin := range source.Source.Terminals {
		row.Terminals = append(row.Terminals, GuardedConsumeViewPhysicalTerminalV3{
			SourceOperation: origin.Operation, SourceBlock: origin.Block,
			Source: origin.Source, Kind: origin.Kind, ReturnIndex: index,
			IslandDropIndex: index, IslandFreeIndex: index,
			ViewClearStores: [][3]int{{index, index, index}, {index, index, index}},
			CleanupBindings: append([]string(nil), origin.CleanupBindings...),
			LiveViewSets:    [][]string{append([]string(nil), origin.LiveViewSets[0]...)},
		})
	}
	row.PreOptFunctionDigest, err = GuardedConsumeViewIRFuncDigestV3(fn)
	if err != nil {
		t.Fatal(err)
	}
	row, err = FinalizeGuardedConsumeViewPhysicalV3(row)
	if err != nil {
		t.Fatal(err)
	}
	return &Plan{
		GuardedConsumeViewCFGV3:      sources,
		GuardedConsumeViewPhysicalV3: []GuardedConsumeViewPhysicalV3{row},
	}, &ir.IRProgram{Funcs: []ir.IRFunc{fn}}
}

func guardedConsumeViewTestPosV3(t *testing.T, source string) frontend.Position {
	t.Helper()
	parts := strings.Split(source, ":")
	if len(parts) != 3 {
		t.Fatalf("unexpected test source %q", source)
	}
	line, lineErr := strconv.Atoi(parts[1])
	col, colErr := strconv.Atoi(parts[2])
	if lineErr != nil || colErr != nil {
		t.Fatalf("unexpected test source %q", source)
	}
	return frontend.Position{File: parts[0], Line: line, Col: col}
}

func TestGuardedConsumeViewPhysicalRetentionV3(t *testing.T) {
	plan, program := guardedConsumeViewRetentionFixtureV3(t)
	if plan.GuardedConsumeViewPhysicalV3[0].Module != "" {
		t.Fatal("default main-module identity unexpectedly changed")
	}
	if err := VerifyGuardedConsumeViewPhysicalRowsV3(plan); err != nil {
		t.Fatal(err)
	}
	if err := VerifyGuardedConsumeViewWholeFuncV3(plan, program); err != nil {
		t.Fatal(err)
	}
	cloned := ClonePlan(plan)
	cloned.GuardedConsumeViewPhysicalV3[0].OwnedParams[0].Guards[0].Slot++
	cloned.GuardedConsumeViewPhysicalV3[0].Terminals[0].LiveViewSets[0][0] = "forged"
	cloned.GuardedConsumeViewPhysicalV3[0].Terminals[0].ViewClearStores[0][0]++
	if plan.GuardedConsumeViewPhysicalV3[0].OwnedParams[0].Guards[0].Slot ==
		cloned.GuardedConsumeViewPhysicalV3[0].OwnedParams[0].Guards[0].Slot ||
		plan.GuardedConsumeViewPhysicalV3[0].Terminals[0].LiveViewSets[0][0] == "forged" ||
		plan.GuardedConsumeViewPhysicalV3[0].Terminals[0].ViewClearStores[0][0] ==
			cloned.GuardedConsumeViewPhysicalV3[0].Terminals[0].ViewClearStores[0][0] {
		t.Fatal("physical row clone aliases nested proof fields")
	}
	if err := VerifyGuardedConsumeViewPhysicalRowsV3(cloned); err == nil {
		t.Fatal("changed nested physical row retained its digest")
	}
	program.Funcs[0].OwnedParams[0].Guards[0].Slot++
	if err := VerifyGuardedConsumeViewWholeFuncV3(plan, program); err == nil {
		t.Fatal("changed owned parameter survived whole-function retention")
	}
}

func TestGuardedConsumeViewPhysicalInventoryAndNoRowV3(t *testing.T) {
	plan, program := guardedConsumeViewRetentionFixtureV3(t)
	plan.GuardedConsumeViewPhysicalV3 = nil
	if err := VerifyGuardedConsumeViewPhysicalRowsV3(plan); err == nil {
		t.Fatal("missing lower-only row passed")
	}
	plan, program = guardedConsumeViewRetentionFixtureV3(t)
	plan.GuardedConsumeViewPhysicalV3 = append(plan.GuardedConsumeViewPhysicalV3,
		CloneGuardedConsumeViewPhysicalV3(plan.GuardedConsumeViewPhysicalV3[0]))
	if err := VerifyGuardedConsumeViewWholeFuncV3(plan, program); err == nil {
		t.Fatal("duplicate lower-only row passed")
	}
	data, err := json.Marshal(&Plan{})
	if err != nil {
		t.Fatal(err)
	}
	if containsGuardedViewKeyV3(data, "guarded_consume_view_physical_v3") {
		t.Fatal("empty Plan changed its optional physical-row wire")
	}
}
