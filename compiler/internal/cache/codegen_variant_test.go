package cache

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestCodegenCacheVariantSeparatesTargetFeatureObjects(t *testing.T) {
	baseline := mustCodegenCacheVariant(
		t,
		"x64-target-features-v1|portable_baseline|sse2",
	)
	avx2 := mustCodegenCacheVariant(
		t,
		"x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1",
	)
	srcHash := sha256.Sum256([]byte("source"))
	depHash := sha256.Sum256([]byte("deps"))
	baselineKey, err := cacheKeyForCodegenVariant(
		"app.game",
		"linux-x64",
		"release-opt",
		srcHash,
		depHash,
		baseline,
	)
	if err != nil {
		t.Fatalf("cacheKeyForCodegenVariant(baseline): %v", err)
	}
	avx2Key, err := cacheKeyForCodegenVariant(
		"app.game",
		"linux-x64",
		"release-opt",
		srcHash,
		depHash,
		avx2,
	)
	if err != nil {
		t.Fatalf("cacheKeyForCodegenVariant(AVX2): %v", err)
	}
	if baselineKey == avx2Key {
		t.Fatalf("target-feature variants share cache key %q", baselineKey)
	}

	root := t.TempDir()
	obj := &tobj.Object{
		Target:                "linux-x64",
		Module:                "app.game",
		SrcHash:               srcHash,
		WorldSigHash:          depHash,
		Code:                  []byte{0xc3},
		Symbols:               []tobj.Symbol{{Name: "main", Offset: 0}},
		MemoryPlanSchema:      tobj.MemoryPlanSchemaV2,
		MemoryPlanDigest:      "memory-plan:sha256:expected",
		MemoryLoweringSchema:  tobj.MemoryLoweringSchemaV2,
		MemoryLoweringDigest:  "lowering:sha256:expected",
		CodegenCacheVariant:   baseline.Discriminator(),
		EmittedISARequirement: tobj.EmittedISARequirementPortable,
	}
	prepareCodegenVariantObject(t, obj)
	if err := StoreCachedObjectForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		baseline,
		obj,
	); err != nil {
		t.Fatalf("StoreCachedObjectForCodegenVariant: %v", err)
	}
	if got, hit, err := LoadCachedObjectForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		baseline,
		"memory-plan:sha256:expected",
		"lowering:sha256:expected",
	); err != nil || !hit || got == nil {
		t.Fatalf("baseline variant hit=%v obj=%#v err=%v", hit, got, err)
	}
	if err := StoreCachedObjectForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		avx2,
		obj,
	); err == nil {
		t.Fatal("AVX2 cache store accepted a baseline-attested object")
	}
	baselinePath, err := cachePathForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		baseline,
	)
	if err != nil {
		t.Fatalf("cachePathForCodegenVariant(baseline): %v", err)
	}
	avx2Path, err := cachePathForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		avx2,
	)
	if err != nil {
		t.Fatalf("cachePathForCodegenVariant(AVX2): %v", err)
	}
	raw, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatalf("read baseline cache entry: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(avx2Path), 0o755); err != nil {
		t.Fatalf("mkdir AVX2 cache path: %v", err)
	}
	if err := os.WriteFile(avx2Path, raw, 0o644); err != nil {
		t.Fatalf("copy baseline object into AVX2 path: %v", err)
	}
	if got, hit, err := LoadCachedObjectForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		"app.game",
		srcHash,
		depHash,
		avx2,
		"memory-plan:sha256:expected",
		"lowering:sha256:expected",
	); err != nil || hit || got != nil {
		t.Fatalf("AVX2 variant hit=%v obj=%#v err=%v, want miss", hit, got, err)
	}
	if _, err := os.Stat(avx2Path); !os.IsNotExist(err) {
		t.Fatalf("misplaced AVX2 cache entry was not removed: %v", err)
	}
}

func TestCodegenCacheRejectsEmittedISARequirementAboveVariant(t *testing.T) {
	avx2 := mustCodegenCacheVariant(
		t,
		"x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1",
	)
	srcHash := sha256.Sum256([]byte("isa-source"))
	depHash := sha256.Sum256([]byte("isa-deps"))
	obj := &tobj.Object{
		Target:                "linux-x64",
		Module:                "app.isa",
		SrcHash:               srcHash,
		WorldSigHash:          depHash,
		Code:                  []byte{0xc3},
		Symbols:               []tobj.Symbol{{Name: "main", Offset: 0}},
		MemoryPlanSchema:      tobj.MemoryPlanSchemaV2,
		MemoryPlanDigest:      "memory-plan:sha256:isa",
		MemoryLoweringSchema:  tobj.MemoryLoweringSchemaV2,
		MemoryLoweringDigest:  "lowering:sha256:isa",
		CodegenCacheVariant:   avx2.Discriminator(),
		EmittedISARequirement: tobj.EmittedISARequirementIntelAVX512F,
	}
	prepareCodegenVariantObject(t, obj)
	root := t.TempDir()
	if err := StoreCachedObjectForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		avx2,
		obj,
	); err == nil || !strings.Contains(err.Error(), "emitted ISA requirement") {
		t.Fatalf("StoreCachedObjectForCodegenVariant error = %v", err)
	}

	path, err := cachePathForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		obj.Module,
		srcHash,
		depHash,
		avx2,
	)
	if err != nil {
		t.Fatalf("cachePathForCodegenVariant: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir cache path: %v", err)
	}
	if err := tobj.WriteObject(path, obj); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	got, hit, err := LoadCachedObjectForCodegenVariant(
		root,
		"linux-x64",
		"release-opt",
		obj.Module,
		srcHash,
		depHash,
		avx2,
		obj.MemoryPlanDigest,
		obj.MemoryLoweringDigest,
	)
	if err != nil || hit || got != nil {
		t.Fatalf("ISA-mismatched cache hit=%v obj=%#v err=%v", hit, got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("ISA-mismatched cache entry was not removed: %v", err)
	}
}

func TestCodegenCacheRejectsCrossTargetIntelVariant(t *testing.T) {
	variant := mustCodegenCacheVariant(
		t,
		"x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1",
	)
	srcHash := sha256.Sum256([]byte("cross-target-source"))
	depHash := sha256.Sum256([]byte("cross-target-deps"))
	obj := &tobj.Object{
		Target:                "linux-x86",
		Module:                "app.cross_target",
		SrcHash:               srcHash,
		WorldSigHash:          depHash,
		Code:                  []byte{0xc3},
		Symbols:               []tobj.Symbol{{Name: "main", Offset: 0}},
		MemoryPlanSchema:      tobj.MemoryPlanSchemaV2,
		MemoryPlanDigest:      "memory-plan:sha256:cross-target",
		MemoryLoweringSchema:  tobj.MemoryLoweringSchemaV2,
		MemoryLoweringDigest:  "lowering:sha256:cross-target",
		CodegenCacheVariant:   variant.Discriminator(),
		EmittedISARequirement: tobj.EmittedISARequirementPortable,
	}
	prepareCodegenVariantObject(t, obj)
	root := t.TempDir()
	if err := StoreCachedObjectForCodegenVariant(
		root,
		obj.Target,
		"release-opt",
		variant,
		obj,
	); err == nil || !strings.Contains(err.Error(), "requires a 64-bit x64 register target") {
		t.Fatalf("cross-target Intel cache store error = %v", err)
	}
	path, err := cachePathForCodegenVariant(
		root,
		obj.Target,
		"release-opt",
		obj.Module,
		srcHash,
		depHash,
		variant,
	)
	if err != nil {
		t.Fatalf("cachePathForCodegenVariant: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir cache path: %v", err)
	}
	if err := tobj.WriteObject(path, obj); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	got, hit, err := LoadCachedObjectForCodegenVariant(
		root,
		obj.Target,
		"release-opt",
		obj.Module,
		srcHash,
		depHash,
		variant,
		obj.MemoryPlanDigest,
		obj.MemoryLoweringDigest,
	)
	if err != nil || hit || got != nil {
		t.Fatalf("cross-target Intel cache hit=%v obj=%#v err=%v", hit, got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cross-target Intel cache entry was not removed: %v", err)
	}
}

func TestCodegenCacheRemovesIntelObjectWithTrailingPayload(t *testing.T) {
	variant := mustCodegenCacheVariant(
		t,
		"x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1",
	)
	srcHash := sha256.Sum256([]byte("trailing-payload-source"))
	depHash := sha256.Sum256([]byte("trailing-payload-deps"))
	obj := &tobj.Object{
		Target:                "linux-x64",
		Module:                "app.trailing_payload",
		SrcHash:               srcHash,
		WorldSigHash:          depHash,
		Code:                  []byte{0xc3},
		Symbols:               []tobj.Symbol{{Name: "main", Offset: 0}},
		MemoryPlanSchema:      tobj.MemoryPlanSchemaV2,
		MemoryPlanDigest:      "memory-plan:sha256:trailing-payload",
		MemoryLoweringSchema:  tobj.MemoryLoweringSchemaV2,
		MemoryLoweringDigest:  "lowering:sha256:trailing-payload",
		CodegenCacheVariant:   variant.Discriminator(),
		EmittedISARequirement: tobj.EmittedISARequirementPortable,
	}
	prepareCodegenVariantObject(t, obj)
	root := t.TempDir()
	if err := StoreCachedObjectForCodegenVariant(
		root,
		obj.Target,
		"release-opt",
		variant,
		obj,
	); err != nil {
		t.Fatalf("StoreCachedObjectForCodegenVariant: %v", err)
	}
	path, err := cachePathForCodegenVariant(
		root,
		obj.Target,
		"release-opt",
		obj.Module,
		srcHash,
		depHash,
		variant,
	)
	if err != nil {
		t.Fatalf("cachePathForCodegenVariant: %v", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open cache object for trailing payload: %v", err)
	}
	if _, err := f.Write([]byte("shadow-payload")); err != nil {
		_ = f.Close()
		t.Fatalf("append trailing payload: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close trailing-payload cache object: %v", err)
	}
	got, hit, err := LoadCachedObjectForCodegenVariant(
		root,
		obj.Target,
		"release-opt",
		obj.Module,
		srcHash,
		depHash,
		variant,
		obj.MemoryPlanDigest,
		obj.MemoryLoweringDigest,
	)
	if err != nil || hit || got != nil {
		t.Fatalf("trailing-payload cache hit=%v obj=%#v err=%v", hit, got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("trailing-payload cache entry was not removed: %v", err)
	}
}

func TestCodegenCacheVariantRejectsNonCanonicalDiscriminators(t *testing.T) {
	for _, value := range []string{
		"",
		" leading",
		"trailing ",
		"embedded\x00nul",
		strings.Repeat("x", 1025),
	} {
		if _, err := NewCodegenCacheVariant(value); err == nil {
			t.Fatalf("NewCodegenCacheVariant(%q) accepted invalid value", value)
		}
	}

	obj := &tobj.Object{Module: "app.game"}
	if err := StoreCachedObjectForCodegenVariant(
		t.TempDir(),
		"linux-x64",
		"",
		CodegenCacheVariant{},
		obj,
	); err == nil {
		t.Fatal("zero codegen cache variant was accepted")
	}
}

func mustCodegenCacheVariant(t *testing.T, value string) CodegenCacheVariant {
	t.Helper()
	variant, err := NewCodegenCacheVariant(value)
	if err != nil {
		t.Fatalf("NewCodegenCacheVariant(%q): %v", value, err)
	}
	if variant.Discriminator() != value {
		t.Fatalf("codegen cache discriminator = %q, want %q", variant.Discriminator(), value)
	}
	return variant
}

func prepareCodegenVariantObject(t *testing.T, obj *tobj.Object) {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(obj.Target, 0)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1(%q): %v", obj.Target, err)
	}
	obj.RequirementProfile = &profile
	for index := range obj.Symbols {
		if obj.Symbols[index].Section == 0 {
			obj.Symbols[index].Section = tobj.SymbolSectionCodeV1
		}
	}
}
