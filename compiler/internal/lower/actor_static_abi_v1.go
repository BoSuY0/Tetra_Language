package lower

import "tetra_language/compiler/internal/semantics"

// Static full-v1 types cannot use the legacy scalar actor backend. Remove this
// boundary only when full-width lowering and authenticated runtime contracts are
// implemented together. Check before plan processing and incremental IR reuse.
func validateActorExecutableABIV1(checked *semantics.CheckedProgram, opt Options) error {
	if opt.CanonicalReleaseLowering && opt.PhysicalOwnerTokenABI {
		return semantics.ValidateActorTypesExecutableABIV1(checked)
	}
	return semantics.ValidateActorExecutableABIV1(checked)
}
