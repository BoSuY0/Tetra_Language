package buildnative

import (
	"testing"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildruntime"
	ctarget "tetra_language/compiler/target"
)

func TestClosedIslandSelectedFullProviderBindsConstructorAndSelectionV1(t *testing.T) {
	target, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	selection, err := CodegenSelectionForTarget(target, buildapi.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	provider, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	provider.CodegenCacheVariant = selection.CacheDiscriminator()
	if err := validateClosedIslandSelectedFullProviderV1(provider, selection); err != nil {
		t.Fatal(err)
	}

	t.Run("missing effective selection attestation", func(t *testing.T) {
		mutated := *provider
		mutated.CodegenCacheVariant = ""
		if err := validateClosedIslandSelectedFullProviderV1(&mutated, selection); err == nil {
			t.Fatal("missing selected variant passed")
		}
	})
	t.Run("wrong effective selection attestation", func(t *testing.T) {
		mutated := *provider
		mutated.CodegenCacheVariant = "x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1"
		if err := validateClosedIslandSelectedFullProviderV1(&mutated, selection); err == nil {
			t.Fatal("wrong selected variant passed")
		}
	})
	t.Run("unrelated metadata change", func(t *testing.T) {
		mutated := *provider
		mutated.PublicAPIHash = "sha256:changed"
		if err := validateClosedIslandSelectedFullProviderV1(&mutated, selection); err == nil {
			t.Fatal("changed constructor metadata passed")
		}
	})
	t.Run("unrelated ISA attestation change", func(t *testing.T) {
		mutated := *provider
		mutated.EmittedISARequirement = "portable"
		if err := validateClosedIslandSelectedFullProviderV1(&mutated, selection); err == nil {
			t.Fatal("changed constructor ISA metadata passed")
		}
	})
}
