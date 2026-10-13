package semantics

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestGuardedReleaseLayoutTracksNestedDiscriminantsV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `enum Inner:
    case empty
    case pair(Int, island, []u8)
    case other(island)
struct Wrap:
    prefix: Int
    inner: Inner?
enum Outer:
    case empty
    case packed(Wrap, island)
func main() -> Int:
    let value: Outer? = none
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	leaves, ok := OwnedReleaseGuardedLeavesV2("Outer?", checked.Types)
	if !ok || len(leaves) != 4 {
		t.Fatalf("layout = %+v, supported=%v", leaves, ok)
	}
	outer := []OwnedReleaseGuardV2{
		{Kind: releasecontract.ReleaseGuardOptionalPresent, Offset: 9},
		{Kind: releasecontract.ReleaseGuardEnumTagEq, Path: "value", ExpectedOrdinal: 1},
	}
	inner := append(append([]OwnedReleaseGuardV2(nil), outer...),
		OwnedReleaseGuardV2{Kind: releasecontract.ReleaseGuardOptionalPresent,
			Path: "value.packed.0.inner", Offset: 7},
		OwnedReleaseGuardV2{Kind: releasecontract.ReleaseGuardEnumTagEq,
			Path: "value.packed.0.inner.value", Offset: 2, ExpectedOrdinal: 1})
	other := append([]OwnedReleaseGuardV2(nil), inner...)
	other[len(other)-1].ExpectedOrdinal = 2
	want := []OwnedGuardedReleaseLeafV2{
		{OwnedAllocationLeafV1{"value.packed.0.inner.value.pair.1", "island", 4},
			"$elem.$case1.payload0.inner.$elem.$case1.payload1", inner},
		{OwnedAllocationLeafV1{"value.packed.0.inner.value.pair.2", "[]u8", 5},
			"$elem.$case1.payload0.inner.$elem.$case1.payload2", inner},
		{OwnedAllocationLeafV1{"value.packed.0.inner.value.other.0", "island", 3},
			"$elem.$case1.payload0.inner.$elem.$case2.payload0", other},
		{OwnedAllocationLeafV1{"value.packed.1", "island", 8},
			"$elem.$case1.payload1", outer},
	}
	if !reflect.DeepEqual(leaves, want) {
		t.Fatalf("layout = %+v, want %+v", leaves, want)
	}
	sumLeaves, ok := OwnedReleaseSumLeavesV2("Outer?", checked.Types)
	if !ok || len(sumLeaves) != len(want) {
		t.Fatalf("nested sum leaves = %+v, supported=%v", sumLeaves, ok)
	}
	for index, leaf := range sumLeaves {
		if leaf.OwnedAllocationLeafV1 != want[index].OwnedAllocationLeafV1 || leaf.Case != "some" {
			t.Fatalf("nested sum leaf %d = %+v", index, leaf)
		}
	}
	if _, ok := OwnedReleaseLeavesV2("Outer?", checked.Types); ok {
		t.Fatal("guarded leaves became unguarded owners")
	}
	leaves[0].Guards[0].Offset = 100
	if !reflect.DeepEqual(leaves[1].Guards, want[1].Guards) {
		t.Fatal("leaf guard storage aliases a sibling")
	}
}

func TestGuardedReleaseLayoutKeepsOverlappingEnumOwnersSeparateV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `enum Owner:
    case first(island)
    case second(island)
func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	leaves, ok := OwnedReleaseGuardedLeavesV2("Owner", checked.Types)
	if !ok || len(leaves) != 2 || leaves[0].Offset != 1 || leaves[1].Offset != 1 {
		t.Fatalf("overlapping payloads = %+v, supported=%v", leaves, ok)
	}
	for i, leaf := range leaves {
		if len(leaf.Guards) != 1 || leaf.Guards[0].Offset != 0 ||
			leaf.Guards[0].ExpectedOrdinal != int32(i) {
			t.Fatalf("case %d guard = %+v", i, leaf.Guards)
		}
	}
	if leaves[0].Path == leaves[1].Path || leaves[0].ResourcePath == leaves[1].ResourcePath {
		t.Fatal("exclusive owners lost their distinct identities")
	}
}

func TestGuardedReleaseLayoutRejectsIncompleteShapesV2(t *testing.T) {
	for _, test := range []struct {
		name  string
		types map[string]*TypeInfo
	}{
		{"missing", nil},
		{"cycle", map[string]*TypeInfo{"Owner": {
			Kind: TypeStruct, Fields: []FieldInfo{{Name: "self", TypeName: "Owner"}},
		}}},
		{"missing-width", map[string]*TypeInfo{"Owner": {
			Kind: TypeEnum, EnumCases: []EnumCaseInfo{{Name: "held", PayloadTypes: []string{"island"}}},
		}}},
		{"optional-without-tag", map[string]*TypeInfo{"Owner": {
			Kind: TypeOptional, ElemType: "island", SlotCount: 1,
		}}},
		{"owning-array", map[string]*TypeInfo{"Owner": {
			Kind: TypeArray, ElemType: "island", ArrayLen: 2, SlotCount: 2,
		}}},
		{"raw-owner", map[string]*TypeInfo{"Owner": {
			Kind: TypeStruct, Fields: []FieldInfo{{Name: "raw", TypeName: "raw.Allocation"}},
		}}},
		{"runtime-owner", map[string]*TypeInfo{"Owner": {
			Kind: TypeStruct, RuntimeOwned: true,
		}}},
		{"raw-array", map[string]*TypeInfo{"Owner": {
			Kind: TypeArray, ElemType: "raw.Allocation", ArrayLen: 2, SlotCount: 10,
		}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if leaves, ok := OwnedReleaseGuardedLeavesV2("Owner", test.types); ok || leaves != nil {
				t.Fatalf("unsupported layout escaped: %+v, supported=%v", leaves, ok)
			}
		})
	}
}

func TestGuardedReleaseLayoutAllowsScalarArrayV2(t *testing.T) {
	types := map[string]*TypeInfo{
		"Int":     {Kind: TypeI32, SlotCount: 1},
		"Scalars": {Kind: TypeArray, ElemType: "Int", ArrayLen: 2, SlotCount: 2},
	}
	if leaves, ok := OwnedReleaseGuardedLeavesV2("Scalars", types); !ok || len(leaves) != 0 {
		t.Fatalf("scalar array acquired release authority: %+v, supported=%v", leaves, ok)
	}
}
