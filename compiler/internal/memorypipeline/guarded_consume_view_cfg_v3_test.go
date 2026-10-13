package memorypipeline

import (
	"bytes"
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/plir"
)

func TestGuardedConsumeViewPatternAliasCloneAndDigestV3(t *testing.T) {
	program := &plir.Program{Schema: plir.PLIRSchemaV3,
		Funcs: []plir.Function{{Name: "take", Module: "main",
			Ops: []plir.Operation{{ID: "op0", Kind: plir.OpAllocIntent,
				GuardedViewOwnerDefinitionV3: "checked-owner"},
				{ID: "throw0", Kind: plir.OpThrow,
					GuardedThrowCaseV3: &plir.GuardedThrowCaseV3{Type: "Failure", Case: "bad", Ordinal: 0}}},
			GuardedViewPatternAliasesV3: []plir.GuardedViewPatternAliasV3{{
				RootParam: "value", RootType: "Inner?", OwnerLocal: "owner",
				CaseName: "held", CaseOrdinal: 1, PayloadPath: "value.held.0",
			}}}}}
	before, err := programIDForPLIR("linux-x64", allocplan.Options{}, program)
	if err != nil {
		t.Fatal(err)
	}
	clone := normalizePLIR(program)
	clone.Funcs[0].GuardedViewPatternAliasesV3[0].PayloadPath = "value.empty.0"
	if program.Funcs[0].GuardedViewPatternAliasesV3[0].PayloadPath != "value.held.0" {
		t.Fatal("normalized PLIR clone aliases checked pattern lineage")
	}
	after, err := programIDForPLIR("linux-x64", allocplan.Options{}, &clone)
	if err != nil {
		t.Fatal(err)
	}
	if after == before {
		t.Fatal("changed checked pattern lineage kept its program digest")
	}
	program.Funcs[0].GuardedViewPatternAliasesV3[0].CaseOrdinal = 0
	ordinal, err := programIDForPLIR("linux-x64", allocplan.Options{}, program)
	if err != nil {
		t.Fatal(err)
	}
	if ordinal == before || ordinal == after {
		t.Fatal("changed enum ordinal kept checked program identity")
	}
	ownerClone := normalizePLIR(program)
	ownerClone.Funcs[0].Ops[0].GuardedViewOwnerDefinitionV3 = "shadowed-owner"
	if program.Funcs[0].Ops[0].GuardedViewOwnerDefinitionV3 != "checked-owner" {
		t.Fatal("normalized PLIR clone aliases a scoped operation owner")
	}
	ownerDigest, err := programIDForPLIR("linux-x64", allocplan.Options{}, &ownerClone)
	if err != nil {
		t.Fatal(err)
	}
	if ownerDigest == ordinal || ownerDigest == before {
		t.Fatal("changed scoped operation owner kept checked program identity")
	}
	throwClone := normalizePLIR(program)
	throwClone.Funcs[0].Ops[1].GuardedThrowCaseV3.Ordinal = 1
	if program.Funcs[0].Ops[1].GuardedThrowCaseV3.Ordinal != 0 {
		t.Fatal("normalized PLIR clone aliases checked throw case")
	}
	throwDigest, err := programIDForPLIR("linux-x64", allocplan.Options{}, &throwClone)
	if err != nil {
		t.Fatal(err)
	}
	if throwDigest == ordinal || throwDigest == before {
		t.Fatal("changed checked throw case kept program identity")
	}
}

func TestGuardedConsumeViewPatternAliasAbsentKeepsLegacyDigestV3(t *testing.T) {
	legacy := &plir.Program{Schema: plir.PLIRSchemaV3,
		Funcs: []plir.Function{{Name: "plain", Module: "main"}}}
	baseline, err := programIDForPLIR("linux-x64", allocplan.Options{}, legacy)
	if err != nil {
		t.Fatal(err)
	}
	withEmpty := normalizePLIR(legacy)
	withEmpty.Funcs[0].GuardedViewPatternAliasesV3 = []plir.GuardedViewPatternAliasV3{}
	again, err := programIDForPLIR("linux-x64", allocplan.Options{}, &withEmpty)
	if err != nil {
		t.Fatal(err)
	}
	if again != baseline {
		t.Fatal("empty V3 lineage changed no-row program digest")
	}
	raw, err := json.Marshal(withEmpty.Funcs[0])
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("guarded_view_pattern_aliases_v3")) {
		t.Fatalf("empty V3 lineage changed prior function wire: %s", raw)
	}
}
