package ir

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCollectionEnumGuardCloneAndLegacyWireV10(t *testing.T) {
	legacy := &CollectionEnumElementV7{
		ValueBytes: 24, FilledOffset: 24, Stride: 48,
		Cases:  []CollectionEnumCaseV7{{Ordinal: 0, ValueOffsets: []uint32{8, 16}}, {Ordinal: 1}},
		Leaves: []CollectionEnumLeafV7{{Ordinal: 0, ValueOffset: 8, TokenOffset: 32, LiveOffset: 40}},
	}
	for _, value := range []*CollectionEnumElementV7{legacy, CloneCollectionEnumV7(legacy)} {
		body, err := json.Marshal(value)
		if err != nil || strings.Contains(string(body), "V10") {
			t.Fatalf("legacy enum wire changed: %s, %v", body, err)
		}
	}
	guard := CollectionElementGuardV10{Kind: CollectionEnumTagV10, Expected: 0}
	legacy.TagsV10 = []CollectionGuardedTagV10{{
		Kind: CollectionOptionalTagV10, Offset: 16, CaseCount: 2,
		Guards: []CollectionElementGuardV10{guard},
	}}
	legacy.ValuesV10 = []CollectionGuardedValueV10{{
		Offset: 8, Guards: []CollectionElementGuardV10{guard},
	}}
	legacy.Leaves[0].GuardsV10 = []CollectionElementGuardV10{guard}
	copy := CloneCollectionEnumV7(legacy)
	copy.TagsV10[0].Guards[0].Expected = 1
	copy.ValuesV10[0].Guards[0].Expected = 1
	copy.Leaves[0].GuardsV10[0].Expected = 1
	if legacy.TagsV10[0].Guards[0].Expected != 0 || legacy.ValuesV10[0].Guards[0].Expected != 0 ||
		legacy.Leaves[0].GuardsV10[0].Expected != 0 {
		t.Fatal("guard clone aliases checked source storage")
	}
}
