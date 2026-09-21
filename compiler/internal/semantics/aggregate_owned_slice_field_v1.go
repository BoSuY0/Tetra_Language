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
// Two constructions are tracked. A literal written here names the local each
// field took its allocation from, so the field and the local are recorded as
// one alias. A call to a frame that allocated the aggregate itself names no
// local at all -- the allocation was born there and arrives owned -- so the
// field takes the authority outright, with nothing to alias it to. Every other
// expression has no per-field provenance here, so its fields keep no authority
// and the release quarantine still covers it.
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
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct {
		return
	}
	literal, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		bindOwnedAllocationSliceProducerFieldsV1(
			target,
			typeName,
			expr,
			info,
			funcs,
			types,
			module,
			imports,
			state,
		)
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

// bindOwnedAllocationSliceProducerFieldsV1 gives a frame the release authority
// over an aggregate a call allocated for it.
//
// A frame that builds the aggregate out of its own locals keeps the authority
// on those locals and the field is recorded as an alias of one. A frame that
// allocated nothing has no such local: the allocation was born in the callee
// and left inside the returned value, so the authority has to land on the
// field path itself or nothing in this frame can ever release it -- `drop`
// answers "drop requires owned allocation authority" and the allocation
// outlives the program.
//
// The condition that keeps this from doubling an authority is the argument
// list. A call handed an allocation this frame still owns is a pass-through:
// the caller keeps the authority on the local it handed over, and granting the
// field one as well would put two claims on one allocation. So authority moves
// only when every argument is something this frame does not own.
func bindOwnedAllocationSliceProducerFieldsV1(
	target string,
	typeName string,
	expr frontend.Expr,
	info *TypeInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) {
	call, isCall := expr.(*frontend.CallExpr)
	if !isCall {
		return
	}
	name, err := resolveCheckedCallName(
		call.Name, funcs, module, imports, call.At,
	)
	if err != nil {
		return
	}
	sig, found := funcs[name]
	if !found || sig.ReturnType != typeName ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
		return
	}
	for _, arg := range call.Args {
		if ownedAllocationSliceExprHasAuthority(
			arg,
			funcs,
			module,
			imports,
			state,
		) {
			return
		}
	}
	for _, field := range info.Fields {
		if !ownedAllocationSliceType(field.TypeName) {
			continue
		}
		state.ownedAllocationSlices[target+"."+field.Name] = true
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

// checkWholeAggregateOwnedSliceDropV1 releases every owned allocation slice an
// aggregate still holds, so `drop(pair)` closes the aggregate without naming
// each field. It reports whether it handled the drop; a value that holds no
// owned field is not a release target and keeps the caller's diagnostic.
//
// Every field is checked before any is consumed. A partially released
// aggregate must be rejected whole rather than release its remaining fields
// and leave the statement half applied.
func checkWholeAggregateOwnedSliceDropV1(
	stmt *frontend.DropStmt,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) (bool, error) {
	if stmt == nil || state == nil || ownedAllocationSliceType(typeName) ||
		!typeContainsOwnedAllocationSlice(typeName, types, nil) {
		return false, nil
	}
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct {
		return false, nil
	}
	path, ok := resourcePathForExpr(stmt.Value)
	if !ok || path == "" {
		return false, nil
	}
	type ownedField struct {
		path     string
		typeName string
	}
	var candidates, owned []ownedField
	for _, field := range info.Fields {
		if !ownedAllocationSliceType(field.TypeName) {
			continue
		}
		entry := ownedField{
			path:     path + "." + field.Name,
			typeName: field.TypeName,
		}
		candidates = append(candidates, entry)
		if state.ownedAllocationSlices[entry.path] {
			owned = append(owned, entry)
		}
	}
	if len(candidates) == 0 {
		return false, nil
	}
	// Check every field the type declares, not only the ones that still hold
	// authority: an aggregate this statement already closed holds none, and
	// reporting it as "not an owned value" would blame the type rather than
	// the second release.
	for _, field := range candidates {
		if err := state.checkNotConsumed(field.path, stmt.At); err != nil {
			return true, err
		}
	}
	if len(owned) == 0 {
		return false, nil
	}
	// Resolve every owner before consuming anything: consuming a field can
	// change what the alias chain answers for its siblings.
	owners := make([]string, 0, len(owned))
	for _, field := range owned {
		owners = append(
			owners,
			canonicalOwnedAllocationSliceOwnerV1(field.path, state),
		)
	}
	for _, field := range owned {
		markConsumedResourceValue(
			field.path,
			field.typeName,
			types,
			state,
			stmt.At,
		)
		delete(state.ownedAllocationSlices, field.path)
	}
	markConsumedResourceValue(path, typeName, types, state, stmt.At)
	stmt.OwnerPath = path
	// Lowering keys a release by the local that owns the allocation, and a
	// whole aggregate drop closes one allocation per owned field, so every
	// owner has to reach it.
	state.recordAggregateDropOwners(stmt, owners)
	return true, nil
}

// canonicalOwnedAllocationSliceOwnerV1 resolves an access path to the local
// that owns the allocation it names. An aggregate field and the local that
// supplied it are one allocation under two names, and lowering keys a release
// by the local, so the canonical name is the one it must be told.
func canonicalOwnedAllocationSliceOwnerV1(
	path string,
	state *regionState,
) string {
	if state == nil || path == "" {
		return path
	}
	seen := map[string]bool{path: true}
	for {
		source, ok := state.ownershipAliasSource(path)
		if !ok || source == "" || seen[source] {
			return path
		}
		seen[source] = true
		path = source
	}
}
