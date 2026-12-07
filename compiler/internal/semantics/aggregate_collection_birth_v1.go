package semantics

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A struct literal that declares a local may create a collection straight
// into one of its fields with core.collection_new. No local supplies that
// collection, so the lowering anchors its release binding on the field path
// itself and releases the collection once, at the end of the struct local's
// scope. A copy of the struct only aliases the backing. Only a verified
// inout call can replace it. These rules keep the claim at the same field:
//   - the collection is created only in a direct field of the literal that
//     declares the local, the one place the lowering anchors it on;
//   - neither the field nor any path above it is assigned again, which would
//     release the collection while a copy of the struct still reads it, or
//     leave the field's release binding naming a collection another local
//     owns;
//   - the collection is not moved out of the field into a binding, which the
//     lowering would make the new owner while the checker still lets the
//     field and its copies read it.
//
// They apply together with the other aggregate collection rules, only when
// the build explicitly selected the V2 memory runtime.
const (
	aggregateCollectionBirthDiagnosticV1 = "collection created in an aggregate " +
		"must fill a field of the struct literal that declares a local"
	aggregateCollectionBirthOverwriteDiagnosticV1 = "struct field that holds a " +
		"collection created in place cannot be overwritten"
	aggregateCollectionBirthMoveDiagnosticV1 = "collection created in a struct " +
		"field cannot be moved out of the field"
)

// markAggregateCollectionBirthsV1 anchors a backing created directly in a
// local struct's field. A checked carrier can also create a packed directory.
// The field's source check can distinguish this birth from any other use.
func markAggregateCollectionBirthsV1(
	name string,
	typeName string,
	value frontend.Expr,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if !aggregateCollectionRulesV1(state) || name == "" {
		return
	}
	lit, ok := value.(*frontend.StructLitExpr)
	if !ok {
		return
	}
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct {
		return
	}
	hasDirectory := len(ManagedBackingFields(typeName, types)) == 2
	for _, field := range lit.Fields {
		call, ok := field.Value.(*frontend.CallExpr)
		if !ok {
			continue
		}
		declared, found := info.FieldMap[field.Name]
		if !found {
			continue
		}
		managedBirth := ownedCollectionTypeV1(declared.TypeName, types) &&
			collectionNewBuiltinV1(call.Name)
		directoryBirth := hasDirectory && declared.TypeName == "[]i32" &&
			managedBackingConstructorAllocation(call.Name, declared.TypeName)
		if !managedBirth && !directoryBirth {
			continue
		}
		if state.aggregateCollectionBirthCallsV1 == nil {
			state.aggregateCollectionBirthCallsV1 = map[*frontend.CallExpr]bool{}
		}
		state.aggregateCollectionBirthCallsV1[call] = true
		if state.aggregateCollectionBirthPathsV1 == nil {
			state.aggregateCollectionBirthPathsV1 = map[string]bool{}
		}
		// Paths are never removed. A later local that shadows the name is
		// held to the same rules, which can only refuse more.
		state.aggregateCollectionBirthPathsV1[name+"."+field.Name] = true
	}
}

// admittedAggregateCollectionBirthV1 reports whether call is a collection
// birth that markAggregateCollectionBirthsV1 admitted for a field of the
// collection type typeName.
func admittedAggregateCollectionBirthV1(
	call *frontend.CallExpr,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	return state != nil && state.aggregateCollectionBirthCallsV1[call] &&
		ownedCollectionTypeV1(typeName, types)
}

// rejectAggregateCollectionBirthOverwriteV1 refuses an assignment to a field
// path that owns a collection created in place, or to any path above it.
func rejectAggregateCollectionBirthOverwriteV1(
	target frontend.Expr,
	state *regionState,
	pos frontend.Position,
) error {
	if !aggregateCollectionRulesV1(state) || len(state.aggregateCollectionBirthPathsV1) == 0 {
		return nil
	}
	path, ok := aggregateCollectionBirthPathV1(target)
	if !ok {
		return nil
	}
	for _, born := range sortedAggregateCollectionBirthPathsV1(state) {
		if born == path || strings.HasPrefix(born, path+".") {
			return ownershipDiagnosticf(
				pos,
				"%s ('%s' holds the collection created at '%s', which its struct "+
					"owns until the end of its scope)",
				aggregateCollectionBirthOverwriteDiagnosticV1,
				path,
				born,
			)
		}
	}
	return nil
}

// rejectAggregateCollectionBirthMoveV1 refuses value when it names a field
// path that owns a collection created in place, as the whole value bound or
// assigned.
func rejectAggregateCollectionBirthMoveV1(value frontend.Expr, state *regionState) error {
	if value == nil || !aggregateCollectionRulesV1(state) ||
		len(state.aggregateCollectionBirthPathsV1) == 0 {
		return nil
	}
	path, ok := aggregateCollectionBirthPathV1(value)
	if !ok || !state.aggregateCollectionBirthPathsV1[path] {
		return nil
	}
	return ownershipDiagnosticf(
		value.Pos(),
		"%s ('%s'); index it, read its length or pass it by borrow",
		aggregateCollectionBirthMoveDiagnosticV1,
		path,
	)
}

// aggregateCollectionBirthPathV1 spells a local or a chain of field accesses
// on it as a dotted path. Any other expression has no path.
func aggregateCollectionBirthPathV1(expr frontend.Expr) (string, bool) {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		return e.Name, e.Name != ""
	case *frontend.FieldAccessExpr:
		base, ok := aggregateCollectionBirthPathV1(e.Base)
		if !ok || e.Field == "" {
			return "", false
		}
		return base + "." + e.Field, true
	}
	return "", false
}

func sortedAggregateCollectionBirthPathsV1(state *regionState) []string {
	paths := make([]string, 0, len(state.aggregateCollectionBirthPathsV1))
	for path := range state.aggregateCollectionBirthPathsV1 {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}
