package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

func collectionLeafGuardsV10(leaf OwnedGuardedReleaseLeafV2) []model.CollectionElementGuardV10 {
	result := make([]model.CollectionElementGuardV10, 0, len(leaf.Guards))
	for _, guard := range leaf.Guards {
		expected := guard.ExpectedOrdinal
		if guard.Kind == releasecontract.ReleaseGuardOptionalPresent {
			expected = 1
		}
		result = append(result, model.CollectionElementGuardV10{
			Kind: string(guard.Kind), Offset: uint32(guard.Offset) * 8, Expected: expected,
		})
	}
	return result
}

func collectionNestedSumValuesV10(
	name string, types map[string]*TypeInfo, layout *model.CollectionEnumElementV7,
) error {
	root := name
	var values []model.CollectionGuardedValueV10
	var tags []model.CollectionGuardedTagV10
	var walk func(string, int, []model.CollectionElementGuardV10, int) error
	walk = func(name string, offset int, guards []model.CollectionElementGuardV10, depth int) error {
		info := types[name]
		if info == nil || depth > collectionOwnerDepthLimitV7 {
			return fmt.Errorf("enum collection nested sum exceeds the checked layout bound")
		}
		word := func(slot int) {
			values = append(values, model.CollectionGuardedValueV10{
				Offset: uint32(offset+slot) * 8,
				Guards: append([]model.CollectionElementGuardV10(nil), guards...),
			})
		}
		switch info.Kind {
		case TypeStruct:
			for _, field := range info.Fields {
				if field.FunctionTypeValue {
					return fmt.Errorf("enum collection payload field '%s' has function ownership", field.Name)
				}
				if err := walk(field.TypeName, offset+field.Offset, guards, depth+1); err != nil {
					return err
				}
			}
		case TypeEnum, TypeOptional:
			tag := offset
			kind := releasecontract.ReleaseGuardEnumTagEq
			count := uint32(len(info.EnumCases))
			if info.Kind == TypeOptional {
				tag += info.SlotCount - 1
				kind, count = releasecontract.ReleaseGuardOptionalPresent, 2
			}
			if len(guards) != 0 || name != root {
				tags = append(tags, model.CollectionGuardedTagV10{
					Kind: string(kind), Offset: uint32(tag) * 8, CaseCount: count,
					Guards: append([]model.CollectionElementGuardV10(nil), guards...),
				})
			}
			word(tag - offset)
			part := func(child string, start int, ordinal int32) error {
				chain := append(append([]model.CollectionElementGuardV10(nil), guards...),
					model.CollectionElementGuardV10{Kind: string(kind),
						Offset: uint32(tag) * 8, Expected: ordinal})
				return walk(child, start, chain, depth+1)
			}
			if info.Kind == TypeOptional {
				return part(info.ElemType, offset, 1)
			}
			for _, variant := range info.EnumCases {
				start := offset + 1
				for _, payload := range variant.PayloadTypes {
					if err := part(payload, start, variant.Ordinal); err != nil {
						return err
					}
					start += types[payload].SlotCount
				}
			}
		default:
			for slot := 0; slot < info.SlotCount; slot++ {
				word(slot)
			}
		}
		return nil
	}
	if err := walk(name, 0, nil, 0); err != nil {
		return err
	}
	if len(tags) != 0 {
		layout.ValuesV10, layout.TagsV10 = values, tags
	}
	return nil
}
