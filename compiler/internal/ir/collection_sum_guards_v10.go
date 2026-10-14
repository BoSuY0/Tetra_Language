package ir

import (
	"fmt"
	"reflect"
)

const (
	CollectionEnumTagV10     = "enum_tag_eq"
	CollectionOptionalTagV10 = "optional_present"
)

type CollectionElementGuardV10 struct {
	Kind     string
	Offset   uint32
	Expected int32
}

type CollectionGuardedValueV10 struct {
	Offset uint32
	Guards []CollectionElementGuardV10
}

type CollectionGuardedTagV10 struct {
	Kind      string
	Offset    uint32
	CaseCount uint32
	Guards    []CollectionElementGuardV10
}

func CollectionLeafGuardsV10(leaf CollectionEnumLeafV7) []CollectionElementGuardV10 {
	if len(leaf.GuardsV10) != 0 {
		return leaf.GuardsV10
	}
	return []CollectionElementGuardV10{{Kind: CollectionEnumTagV10, Expected: leaf.Ordinal}}
}

func CollectionGuardsExclusiveV10(left, right []CollectionElementGuardV10) bool {
	for _, first := range left {
		for _, second := range right {
			if first.Kind == second.Kind && first.Offset == second.Offset &&
				first.Expected != second.Expected {
				return true
			}
		}
	}
	return false
}

func cloneCollectionSumGuardsV10(layout *CollectionEnumElementV7) {
	for i := range layout.Leaves {
		layout.Leaves[i].GuardsV10 = append([]CollectionElementGuardV10(nil),
			layout.Leaves[i].GuardsV10...)
	}
	layout.ValuesV10 = append([]CollectionGuardedValueV10(nil), layout.ValuesV10...)
	for i := range layout.ValuesV10 {
		layout.ValuesV10[i].Guards = append([]CollectionElementGuardV10(nil),
			layout.ValuesV10[i].Guards...)
	}
	layout.TagsV10 = append([]CollectionGuardedTagV10(nil), layout.TagsV10...)
	for i := range layout.TagsV10 {
		layout.TagsV10[i].Guards = append([]CollectionElementGuardV10(nil), layout.TagsV10[i].Guards...)
	}
}

func validateCollectionSumGuardsV10(layout *CollectionEnumElementV7) error {
	chain := func(guards []CollectionElementGuardV10) bool {
		if len(guards) > 8 {
			return false
		}
		for index, guard := range guards {
			if guard.Offset%8 != 0 || guard.Offset >= layout.ValueBytes || guard.Expected < 0 {
				return false
			}
			if index == 0 && guard.Offset == 0 && guard.Kind == CollectionEnumTagV10 &&
				int(guard.Expected) < len(layout.Cases) {
				continue
			}
			found := false
			for _, tag := range layout.TagsV10 {
				found = found || tag.Offset == guard.Offset && tag.Kind == guard.Kind &&
					uint32(guard.Expected) < tag.CaseCount &&
					(guard.Kind != CollectionOptionalTagV10 || guard.Expected == 1) &&
					reflect.DeepEqual(tag.Guards, guards[:index])
			}
			if !found {
				return false
			}
		}
		return true
	}
	if (len(layout.ValuesV10) == 0) != (len(layout.TagsV10) == 0) {
		return fmt.Errorf("nested sum collection omits guarded value storage")
	}
	for _, tag := range layout.TagsV10 {
		if tag.Offset == 0 || tag.Offset%8 != 0 || tag.Offset >= layout.ValueBytes ||
			len(tag.Guards) == 0 || !chain(tag.Guards) ||
			!(tag.Kind == CollectionEnumTagV10 && tag.CaseCount >= 1 && tag.CaseCount <= 64 ||
				tag.Kind == CollectionOptionalTagV10 && tag.CaseCount == 2) {
			return fmt.Errorf("nested sum collection tag lacks an ordered outer guard")
		}
	}
	for _, value := range layout.ValuesV10 {
		if value.Offset%8 != 0 || value.Offset >= layout.ValueBytes || !chain(value.Guards) ||
			(value.Offset == 0) != (len(value.Guards) == 0) {
			return fmt.Errorf("nested sum collection value lacks an exact active path")
		}
	}
	for _, leaf := range layout.Leaves {
		guards := CollectionLeafGuardsV10(leaf)
		if !chain(guards) || guards[0].Offset != 0 || guards[0].Kind != CollectionEnumTagV10 ||
			guards[0].Expected != leaf.Ordinal {
			return fmt.Errorf("nested sum collection leaf has a mismatched guard")
		}
	}
	return nil
}
