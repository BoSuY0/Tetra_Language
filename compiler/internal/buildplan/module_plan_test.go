package buildplan

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/format/tobj"
)

const portableX64CodegenVariant = "x64-target-features-v1|portable_baseline|sse2"
const intelAVX2CodegenVariant = "x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1"
const intelAVX512FCodegenVariant = "x64-target-features-v1|intel_cpuid|avx2,avx512f,sse2,sse4.1"

func mustModulePlanCodegenVariant(
	t *testing.T,
	discriminator string,
) cache.CodegenCacheVariant {
	t.Helper()
	variant, err := cache.NewCodegenCacheVariant(discriminator)
	if err != nil {
		t.Fatalf("NewCodegenCacheVariant(%q): %v", discriminator, err)
	}
	return variant
}

func TestObjectsFromModulePlanRequiresExactCodegenVariant(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app", "empty"},
		TargetTriple:        "linux-x64",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, portableX64CodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {
				Target:              "linux-x64",
				Module:              "app",
				CodegenCacheVariant: portableX64CodegenVariant,
			},
		},
		ObjectlessModules: map[string]bool{"empty": true},
	}

	objects, err := ObjectsFromModulePlan(plan)
	if err != nil {
		t.Fatalf("ObjectsFromModulePlan: %v", err)
	}
	if len(objects) != 1 || objects[0] != plan.ObjectsByModule["app"] {
		t.Fatalf("objects = %#v", objects)
	}
}

func TestObjectsFromModulePlanRejectsMixedCodegenVariant(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app"},
		TargetTriple:        "linux-x64",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, portableX64CodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {
				Target:              "linux-x64",
				Module:              "app",
				CodegenCacheVariant: intelAVX2CodegenVariant,
			},
		},
	}

	_, err := ObjectsFromModulePlan(plan)
	if err == nil || !strings.Contains(err.Error(), "does not match module build plan") {
		t.Fatalf("ObjectsFromModulePlan error = %v", err)
	}
}

func TestObjectsFromModulePlanRejectsEmittedISARequirementAboveVariant(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app"},
		TargetTriple:        "linux-x64",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, intelAVX2CodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {
				Target:                "linux-x64",
				Module:                "app",
				CodegenCacheVariant:   intelAVX2CodegenVariant,
				EmittedISARequirement: tobj.EmittedISARequirementIntelAVX512F,
			},
		},
	}

	_, err := ObjectsFromModulePlan(plan)
	if err == nil || !strings.Contains(err.Error(), "emitted ISA requirement") {
		t.Fatalf("ObjectsFromModulePlan error = %v", err)
	}
}

func TestObjectsFromModulePlanAllowsLowerEmittedISARequirementUnderHigherVariant(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app"},
		TargetTriple:        "linux-x64",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, intelAVX512FCodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {
				Target:                "linux-x64",
				Module:                "app",
				CodegenCacheVariant:   intelAVX512FCodegenVariant,
				EmittedISARequirement: tobj.EmittedISARequirementIntelAVX2,
			},
		},
	}

	objects, err := ObjectsFromModulePlan(plan)
	if err != nil {
		t.Fatalf("ObjectsFromModulePlan: %v", err)
	}
	if len(objects) != 1 || objects[0] != plan.ObjectsByModule["app"] {
		t.Fatalf("objects = %#v", objects)
	}
}

func TestObjectsFromModulePlanRejectsCrossTargetIntelVariant(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app"},
		TargetTriple:        "linux-x86",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, intelAVX2CodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {
				Target:                "linux-x86",
				Module:                "app",
				CodegenCacheVariant:   intelAVX2CodegenVariant,
				EmittedISARequirement: tobj.EmittedISARequirementPortable,
			},
		},
	}
	_, err := ObjectsFromModulePlan(plan)
	if err == nil || !strings.Contains(err.Error(), "requires a 64-bit x64 register target") {
		t.Fatalf("ObjectsFromModulePlan cross-target Intel error = %v", err)
	}
}

func TestObjectsFromModulePlanRejectsExactTargetDrift(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app"},
		TargetTriple:        "linux-x64",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, intelAVX2CodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {
				Target:                "windows-x64",
				Module:                "app",
				CodegenCacheVariant:   intelAVX2CodegenVariant,
				EmittedISARequirement: tobj.EmittedISARequirementPortable,
			},
		},
	}
	_, err := ObjectsFromModulePlan(plan)
	if err == nil || !strings.Contains(err.Error(), "does not match module build plan target") {
		t.Fatalf("ObjectsFromModulePlan target drift error = %v", err)
	}
}

func TestObjectsFromModulePlanRejectsNonCanonicalTarget(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app"},
		TargetTriple:        "amd64",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, portableX64CodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {
				Target:              "amd64",
				Module:              "app",
				CodegenCacheVariant: portableX64CodegenVariant,
			},
		},
	}
	_, err := ObjectsFromModulePlan(plan)
	if err == nil || !strings.Contains(err.Error(), "is not canonical; use \"linux-x64\"") {
		t.Fatalf("ObjectsFromModulePlan non-canonical target error = %v", err)
	}
}

func TestObjectsFromModulePlanRejectsLegacyUnattestedObject(t *testing.T) {
	plan := ModuleBuildPlan{
		Modules:             []string{"app"},
		TargetTriple:        "linux-x64",
		CodegenCacheVariant: mustModulePlanCodegenVariant(t, portableX64CodegenVariant),
		ObjectsByModule: map[string]*tobj.Object{
			"app": {Target: "linux-x64", Module: "app"},
		},
	}

	_, err := ObjectsFromModulePlan(plan)
	if err == nil || !strings.Contains(err.Error(), "does not match module build plan") {
		t.Fatalf("ObjectsFromModulePlan error = %v", err)
	}
}

func TestObjectsFromModulePlanRejectsZeroCodegenVariant(t *testing.T) {
	_, err := ObjectsFromModulePlan(ModuleBuildPlan{})
	if err == nil || !strings.Contains(err.Error(), "discriminator must be non-empty") {
		t.Fatalf("ObjectsFromModulePlan error = %v", err)
	}
}
