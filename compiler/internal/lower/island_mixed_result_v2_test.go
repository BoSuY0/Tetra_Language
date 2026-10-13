package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandMixedConditionalSourceV2(t *testing.T) {
	for _, test := range []struct{ name, types, result, held, empty string }{
		{"optional", "struct Owner:\n    arena: island\n    bytes: []u8\n",
			"Owner?", "Owner(arena: core.island_new(64), bytes: make_u8(8))", "none"},
		{"enum", "enum Owner:\n    case empty\n    case held(island, []u8)\n",
			"Owner", "Owner.held(core.island_new(64), make_u8(8))", "Owner.empty"},
		{"alternating", "enum Owner:\n    case bytes([]u8)\n    case arena(island)\n",
			"Owner", "Owner.arena(core.island_new(64))", "Owner.bytes(make_u8(8))"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := test.types + `func create(flag: Bool) -> ` + test.result + `
uses alloc, islands, mem:
    unsafe:
        if flag:
            return ` + test.held + `
        return ` + test.empty + `
func relay(flag: Bool) -> ` + test.result + `
uses alloc, islands, mem:
    return create(flag)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let held: ` + test.result + ` = relay(true)
        let empty: ` + test.result + ` = relay(false)
        drop(held)
        drop(empty)
        return 0
`
			checked, state := aggregateDataflowCheckedStateV1(t, source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, memoryRuntimeV2LowerOptions())
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
		})
	}
}

const mixedConditionalProofSourceV2 = `enum Owner:
    case empty
    case held(island, []u8)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64), make_u8(8))
        return Owner.empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = create(true)
        drop(value)
        return 0
`

func TestIslandMixedConditionalHeapProofV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "predicate-local", "predicate-ordinal", "skip-target", "pointer", "token", "tag-store",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, mixedConditionalProofSourceV2, true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked,
				state.Plan,
				memoryRuntimeV2LowerOptions(),
				schedule,
			)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			proof := schedule.function("main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed, heaps := mutation == "none", 0
			for i, instr := range fn.Instrs {
				if instr.Kind != ir.IRDropOwned || instr.OwnershipDomain != ir.IROwnershipDomainHeap {
					continue
				}
				heaps++
				binding := proof.bindings[instr.ReleasePlan.BindingID]
				if len(binding.heapResultGuards) != 1 || !instr.HasOwnerToken ||
					!canonicalReleaseLeafGuardedAtV1(fn, i,
						canonicalReleaseLeaf{guards: binding.heapResultGuards}) {
					t.Fatal("mixed heap leaf lacks independent guard or allocation token")
				}
				if changed {
					continue
				}
				switch mutation {
				case "predicate-local":
					fn.Instrs[i-5].Local++
				case "predicate-ordinal":
					fn.Instrs[i-4].Imm = 0
				case "skip-target":
					fn.Instrs[i-2].Label++
				case "pointer":
					fn.Instrs[i-1].Local++
				case "token":
					fn.Instrs[i].OwnerTokenLocal++
				case "tag-store":
					for j := 0; j < i; j++ {
						if fn.Instrs[j].Kind == ir.IRStoreLocal &&
							fn.Instrs[j].Local == binding.heapResultGuards[0].valueLocal {
							fn.Instrs[j].Local++
							changed = true
							break
						}
					}
					if !changed {
						t.Fatal("no checked discriminator store")
					}
				}
				changed = true
			}
			if heaps != 1 || !changed {
				t.Fatalf("guarded heap drops=%d, mutation=%t", heaps, changed)
			}
			err = proof.validateIR(fn)
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("mixed conditional heap proof = %v", err)
			}
		})
	}
}
