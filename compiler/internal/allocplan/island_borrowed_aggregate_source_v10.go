package allocplan

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/semantics"
)

// The private authority retains the independently derived source and CallABI.
// A report, JSON round trip or coordinate mutation cannot mint an input seed.
type IslandBorrowedParamSourceV10 struct {
	Function, AllocationID, ContractDigest, CallABIDigest, LogicalCallABIDigest string
	ParamSlot, ParamSlots, SourceBase                                           int

	Source semantics.IslandBorrowedAggregateSourceV10

	authority *islandBorrowedParamAuthorityV10
}

type islandBorrowedParamAuthorityV10 struct {
	expected IslandBorrowedParamSourceV10
}

func BindIslandBorrowedParamSourcesV10(plan *Plan, checked *semantics.CheckedProgram) error {
	if plan == nil || checked == nil {
		return fmt.Errorf("borrowed Island source: missing checked program or plan")
	}
	if err := VerifyIslandBorrowedParamSourcesV10(plan); err != nil {
		return err
	}
	var rows []IslandBorrowedParamSourceV10
	for _, fn := range checked.Funcs {
		sig, found := checked.FuncSigs[fn.Name]
		if !found {
			continue
		}
		source, proved := semantics.CheckedIslandBorrowedAggregateSourceV10(fn, sig, checked.Types)
		if !proved {
			continue
		}
		contract, err := semantics.ProjectFunctionContractV1(fn.Name, sig)
		if err != nil {
			return fmt.Errorf("borrowed Island source: %w", err)
		}
		abi, err := physicalabi.DeriveLinuxX64FunctionV3WithOwnerTokenMode(fn.Name, sig,
			checked.Types, checked.ReleaseDescriptors, true)
		if err != nil || abi == nil || abi.SRetFrame != nil || !abi.RequiresMemDomain ||
			abi.ResultSlotCount != 2 || abi.SourceValueBaseSlot+fn.ParamSlots != abi.PhysicalParamSlots {
			return fmt.Errorf("borrowed Island source: %s lacks an exact value-only CallABI", fn.Name)
		}
		matches := 0
		for _, planned := range plan.Functions {
			if planned.Name != fn.Name {
				continue
			}
			for _, allocation := range planned.Allocations {
				if allocation.Source != source.Source || allocation.Builtin != source.Builtin {
					continue
				}
				if allocation.Storage != StorageExplicitIsland || allocation.ValueID == "" ||
					allocation.RegionID != "island:"+source.Operand ||
					allocation.ExplicitIslandHandleParamSlotKnown {
					return fmt.Errorf("borrowed Island source: %s allocation ancestry differs", fn.Name)
				}
				matches++
				row := IslandBorrowedParamSourceV10{
					Function: fn.Name, AllocationID: allocation.ID, Source: source,
					ContractDigest: contract.Digest, CallABIDigest: abi.Digest,
					LogicalCallABIDigest: abi.LogicalDigest, SourceBase: abi.SourceValueBaseSlot,
					ParamSlot:  abi.SourceValueBaseSlot + source.FieldOffset,
					ParamSlots: abi.PhysicalParamSlots,
				}
				row.authority = &islandBorrowedParamAuthorityV10{expected: row}
				rows = append(rows, row)
			}
		}
		if matches != 1 {
			return fmt.Errorf("borrowed Island source: %s has %d matching allocations", fn.Name, matches)
		}
	}
	plan.IslandBorrowedParamsV10 = rows
	return VerifyIslandBorrowedParamSourcesV10(plan)
}

func VerifyIslandBorrowedParamSourcesV10(plan *Plan) error {
	if plan == nil {
		return fmt.Errorf("borrowed Island source: missing plan")
	}
	seen := map[string]bool{}
	for _, row := range plan.IslandBorrowedParamsV10 {
		key := row.Function + "\x00" + row.AllocationID
		actual := row
		actual.authority = nil
		if row.authority == nil || seen[key] || !reflect.DeepEqual(actual, row.authority.expected) {
			return fmt.Errorf("borrowed Island source: altered or unauthenticated source row")
		}
		seen[key] = true
		matches := 0
		for _, fn := range plan.Functions {
			for _, allocation := range fn.Allocations {
				if fn.Name == row.Function && allocation.ID == row.AllocationID &&
					allocation.Source == row.Source.Source && allocation.Builtin == row.Source.Builtin &&
					allocation.RegionID == "island:"+row.Source.Operand &&
					allocation.Storage == StorageExplicitIsland &&
					!allocation.ExplicitIslandHandleParamSlotKnown {
					matches++
				}
			}
		}
		if matches != 1 {
			return fmt.Errorf("borrowed Island source: source row lost its exact allocation")
		}
	}
	return nil
}

func IslandBorrowedParamSlotV10(plan *Plan, fn ir.IRFunc, allocation string) (int, bool, error) {
	if err := VerifyIslandBorrowedParamSourcesV10(plan); err != nil {
		return 0, false, err
	}
	for _, row := range plan.IslandBorrowedParamsV10 {
		if row.Function != fn.Name || row.AllocationID != allocation {
			continue
		}
		if !fn.ExplicitMemoryRuntimeV2 || !fn.NativeIslandCapabilityV2 ||
			!fn.RequiresContractDigest || fn.ContractDigest != row.ContractDigest ||
			!fn.RequiresCallABIDigest || fn.CallABIDigest != row.CallABIDigest ||
			fn.LogicalCallABIDigest != row.LogicalCallABIDigest || !fn.RequiresMemDomain ||
			fn.MemoryDomainLocal != 0 || fn.AllocatorAuthorityLocal != 1 ||
			fn.SourceValueBaseLocal != row.SourceBase || fn.ParamSlots != row.ParamSlots ||
			row.ParamSlot < row.SourceBase || row.ParamSlot >= fn.ParamSlots ||
			row.ParamSlot >= len(fn.ParamScalarKinds) ||
			fn.ParamScalarKinds[row.ParamSlot] != ir.IRScalarI32V1 {
			return 0, false, fmt.Errorf("borrowed Island source: %s physical parameter differs", fn.Name)
		}
		for _, param := range fn.OwnedParams {
			if param.Local == row.ParamSlot {
				return 0, false, fmt.Errorf("borrowed Island source: parameter acquired release authority")
			}
		}
		if err := verifyBorrowedIslandBodyV10(row, fn); err != nil {
			return 0, false, err
		}
		return row.ParamSlot, true, nil
	}
	return 0, false, nil
}

// Repeat the complete linear borrow body. A source row never authorizes an
// inserted drop, reset, call, parameter store, alternate exit or forged view.
func verifyBorrowedIslandBodyV10(row IslandBorrowedParamSourceV10, fn ir.IRFunc) error {
	fail := func() error {
		return fmt.Errorf("borrowed Island source: %s physical allocation-return body differs", fn.Name)
	}
	if fn.Policy.HasBudget || fn.Policy.HasConsent || fn.ReturnSlots != 2 ||
		fn.LocalSlots < fn.ParamSlots || len(fn.Instrs) == 0 {
		return fail()
	}
	type value struct {
		kind string
		imm  int32
	}
	locals := make([]value, fn.LocalSlots)
	locals[row.ParamSlot] = value{kind: "capability"}
	var stack []value
	allocations, exits := 0, 0
	for index, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRLoadLocal:
			if instr.Local < 0 || instr.Local >= len(locals) {
				return fail()
			}
			stack = append(stack, locals[instr.Local])
		case ir.IRConstI32:
			stack = append(stack, value{kind: "scalar", imm: instr.Imm})
		case ir.IRStoreLocal:
			if len(stack) == 0 || instr.Local < fn.ParamSlots || instr.Local >= len(locals) {
				return fail()
			}
			locals[instr.Local] = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
		case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
			want := ir.IRIslandMakeSliceU8
			if row.Source.Builtin == "core.island_make_u16" {
				want = ir.IRIslandMakeSliceU16
			} else if row.Source.Builtin == "core.island_make_i32" ||
				row.Source.Builtin == "core.island_make_bool" {
				want = ir.IRIslandMakeSliceI32
			}
			if instr.Kind != want || instr.Name != row.AllocationID ||
				frontend.FormatPos(instr.Pos) != row.Source.Source || len(stack) != 2 ||
				stack[0].kind != "capability" || stack[1].kind != "scalar" ||
				stack[1].imm != row.Source.Length || allocations != 0 ||
				instr.ReleasePlan != (ir.IRReleasePlanRefV1{}) ||
				instr.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) ||
				instr.ReleaseProducePlan != (ir.IRReleasePlanRefV1{}) {
				return fail()
			}
			allocations++
			stack = []value{{kind: "view"}, {kind: "length", imm: row.Source.Length}}
		case ir.IRReturn:
			if index != len(fn.Instrs)-1 || allocations != 1 || exits != 0 || len(stack) != 2 ||
				stack[0].kind != "view" || stack[1].kind != "length" ||
				instr.ReleaseTransferPlan != (ir.IRReleasePlanRefV1{}) {
				return fail()
			}
			exits++
		default:
			return fail()
		}
	}
	if exits != 1 || allocations != 1 {
		return fail()
	}
	return nil
}
