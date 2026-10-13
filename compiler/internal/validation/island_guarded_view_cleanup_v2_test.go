package validation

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
)

const guardedViewWriteValidationSourceV2 = `enum Inner:
    case empty
    case held(island)
func take(value: consume Inner?) -> Int
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner):
                var bytes: []u8 = core.island_make_u8(owner, 1)
                bytes[0] = 7
                return bytes[0]
            case Inner.empty:
                return 0
        return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(64))
        return take(value)
`

func TestGuardedConsumedViewWriteReadFinalValidationV2(t *testing.T) {
	validateGuardedViewSourceV2(t, guardedViewWriteValidationSourceV2)
}

func TestGuardedConsumedViewMixedHeapFinalValidationV2(t *testing.T) {
	source := strings.NewReplacer(
		"case held(island)", "case held(island, []u8)",
		"case Inner.held(owner):", "case Inner.held(owner, heap):",
		"Inner.held(core.island_new(64))", "Inner.held(core.island_new(64), core.make_u8(3))",
	).Replace(guardedViewWriteValidationSourceV2)
	validateGuardedViewSourceV2(t, source)
}

func TestGuardedConsumedViewOtherArmHeapFinalValidationV2(t *testing.T) {
	source := strings.NewReplacer(
		"case empty", "case spare([]u8)",
		"case Inner.empty:", "case Inner.spare(heap):",
	).Replace(guardedViewWriteValidationSourceV2)
	validateGuardedViewSourceV2(t, source)
}

func validateGuardedViewSourceV2(t *testing.T, source string) {
	plan, program := guardedViewLoweredFixtureV2(t, source)
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatal(err)
	}
}

func guardedViewLoweredFixtureV2(t *testing.T, source string) (*allocplan.Plan, *ir.IRProgram) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "guarded-view-validation.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	return state.Plan, result.Program
}

func TestGuardedConsumedViewPhysicalMutationsV2(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*ir.IRFunc, *guardedNestedParamGroupV2)
	}{
		{"wrong-present-slot", func(fn *ir.IRFunc, group *guardedNestedParamGroupV2) {
			fn.Instrs[2].Local = group.enumSlot
		}},
		{"wrong-held-ordinal", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[5].Imm = 1 - fn.Instrs[5].Imm
		}},
		{"wrong-owner-root", func(fn *ir.IRFunc, group *guardedNestedParamGroupV2) {
			fn.Instrs[8].Local = group.enumSlot
		}},
		{"wrong-token-origin", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[15].Local = fn.Instrs[9].Local
		}},
		{"wrong-make-site", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[12].Pos.Col++
		}},
		{"wrong-make-id", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[12].Name = "not-the-checked-allocation"
		}},
		{"wrong-view-token-clear", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[33].Local = fn.Instrs[9].Local
		}},
		{"wrong-view-base-clear", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[35].Local = fn.Instrs[9].Local
		}},
		{"wrong-view-length-clear", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[37].Local = fn.Instrs[9].Local
		}},
		{"wrong-branch-target", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			fn.Instrs[7].Label = fn.Instrs[41].Label
		}},
		{"stale-view-read", func(fn *ir.IRFunc, _ *guardedNestedParamGroupV2) {
			viewBase := fn.Instrs[14].Local
			fn.Instrs = append(
				fn.Instrs[:42],
				append([]ir.IRInstr{{Kind: ir.IRLoadLocal, Local: viewBase}}, fn.Instrs[42:]...)...,
			)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, program := guardedViewLoweredFixtureV2(t, guardedViewWriteValidationSourceV2)
			index := -1
			for i, fn := range program.Funcs {
				if fn.Name == "take" {
					index = i
				}
			}
			if index < 0 {
				t.Fatal("missing callee")
			}
			calls := newIslandCallLifetimesV2(plan, program)
			group, err := calls.guardedNestedParamGroupV2(program.Funcs[index])
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(&program.Funcs[index], group)
			if _, err := calls.guardedViewPhysicalReadsV2(program.Funcs[index], group); err == nil {
				t.Fatal("changed guarded-view proof was accepted")
			}
			finalErr := ValidateAllocationLowering(plan, program)
			if finalErr == nil {
				t.Fatal("changed guarded-view IR passed final validation")
			}
			if tc.name == "wrong-make-site" &&
				!strings.Contains(finalErr.Error(), "guarded view allocation site changed") {
				t.Fatalf("wanted exact final source-site refusal, got %v", finalErr)
			}
		})
	}
}

func TestGuardedConsumedViewMixedHeapMutationsV2(t *testing.T) {
	source := strings.NewReplacer(
		"case held(island)", "case held(island, []u8)",
		"case Inner.held(owner):", "case Inner.held(owner, heap):",
		"Inner.held(core.island_new(64))", "Inner.held(core.island_new(64), core.make_u8(3))",
	).Replace(guardedViewWriteValidationSourceV2)
	for _, tc := range []struct {
		name   string
		mutate func(*ir.IRFunc, ir.IROwnedParam)
	}{
		{"wrong-heap-arm", func(fn *ir.IRFunc, _ ir.IROwnedParam) {
			fn.Instrs[29].Imm = 1 - fn.Instrs[29].Imm
		}},
		{"missing-heap-drop", func(fn *ir.IRFunc, _ ir.IROwnedParam) {
			fn.Instrs[33].Kind = ir.IRConstI32
		}},
		{"missing-heap-release", func(fn *ir.IRFunc, _ ir.IROwnedParam) {
			fn.Instrs[34].Kind = ir.IRConstI32
		}},
		{"wrong-heap-token-lane", func(fn *ir.IRFunc, heap ir.IROwnedParam) {
			fn.Instrs[33].OwnerTokenLocal = heap.OwnerTokenLocal + 1
		}},
		{"wrong-heap-root", func(fn *ir.IRFunc, _ ir.IROwnedParam) {
			fn.Instrs[32].Local = fn.Instrs[8].Local
		}},
		{"nonmatching-view-owner", func(fn *ir.IRFunc, heap ir.IROwnedParam) {
			fn.Instrs[8].Local = heap.Local
		}},
		{"nonmatching-view-token", func(fn *ir.IRFunc, heap ir.IROwnedParam) {
			fn.Instrs[15].Local = heap.OwnerTokenLocal
		}},
		{"duplicate-heap-drop", func(fn *ir.IRFunc, heap ir.IROwnedParam) {
			duplicate := []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: heap.Local},
				fn.Instrs[33], fn.Instrs[34]}
			fn.Instrs = append(fn.Instrs[:35], append(duplicate, fn.Instrs[35:]...)...)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, program := guardedViewLoweredFixtureV2(t, source)
			index := -1
			for i, fn := range program.Funcs {
				if fn.Name == "take" {
					index = i
				}
			}
			if index < 0 {
				t.Fatal("missing callee")
			}
			fn := &program.Funcs[index]
			calls := newIslandCallLifetimesV2(plan, program)
			group, err := calls.guardedNestedParamGroupV2(*fn)
			if err != nil {
				t.Fatal(err)
			}
			var heap ir.IROwnedParam
			for _, owner := range group.owners {
				if owner.OwnershipDomain == ir.IROwnershipDomainHeap {
					heap = owner
				}
			}
			if heap.ReleaseBinding.BindingID == "" || fn.Instrs[33].Kind != ir.IRDropOwned ||
				fn.Instrs[33].ReleasePlan.BindingID != heap.ReleaseBinding.BindingID {
				t.Fatal("mixed heap fixture lost exact active cleanup")
			}
			tc.mutate(fn, heap)
			if _, err := calls.guardedViewPhysicalReadsV2(*fn, group); err == nil {
				t.Fatal("mixed heap mutation passed exact guarded-view proof")
			}
			if err := ValidateAllocationLowering(plan, program); err == nil {
				t.Fatal("mixed heap mutation passed final validation")
			}
		})
	}
}
