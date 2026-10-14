package semantics

import "tetra_language/compiler/internal/frontend"

func (s *releaseDataflowBoundaryV1) setGlobalOwnedInoutBoundaryV10(
	fn *frontend.FuncDecl, sig FuncSig,
) {
	if !s.explicitDeferredReleaseV2 || !s.canonicalAggregates || sig.Async ||
		sig.ThrowsType != "" || !sig.ReleaseContractLocal {
		return
	}
	s.globalOwnedInoutV10 = map[string]bool{}
	for name := range sig.GlobalOwnedRootsV10 {
		s.globalOwnedInoutV10[name] = true
	}
	for index := range sig.GlobalOwnedWritebacksV10 {
		if index < len(fn.Params) && index < len(sig.ParamTypes) &&
			fn.Params[index].Ownership == "inout" &&
			globalOwnedWritebackTypeV10(sig.ParamTypes[index], s.types) {
			s.globalOwnedInoutV10[fn.Params[index].Name] = true
		}
	}
}

// This is only the materialization boundary. It retains the incoming and
// outgoing claims for the unchanged PLIR and physical token validators.
func (s *releaseDataflowBoundaryV1) globalOwnedWritebackAssignmentV10(
	stmt *frontend.AssignStmt,
) bool {
	name := exprNameForInoutV2(stmt.Target)
	typeName := s.inoutTypes[name]
	if typeName == "" {
		typeName = s.localTypes[name]
	}
	return s.globalOwnedInoutV10[name] && stmt.CompoundValue == nil &&
		globalFreshProducerV10(stmt.Value, typeName, s.funcs, s.types,
			s.module, s.imports, false)
}
