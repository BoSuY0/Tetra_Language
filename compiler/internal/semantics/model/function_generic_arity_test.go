package model

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestFunctionContractGenericArityRoundTripAndDigest(t *testing.T) {
	one := genericArityFuncSigForTest(1, 0)
	two := genericArityFuncSigForTest(2, 0)
	oneContract, err := ProjectFunctionContractV1("pkg.identity", one)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1(one): %v", err)
	}
	twoContract, err := ProjectFunctionContractV1("pkg.identity", two)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1(two): %v", err)
	}
	if oneContract.GenericArity != 1 {
		t.Fatalf("GenericArity = %d, want 1", oneContract.GenericArity)
	}
	if oneContract.Digest == twoContract.Digest {
		t.Fatalf("generic arity did not change contract digest %q", oneContract.Digest)
	}
	base := one
	base.ReturnReleaseDescriptor = nil
	imported, err := ApplyFunctionContractV1ToFuncSig(
		"pkg.identity",
		base,
		oneContract,
	)
	if err != nil {
		t.Fatalf("ApplyFunctionContractV1ToFuncSig: %v", err)
	}
	if !imported.Generic || imported.GenericArity != 1 {
		t.Fatalf("imported generic signature = %#v", imported)
	}
}

func TestFunctionContractRejectsInconsistentGenericArity(t *testing.T) {
	tests := []FuncSig{
		{Generic: true, GenericArity: 0},
		{Generic: false, GenericArity: 1},
		{Generic: true, GenericArity: -1},
	}
	for _, sig := range tests {
		sig.ReturnRegionParam = SummaryParamNone
		sig.ReturnResourceParam = SummaryParamNone
		err := ValidateFuncSigContract("pkg.bad", sig, nil)
		if err == nil || !strings.Contains(err.Error(), "generic arity") {
			t.Fatalf("ValidateFuncSigContract(%#v) error = %v", sig, err)
		}
	}
}

func TestFunctionContractRejectsTypeParameterIndexOutsideArity(t *testing.T) {
	sig := genericArityFuncSigForTest(1, 999)
	err := ValidateFuncSigContract("pkg.bad", sig, nil)
	if err == nil || !strings.Contains(err.Error(), "outside generic arity 1") {
		t.Fatalf("ValidateFuncSigContract error = %v, want arity rejection", err)
	}
}

func genericArityFuncSigForTest(arity, index int) FuncSig {
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:           releasecontract.DescriptorRefTypeParam,
		TypeParamIndex: &index,
	}
	return FuncSig{
		Generic:                 true,
		GenericArity:            arity,
		ReturnType:              "T",
		ReturnOwnership:         "owned",
		ReturnReleaseDescriptor: &ref,
		ReturnRegionParam:       SummaryParamNone,
		ReturnResourceParam:     SummaryParamNone,
	}
}
