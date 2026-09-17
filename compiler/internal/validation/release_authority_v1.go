package validation

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/ir"
)

// This check preserves the ordered lifecycle events and entry authority. It is
// additional to scalar equivalence, not a proof of cleanup coverage or CFG
// equivalence. A future lifecycle rewrite needs an explicit canonical plan delta.
func validateReleaseAuthorityV1(before, after ir.IRFunc) error {
	if before.UsesCanonicalSRetV2 != after.UsesCanonicalSRetV2 {
		return fmt.Errorf(
			"translation validation: %s release authority return transport changed", before.Name,
		)
	}
	if !reflect.DeepEqual(before.OwnedParams, after.OwnedParams) {
		return fmt.Errorf("translation validation: %s entry release authority changed", before.Name)
	}
	events := func(fn ir.IRFunc) []ir.IRInstr {
		var result []ir.IRInstr
		for _, instr := range fn.Instrs {
			if instr.HasReleaseAuthorityV1() {
				result = append(result, instr)
			}
		}
		return result
	}
	if !reflect.DeepEqual(events(before), events(after)) {
		return fmt.Errorf("translation validation: %s release authority changed", before.Name)
	}
	return nil
}
