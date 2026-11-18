package semantics

import (
	"fmt"
	"math"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

const collectionOwnerDepthLimitV7 = 8

// This construction is selected only by explicit V2. It preserves the V1
// value slots and token/live offsets, then binds each nested backing owner to
// its checked element layout. It does not authorize a source transfer.
func collectionElementLayoutV7(
	name string, types map[string]*TypeInfo, active map[string]bool, depth int,
) (*CollectionElementLayoutV1, error) {
	if name == "island" {
		return islandCollectionLeafLayoutV12()
	}
	if name == "str" {
		return nil, fmt.Errorf("nested collection leaf '%s' requires its own transport proof", name)
	}
	if depth > collectionOwnerDepthLimitV7 {
		return nil, fmt.Errorf("collection owner nesting exceeds limit %d", collectionOwnerDepthLimitV7)
	}
	if active[name] {
		return nil, fmt.Errorf("cyclic collection owner type '%s' is not supported", name)
	}
	info := types[name]
	if info == nil {
		return nil, fmt.Errorf("unknown collection element type '%s'", name)
	}
	if layout, handled, err := collectionClosureRecordLayoutV12(name, types); handled {
		return layout, err
	}
	if info.Kind == TypeEnum {
		return collectionEnumElementLayoutWalkV8(name, types, active, depth)
	}
	active[name] = true
	defer delete(active, name)
	var layout *CollectionElementLayoutV1
	var children []*CollectionElementLayoutV1
	switch info.Kind {
	case TypeSlice:
		layout = aggregateValueLayoutV1(info.SlotCount)
		if info.SlotCount != 2 || (!ownedAllocationSliceType(name) &&
			(info.CollectionElement == nil || len(info.CollectionElement.OwnedLeaves) == 0)) {
			return nil, fmt.Errorf("collection element '%s' lacks an owned backing contract", name)
		}
		layout.OwnedLeaves = []CollectionOwnedLeafLayoutV1{{Path: "", TypeName: name}}
		var child *CollectionElementLayoutV1
		if !ownedAllocationSliceType(name) {
			var err error
			child, err = collectionElementLayoutV7(info.ElemType, types, active, depth+1)
			if err != nil {
				return nil, err
			}
			if len(child.OwnedLeaves) == 0 {
				return nil, fmt.Errorf("nested collection '%s' lacks element release authority", name)
			}
		}
		children = append(children, child)
	case TypeStruct:
		layout = aggregateValueLayoutV1(info.SlotCount)
		for _, field := range info.Fields {
			if field.FunctionTypeValue {
				return nil, fmt.Errorf("collection field '%s' has unsupported function ownership", field.Name)
			}
			part, err := collectionElementLayoutV7(field.TypeName, types, active, depth)
			if err != nil {
				return nil, err
			}
			if part.EnumV7 != nil || part.OptionalV4 != nil {
				return nil, fmt.Errorf("collection struct field '%s' requires a nested sum record guard proof",
					field.Name)
			}
			for i, leaf := range part.OwnedLeaves {
				leaf.Path = joinCollectionLeafPathV1(field.Name, leaf.Path)
				leaf.ValueOffset += uint32(field.Offset) * 8
				leaf.TokenOffset, leaf.LiveOffset = 0, 0
				layout.OwnedLeaves = append(layout.OwnedLeaves, leaf)
				var child *CollectionElementLayoutV1
				if part.NestedV7 != nil {
					child = part.NestedV7.Children[i]
				}
				children = append(children, child)
			}
		}
	default:
		return collectionElementLayoutV1(name, types)
	}
	finished, err := finishCollectionElementLayoutV1(layout)
	if err != nil {
		return nil, err
	}
	if finished.Stride > math.MaxInt32 {
		return nil, fmt.Errorf("nested collection record exceeds the linux-x64 stride limit")
	}
	for _, child := range children {
		if child != nil {
			finished.NestedV7 = &model.CollectionNestedElementV7{
				ElementType: name, Children: children,
			}
			break
		}
	}
	return finished, nil
}

// The nested value layout is a checked explicit-V2 fact. A name alone grants
// no recursive release authority.
func ownedCollectionReleaseV7(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	return info != nil && info.Kind == TypeSlice && info.CollectionValue != nil &&
		info.CollectionValue.NestedV7 != nil &&
		info.CollectionElement != nil && len(info.CollectionElement.OwnedLeaves) != 0
}

func cachedCollectionNestedValueV7(
	name string, types map[string]*TypeInfo,
) *CollectionElementLayoutV1 {
	info := types[name]
	if info != nil && info.CollectionValue != nil && info.CollectionValue.NestedV7 != nil {
		return info.CollectionValue
	}
	return nil
}

func prepareCollectionConstructionV7(
	name string, types map[string]*TypeInfo, state *regionState,
) error {
	if !aggregateCollectionRulesV1(state) {
		return nil
	}
	var build func(string) (*TypeInfo, error)
	build = func(name string) (*TypeInfo, error) {
		if info := types[name]; info != nil {
			return info, nil
		}
		if info, handled, err := buildCollectionTypeV7(name, types, CheckOptions{
			CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
		}, build); handled {
			return info, err
		}
		if info, handled, err := buildCollectionWideScalarTypeV12(name, types, CheckOptions{
			CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
		}); handled {
			return info, err
		}
		return ensureTypeInfo(name, types)
	}
	_, _, err := buildCollectionTypeV7(name, types, CheckOptions{
		CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	}, build)
	return err
}

func buildCollectionTypeV7(
	name string, types map[string]*TypeInfo, opt CheckOptions,
	build func(string) (*TypeInfo, error),
) (*TypeInfo, bool, error) {
	element, slice := sliceElemName(name)
	if !slice || !opt.CanonicalAggregateReleaseV1 || !opt.ExplicitMemoryRuntimeV2 {
		return nil, false, nil
	}
	elem, err := build(element)
	if err != nil {
		return nil, true, err
	}
	// String belongs to its own successor. Optional admissions stay with V4.
	if elem.Kind == TypeEnum {
		layout, err := collectionEnumElementLayoutV7(element, types)
		if err != nil {
			return nil, true, err
		}
		info := makeSliceTypeInfo(name, element)
		info.CollectionElement, elem.CollectionValue = layout, layout
		types[name] = info
		info.CollectionValue, err = collectionElementLayoutV7(name, types, map[string]bool{}, 1)
		return info, true, err
	}
	if elem.Kind == TypeStr || elem.Kind == TypeOptional {
		return nil, false, nil
	}
	if !strings.HasPrefix(element, "[]") && elem.Kind != TypeStruct {
		return nil, false, nil
	}
	if elem.Kind == TypeStruct {
		_, closureRecord, closureErr := collectionClosureRecordLayoutV12(element, types)
		if closureErr != nil {
			return nil, true, closureErr
		}
		_, _, held := aggregateCollectionLeafV1(element, types, map[string]bool{})
		if !held && !closureRecord && !islandCollectionElementV12(element, types) {
			return nil, false, nil
		}
	}
	layout, err := collectionElementLayoutV7(element, types, map[string]bool{}, 1)
	if err != nil {
		return nil, true, err
	}
	info := makeSliceTypeInfo(name, element)
	info.CollectionElement, elem.CollectionValue = layout, layout
	types[name] = info
	info.CollectionValue, err = collectionElementLayoutV7(name, types, map[string]bool{}, 1)
	if err != nil {
		delete(types, name)
	}
	return info, true, err
}

func prepareCollectionNestedLocalTypesV7(
	fn *frontend.FuncDecl, types map[string]*TypeInfo,
	module string, imports map[string]string, opt CheckOptions,
) error {
	if fn == nil || !opt.CanonicalAggregateReleaseV1 || !opt.ExplicitMemoryRuntimeV2 {
		return nil
	}
	var build func(string) (*TypeInfo, error)
	build = func(name string) (*TypeInfo, error) {
		if info := types[name]; info != nil {
			return info, nil
		}
		if info, handled, err := buildCollectionTypeV7(name, types, opt, build); handled {
			return info, err
		}
		if info, handled, err := buildCollectionWideScalarTypeV12(name, types, opt); handled {
			return info, err
		}
		return ensureTypeInfo(name, types)
	}
	seed := func(ref frontend.TypeRef) error {
		if ref.Name == "" && ref.Elem == nil {
			return nil
		}
		name, err := resolveTypeName(&ref, module, imports)
		if err != nil {
			return err
		}
		if _, slice := sliceElemName(name); slice {
			_, err = build(name)
		}
		return err
	}
	var walk func([]frontend.Stmt) error
	walk = func(body []frontend.Stmt) error {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				if err := seed(stmt.Type); err != nil {
					return err
				}
				if call, direct := stmt.Value.(*frontend.CallExpr); direct {
					if name := collectionEnumConstructorTypeV8(call, types, module, imports); name != "" {
						if _, err := build(name); err != nil {
							return err
						}
					}
				}
			case *frontend.WhileStmt:
				if err := walk(stmt.Body); err != nil {
					return err
				}
			case *frontend.IfStmt:
				if err := walk(stmt.Then); err != nil {
					return err
				}
				if err := walk(stmt.Else); err != nil {
					return err
				}
			case *frontend.IfLetStmt:
				if err := walk(stmt.Then); err != nil {
					return err
				}
				if err := walk(stmt.Else); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(fn.Body)
}
