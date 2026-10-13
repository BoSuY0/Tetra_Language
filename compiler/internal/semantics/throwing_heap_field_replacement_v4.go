package semantics

import "tetra_language/compiler/internal/frontend"

// This admits materialization of a direct try into an unguarded local field.
// PLIR stages the successor, propagates failure with the old owner still live,
// and retires the old owner only after success. The ordinary transfer verifier
// and physical token verifier still prove each generation independently.
func (s *releaseDataflowBoundaryV1) throwingHeapFieldReplacementRHSV4(
	stmt *frontend.AssignStmt,
) bool {
	if s == nil || !s.explicitDeferredReleaseV2 || s.ownedSliceFlowV2 == nil ||
		stmt == nil || s.branchDepth != 0 || stmt.CompoundValue != nil ||
		stmt.Op != 0 {
		return false
	}
	field, direct := stmt.Target.(*frontend.FieldAccessExpr)
	if !direct || field == nil {
		return false
	}
	root, direct := field.Base.(*frontend.IdentExpr)
	if !direct || root == nil || !s.locals[root.Name] || s.inout[root.Name] ||
		!s.owners[root.Name] {
		return false
	}
	info := s.types[s.localTypes[root.Name]]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	declared, found := info.FieldMap[field.Field]
	if !found || !ownedAllocationSliceType(declared.TypeName) {
		return false
	}
	leaves, supported := OwnedReleaseLeavesV2(info.Name, s.types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if !ownedAllocationSliceType(leaf.TypeName) {
			return false
		}
	}
	if !s.directThrowingOwnedSliceTryV2(declared.TypeName, stmt.Value) {
		return false
	}
	call := stmt.Value.(*frontend.TryExpr).X.(*frontend.CallExpr)
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	return err == nil && ThrowingHeapSliceProducerV4(s.funcs[name], s.types)
}
