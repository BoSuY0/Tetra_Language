package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// bindOwnedAllocationSliceAggregateFieldsV1 carries the release authority of an
// owned allocation slice from the local that held it to the aggregate field
// that now owns it. Without the move the field has no authority, so `drop`
// rejects it and the allocation can never be released; the source local would
// also keep an authority it no longer owns, which is a double release.
//
// Only a literal construction is tracked. A value that arrives from a call or
// any other expression has no per-field provenance here, so its fields keep no
// authority and the release quarantine still covers it.
//
// Construction deliberately does not consume the source local: main keeps the
// source readable afterwards and covers the aggregate with the release
// quarantine instead, which
// TestOwnedSliceAggregateConstructorPreservesSourceForPLIRMarker pins.
// Invalidating the source alias is the job of the release itself, not of the
// construction.
func bindOwnedAllocationSliceAggregateFieldsV1(
	target string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) {
	if state == nil || target == "" || ownedAllocationSliceType(typeName) ||
		!typeContainsOwnedAllocationSlice(typeName, types, nil) {
		return
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	literal, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		return
	}
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct {
		return
	}
	for _, init := range literal.Fields {
		field, found := info.FieldMap[init.Name]
		if !found || !ownedAllocationSliceType(field.TypeName) {
			continue
		}
		if !ownedAllocationSliceExprHasAuthority(
			init.Value,
			funcs,
			module,
			imports,
			state,
		) {
			continue
		}
		path := target + "." + init.Name
		state.ownedAllocationSlices[path] = true
		// The field and the local that supplied it name one allocation.
		// Recording the alias is what makes a release through either path
		// invalidate the other.
		if source, ok := resourcePathForExpr(init.Value); ok && source != path {
			state.bindOwnershipAlias(path, source)
		}
	}
}

// clearOwnedAllocationSliceFieldsV1 drops any authority recorded under the
// target's field paths. Rebinding the local replaces the whole aggregate, so
// stale field authority from an earlier binding must not survive it.
func clearOwnedAllocationSliceFieldsV1(target string, state *regionState) {
	if state == nil || target == "" {
		return
	}
	prefix := target + "."
	for path := range state.ownedAllocationSlices {
		if len(path) > len(prefix) && path[:len(prefix)] == prefix {
			delete(state.ownedAllocationSlices, path)
		}
	}
}
