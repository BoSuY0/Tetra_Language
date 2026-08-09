package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestFunctionSummaryPreservesGenericArityAndDigest(t *testing.T) {
	index := 0
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:           releasecontract.DescriptorRefTypeParam,
		TypeParamIndex: &index,
	}
	base := semantics.FuncSig{
		Generic:                 true,
		GenericArity:            1,
		ReturnType:              "T",
		ReturnReleaseDescriptor: &ref,
		ReturnRegionParam:       semantics.SummaryParamNone,
		ReturnResourceParam:     semantics.SummaryParamNone,
	}
	one, err := FunctionSummaryFromFuncSig("pkg.identity", base)
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig(one): %v", err)
	}
	base.GenericArity = 2
	two, err := FunctionSummaryFromFuncSig("pkg.identity", base)
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig(two): %v", err)
	}
	if one.GenericArity != 1 {
		t.Fatalf("summary GenericArity = %d, want 1", one.GenericArity)
	}
	if one.ContractDigest == two.ContractDigest {
		t.Fatalf("generic arity did not change summary digest %q", one.ContractDigest)
	}
}

func TestVerifyProgramRejectsReleaseTypeParameterOutsideGenericArity(
	t *testing.T,
) {
	prog := genericReleaseArityProgramForTest(t, 999)
	err := VerifyProgram(&prog)
	if err == nil || !strings.Contains(err.Error(), "outside generic arity 1") {
		t.Fatalf("VerifyProgram error = %v, want nested arity rejection", err)
	}
}

func TestVerifyProgramRejectsRootTypeParameterOutsideGenericArity(
	t *testing.T,
) {
	index := 999
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	prog := Program{
		Schema:                PLIRSchemaV3,
		MemoryCallABI:         MemoryCallABIContractV3,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Funcs: []Function{{
			Name: "pkg.generic",
			Summary: &FunctionSummary{
				Generic:      true,
				GenericArity: 1,
				ReturnReleaseDescriptor: &releasecontract.ReleaseDescriptorRefV1{
					Kind:           releasecontract.DescriptorRefTypeParam,
					TypeParamIndex: &index,
				},
			},
		}},
	}
	err = VerifyProgram(&prog)
	if err == nil || !strings.Contains(err.Error(), "outside generic arity 1") {
		t.Fatalf("VerifyProgram error = %v, want root arity rejection", err)
	}
}

func TestVerifyFunctionRejectsInconsistentGenericArity(t *testing.T) {
	err := VerifyFunction(Function{
		Name: "pkg.bad",
		Summary: &FunctionSummary{
			Generic:      true,
			GenericArity: 0,
		},
	})
	if err == nil || !strings.Contains(err.Error(), "generic arity") {
		t.Fatalf("VerifyFunction error = %v, want generic-arity rejection", err)
	}
}

func genericReleaseArityProgramForTest(t *testing.T, index int) Program {
	t.Helper()
	root, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutStruct,
				ShapeID: releasecontract.ReleaseShapeDigestPrefix + strings.Repeat("7", 64),
				Arity:   1,
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionChildren,
			},
			Children: []releasecontract.ReleaseChildV1{{
				Path:           "payload",
				TypeParamIndex: &index,
			}},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{root},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	return Program{
		Schema:                PLIRSchemaV3,
		MemoryCallABI:         MemoryCallABIContractV3,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Funcs: []Function{{
			Name: "pkg.generic",
			Summary: &FunctionSummary{
				Generic:      true,
				GenericArity: 1,
				ReturnReleaseDescriptor: &releasecontract.ReleaseDescriptorRefV1{
					Kind:         releasecontract.DescriptorRefConcrete,
					DescriptorID: root.ID,
				},
			},
		}},
	}
}
