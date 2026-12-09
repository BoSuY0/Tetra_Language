package model

import (
	"encoding/json"
	"testing"
)

func TestCollectionOptionalLegacyWireV4(t *testing.T) {
	for _, test := range []struct {
		name   string
		layout CollectionElementLayoutV1
		wire   string
	}{
		{"scalar", CollectionElementLayoutV1{
			ValueBytes: 4, Alignment: 4, Stride: 4, ValueSlotOffsets: []uint32{0},
		}, `{"ValueBytes":4,"Alignment":4,"Stride":4,` +
			`"ValueSlotOffsets":[0],"OwnedLeaves":null}`},
		{"allocation", CollectionElementLayoutV1{
			ValueBytes: 16, Alignment: 8, Stride: 32, ValueSlotOffsets: []uint32{0, 8},
			OwnedLeaves: []CollectionOwnedLeafLayoutV1{{
				TypeName: "[]u8", TokenOffset: 16, LiveOffset: 24,
			}},
		}, `{"ValueBytes":16,"Alignment":8,"Stride":32,"ValueSlotOffsets":[0,8],` +
			`"OwnedLeaves":[{"Path":"","TypeName":"[]u8","ValueOffset":0,` +
			`"TokenOffset":16,"LiveOffset":24}]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := json.Marshal(test.layout)
			if err != nil || string(got) != test.wire {
				t.Fatalf("legacy collection wire changed: %s, %v", got, err)
			}
		})
	}
}
