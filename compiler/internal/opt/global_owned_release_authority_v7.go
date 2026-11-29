package opt

import "tetra_language/compiler/internal/ir"

// Scalar dead-store and copy elimination do not carry a proof for deleting
// canonical release-authority events. Global roots can use the existing narrow
// inout writeback frame. Keep its events opaque on the checked explicit lane;
// the input, output and translation validators still run without an exception.
func globalOwnedReleaseAuthorityOpaqueV7(fn ir.IRFunc) bool {
	if !fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	for index := range fn.Instrs {
		if fn.Instrs[index].HasReleaseAuthorityV1() {
			return true
		}
	}
	return false
}
