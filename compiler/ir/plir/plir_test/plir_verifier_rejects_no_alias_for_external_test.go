package plir_test

import (
	"strings"
	"testing"
	. "tetra_language/compiler/ir/plir"
)

func TestVerifierRejectsNoAliasForExternalProvenance(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "bad",
		Values: []Value{{
			ID:         "param:xs",
			Kind:       ValueParam,
			Type:       "[]u8",
			Provenance: Provenance{Kind: ProvenanceExternal, Root: "raw_parts"},
			Lifetime:   Lifetime{Birth: "entry", Death: "return", Owner: "xs"},
			Borrow:     BorrowMut,
		}},
		Facts: []Fact{
			{ID: "f0", Kind: FactBorrowedMut, ValueID: "param:xs"},
			{ID: "f1", Kind: FactRegionAlive, ValueID: "param:xs", Region: "fn:bad"},
			{
				ID:      "f2",
				Kind:    FactNoAlias,
				ValueID: "param:xs",
				Reason:  "forged external alias claim",
			},
		},
	}}}
	err := VerifyProgram(prog)
	if err == nil ||
		!strings.Contains(err.Error(), "no_alias requires parameter provenance") {
		t.Fatalf("VerifyProgram error = %v, want no_alias provenance rejection", err)
	}
}

func matrixAffinePLIRProgram(
	cDecl string,
	rowGuard string,
	colGuard string,
	storeIndex string,
	rowInc string,
	colInc string,
	beforeStore string,
) string {
	if beforeStore != "" {
		beforeStore = "\n            " + beforeStore
	}
	return strings.NewReplacer(
		"$C_DECL", cDecl,
		"$ROW_GUARD", rowGuard,
		"$COL_GUARD", colGuard,
		"$STORE_INDEX", storeIndex,
		"$ROW_INC", rowInc,
		"$COL_INC", colInc,
		"$BEFORE_STORE", beforeStore,
	).Replace(`
func main() -> Int
uses alloc, mem:
    var a: []i32 = core.make_i32(9)
    var b: []i32 = core.make_i32(9)
    $C_DECL
    var row: Int = 0
    while $ROW_GUARD:
        var col: Int = 0
        while $COL_GUARD:
            var k: Int = 0
            var total: Int = 0
            while k < 3:
                total = total + a[row * 3 + k] * b[k * 3 + col]
                k = k + 1$BEFORE_STORE
            c[$STORE_INDEX] = total
            $COL_INC
        $ROW_INC
    return 0
`)
}

func matrixAffineLoadPLIRProgram(
	aDecl string,
	cDecl string,
	rowGuard string,
	kGuard string,
	aLoadIndex string,
	colGuard string,
	storeIndex string,
	rowInc string,
	kInc string,
	colInc string,
	beforeLoad string,
) string {
	if beforeLoad != "" {
		beforeLoad = "\n                " + beforeLoad
	}
	return strings.NewReplacer(
		"$A_DECL", aDecl,
		"$C_DECL", cDecl,
		"$ROW_GUARD", rowGuard,
		"$K_GUARD", kGuard,
		"$A_LOAD_INDEX", aLoadIndex,
		"$COL_GUARD", colGuard,
		"$STORE_INDEX", storeIndex,
		"$ROW_INC", rowInc,
		"$K_INC", kInc,
		"$COL_INC", colInc,
		"$BEFORE_LOAD", beforeLoad,
	).Replace(`
func main() -> Int
uses alloc, mem:
    $A_DECL
    var b: []i32 = core.make_i32(9)
    $C_DECL
    var row: Int = 0
    while $ROW_GUARD:
        var col: Int = 0
        while $COL_GUARD:
            var k: Int = 0
            var total: Int = 0
            while $K_GUARD:$BEFORE_LOAD
                total = total + a[$A_LOAD_INDEX] * b[k * 3 + col]
                $K_INC
            c[$STORE_INDEX] = total
            $COL_INC
        $ROW_INC
    return 0
`)
}

func singleAffineProofTerm(fn Function) (ProofTerm, bool) {
	var term ProofTerm
	count := 0
	for _, candidate := range fn.ProofTerms {
		if strings.HasPrefix(candidate.ID, "proof:affine-const:") {
			term = candidate
			count++
		}
	}
	return term, count == 1
}

func affineProofTermsForBase(fn Function, base string) []ProofTerm {
	var out []ProofTerm
	for _, candidate := range fn.ProofTerms {
		if strings.HasPrefix(candidate.ID, "proof:affine-const:") &&
			candidate.SubjectBaseID == base {
			out = append(out, candidate)
		}
	}
	return out
}

func affineProofTermFor(fn Function, base string, operation string) (ProofTerm, bool) {
	var term ProofTerm
	count := 0
	for _, candidate := range fn.ProofTerms {
		if strings.HasPrefix(candidate.ID, "proof:affine-const:") &&
			candidate.SubjectBaseID == base &&
			candidate.Operation == operation {
			term = candidate
			count++
		}
	}
	return term, count == 1
}

func hasAffineProofMetadata(fn Function) bool {
	for _, guard := range fn.ProofGuards {
		if strings.HasPrefix(guard.ID, "proof:affine-const:") {
			return true
		}
	}
	for _, use := range fn.ProofUses {
		if strings.HasPrefix(use.ProofID, "proof:affine-const:") {
			return true
		}
	}
	for _, term := range fn.ProofTerms {
		if strings.HasPrefix(term.ID, "proof:affine-const:") {
			return true
		}
	}
	for _, fact := range fn.RangeFacts {
		if strings.HasPrefix(fact.ProofID, "proof:affine-const:") {
			return true
		}
	}
	return false
}

func proofGuardForID(fn Function, proofID string) (ProofGuard, bool) {
	for _, guard := range fn.ProofGuards {
		if guard.ID == proofID {
			return guard, true
		}
	}
	return ProofGuard{}, false
}

func proofUseForID(fn Function, proofID string) (ProofUse, bool) {
	for _, use := range fn.ProofUses {
		if use.ProofID == proofID {
			return use, true
		}
	}
	return ProofUse{}, false
}

func operationForID(fn Function, opID string) (Operation, bool) {
	for _, op := range fn.Ops {
		if op.ID == opID {
			return op, true
		}
	}
	return Operation{}, false
}

func rangeFactForProofID(fn Function, proofID string) (RangeFact, bool) {
	for _, fact := range fn.RangeFacts {
		if fact.ProofID == proofID {
			return fact, true
		}
	}
	return RangeFact{}, false
}
