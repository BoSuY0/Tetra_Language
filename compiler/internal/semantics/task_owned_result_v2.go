package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

const taskOwnedSourceProofBoundaryV2 = "source admission requires the " +
	"constructor-authenticated owner scheduler and successor entry permit; " +
	"missing proof: result-parameterized protected P68 source leaf, " +
	"authenticated WorkerLocal owner construction, native terminal join, " +
	"and final-image permit"

// checkTaskOwnedResultSuccessorV2 keeps source admission closed until the
// selected native owner route, successor entry permit and caller birth exist.
// The user selected the successor; the decision alone is not an execution proof.
func checkTaskOwnedResultSuccessorV2(
	call *frontend.CallExpr, target FuncSig, state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 ||
		len(target.ParamTypes) != 0 || target.ReturnType == "i32" {
		return nil
	}
	if target.ReturnType == "[]u8" && target.ReturnOwnership != "borrow" {
		return fmt.Errorf(
			"%s: task owned result v2: task_spawn_i32_typed has a legacy i32 handle; "+
				"[]u8 requires the unselected full-generation successor entry "+
				"and authenticated owner scheduler",
			frontend.FormatPos(call.At))
	}
	return fmt.Errorf(
		"%s: task owned result v2: result '%s' is not lowered; "+
			"the first carrier supports only owned []u8",
		frontend.FormatPos(call.At), target.ReturnType)
}

// The successor uses result-parameterized operations, never the i32 handle.
// Keep the default unknown-function path byte-exact. On explicit v2, name the
// precise owner/entry proof boundary instead of admitting staged native code.
func checkTaskOwnedBuiltinBoundaryV2(call *frontend.CallExpr, state *regionState) error {
	if call == nil || state == nil || !state.explicitMemoryRuntimeV2 {
		return nil
	}
	switch call.Name {
	case "core.task_spawn_owned_v2", "core.task_join_owned_v2", "core.task_drop_owned_v2":
	default:
		return nil
	}
	if len(call.TypeArgs) != 1 || call.TypeArgs[0].Kind != frontend.TypeRefSlice ||
		call.TypeArgs[0].Elem == nil || call.TypeArgs[0].Elem.Kind != frontend.TypeRefNamed ||
		call.TypeArgs[0].Elem.Name != "u8" || len(call.TypeArgs[0].Elem.TypeArgs) != 0 {
		return fmt.Errorf(
			"%s: task owned result v2: successor operation requires the owned []u8 result parameter",
			frontend.FormatPos(call.At))
	}
	return fmt.Errorf("%s: task owned result v2: %s",
		frontend.FormatPos(call.At), taskOwnedSourceProofBoundaryV2)
}

// checkTaskOwnedInitializerBoundaryV2 is the future pre-inference hook for a
// direct successor initializer. It grants no type hint or source admission.
// The owned semantics_expressions hook already handles checked call contexts;
// semantics_checker must call this before inferring an unannotated declaration.
func checkTaskOwnedInitializerBoundaryV2(expr frontend.Expr, state *regionState) error {
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return nil
	}
	return checkTaskOwnedBuiltinBoundaryV2(call, state)
}
