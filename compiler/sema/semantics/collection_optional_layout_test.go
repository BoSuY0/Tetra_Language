package semantics

import "testing"

func TestCollectionOptionalElementLayoutV4(t *testing.T) {
	types := baseTypes()
	if _, err := ensureTypeInfo("[]u8", types); err != nil {
		t.Fatal(err)
	}
	types["[]u8?"] = &TypeInfo{
		Name: "[]u8?", Kind: TypeOptional, ElemType: "[]u8", SlotCount: 3,
	}
	types["Island?"] = &TypeInfo{
		Name: "Island?", Kind: TypeOptional, ElemType: "island", SlotCount: 2,
	}
	types["str?"] = &TypeInfo{
		Name: "str?", Kind: TypeOptional, ElemType: "str", SlotCount: 3,
	}
	for _, test := range []struct {
		name string
		want bool
	}{
		{"[]u8?", true}, {"Island?", false}, {"str?", false}, {"[]u8", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			layout, err := collectionOptionalElementLayoutV4(test.name, types)
			if (err == nil) != test.want {
				t.Fatalf("layout = %+v, %v; want admission=%v", layout, err, test.want)
			}
			if test.want && (layout.TagOffset != 16 || layout.FilledOffset != 24 ||
				layout.Stride != 48 || len(layout.Leaves) != 1 ||
				layout.Leaves[0].TokenOffset != 32 || layout.Leaves[0].LiveOffset != 40 ||
				layout.Leaves[0].PresentValue != 1) {
				t.Fatalf("incorrect guarded layout: %+v", layout)
			}
		})
	}
}

func TestCollectionOptionalElementSourceTagV4(t *testing.T) {
	for _, mutation := range []string{"optional_width", "payload_width"} {
		t.Run(mutation, func(t *testing.T) {
			types := baseTypes()
			info, err := ensureTypeInfo("[]u8?", types)
			if err != nil {
				t.Fatal(err)
			}
			if mutation == "optional_width" {
				info.SlotCount++
			} else {
				types["[]u8"].SlotCount++
				info.SlotCount++
			}
			if _, err := collectionOptionalElementLayoutV4(info.Name, types); err == nil {
				t.Fatal("collection tag accepted a changed checked payload width")
			}
		})
	}
}
