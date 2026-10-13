package semantics

import (
	"strings"
	"testing"
)

func TestCollectionNestedLayoutV7(t *testing.T) {
	for _, depth := range []int{2, 3, 4, 8, 9} {
		t.Run(strings.Repeat("[]", depth)+"u8", func(t *testing.T) {
			types := map[string]*TypeInfo{
				"u8":   {Name: "u8", SlotCount: 1},
				"[]u8": makeSliceTypeInfo("[]u8", "u8"),
			}
			var build func(string) (*TypeInfo, error)
			build = func(name string) (*TypeInfo, error) {
				if info := types[name]; info != nil {
					return info, nil
				}
				info, handled, err := buildCollectionTypeV7(name, types, CheckOptions{
					CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
				}, build)
				if !handled {
					t.Fatalf("nested type was not selected: %s", name)
				}
				return info, err
			}
			info, err := build(strings.Repeat("[]", depth) + "u8")
			if depth > collectionOwnerDepthLimitV7 {
				if err == nil || !strings.Contains(err.Error(), "nesting exceeds limit 8") {
					t.Fatalf("nesting limit = %v", err)
				}
				return
			}
			if err != nil || info == nil || !ownedCollectionReleaseV7(info.Name, types) {
				t.Fatalf("nested backing contract = %#v, %v", info, err)
			}
			if (info.CollectionElement.NestedV7 != nil) != (depth > 2) {
				t.Fatalf("element walk depth %d: %#v", depth, info.CollectionElement)
			}
			if info.CollectionElement.Stride != 32 {
				t.Fatalf("slice element header/token/live stride = %d", info.CollectionElement.Stride)
			}
		})
	}
}

func TestCollectionNestedLayoutExplicitOnlyV7(t *testing.T) {
	for _, opt := range []CheckOptions{{}, {CanonicalAggregateReleaseV1: true}} {
		types := map[string]*TypeInfo{}
		_, handled, err := buildCollectionTypeV7("[][][]u8", types, opt,
			func(string) (*TypeInfo, error) { t.Fatal("default construction ran"); return nil, nil })
		if handled || err != nil || len(types) != 0 {
			t.Fatalf("default recursive admission = %t, %v, %#v", handled, err, types)
		}
	}
}
