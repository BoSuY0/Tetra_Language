package lower

import (
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

func TestLowerIslandAggregateResultProofV2(t *testing.T) {
	const source = `
struct Pair:
    first: island
    marker: Int
    second: island
func forward(pair: consume Pair) -> Pair:
    return pair
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let input: Pair = Pair(first: core.island_new(64), marker: 19,
            second: core.island_new(64))
        let pair: Pair = forward(input)
        drop(pair)
        return 0
`
	for _, function := range []string{"main", "forward"} {
		for _, mutation := range []string{"none", "missing", "slot", "binding", "swapped"} {
			t.Run(function+"/"+mutation, func(t *testing.T) {
				checked, state := aggregateDataflowCheckedStateV1(t, source, true)
				schedule := canonicalReleaseScheduleForTest(t, checked, state)
				result, err := lowerWithVerifiedPlan(checked, state.Plan,
					memoryRuntimeV2LowerOptions(), schedule)
				if err != nil {
					t.Fatal(err)
				}
				fn := findIRFuncByName(t, result.Program.Funcs, function)
				proof := schedule.function(function)
				if err := proof.validateIR(fn); err != nil {
					t.Fatal(err)
				}
				changed := false
				for i := range fn.Instrs {
					instr := &fn.Instrs[i]
					if len(instr.IslandResultPlansV2) != 2 {
						continue
					}
					changed = true
					switch mutation {
					case "missing":
						instr.IslandResultPlansV2 = nil
					case "slot":
						instr.IslandResultPlansV2[1].Slot = 1
					case "binding":
						instr.IslandResultPlansV2[1].Plan.BindingID += "wrong"
					case "swapped":
						instr.IslandResultPlansV2[0].Plan, instr.IslandResultPlansV2[1].Plan =
							instr.IslandResultPlansV2[1].Plan, instr.IslandResultPlansV2[0].Plan
					}
				}
				if !changed {
					t.Fatal("missing aggregate result proof")
				}
				err = proof.validateIR(fn)
				if mutation == "none" && err != nil || mutation != "none" && err == nil {
					t.Fatalf("canonical result proof = %v", err)
				}
			})
		}
	}
}

func TestIslandAggregateDropSelectsUniqueOwnerV2(t *testing.T) {
	for _, owner := range []string{"first", "second", "alias", "unknown", ""} {
		t.Run(owner, func(t *testing.T) {
			pos := frontend.Position{Line: 3, Col: 5}
			source := releaseSource(pos)
			f := canonicalReleaseFunction{
				bindings: map[string]canonicalReleaseBinding{
					"a": {localName: "first"}, "b": {localName: "second"},
				},
				aliases: map[string]string{"alias": "first"},
				dropBySource: map[string][]allocplan.ReleasePlanV1{source: {
					{BindingID: "b", Role: plir.ReleaseUseDrop},
					{BindingID: "a", Role: plir.ReleaseUseDrop},
				}},
			}
			ref, err := f.takeExplicitDrop(owner, pos)
			if owner == "unknown" || owner == "" {
				if err == nil || len(f.dropBySource[source]) != 2 {
					t.Fatalf("invalid owner changed pending drops: %v", err)
				}
				return
			}
			want := "a"
			if owner == "second" {
				want = "b"
			}
			if err != nil || ref.BindingID != want || len(f.dropBySource[source]) != 1 ||
				f.dropBySource[source][0].BindingID == want {
				t.Fatalf("selected drop = %+v, pending = %+v, error = %v", ref, f.dropBySource[source], err)
			}
			f.dropBySource[source] = []allocplan.ReleasePlanV1{
				{BindingID: want}, {BindingID: want},
			}
			if _, err := f.takeExplicitDrop(owner, pos); err == nil || len(f.dropBySource[source]) != 2 {
				t.Fatal("accepted ambiguous drop or changed its pending plans")
			}
		})
	}
}

func TestIslandProducedValueCrossesOnlyExactBudgetRestoreV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "clear-value", "clear-target", "reload", "spill", "charge", "owner-overlap",
	} {
		t.Run(mutation, func(t *testing.T) {
			l := lowerer{stackHeight: 2, localSlots: 3, budgetLocal: 2,
				budgetScratchBase: -1, budgetFailLabel: 7}
			l.emitBudgetGuardPreservingStack(frontend.Position{}, 1)
			restore := 2 + budgetGuardInstrs
			switch mutation {
			case "clear-value":
				l.instrs[restore+1].Imm = 1
			case "clear-target":
				l.instrs[restore+2].Local++
			case "reload":
				l.instrs[restore].Local++
			case "spill":
				l.instrs[0].Local++
			case "charge":
				l.instrs[3].Imm++
			}
			fn := ir.IRFunc{LocalSlots: 7,
				Policy: ir.IRPolicy{HasBudget: true, BudgetLocal: 2, FailLabel: 7},
				Instrs: []ir.IRInstr{{Kind: ir.IRIslandNew}, {Kind: ir.IRConstI32, Imm: 2}}}
			fn.Instrs = append(fn.Instrs, l.instrs...)
			fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRMakeSliceU8},
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: 6}, ir.IRInstr{Kind: ir.IRStoreLocal, Local: 5},
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: 0})
			binding := canonicalReleaseBinding{local: 0, slots: 1}
			if mutation == "owner-overlap" {
				binding.local = l.budgetScratchBase
			}
			got := canonicalIslandValueStoredAfterV2(fn, 0, binding)
			if got != (mutation == "none") {
				t.Fatalf("produced operand accepted = %t", got)
			}
		})
	}
}

func TestIslandResultMetadataParticipatesInLoweringDigestV2(t *testing.T) {
	instr := ir.IRInstr{Kind: ir.IRReturn}
	raw, err := json.Marshal(instr)
	if err != nil || strings.Contains(string(raw), "IslandResultPlansV2") {
		t.Fatalf("absent result metadata changed old JSON: %v", err)
	}
	var previous [32]byte
	for slot := 0; slot < 2; slot++ {
		instr.IslandResultPlansV2 = []ir.IRIslandResultPlanV2{{Slot: slot,
			Plan: ir.IRReleasePlanRefV1{PlanID: "island-result"}}}
		payload := moduleLoweringDigestPayload{Schema: "tetra.lowering.module.v1",
			Funcs: []ir.IRFunc{{Name: "create", Instrs: []ir.IRInstr{instr}}}}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		digest, err := moduleLoweringPayloadSHA256(payload)
		if err != nil || digest != sha256.Sum256(raw) || digest == previous {
			t.Fatalf("result authority digest = %x, error = %v", digest, err)
		}
		previous = digest
	}
}
