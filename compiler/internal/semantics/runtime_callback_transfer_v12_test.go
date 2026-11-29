package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

const runtimeCallbackConsumeTransferSourceV12 = `
struct Box:
    data: []u8

func consume_box(box: consume Box) -> Int:
    return box.data.len

func invoke(callback: fn(consume Box) -> Int, box: consume Box) -> Int:
    return callback(box)

func main() -> Int:
    return 0
`

func TestRuntimeCallbackConsumeTransferV12IsExplicitOnly(t *testing.T) {
	program, err := frontend.Parse([]byte(runtimeCallbackConsumeTransferSourceV12))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name        string
		explicit    bool
		unsupported string
	}{
		{name: "default", unsupported: ReleaseLifecycleUnsupportedAggregateTransferV1},
		{name: "explicit-v2", explicit: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked, err := checkAggregateCollectionLaneV1(program, row.explicit)
			if err != nil {
				t.Fatal(err)
			}
			got := checked.FuncSigs["invoke"].ReleaseLifecycleUnsupported
			if got != row.unsupported {
				t.Fatalf("release lifecycle unsupported = %q, want %q", got, row.unsupported)
			}
		})
	}
}

func TestRuntimeCallbackConsumeTransferV12RequiresExactContract(t *testing.T) {
	program, err := frontend.Parse([]byte(runtimeCallbackConsumeTransferSourceV12))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := checkAggregateCollectionLaneV1(program, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range checked.Funcs {
		if fn.Name == "invoke" &&
			!CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) {
			t.Fatal("completed semantic contract still fails the release dataflow boundary")
		}
	}
	base := checked.FuncSigs["invoke"]
	fact, exact := RuntimeCallbackConsumeTransferV12(base, "callback", "box", checked.Types)
	if !exact || fact.CallableParamIndex != 0 || fact.SourceParamIndex != 1 ||
		fact.SourceType != "Box" || fact.LeafPath != "data" || fact.LeafType != "[]u8" ||
		fact.RootDescriptorID == "" {
		t.Fatalf("runtime callback fact = %+v, exact=%v", fact, exact)
	}
	for _, row := range []struct {
		name   string
		mutate func(*FuncSig)
	}{
		{
			name: "borrowed callback argument",
			mutate: func(sig *FuncSig) {
				sig.ParamFunctionOwnership = append([][]string(nil), sig.ParamFunctionOwnership...)
				sig.ParamFunctionOwnership[0] = []string{"borrow"}
			},
		},
		{
			name: "callback effect",
			mutate: func(sig *FuncSig) {
				sig.ParamFunctionEffects = append([][]string(nil), sig.ParamFunctionEffects...)
				sig.ParamFunctionEffects[0] = []string{"mem"}
			},
		},
		{
			name: "missing release root",
			mutate: func(sig *FuncSig) {
				sig.ParamReleaseDescriptors = append(
					[]*releasecontract.ReleaseDescriptorRefV1(nil), sig.ParamReleaseDescriptors...,
				)
				sig.ParamReleaseDescriptors[1] = nil
			},
		},
		{
			name:   "throwing caller",
			mutate: func(sig *FuncSig) { sig.ThrowsType = "Error" },
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			candidate := base
			candidate.ParamFunctionOwnership = cloneRuntimeCallbackRowsV12(
				base.ParamFunctionOwnership,
			)
			candidate.ParamFunctionEffects = cloneRuntimeCallbackRowsV12(
				base.ParamFunctionEffects,
			)
			candidate.ParamReleaseDescriptors = append(
				[]*releasecontract.ReleaseDescriptorRefV1(nil),
				base.ParamReleaseDescriptors...,
			)
			row.mutate(&candidate)
			if _, ok := RuntimeCallbackConsumeTransferV12(
				candidate, "callback", "box", checked.Types,
			); ok {
				t.Fatal("unproved runtime callback transfer was admitted")
			}
		})
	}
}

func cloneRuntimeCallbackRowsV12(rows [][]string) [][]string {
	clone := make([][]string, len(rows))
	for index := range rows {
		clone[index] = append([]string(nil), rows[index]...)
	}
	return clone
}
