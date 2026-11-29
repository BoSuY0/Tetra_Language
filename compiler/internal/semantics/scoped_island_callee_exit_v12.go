package semantics

import "tetra_language/compiler/internal/frontend"

// scopedIslandScalarCallBoundaryV12 identifies the authority-free side of an
// isolated scoped-Island call boundary. The callee keeps its control-flow
// marker. The lowering preflight must still prove that the marked body contains
// a scoped Island, transfers no owner, and has no heap or raw-memory lifecycle.
func scopedIslandScalarCallBoundaryV12(
	sig FuncSig,
	call *frontend.CallExpr,
) bool {
	if call == nil || len(call.Args) != 0 || sig.Generic || sig.Async ||
		sig.HasBudget || sig.TouchesMutableGlobals ||
		!sig.ReleaseContractLocal ||
		sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedControlFlowV1 ||
		len(sig.ParamTypes) != 0 || len(sig.ParamOwnership) != 0 ||
		len(sig.ParamReleaseDescriptors) != 0 || sig.ParamSlots != 0 ||
		sig.ReturnType != "i32" || sig.ReturnSlots != 1 ||
		sig.ReturnReleaseDescriptor != nil || sig.ThrowsType != "" ||
		sig.ThrowReleaseDescriptor != nil {
		return false
	}
	islands := false
	for _, effect := range sig.Effects {
		switch effect {
		case "alloc", "mem":
		case "islands":
			islands = true
		default:
			return false
		}
	}
	return islands
}
