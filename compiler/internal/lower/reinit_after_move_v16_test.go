package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

func reinitAfterMoveSiteFunctionV16() *canonicalReleaseFunction {
	return &canonicalReleaseFunction{
		name: "step",
		reinitAfterMoveSitesV16: map[string]reinitAfterMoveSiteV16{
			"produce:a": {
				transferRef: ir.IRReleasePlanRefV1{PlanID: "transfer:b"},
				produceRef:  ir.IRReleasePlanRefV1{PlanID: "produce:a"},
				produceTok:  7,
			},
		},
	}
}

func reinitAfterMoveSiteIRV16(extra ...ir.IRInstr) ir.IRFunc {
	pos := frontend.Position{Line: 5, Col: 5}
	instrs := append([]ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 1, Pos: pos}}, extra...)
	instrs = append(instrs,
		ir.IRInstr{
			Kind: ir.IRLoadLocal, Local: 4, Pos: pos,
			ReleaseTransferPlan: ir.IRReleasePlanRefV1{PlanID: "transfer:b"},
		},
		ir.IRInstr{
			Kind: ir.IRStoreLocal, Local: 7, Pos: pos,
			ReleaseProducePlan: ir.IRReleasePlanRefV1{PlanID: "produce:a"},
		},
	)
	return ir.IRFunc{Name: "step", Instrs: instrs}
}

func TestReinitAfterMoveV16ValidatesDropFreeSite(t *testing.T) {
	f := reinitAfterMoveSiteFunctionV16()
	if err := f.validateReinitAfterMoveIRV16(reinitAfterMoveSiteIRV16()); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestReinitAfterMoveV16RefusesBrokenSites(t *testing.T) {
	pos := frontend.Position{Line: 5, Col: 5}
	stray := reinitAfterMoveSiteIRV16()
	stray.Instrs[2].Local = 9
	unpaired := reinitAfterMoveSiteIRV16()
	unpaired.Instrs[1].ReleaseTransferPlan = ir.IRReleasePlanRefV1{}
	twice := reinitAfterMoveSiteIRV16()
	twice.Instrs = append(twice.Instrs, twice.Instrs[1], twice.Instrs[2])
	missing := reinitAfterMoveSiteIRV16()
	missing.Instrs = missing.Instrs[:2]
	for _, row := range []struct {
		name string
		fn   ir.IRFunc
		want string
	}{
		{"drop_of_moved_owner", reinitAfterMoveSiteIRV16(
			ir.IRInstr{Kind: ir.IRDropOwned, Local: 7, Pos: pos},
		), "reinit after move releases the moved owner"},
		{"allocation_release", reinitAfterMoveSiteIRV16(
			ir.IRInstr{Kind: ir.IRReleaseAllocation, Local: 7, Pos: pos},
		), "reinit after move releases the moved owner"},
		{"store_into_other_token", stray, "reinit after move produce store"},
		{"store_without_token_move", unpaired, "reinit after move token move"},
		{"two_stores", twice, "reinit after move produce store"},
		{"no_store", missing, "reinit after move produce store"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := reinitAfterMoveSiteFunctionV16().validateReinitAfterMoveIRV16(row.fn)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("validate = %v, want %q", err, row.want)
			}
		})
	}
}

// The reinit release shape needs no drop, one transfer and one produce of
// distinct local owners; any other shape keeps the ordinary assignment path.
func TestReinitAfterMoveV16RejectsOtherShapes(t *testing.T) {
	one := []allocplan.ReleasePlanV1{{BindingID: "x"}}
	f := &canonicalReleaseFunction{name: "step"}
	for _, row := range []struct {
		name                       string
		target, source             string
		drops, transfers, produces []allocplan.ReleasePlanV1
	}{
		{"plain_overwrite_with_drop", "a", "b", one, one, one},
		{"no_transfer", "a", "b", nil, nil, one},
		{"no_produce", "a", "b", nil, one, nil},
		{"field_target", "s.a", "b", nil, one, one},
		{"field_source", "a", "s.b", nil, one, one},
		{"self_assignment", "a", "a", nil, one, one},
		{"unknown_bindings", "a", "b", nil, one, one},
	} {
		t.Run(row.name, func(t *testing.T) {
			if _, ok := f.takeReinitAfterMoveReleaseV16(
				row.target, row.source, "site", row.drops, row.transfers, row.produces,
			); ok {
				t.Fatal("shape was accepted as a reinit after move")
			}
			if len(f.reinitAfterMoveSitesV16) != 0 {
				t.Fatal("a refused shape recorded a reinit site")
			}
		})
	}
}
