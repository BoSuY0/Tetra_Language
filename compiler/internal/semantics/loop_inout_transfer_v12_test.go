package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

const loopInoutIdentityTransferSourceV12 = `
struct Box:
    data: []u8

func mutate(value: inout Box, mark: Int) -> Int:
    value.data[0] = mark
    return value.data[0] - mark

func work() -> Int uses alloc, mem:
    var box: Box = Box(data: core.make_u8(32))
    var j: Int = 0
    var result: Int = 0
    while j < 3:
        let delta: Int = mutate(box, j + 1)
        result = result + delta
        j = j + 1
    return result

func main() -> Int uses alloc, mem:
    return work()
`

func TestLoopCarriedInoutIdentityTransferV12IsExplicitOnly(t *testing.T) {
	program, err := frontend.Parse([]byte(loopInoutIdentityTransferSourceV12))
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
			got := checked.FuncSigs["work"].ReleaseLifecycleUnsupported
			if got != row.unsupported {
				t.Fatalf("release lifecycle unsupported = %q, want %q", got, row.unsupported)
			}
		})
	}
}

func TestLoopCarriedInoutIdentityTransferV12RejectsUnprovedChanges(t *testing.T) {
	types := map[string]*TypeInfo{
		"Box": {
			Name: "Box", Kind: TypeStruct,
			Fields: []FieldInfo{{Name: "data", TypeName: "[]u8"}},
		},
		"Nested": {
			Name: "Nested", Kind: TypeStruct,
			Fields: []FieldInfo{{Name: "box", TypeName: "Box"}},
		},
	}
	base := FuncSig{
		ReleaseContractLocal: true,
		ParamTypes:           []string{"Box", "i32"},
		ParamOwnership:       []string{"inout", ""},
		ReturnType:           "i32",
		InoutSliceOwnerSummary: map[int]ReturnResourceSummary{
			0: {"data": {{ParamIndex: 0, ParamPath: "data"}}},
		},
	}
	if !loopCarriedInoutIdentityTransferV12(base, 0, types) {
		t.Fatal("exact identity transfer was not proved")
	}
	for _, row := range []struct {
		name   string
		mutate func(*FuncSig)
	}{
		{
			name: "different source",
			mutate: func(sig *FuncSig) {
				sig.InoutSliceOwnerSummary[0]["data"][0].ParamIndex = 1
			},
		},
		{
			name: "different path",
			mutate: func(sig *FuncSig) {
				sig.InoutSliceOwnerSummary[0]["data"][0].ParamPath = "other"
			},
		},
		{
			name: "unsupported callee",
			mutate: func(sig *FuncSig) {
				sig.ReleaseLifecycleUnsupported = "release lifecycle unsupported: control flow"
			},
		},
		{
			name:   "throwing callee",
			mutate: func(sig *FuncSig) { sig.ThrowsType = "Error" },
		},
		{
			name: "nested leaf",
			mutate: func(sig *FuncSig) {
				sig.ParamTypes = append([]string(nil), sig.ParamTypes...)
				sig.ParamTypes[0] = "Nested"
				sig.InoutSliceOwnerSummary = map[int]ReturnResourceSummary{
					0: {"box.data": {{ParamIndex: 0, ParamPath: "box.data"}}},
				}
			},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			candidate := base
			candidate.InoutSliceOwnerSummary = cloneInoutSliceOwnerSummary(
				base.InoutSliceOwnerSummary,
			)
			row.mutate(&candidate)
			if loopCarriedInoutIdentityTransferV12(candidate, 0, types) {
				t.Fatal("unproved transfer was admitted")
			}
		})
	}
}
