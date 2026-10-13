package semantics

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// bindOwnedAllocationSliceAggregateFieldsV1 tracks each nested owned leaf.
// Constructor fields alias their source. Releasing either alias invalidates
// both. A producer result owns a fresh leaf unless its contract identifies a
// non-consuming argument as the source. Assignment moves canonical leaves;
// fields that already alias a separate owner keep that canonical owner.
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
	if source, ok := resourcePathForExpr(expr); ok && source != target {
		leaves, supported := ownedAllocationLeavesForStateV2(typeName, types, state)
		if supported {
			var moved []string
			aliases := map[string]string{}
			for _, leaf := range leaves {
				path := source + "." + leaf.Path
				if state.ownedAllocationSlices[path] {
					owner := canonicalOwnedAllocationSliceOwnerV1(path, state)
					if owner == path {
						moved = append(moved, leaf.Path)
					} else {
						aliases[leaf.Path] = owner
					}
				}
			}
			if len(moved) != 0 {
				markConsumedResourceValue(source, typeName, types, state, expr.Pos())
			}
			clearOwnedAllocationSliceFieldsV1(target, state)
			for _, path := range moved {
				state.ownedAllocationSlices[target+"."+path] = true
			}
			for path, owner := range aliases {
				state.ownedAllocationSlices[target+"."+path] = true
				state.bindOwnershipAlias(target+"."+path, owner)
			}
			return
		}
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
		if !found {
			continue
		}
		path := target + "." + init.Name
		if !ownedAllocationSliceType(field.TypeName) {
			// Surface frames retain their separate present/turn lifetime.
			if surfaceAggregateFieldStorageAllowed(typeName, init.Name, field.TypeName) {
				continue
			}
			if source, ok := resourcePathForExpr(init.Value); ok {
				leaves, supported := ownedAllocationLeavesForStateV2(field.TypeName, types, state)
				if supported {
					for _, leaf := range leaves {
						from := source + "." + leaf.Path
						if state.ownedAllocationSlices[from] {
							to := path + "." + leaf.Path
							state.ownedAllocationSlices[to] = true
							state.bindOwnershipAlias(to, from)
						}
					}
					continue
				}
			}
			bindOwnedAllocationSliceAggregateFieldsV1(
				path, field.TypeName, init.Value, funcs, types, module, imports, state,
			)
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
	leaves, supported := ownedAllocationLeavesForStateV2(typeName, types, state)
	if !supported {
		return
	}
	for _, leaf := range leaves {
		path := target + "." + leaf.Path
		if source, found := OwnedAllocationReturnSourceV1(sig, leaf, types); found &&
			source.ParamIndex < len(call.Args) &&
			releaseOwnershipAt(sig.ParamOwnership, source.ParamIndex) != "consume" {
			if arg, ok := resourcePathForExpr(call.Args[source.ParamIndex]); ok {
				arg = joinResourcePath(arg, source.ParamPath)
				if state.ownedAllocationSlices[arg] {
					state.ownedAllocationSlices[path] = true
					state.bindOwnershipAlias(path, arg)
				}
			}
			continue
		}
		state.ownedAllocationSlices[path] = true
	}
}

// bindOwnedAllocationSumLeavesV1 records the leaves of an enum or optional
// value the canonical lane owns. Only the case the value is built with holds
// leaves, so a constructor, a none literal or a value of the optional's
// element type says exactly which leaves are live. Moving a whole sum value
// moves the leaves its source still owns. Any other value leaves no
// authority here, and the release dataflow boundary refuses it. It reports
// whether the value was a sum it handled.
func bindOwnedAllocationSumLeavesV1(
	target string,
	typeName string,
	valueType string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) bool {
	if !stateCanonicalReleaseV1(state) {
		return false
	}
	info := types[typeName]
	if info == nil || info.Kind != TypeEnum && info.Kind != TypeOptional {
		return false
	}
	leaves, supported := OwnedReleaseSumLeavesV2(typeName, types)
	if !supported {
		return false
	}
	clearOwnedAllocationSliceFieldsV1(target, state)
	delete(state.ownedAllocationSlices, target)
	if source, ok := resourcePathForExpr(expr); ok && source != target && valueType == typeName {
		moved := false
		if state.ownedAllocationSlices[source] {
			state.ownedAllocationSlices[target] = true
			delete(state.ownedAllocationSlices, source)
			state.markConsumed(source, expr.Pos())
			moved = true
		}
		for _, leaf := range leaves {
			from := source + "." + leaf.Path
			if !state.ownedAllocationSlices[from] {
				continue
			}
			to := target + "." + leaf.Path
			state.ownedAllocationSlices[to] = true
			if owner := canonicalOwnedAllocationSliceOwnerV1(from, state); owner != from {
				state.bindOwnershipAlias(to, owner)
			} else {
				moved = true
			}
		}
		if moved {
			if typeContainsIslandReleaseV2(typeName, types, nil) {
				// Copying a mixed sum moves its heap claims. Its Island paths
				// still alias the same live capability; consuming that identity
				// here would also invalidate the destination before its drop.
				guarded, _ := OwnedReleaseGuardedLeavesV2(typeName, types)
				for _, leaf := range guarded {
					if ownedAllocationSliceType(leaf.TypeName) {
						markConsumedResourceValue(joinResourcePath(source, leaf.ResourcePath),
							leaf.TypeName, types, state, expr.Pos())
					}
				}
			} else {
				markConsumedResourceValue(source, typeName, types, state, expr.Pos())
			}
		}
		return true
	}
	payloads, known := ownedAllocationSumPayloadsV1(typeName, valueType, expr, types)
	if !known {
		call, direct := expr.(*frontend.CallExpr)
		throwing := false
		if try, ok := expr.(*frontend.TryExpr); ok && try != nil {
			call, direct = try.X.(*frontend.CallExpr)
			throwing = true
		}
		if direct {
			if sig, found := ownedAllocationSliceCallSig(call, funcs); found &&
				sig.ReturnType == typeName &&
				semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
				sig.ReturnReleaseDescriptor != nil {
				if throwing {
					if sig.ThrowsType == "" || !sig.ReleaseContractLocal ||
						sig.ReleaseLifecycleUnsupported != "" ||
						!canonicalNestedThrowingResultDescriptorV2(
							typeName, sig.ReturnReleaseDescriptor, types) {
						return true
					}
					guarded, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
					proved := false
					for _, leaf := range guarded {
						proved = proved || leaf.TypeName == "island" && len(leaf.Guards) > 1
					}
					if !supported || !proved {
						return true
					}
				}
				// The authenticated descriptor proves one runtime-selected arm owns
				// its payload. Keep one root authority marker until a match extracts
				// the active arm or a whole-value release closes the sum.
				state.ownedAllocationSlices[target] = true
				if typeContainsIslandReleaseV2(typeName, types, nil) {
					// Mixed called sums have separate conditional leaf bindings.
					// Record each possible heap claim so whole-value drops include
					// both domains. Runtime discriminants select the live leaves.
					delete(state.ownedAllocationSlices, target)
					for _, leaf := range leaves {
						if ownedAllocationSliceType(leaf.TypeName) {
							state.ownedAllocationSlices[target+"."+leaf.Path] = true
						}
					}
				}
			}
		}
		return true
	}
	for _, payload := range payloads {
		path := target + "." + payload.path
		if !ownedAllocationSliceType(payload.typeName) {
			bindOwnedAllocationSliceAggregateFieldsV1(
				path, payload.typeName, payload.value, funcs, types, module, imports, state,
			)
			continue
		}
		if !ownedAllocationSliceExprHasAuthority(payload.value, funcs, module, imports, state) {
			continue
		}
		state.ownedAllocationSlices[path] = true
		if source, ok := resourcePathForExpr(payload.value); ok && source != path {
			state.bindOwnershipAlias(path, source)
		}
	}
	return true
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
	if stmt == nil || state == nil || ownedAllocationSliceType(typeName) || typeName == "island" {
		return false, nil
	}
	withIslands := stateCanonicalReleaseV1(state) && typeContainsIslandReleaseV2(typeName, types, nil)
	if !typeContainsOwnedAllocationSlice(typeName, types, nil) && !withIslands {
		return false, nil
	}
	info := types[typeName]
	// On the canonical lane an enum or optional local is a release root too.
	// Only the case it holds has live leaves, so it may have none at all: the
	// drop then consumes the root and releases nothing.
	sum := info != nil && (info.Kind == TypeEnum || info.Kind == TypeOptional) &&
		stateCanonicalReleaseV1(state)
	if info == nil || info.Kind != TypeStruct && !sum {
		return false, nil
	}
	path, ok := resourcePathForExpr(stmt.Value)
	if !ok || path == "" {
		return false, nil
	}
	type ownedField struct {
		path        string
		typeName    string
		releasePath string
	}
	var candidates, owned []ownedField
	leaves, supported := OwnedAllocationLeavesV1(typeName, types)
	if withIslands {
		leaves, supported = OwnedReleaseLeavesV2(typeName, types)
	}
	if sum {
		root, _, _ := strings.Cut(path, ".")
		if root != path || slices.Contains(state.paramNames, root) {
			return false, nil
		}
		sumLeaves, sumSupported := OwnedReleaseSumLeavesV2(typeName, types)
		leaves, supported = nil, sumSupported
		for _, leaf := range sumLeaves {
			leaves = append(leaves, leaf.OwnedAllocationLeafV1)
		}
		// A moved sum is consumed under its resource leaf names, not the
		// release leaf paths above.
		for _, leaf := range append([]string{""}, ownershipLeafPaths(typeName, types, "")...) {
			if err := state.checkNotConsumed(joinResourcePath(path, leaf), stmt.At); err != nil {
				return true, err
			}
		}
	}
	if !supported {
		return false, nil
	}
	for _, field := range leaves {
		entry := ownedField{
			path:        path + "." + field.Path,
			typeName:    field.TypeName,
			releasePath: path + "." + field.Path,
		}
		if sum && field.TypeName == "island" {
			entry.path = sumIslandResourcePathV2(path, field.Path, typeName, types)
			if entry.path == "" {
				return false, nil
			}
			if _, present := state.resourceID(entry.path); !present {
				continue
			}
		}
		candidates = append(candidates, entry)
		if field.TypeName == "island" || state.ownedAllocationSlices[entry.path] {
			owned = append(owned, entry)
		}
	}
	if len(candidates) == 0 && !sum {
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
	if len(owned) == 0 && !sum {
		return false, nil
	}
	// Resolve every owner before consuming anything: consuming a field can
	// change what the alias chain answers for its siblings.
	owners := make([]string, 0, len(owned))
	for _, field := range owned {
		if field.typeName == "island" {
			owner, err := aggregateIslandDropOwnerV2(field.path, state, stmt.At)
			if err != nil {
				return true, err
			}
			for i, prior := range owners {
				if owned[i].typeName == "island" && state.resourcePathsAlias(prior, owner) {
					return true, ownershipDiagnosticf(stmt.At,
						"aggregate drop duplicates Island ownership for '%s'", field.path)
				}
			}
			owners = append(owners, owner)
			continue
		}
		owners = append(
			owners,
			canonicalOwnedAllocationSliceOwnerV1(field.path, state),
		)
	}
	for index, field := range owned {
		markConsumedResourceValue(
			field.path,
			field.typeName,
			types,
			state,
			stmt.At,
		)
		delete(state.ownedAllocationSlices, field.path)
		if field.typeName == "island" {
			state.markOwnedRegionSlicesConsumedByOwner(owners[index], stmt.At)
			state.markResourceFinalized(owners[index], "dropped", stmt.At)
		}
	}
	markConsumedResourceValue(path, typeName, types, state, stmt.At)
	stmt.OwnerPath = path
	// Lowering keys a release by the local that owns the allocation, and a
	// whole aggregate drop closes one allocation per owned field, so every
	// owner has to reach it.
	if sum && withIslands {
		for index, field := range owned {
			if field.typeName == "island" {
				owners[index] = field.releasePath
			}
		}
	}
	state.recordAggregateDropOwners(stmt, owners)
	return true, state.checkPendingDeferCaptures(stmt.At)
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
