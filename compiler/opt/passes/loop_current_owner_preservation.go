package opt

import "fmt"

// sealedOwnedFunctionProtectedV1 asks only State-issued tickets. A mutable IR
// flag, caller option, or physical row cannot identify a protected function.
func sealedOwnedFunctionProtectedV1(ctx *PassContext, name string) (bool, error) {
	if ctx == nil {
		return false, nil
	}
	if ctx.guardedConsumeViewV3 != nil && ctx.loopCurrentOwnerV1 != nil {
		return false, fmt.Errorf(
			"mixed V3 view and loop owner optimizer tickets need a separate joint proof",
		)
	}
	guarded, err := guardedConsumeViewProtectedV3(ctx, name)
	if err != nil {
		return false, err
	}
	if ctx.loopCurrentOwnerV1 == nil {
		return guarded, nil
	}
	loop, err := ctx.loopCurrentOwnerV1.ProtectsFunction(name)
	if err != nil {
		return false, fmt.Errorf("loop current owner optimizer protection: %w", err)
	}
	return guarded || loop, nil
}
