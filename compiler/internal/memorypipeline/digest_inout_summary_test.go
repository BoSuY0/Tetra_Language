package memorypipeline

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/plir"
)

func TestCloneSummaryDeepClonesInoutSliceOwnerSummary(t *testing.T) {
	original := &plir.FunctionSummary{
		InoutSliceOwnerSummary: plir.InoutSliceOwnerSummary{
			1: {
				"payload": {
					{ParamIndex: 0, ParamPath: "source"},
				},
			},
		},
	}

	cloned := cloneSummary(original)
	cloned.InoutSliceOwnerSummary[1]["payload"][0].ParamPath = "changed"
	cloned.InoutSliceOwnerSummary[1]["other"] = []plir.ResourceProvenance{
		{ParamIndex: 1},
	}
	cloned.InoutSliceOwnerSummary[2] = plir.ResourceProvenanceSummary{
		"": {{ParamIndex: 0}},
	}

	want := plir.InoutSliceOwnerSummary{
		1: {
			"payload": {
				{ParamIndex: 0, ParamPath: "source"},
			},
		},
	}
	if !reflect.DeepEqual(original.InoutSliceOwnerSummary, want) {
		t.Fatalf(
			"cloneSummary mutation changed original inout summary: %#v",
			original.InoutSliceOwnerSummary,
		)
	}
}

func TestNormalizePLIRCanonicalizesEveryProvenanceList(t *testing.T) {
	unsorted := []plir.ResourceProvenance{
		{ParamIndex: 1, ParamPath: "z"},
		{ParamIndex: 0, ParamPath: "z"},
		{ParamIndex: 0, ParamPath: "a"},
	}
	original := &plir.Program{Funcs: []plir.Function{{
		Name: "store",
		Summary: &plir.FunctionSummary{
			ReturnResourceSummary: plir.ResourceProvenanceSummary{
				"return": append([]plir.ResourceProvenance(nil), unsorted...),
			},
			ThrowResourceSummary: plir.ResourceProvenanceSummary{
				"throw": append([]plir.ResourceProvenance(nil), unsorted...),
			},
			InoutSliceOwnerSummary: plir.InoutSliceOwnerSummary{
				1: {
					"stored": append([]plir.ResourceProvenance(nil), unsorted...),
				},
			},
		},
	}}}

	normalized := normalizePLIR(original)
	want := []plir.ResourceProvenance{
		{ParamIndex: 0, ParamPath: "a"},
		{ParamIndex: 0, ParamPath: "z"},
		{ParamIndex: 1, ParamPath: "z"},
	}
	gotSummary := normalized.Funcs[0].Summary
	gotLists := []struct {
		name string
		got  []plir.ResourceProvenance
	}{
		{name: "return", got: gotSummary.ReturnResourceSummary["return"]},
		{name: "throw", got: gotSummary.ThrowResourceSummary["throw"]},
		{name: "inout", got: gotSummary.InoutSliceOwnerSummary[1]["stored"]},
	}
	for _, item := range gotLists {
		if !reflect.DeepEqual(item.got, want) {
			t.Errorf("normalized %s provenance = %#v, want %#v", item.name, item.got, want)
		}
	}
	if !reflect.DeepEqual(
		original.Funcs[0].Summary.InoutSliceOwnerSummary[1]["stored"],
		unsorted,
	) {
		t.Fatalf(
			"normalizePLIR mutated original inout provenance: %#v",
			original.Funcs[0].Summary.InoutSliceOwnerSummary,
		)
	}
}
