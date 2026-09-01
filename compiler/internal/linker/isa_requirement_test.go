package linker

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
)

func TestNativeLinkISARequirementForTargetCoversGeneratedMachineCode(t *testing.T) {
	for _, targetTriple := range []string{
		"linux-x64",
		"linux-x32",
		"linux-x86",
		"macos-x64",
		"windows-x64",
	} {
		t.Run(targetTriple, func(t *testing.T) {
			contract, err := NativeLinkISARequirementForTarget(targetTriple)
			if err != nil {
				t.Fatalf("NativeLinkISARequirementForTarget: %v", err)
			}
			if contract.TargetTriple() != targetTriple {
				t.Fatalf("native link target = %q", contract.TargetTriple())
			}
			requirement, err := contract.Requirement()
			if err != nil {
				t.Fatalf("NativeLinkISARequirement.Requirement: %v", err)
			}
			if requirement != x64.EmittedISARequirementPortable {
				t.Fatalf("native link ISA requirement = %q", requirement)
			}
		})
	}

	if _, err := NativeLinkISARequirementForTarget("future-x64"); err == nil ||
		!strings.Contains(err.Error(), "unsupported target") {
		t.Fatalf("unsupported native link target error = %v", err)
	}
}

func TestNativeLinkISARequirementRejectsRequirementMutation(t *testing.T) {
	contract, err := NativeLinkISARequirementForTarget("linux-x64")
	if err != nil {
		t.Fatalf("NativeLinkISARequirementForTarget: %v", err)
	}
	contract.requirement = x64.EmittedISARequirementIntelAVX2
	if err := contract.Validate(); err == nil ||
		!strings.Contains(err.Error(), "does not match target") {
		t.Fatalf("mutated native link ISA requirement error = %v", err)
	}
}
