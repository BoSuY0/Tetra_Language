package validation

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func releaseAuthorityProgramV1() *ir.IRProgram {
	return &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{{Name: "main",
		ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal}, {Kind: ir.IRReturn}},
	}}}
}

func TestReleaseAuthorityTranslationAndHashBindEveryPlanField(t *testing.T) {
	for _, role := range []string{
		"ReleasePlan", "ReleaseProducePlan", "ReleaseTransferPlan", "ReleaseConsumePlan",
		"ReleaseConsumePlans",
	} {
		t.Run(role, func(t *testing.T) {
			refType := reflect.TypeOf(ir.IRReleasePlanRefV1{})
			for field := 0; field < refType.NumField(); field++ {
				t.Run(refType.Field(field).Name, func(t *testing.T) {
					before, after := releaseAuthorityProgramV1(), releaseAuthorityProgramV1()
					ref := reflect.ValueOf(&after.Funcs[0].Instrs[0]).Elem().FieldByName(role)
					if role == "ReleaseConsumePlans" {
						ref.Set(reflect.MakeSlice(ref.Type(), 2, 2))
						ref = ref.Index(1)
					}
					value := ref.Field(field)
					if value.Kind() == reflect.Bool {
						value.SetBool(true)
					} else {
						value.SetString("changed")
					}
					if _, err := ValidateTranslation(before, after); err == nil ||
						!strings.Contains(err.Error(), "release authority") {
						t.Fatalf("unbound release plan field: %v", err)
					}
					if stableIRHash(before) == stableIRHash(after) {
						t.Fatal("release plan field did not change the evidence hash")
					}
				})
			}
		})
	}
}

func TestReleaseAuthorityTranslationAndHashBindTokenLocals(t *testing.T) {
	for _, consume := range []bool{false, true} {
		before, after := releaseAuthorityProgramV1(), releaseAuthorityProgramV1()
		instr := &after.Funcs[0].Instrs[0]
		if consume {
			instr.HasConsumeOwnerToken = true
		} else {
			instr.HasOwnerToken = true
		}
		if _, err := ValidateTranslation(before, after); err == nil {
			t.Fatal("changed token authority was accepted")
		}
		if stableIRHash(before) == stableIRHash(after) {
			t.Fatal("token authority missing from evidence hash")
		}
	}
}

func TestReleaseAuthorityTranslationPreservesUnchangedEvents(t *testing.T) {
	before, after := releaseAuthorityProgramV1(), releaseAuthorityProgramV1()
	for _, prog := range []*ir.IRProgram{before, after} {
		prog.Funcs[0].Instrs[0].ReleaseTransferPlan.PlanID = "transfer"
		prog.Funcs[0].OwnedParams = []ir.IROwnedParam{{Local: 0, LayoutID: "leaf",
			OwnershipDomain: ir.IROwnershipDomainHeap, ReleaseKind: "allocation"}}
	}
	if _, err := ValidateTranslation(before, after); err != nil {
		t.Fatal(err)
	}
	if stableIRHash(before) != stableIRHash(after) {
		t.Fatal("unchanged lifecycle evidence is not stable")
	}
	after.Funcs[0].OwnedParams[0].LayoutID = "wrong"
	if _, err := ValidateTranslation(before, after); err == nil {
		t.Fatal("changed entry authority was accepted")
	}
	if stableIRHash(before) == stableIRHash(after) {
		t.Fatal("entry authority missing from evidence hash")
	}
}

func TestReleaseAuthorityTranslationAndHashBindCanonicalSRet(t *testing.T) {
	for _, call := range []bool{false, true} {
		before, after := releaseAuthorityProgramV1(), releaseAuthorityProgramV1()
		if call {
			after.Funcs[0].Instrs[0].UsesCanonicalSRetV2 = true
		} else {
			after.Funcs[0].UsesCanonicalSRetV2 = true
		}
		if _, err := ValidateTranslation(before, after); err == nil ||
			!strings.Contains(err.Error(), "release authority") {
			t.Fatalf("unbound SRet transport: %v", err)
		}
		if stableIRHash(before) == stableIRHash(after) {
			t.Fatal("SRet transport did not change the evidence hash")
		}
	}
}
