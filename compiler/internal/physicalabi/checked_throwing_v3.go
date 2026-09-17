package physicalabi

import (
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// DeriveLinuxX64CheckedFunctionV3 translates the checked source return-slot
// count (which includes the throwing envelope) to the value-only ABI request.
// The physical V3 result always keeps success, error and status in separate
// lanes; the older compact one-word-success/one-word-error source layout does
// not determine the physical result width.
func DeriveLinuxX64CheckedFunctionV3(
	name string, sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1, linkage LinuxX64FunctionLinkageV3,
) (*callabi.LinuxX64CallABIV3, error) {
	if sig.ThrowsType != "" {
		result, failure := types[sig.ReturnType], types[sig.ThrowsType]
		if result == nil || failure == nil || result.SlotCount < 0 || failure.SlotCount < 1 ||
			result.SlotCount > callabi.LinuxX64ParamValueSlotLimitV2 ||
			failure.SlotCount > callabi.LinuxX64ParamValueSlotLimitV2 {
			return nil, fmt.Errorf("physical ABI v3: function %q has unresolved throwing values", name)
		}
		want := result.SlotCount + failure.SlotCount + 1
		if result.SlotCount == 1 && failure.SlotCount == 1 {
			want = 2
		}
		if sig.ReturnSlots != want {
			return nil, fmt.Errorf(
				"physical ABI v3: function %q has inconsistent checked throwing slots", name,
			)
		}
		sig.ReturnSlots = result.SlotCount
	}
	return DeriveLinuxX64FunctionV3(name, sig, types, descriptors, linkage)
}
