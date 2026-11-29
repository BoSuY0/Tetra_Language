package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// Per-leaf presence for optional owned struct fields (wave 13, lane w10-l1).
//
// A struct collection element may carry one owned leaf behind an optional
// struct field, for example `struct Opt { name: String?, id: Int }`. The leaf
// is present at a put site only when the field is a proven owned source; the
// literal `none` leaves it absent. Presence is per put, so the admitted element
// layout keeps the static leaf, and the runtime live flag is set per leaf at
// put time (see the backend emitCollectionPutV1 live=0 path for an absent leaf).
//
// The admission here stays narrow: exactly one owned payload (an owned
// allocation slice or a String) behind one optional tag that occupies the
// optional's final slot. Anything else keeps the stable "is not supported"
// diagnostic from collectionElementLayoutWalkV1.

// optionalFieldComponentLayoutV20 lifts an optional struct-field component into
// its inner owned leaf. It returns ok=false (no error) for any optional shape it
// does not admit, so the caller falls back to the stable refusal.
func optionalFieldComponentLayoutV20(
	name string,
	info *TypeInfo,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (*CollectionElementLayoutV1, bool, error) {
	if info == nil || info.Kind != TypeOptional || info.SlotCount < 2 {
		return nil, false, nil
	}
	payload := types[info.ElemType]
	if payload == nil || payload.SlotCount+1 != info.SlotCount {
		return nil, false, nil
	}
	if !optionalFieldPayloadTypeV20(info.ElemType) {
		return nil, false, nil
	}
	inner, err := collectionElementLayoutWalkV1(info.ElemType, types, visiting, true)
	if err != nil {
		return nil, false, err
	}
	if len(inner.OwnedLeaves) != 1 || inner.OwnedLeaves[0].Path != "" ||
		inner.OwnedLeaves[0].ValueOffset != 0 {
		return nil, false, nil
	}
	layout := aggregateValueLayoutV1(info.SlotCount)
	layout.OwnedLeaves = []CollectionOwnedLeafLayoutV1{inner.OwnedLeaves[0]}
	return layout, true, nil
}

// optionalFieldPayloadTypeV20 names the owned payloads an optional struct field
// may carry: an owned allocation slice, or a String whose `.copy()` birth owns
// its bytes exactly like a []u8 does. This matches collectionOptionalLeafTypeV4.
func optionalFieldPayloadTypeV20(typeName string) bool {
	return collectionOptionalLeafTypeV4(typeName)
}

// structOptionalOwnedFieldLeafV20 reports whether the leaf at path sits inside
// an optional struct field of the element type named by elemType, so it may be
// legitimately absent at a put site. Only a single-level field path is admitted
// (nested optional struct fields stay deferred).
func structOptionalOwnedFieldLeafV20(
	elemType string,
	leafPath string,
	types map[string]*TypeInfo,
) bool {
	if elemType == "" || leafPath == "" {
		return false
	}
	info := types[elemType]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	fieldName := leafPath
	if idx := indexByteV20(leafPath, '.'); idx >= 0 {
		// Nested paths are not admitted for per-leaf presence yet.
		return false
	}
	for _, field := range info.Fields {
		if field.Name != fieldName {
			continue
		}
		fieldInfo := types[field.TypeName]
		return fieldInfo != nil && fieldInfo.Kind == TypeOptional &&
			optionalFieldPayloadTypeV20(fieldInfo.ElemType)
	}
	return false
}

func indexByteV20(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// collectionHasOptionalOwnedFieldV20 reports whether a struct element type owns
// at least one optional owned field (so its collection admits per-leaf presence).
func collectionHasOptionalOwnedFieldV20(info *TypeInfo, types map[string]*TypeInfo) bool {
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	for _, field := range info.Fields {
		fieldInfo := types[field.TypeName]
		if fieldInfo != nil && fieldInfo.Kind == TypeOptional &&
			optionalFieldPayloadTypeV20(fieldInfo.ElemType) {
			return true
		}
	}
	return false
}

// seedOptionalFieldCollectionV20 computes the canonical `[]elemType` collection
// type info for a struct element that owns an optional field, so the element
// type resolves to its checked layout before the slice annotation is resolved.
func seedOptionalFieldCollectionV20(
	elemType string,
	types map[string]*TypeInfo,
) error {
	info := types[elemType]
	if !collectionHasOptionalOwnedFieldV20(info, types) {
		return nil
	}
	if _, err := collectionElementLayoutV1(elemType, types); err != nil {
		// The element does not admit a checked layout; keep it refused.
		return nil
	}
	_, err := ensureCanonicalCollectionTypeInfoV1("[]"+elemType, types)
	return err
}

// seedOptionalFieldCollectionsFromBodyV20 walks a function body for collection
// construction and slice annotations whose element is a struct with an optional
// owned field, seeding each one. It runs under the explicit/auto v2 attempt.
func seedOptionalFieldCollectionsFromBodyV20(
	fn *frontend.FuncDecl,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	if fn == nil {
		return nil
	}
	seedRef := func(ref frontend.TypeRef, collection bool) error {
		name, err := resolveTypeName(&ref, module, imports)
		if err != nil {
			// Unresolved type references are reported by the main checker.
			return nil
		}
		if collection {
			elem, slice := sliceElemName(name)
			if !slice {
				return nil
			}
			name = elem
		}
		return seedOptionalFieldCollectionV20(name, types)
	}
	var expr func(frontend.Expr) error
	expr = func(raw frontend.Expr) error {
		switch e := raw.(type) {
		case *frontend.CallExpr:
			if collectionNewBuiltinV1(e.Name) && len(e.TypeArgs) == 1 {
				if err := seedRef(e.TypeArgs[0], false); err != nil {
					return err
				}
			}
			for _, arg := range e.Args {
				if err := expr(arg); err != nil {
					return err
				}
			}
		case *frontend.StructLitExpr:
			for _, field := range e.Fields {
				if err := expr(field.Value); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var walk func([]frontend.Stmt) error
	walk = func(body []frontend.Stmt) error {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				if err := seedRef(stmt.Type, true); err != nil {
					return err
				}
				if err := expr(stmt.Value); err != nil {
					return err
				}
			case *frontend.AssignStmt:
				if err := expr(stmt.Value); err != nil {
					return err
				}
			case *frontend.WhileStmt:
				if err := walk(stmt.Body); err != nil {
					return err
				}
			case *frontend.ForRangeStmt:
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
			case *frontend.MatchStmt:
				for _, arm := range stmt.Cases {
					if err := walk(arm.Body); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	return walk(fn.Body)
}
