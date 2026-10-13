package validation

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

func validateIslandExplicitSelectionV2(before, after ir.IRFunc) error {
	if before.ExplicitMemoryRuntimeV2 != after.ExplicitMemoryRuntimeV2 {
		return fmt.Errorf(
			"translation validation: %s checked explicit memory runtime selection changed",
			before.Name,
		)
	}
	return nil
}
