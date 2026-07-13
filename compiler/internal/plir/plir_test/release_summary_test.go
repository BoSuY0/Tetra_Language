package plir_test

import (
	"strings"
	"testing"

	. "tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestFunctionSummaryPreservesReleaseDescriptorRoots(t *testing.T) {
	param := releaseSummaryRef("a")
	result := releaseSummaryRef("b")
	thrown := releaseSummaryRef("c")
	summary, err := FunctionSummaryFromFuncSig("pkg.transfer", semantics.FuncSig{
		ParamNames:              []string{"payload"},
		ParamTypes:              []string{"Box"},
		ParamOwnership:          []string{"consume"},
		ReturnType:              "Box",
		ThrowsType:              "Failure",
		ReturnRegionParam:       semantics.SummaryParamNone,
		ReturnResourceParam:     semantics.SummaryParamNone,
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{&param},
		ReturnReleaseDescriptor: &result,
		ThrowReleaseDescriptor:  &thrown,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	if len(summary.ParamReleaseDescriptors) != 1 ||
		summary.ParamReleaseDescriptors[0] == nil ||
		*summary.ParamReleaseDescriptors[0] != param {
		t.Fatalf("parameter release roots = %#v", summary.ParamReleaseDescriptors)
	}
	if summary.ReturnReleaseDescriptor == nil ||
		*summary.ReturnReleaseDescriptor != result {
		t.Fatalf("return release root = %#v", summary.ReturnReleaseDescriptor)
	}
	if summary.ThrowReleaseDescriptor == nil || *summary.ThrowReleaseDescriptor != thrown {
		t.Fatalf("throw release root = %#v", summary.ThrowReleaseDescriptor)
	}
}

func releaseSummaryRef(fill string) releasecontract.ReleaseDescriptorRefV1 {
	return releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: "release:sha256:" + strings.Repeat(fill, 64),
	}
}
