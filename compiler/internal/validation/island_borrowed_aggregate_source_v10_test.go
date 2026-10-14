package validation_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

const islandBorrowedSourceCoordinatesV10 = `struct Box:
    marker: Int
    value: island
func view(box: borrow Box) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(box.value, 2)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Box = Box(marker: 7, value: owner)
        let bytes: []u8 = view(box)
        let result: Int = bytes[0]
        drop(box.value)
        return result
`

func borrowedIslandSourceFixtureV10(t *testing.T) (*memorypipeline.State, *lower.ProgramResult) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(islandBorrowedSourceCoordinatesV10), "entry.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
		AllowIsolatedLegacyIslandLowering: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == "view" {
			t.Logf("view params=%d source_base=%d kinds=%v", fn.ParamSlots,
				fn.SourceValueBaseLocal, fn.ParamScalarKinds)
		}
	}
	if len(state.Plan.IslandBorrowedParamsV10) != 1 {
		t.Fatal("borrowed struct entry has no unique checked source row")
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if err := validation.ValidateAllocationLowering(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
	return state, result
}

func TestIslandBorrowedSourceV10Coordinates(t *testing.T) {
	state, _ := borrowedIslandSourceFixtureV10(t)
	row := state.Plan.IslandBorrowedParamsV10[0]
	if row.ParamSlot != 3 || row.Source.FieldPath != "value" || row.Source.FieldOffset != 1 ||
		row.Source.RootSlots != 2 || row.ParamSlots != 4 {
		t.Fatalf("borrowed struct entry coordinates differ: %+v", row)
	}
}

func TestIslandBorrowedSourceV10Mutations(t *testing.T) {
	for _, mutation := range []string{
		"source-field", "source-offset", "source-length", "source-operand", "parameter-slot",
		"unauthenticated-row", "duplicate-row", "default", "no-native", "contract", "call-abi",
		"logical-abi", "root-base", "parameter-kind", "memory-domain", "allocator-authority",
		"field-load", "literal-length", "allocation-source", "inserted-release", "inserted-reset",
		"inserted-call", "parameter-store", "wrong-return", "alternate-exit", "missing-row",
	} {
		t.Run(mutation, func(t *testing.T) {
			state, result := borrowedIslandSourceFixtureV10(t)
			row := &state.Plan.IslandBorrowedParamsV10[0]
			var fn *ir.IRFunc
			for index := range result.Program.Funcs {
				if result.Program.Funcs[index].Name == "view" {
					fn = &result.Program.Funcs[index]
				}
			}
			if fn == nil {
				t.Fatal("fixture lost its view function")
			}
			allocation := row.AllocationID
			switch mutation {
			case "source-field":
				row.Source.FieldPath = "marker"
			case "source-offset":
				row.Source.FieldOffset--
			case "source-length":
				row.Source.Length++
			case "source-operand":
				row.Source.Operand = "other.value"
			case "parameter-slot":
				row.ParamSlot--
			case "unauthenticated-row":
				*row = allocplan.IslandBorrowedParamSourceV10{Function: row.Function,
					AllocationID: allocation, Source: row.Source, ParamSlot: row.ParamSlot}
			case "duplicate-row":
				state.Plan.IslandBorrowedParamsV10 = append(state.Plan.IslandBorrowedParamsV10, *row)
			case "default":
				fn.ExplicitMemoryRuntimeV2 = false
			case "no-native":
				fn.NativeIslandCapabilityV2 = false
			case "contract":
				fn.ContractDigest += "wrong"
			case "call-abi":
				fn.CallABIDigest += "wrong"
			case "logical-abi":
				fn.LogicalCallABIDigest += "wrong"
			case "root-base":
				fn.SourceValueBaseLocal++
			case "parameter-kind":
				fn.ParamScalarKinds[row.ParamSlot] = ir.IRScalarI64V1
			case "memory-domain":
				fn.MemoryDomainLocal++
			case "allocator-authority":
				fn.AllocatorAuthorityLocal++
			case "field-load":
				for index := range fn.Instrs {
					if fn.Instrs[index].Kind == ir.IRLoadLocal && fn.Instrs[index].Local == row.ParamSlot {
						fn.Instrs[index].Local--
					}
				}
			case "literal-length":
				for index := range fn.Instrs {
					if fn.Instrs[index].Kind == ir.IRConstI32 && fn.Instrs[index].Imm == row.Source.Length {
						fn.Instrs[index].Imm++
					}
				}
			case "allocation-source":
				for index := range fn.Instrs {
					if fn.Instrs[index].Name == allocation {
						fn.Instrs[index].Pos.Line++
					}
				}
			case "inserted-release", "inserted-reset", "inserted-call", "parameter-store":
				instr := ir.IRInstr{Kind: ir.IRIslandFree}
				if mutation == "inserted-reset" {
					instr.Kind = ir.IRIslandReset
				} else if mutation == "inserted-call" {
					instr.Kind, instr.Name = ir.IRCall, "other"
				} else if mutation == "parameter-store" {
					instr.Kind, instr.Local = ir.IRStoreLocal, row.ParamSlot
				}
				fn.Instrs = append([]ir.IRInstr{instr}, fn.Instrs...)
			case "wrong-return":
				fn.Instrs[len(fn.Instrs)-2] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 3}
			case "alternate-exit":
				fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRReturn}}, fn.Instrs...)
			case "missing-row":
				state.Plan.IslandBorrowedParamsV10 = nil
			}
			if mutation != "missing-row" {
				_, _, err := allocplan.IslandBorrowedParamSlotV10(state.Plan, *fn, allocation)
				if err == nil || !strings.Contains(err.Error(), "borrowed Island source:") {
					t.Fatalf("mutated borrowed entry=%v, want exact source/physical refusal", err)
				}
			}
			err := validation.ValidateAllocationLowering(state.Plan, result.Program)
			if err == nil {
				t.Fatal("mutated borrower retained complete allocation-lifetime authority")
			}
			if mutation == "missing-row" && !strings.Contains(err.Error(), "no active island handle") {
				t.Fatalf("missing borrowed source=%v, want the existing unproved-handle refusal", err)
			}
		})
	}
}
