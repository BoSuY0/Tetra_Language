package buildnative

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

func TestNativeArtifactISARequirementForObjectsReturnsExactMaximum(t *testing.T) {
	objects := []*tobj.Object{
		{
			Module:                "portable",
			CodegenCacheVariant:   testIntelAVX512FCodegenVariant,
			EmittedISARequirement: tobj.EmittedISARequirementPortable,
		},
		{
			Module:                "avx2",
			CodegenCacheVariant:   testIntelAVX512FCodegenVariant,
			EmittedISARequirement: tobj.EmittedISARequirementIntelAVX2,
		},
		{
			Module:                "avx512f",
			CodegenCacheVariant:   testIntelAVX512FCodegenVariant,
			EmittedISARequirement: tobj.EmittedISARequirementIntelAVX512F,
		},
	}

	got, err := NativeArtifactISARequirementForObjects(objects)
	if err != nil {
		t.Fatalf("NativeArtifactISARequirementForObjects: %v", err)
	}
	if got != tobj.EmittedISARequirementIntelAVX512F {
		t.Fatalf("artifact ISA requirement = %q", got)
	}
}

func TestNativeArtifactISARequirementForObjectsKeepsOpaqueInputsOpaque(t *testing.T) {
	objects := []*tobj.Object{
		{
			Module:                "avx2",
			CodegenCacheVariant:   testIntelAVX2CodegenVariant,
			EmittedISARequirement: tobj.EmittedISARequirementIntelAVX2,
		},
		{Module: "legacy"},
	}

	got, err := NativeArtifactISARequirementForObjects(objects)
	if err != nil {
		t.Fatalf("NativeArtifactISARequirementForObjects: %v", err)
	}
	if got != NativeArtifactISARequirementOpaque {
		t.Fatalf("artifact ISA requirement = %q", got)
	}
}

func TestNativeArtifactISARequirementForObjectsRejectsRequirementAboveVariant(t *testing.T) {
	_, err := NativeArtifactISARequirementForObjects([]*tobj.Object{{
		Module:                "drift",
		CodegenCacheVariant:   testIntelAVX2CodegenVariant,
		EmittedISARequirement: tobj.EmittedISARequirementIntelAVX512F,
	}})
	if err == nil || !strings.Contains(err.Error(), "exceeds codegen variant tier") {
		t.Fatalf("NativeArtifactISARequirementForObjects error = %v", err)
	}
}

func TestNativeArtifactISARequirementIncludesNativeLinkRequirement(t *testing.T) {
	objects := []*tobj.Object{{
		Module:                "portable",
		CodegenCacheVariant:   testIntelAVX512FCodegenVariant,
		EmittedISARequirement: tobj.EmittedISARequirementPortable,
	}}
	got, err := nativeArtifactISARequirementForObjectsAndLink(
		objects,
		x64.EmittedISARequirementIntelAVX2,
	)
	if err != nil {
		t.Fatalf("native artifact/link ISA requirement: %v", err)
	}
	if got != tobj.EmittedISARequirementIntelAVX2 {
		t.Fatalf("artifact ISA requirement with AVX2 native link = %q", got)
	}

	objects = append(objects, &tobj.Object{Module: "opaque"})
	got, err = nativeArtifactISARequirementForObjectsAndLink(
		objects,
		x64.EmittedISARequirementIntelAVX2,
	)
	if err != nil || got != NativeArtifactISARequirementOpaque {
		t.Fatalf("opaque artifact/link ISA requirement = %q, %v", got, err)
	}
}

func TestNativeArtifactISARequirementForExecutableUsesSealedLinkContract(t *testing.T) {
	objects := []*tobj.Object{{
		Module:                "portable",
		CodegenCacheVariant:   testIntelAVX2CodegenVariant,
		EmittedISARequirement: tobj.EmittedISARequirementPortable,
	}}
	got, err := NativeArtifactISARequirementForExecutable(
		objects,
		"linux-x64",
		testIntelAVX2CodegenVariant,
	)
	if err != nil || got != tobj.EmittedISARequirementPortable {
		t.Fatalf("linux-x64 artifact/link ISA requirement = %q, %v", got, err)
	}
	if _, err := NativeArtifactISARequirementForExecutable(
		objects,
		"future-x64",
		testIntelAVX2CodegenVariant,
	); err == nil || !strings.Contains(err.Error(), "unsupported target") {
		t.Fatalf("unsupported executable ISA requirement error = %v", err)
	}
}

func TestNativeLinkISARequirementMustFitSelectedVariant(t *testing.T) {
	const portableVariant = "x64-target-features-v1|portable_baseline|sse2"
	if err := validateNativeLinkISARequirementForVariant(
		x64.EmittedISARequirementIntelAVX2,
		portableVariant,
	); err == nil || !strings.Contains(err.Error(), "requires a canonical Intel variant") {
		t.Fatalf("native link above selected variant error = %v", err)
	}
	if err := validateNativeLinkISARequirementForVariant(
		x64.EmittedISARequirementIntelAVX2,
		testIntelAVX512FCodegenVariant,
	); err != nil {
		t.Fatalf("higher selected variant rejected native link requirement: %v", err)
	}
}
