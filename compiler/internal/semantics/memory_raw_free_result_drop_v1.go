package semantics

import "tetra_language/compiler/internal/frontend"

// A FreeResult owns its rejected payload conditionally. It must not be added
// to the opaque affine-type set: freed has no resource and remains a plain
// constructible variant. Drop consumes the local wrapper in either case.
func checkMemoryRawFreeResultDropV1(
	stmt *frontend.DropStmt, locals map[string]LocalInfo,
	types map[string]*TypeInfo, state *regionState,
) error {
	root, named := stmt.Value.(*frontend.IdentExpr)
	if !named || !MemoryRawTypeMatchesV1(memoryRawFreeResultType, types[memoryRawFreeResultType]) {
		return ownershipDiagnosticf(stmt.At, "raw.FreeResult drop requires a local value")
	}
	local, exists := locals[root.Name]
	if !exists || local.TypeName != memoryRawFreeResultType || state == nil {
		return ownershipDiagnosticf(stmt.At, "raw.FreeResult drop requires a local value")
	}
	if err := state.checkNotConsumed(root.Name, stmt.At); err != nil {
		return err
	}
	if err := state.checkNoConsumedDescendants(root.Name, stmt.At); err != nil {
		return err
	}
	payload := joinResourcePath(root.Name, resourceEnumPayloadPath("", 1, 0))
	source := resourceSourceForPath(payload, state)
	if source.unknown {
		return ownershipDiagnosticf(stmt.At, "raw.FreeResult drop requires known payload ownership")
	}
	if source.known {
		ownership, _, parameter := state.resourceParamOwnershipForPath(payload)
		if parameter && ownership != "consume" {
			return ownershipDiagnosticf(stmt.At, "raw.FreeResult drop requires owned payload authority")
		}
		if at, pending := state.pendingDeferredDrop(payload); pending {
			return ownershipDiagnosticf(stmt.At, "raw.FreeResult payload is scheduled for drop at %s",
				frontend.FormatPos(at))
		}
		state.markOwnedRegionSlicesConsumedByOwner(payload, stmt.At)
		state.markResourceFinalized(payload, "dropped", stmt.At)
	}
	stmt.OwnerPath = root.Name
	markConsumedResourceValue(root.Name, memoryRawFreeResultType, types, state, stmt.At)
	state.markConsumed(root.Name, stmt.At)
	return state.checkPendingDeferCaptures(stmt.At)
}
