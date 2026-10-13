package semantics

import "tetra_language/compiler/internal/frontend"

// An untyped const must reach the ordinary constant-expression checker.
// That checker proves its type and rejects non-constant allocation calls.
// It cannot acquire process-root release authority from this prepass.
func globalConstAwaitingInferenceV9(global *frontend.GlobalDecl) bool {
	return global != nil && global.Const && global.Type.Kind == frontend.TypeRefNamed &&
		global.Type.Name == "" && global.Type.Elem == nil && len(global.Type.TypeArgs) == 0
}
