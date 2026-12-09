package semantics

import (
	"fmt"
	"sort"
)

// An enum collection header has two value slots independent of its payload
// layout. During declaration resolution it grants no element release fact.
func pendingCollectionEnumHeaderV8(
	name string, types map[string]*TypeInfo, opt CheckOptions, complete bool,
	pending map[string]bool,
) (*TypeInfo, bool) {
	if complete || !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return nil, false
	}
	element, slice := sliceElemName(name)
	if !slice {
		return nil, false
	}
	stem := element
	for {
		next, nested := sliceElemName(stem)
		if !nested {
			break
		}
		stem = next
	}
	if info := types[stem]; info == nil || info.Kind != TypeEnum {
		return nil, false
	}
	if types[element] == nil {
		pendingCollectionEnumHeaderV8(element, types, opt, false, pending)
	}
	info := makeSliceTypeInfo(name, element)
	types[name] = info
	pending[name] = true
	return info, true
}

// Finish all deferred headers before any constructor, claim, descriptor or
// function body is checked. Dependency cycles never gain release authority.
func completeCollectionEnumHeadersV8(
	types map[string]*TypeInfo, opt CheckOptions, pending map[string]bool,
) error {
	if !opt.ExplicitMemoryRuntimeV2 || !opt.CanonicalAggregateReleaseV1 {
		return nil
	}
	active, done := map[string]bool{}, map[string]bool{}
	var build func(string) (*TypeInfo, error)
	build = func(name string) (*TypeInfo, error) {
		info := types[name]
		if info == nil {
			return nil, fmt.Errorf("enum collection dependency '%s' has no checked type", name)
		}
		if done[name] {
			return info, nil
		}
		if active[name] {
			return nil, fmt.Errorf("enum collection owner nesting is cyclic at '%s' (limit %d)",
				name, collectionOwnerDepthLimitV7)
		}
		active[name] = true
		defer delete(active, name)
		var dependencies []string
		switch info.Kind {
		case TypeSlice, TypeOptional:
			dependencies = append(dependencies, info.ElemType)
		case TypeStruct:
			for _, field := range info.Fields {
				dependencies = append(dependencies, field.TypeName)
			}
		case TypeEnum:
			for _, variant := range info.EnumCases {
				dependencies = append(dependencies, variant.PayloadTypes...)
			}
		}
		for _, dependency := range dependencies {
			if _, err := build(dependency); err != nil {
				return nil, err
			}
		}
		if info.Kind == TypeSlice && info.CollectionElement == nil {
			if resolved, handled, err := buildCollectionTypeV7(name, types, opt, build); handled {
				if err != nil {
					return nil, err
				}
				info = resolved
			}
		}
		done[name] = true
		return info, nil
	}
	var names []string
	for name := range pending {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, err := build(name); err != nil {
			return err
		}
	}
	return nil
}
