package codegenvariant

import (
	"strings"
	"testing"
)

func TestValidateIntelTargetBindingIsStrictAndX32Aware(t *testing.T) {
	const intelAVX2 = "x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1"
	for _, target := range []string{"linux-x64", "linux-x32", "macos-x64", "windows-x64"} {
		if err := ValidateIntelTargetBinding(target, intelAVX2); err != nil {
			t.Fatalf("ValidateIntelTargetBinding(%q): %v", target, err)
		}
	}
	if err := ValidateIntelTargetBinding(
		"linux-x86",
		intelAVX2,
	); err == nil || !strings.Contains(err.Error(), "requires a 64-bit x64 register target") {
		t.Fatalf("x86 Intel target binding error = %v", err)
	}
	if err := ValidateIntelTargetBinding(
		"amd64",
		intelAVX2,
	); err == nil || !strings.Contains(err.Error(), "is not canonical; use \"linux-x64\"") {
		t.Fatalf("aliased Intel target binding error = %v", err)
	}
	if err := ValidateIntelTargetBinding(
		"linux-x64",
		"x64-target-features-v1|intel_cpuid|avx2,sse2",
	); err == nil || !strings.Contains(err.Error(), "canonical supported ISA tier") {
		t.Fatalf("malformed Intel target binding error = %v", err)
	}
	if err := ValidateIntelTargetBinding(
		"linux-x86",
		"x64-target-features-v1|portable_baseline|",
	); err != nil {
		t.Fatalf("portable target binding entered Intel boundary: %v", err)
	}
}
