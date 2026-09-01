package codegenvariant

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	ctarget "tetra_language/compiler/target"
)

// ValidateIntelTargetBinding rejects a persisted Intel CPUID codegen variant
// unless it is one of the canonical sealed tiers and its target has 64-bit x64
// registers. Other codegen-variant schemas remain outside this Intel boundary.
func ValidateIntelTargetBinding(targetTriple, discriminator string) error {
	if !x64.TargetFeatureCacheDiscriminatorClaimsIntelCPUID(discriminator) {
		return nil
	}
	if _, err := x64.IntelISATierForTargetFeatureCacheDiscriminator(
		discriminator,
	); err != nil {
		return fmt.Errorf("Intel codegen variant target binding: %w", err)
	}
	tgt, err := ctarget.Parse(targetTriple)
	if err != nil {
		return fmt.Errorf("Intel codegen variant target binding: %w", err)
	}
	if tgt.Triple != targetTriple {
		return fmt.Errorf(
			"Intel codegen variant target %q is not canonical; use %q",
			targetTriple,
			tgt.Triple,
		)
	}
	if tgt.Arch != ctarget.ArchX64 || tgt.RegisterWidthBits != 64 {
		return fmt.Errorf(
			"Intel codegen variant target %q requires a 64-bit x64 register target",
			targetTriple,
		)
	}
	return nil
}
