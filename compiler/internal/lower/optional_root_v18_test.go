package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func TestOptionalRootBuiltinMakeV18(t *testing.T) {
	for name, want := range map[string]bool{
		"core.make_u8": true, "make_u8": true, "make_u16": true, "core.make_i32": true,
		"make_bool": true, "core.collection_new": false, "fill": false,
	} {
		if got := optionalRootBuiltinMakeV18(name); got != want {
			t.Errorf("optionalRootBuiltinMakeV18(%q) = %v, want %v", name, got, want)
		}
	}
}

// An inline builtin birth is accepted only when it is followed by the
// presence flag 1 and the staged stores, last slot first, for exactly one
// builtin site that transfers this binding into a slot at the same local.
func TestOptionalRootBuiltinBirthAtV18(t *testing.T) {
	payload := canonicalReleaseBinding{
		binding: releasecontract.ReleaseBindingV1{ID: "birth"}, local: 5, slots: 2,
		storage: canonicalReleaseStorageAllocation,
	}
	root := canonicalReleaseBinding{
		local: 5, slots: 3, composite: true,
		leaves: []canonicalReleaseLeaf{{path: "value", tokenLocal: 9}},
	}
	site := optionalRootSlotSiteV2{
		builtin: true, produce: "root", transfer: "birth", payloadBase: 40,
	}
	staged := []ir.IRInstr{
		{Kind: ir.IRCall},
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRStoreLocal, Local: 42},
		{Kind: ir.IRStoreLocal, Local: 41},
		{Kind: ir.IRStoreLocal, Local: 40},
	}
	function := func(sites ...optionalRootSlotSiteV2) *canonicalReleaseFunction {
		f := &canonicalReleaseFunction{
			bindings:            map[string]canonicalReleaseBinding{"root": root},
			optionalRootSlotsV2: map[string]optionalRootSlotSiteV2{},
		}
		for index, s := range sites {
			f.optionalRootSlotsV2[string(rune('a'+index))] = s
		}
		return f
	}
	if !function(site).optionalRootBuiltinBirthAtV18(ir.IRFunc{Instrs: staged}, 0, payload) {
		t.Fatal("staged builtin birth refused")
	}
	reordered := append([]ir.IRInstr(nil), staged...)
	reordered[2], reordered[4] = reordered[4], reordered[2]
	absent := append([]ir.IRInstr(nil), staged...)
	absent[1].Imm = 0
	planned := append([]ir.IRInstr(nil), staged...)
	planned[3].ReleasePlan.PlanID = "drop"
	for name, instrs := range map[string][]ir.IRInstr{
		"reordered": reordered, "absent_flag": absent, "planned_store": planned,
		"truncated": staged[:4],
	} {
		if function(site).optionalRootBuiltinBirthAtV18(ir.IRFunc{Instrs: instrs}, 0, payload) {
			t.Fatalf("%s staging accepted", name)
		}
	}
	userCall := site
	userCall.builtin = false
	other := site
	other.transfer = "other"
	moved := root
	moved.local = 6
	for name, f := range map[string]*canonicalReleaseFunction{
		"user_call": function(userCall), "two_sites": function(site, site),
		"other_transfer": function(other),
	} {
		if f.optionalRootBuiltinBirthAtV18(ir.IRFunc{Instrs: staged}, 0, payload) {
			t.Fatalf("%s accepted", name)
		}
	}
	f := function(site)
	f.bindings["root"] = moved
	if f.optionalRootBuiltinBirthAtV18(ir.IRFunc{Instrs: staged}, 0, payload) {
		t.Fatal("slot at another local accepted")
	}
}
