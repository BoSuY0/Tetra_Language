package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func conditionalResultInstrV2() ir.IRInstr {
	return ir.IRInstr{Kind: ir.IRReturn, IslandResultPlansV2: []ir.IRIslandResultPlanV2{{
		Slot: 1,
		Plan: ir.IRReleasePlanRefV1{PlanID: "owner", Role: "transfer",
			DescriptorAction: "release_island"},
		Guards: []ir.IRIslandResultGuardV2{{Slot: 0, Kind: ir.IRIslandResultEnumTagEqV2}},
	}}}
}

func TestIslandConditionalResultShapeV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "exclusive-case", "same-case", "different-tag", "unguarded", "owner-tag",
	} {
		t.Run(mutation, func(t *testing.T) {
			instr := conditionalResultInstrV2()
			want := mutation == "none" || mutation == "exclusive-case"
			if mutation == "owner-tag" {
				instr.IslandResultPlansV2[0].Guards[0].Slot = 1
			} else if mutation != "none" {
				other := ir.CloneIslandResultPlansV2(instr.IslandResultPlansV2)[0]
				other.Plan.PlanID = "other"
				switch mutation {
				case "exclusive-case":
					other.Guards[0].ExpectedOrdinal = 1
				case "different-tag":
					other.Guards[0].Slot = 2
					other.Guards[0].ExpectedOrdinal = 1
				case "unguarded":
					other.Guards = nil
				}
				instr.IslandResultPlansV2 = append(instr.IslandResultPlansV2, other)
			}
			fn := ir.IRFunc{Name: "result", ReturnSlots: 3, Instrs: []ir.IRInstr{instr}}
			if err := verifyIslandResultSlotsV2(fn, 0, &instr); (err == nil) != want {
				t.Fatalf("shape error = %v, want accepted=%v", err, want)
			}
		})
	}
}

func TestIslandResultWitnessAndCacheDoNotAliasV2(t *testing.T) {
	instr := conditionalResultInstrV2()
	f := &canonicalReleaseFunction{}
	f.bindLeafPlanSiteV1(instr, 0, nil)
	if !f.islandResultPlansMatchV2(0, instr) {
		t.Fatal("initial witness mismatch")
	}
	fn := ir.IRFunc{Instrs: []ir.IRInstr{instr}}
	copy := cloneIRFunc(fn)
	copy.Instrs[0].IslandResultPlansV2[0].Guards[0].ExpectedOrdinal = 1
	copy.Instrs[0].IslandResultPlansV2[0].Plan.PlanID = "different"
	if !f.islandResultPlansMatchV2(0, fn.Instrs[0]) {
		t.Fatal("cache clone changed its source authority")
	}
	instr.IslandResultPlansV2[0].Guards[0].ExpectedOrdinal = 2
	if f.islandResultPlansMatchV2(0, instr) {
		t.Fatal("emitted guard mutation changed the private witness")
	}
}
