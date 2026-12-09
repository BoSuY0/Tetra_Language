package machine

import (
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
)

// LogicalParamSlotsForCallABIV3 returns source-visible parameter slots while
// retaining the physical hidden Memory CallABI v3 pair in the IR function.
// Machine recognizers use the logical count only for exact source-shape gates;
// all local bounds and emitted ABI metadata continue to use physical slots.
func LogicalParamSlotsForCallABIV3(fn ir.IRFunc) (int, bool) {
	base, ok := logicalSourceLocalBaseForCallABIV3(fn)
	if !ok || base > fn.ParamSlots {
		return 0, false
	}
	return fn.ParamSlots - base, true
}

func logicalSourceLocalBaseForCallABIV3(fn ir.IRFunc) (int, bool) {
	base, err := callabi.IRFunctionSourceValueBaseV3(fn)
	if err != nil || (base > 0 && len(fn.OwnedParams) != 0) {
		return 0, false
	}
	return base, true
}

func hasLogicalParamSlotsForCallABIV3(fn ir.IRFunc, want int) bool {
	got, ok := LogicalParamSlotsForCallABIV3(fn)
	return ok && got == want
}
