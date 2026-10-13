package opt

import "fmt"

// guardedConsumeViewProtectedV3 asks the State-issued ticket, not mutable IR
// metadata, which function must retain its complete lower-produced body.
func guardedConsumeViewProtectedV3(ctx *PassContext, name string) (bool, error) {
	if ctx == nil || ctx.guardedConsumeViewV3 == nil {
		return false, nil
	}
	protected, err := ctx.guardedConsumeViewV3.ProtectsFunction(name)
	if err != nil {
		return false, fmt.Errorf("V3 guarded consume view optimizer protection: %w", err)
	}
	return protected, nil
}
