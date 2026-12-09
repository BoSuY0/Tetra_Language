package x64

import (
	"strings"
	"testing"
)

func TestIntelCodegenPolicyCapsFeaturesAtRequestedTier(t *testing.T) {
	profile := testIntelTargetProfile(t, true)
	policy, err := NewIntelCodegenPolicy(profile, IntelISATierSSE41)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy: %v", err)
	}
	if policy.ISATier() != IntelISATierSSE41 {
		t.Fatalf("policy ISA tier = %q, want intel_sse4_1", policy.ISATier())
	}

	configured, err := policy.Apply(CodegenOptions{ReleaseOptimize: true})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply: %v", err)
	}
	if !configured.ReleaseOptimize {
		t.Fatalf("IntelCodegenPolicy.Apply discarded unrelated codegen options")
	}
	features, err := configured.EffectiveTargetFeatures()
	if err != nil {
		t.Fatalf("EffectiveTargetFeatures: %v", err)
	}
	if got := strings.Join(features.FeatureNames(), ","); got != "sse2,sse4.1" {
		t.Fatalf("policy target features = %q, want sse2,sse4.1", got)
	}
	if features.Has(TargetFeatureAVX2) {
		t.Fatalf("SSE4.1 policy leaked the host AVX2 capability: %#v", features)
	}
	discriminator, err := configured.TargetFeatureCacheDiscriminator()
	if err != nil {
		t.Fatalf("TargetFeatureCacheDiscriminator: %v", err)
	}
	if discriminator != "x64-target-features-v1|intel_cpuid|sse2,sse4.1" {
		t.Fatalf("target feature cache discriminator = %q", discriminator)
	}
	avx2Policy, err := NewIntelCodegenPolicy(profile, IntelISATierAVX2)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy(AVX2): %v", err)
	}
	avx2Configured, err := avx2Policy.Apply(CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply(AVX2): %v", err)
	}
	avx2Discriminator, err := avx2Configured.TargetFeatureCacheDiscriminator()
	if err != nil {
		t.Fatalf("TargetFeatureCacheDiscriminator(AVX2): %v", err)
	}
	if avx2Discriminator == discriminator ||
		!strings.Contains(avx2Discriminator, "avx2") {
		t.Fatalf("AVX2 cache discriminator = %q, SSE4.1 = %q", avx2Discriminator, discriminator)
	}
}

func TestIntelCodegenPolicyDoesNotAliasCallerProfileFeatures(t *testing.T) {
	profile := testIntelTargetProfile(t, true)
	policy, err := NewIntelCodegenPolicy(profile, IntelISATierAVX2)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy: %v", err)
	}
	profile.TargetFeatures.Features[0] = TargetFeature("mutated")
	opt, err := policy.Apply(CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply after caller mutation: %v", err)
	}
	features, err := opt.EffectiveTargetFeatures()
	if err != nil {
		t.Fatalf("EffectiveTargetFeatures: %v", err)
	}
	if !features.Has(TargetFeatureAVX2) {
		t.Fatalf("sealed Intel codegen policy lost AVX2: %#v", features)
	}
}

func TestIntelCodegenPolicyCapsAVX512FHostAtExplicitTier(t *testing.T) {
	profile := testIntelAVX512FTargetProfile(t)
	avx512Policy, err := NewIntelCodegenPolicy(profile, IntelISATierAVX512F)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy(AVX-512F): %v", err)
	}
	configured, err := avx512Policy.Apply(CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply(AVX-512F): %v", err)
	}
	features, err := configured.EffectiveTargetFeatures()
	if err != nil {
		t.Fatalf("EffectiveTargetFeatures(AVX-512F): %v", err)
	}
	if got := strings.Join(features.FeatureNames(), ","); got != "avx2,avx512f,sse2,sse4.1" {
		t.Fatalf("AVX-512F policy features = %q", got)
	}
	if allowed, err := configured.AllowsIntelAVX512FCodegen(); err != nil || !allowed {
		t.Fatalf("AllowsIntelAVX512FCodegen = %v, %v; want true, nil", allowed, err)
	}
	avx2Policy, err := NewIntelCodegenPolicy(profile, IntelISATierAVX2)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy(AVX2 cap): %v", err)
	}
	avx2Configured, err := avx2Policy.Apply(CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply(AVX2 cap): %v", err)
	}
	avx2Features, err := avx2Configured.EffectiveTargetFeatures()
	if err != nil {
		t.Fatalf("EffectiveTargetFeatures(AVX2 cap): %v", err)
	}
	if avx2Features.Has(TargetFeatureAVX512F) ||
		!avx2Features.Has(TargetFeatureAVX2) {
		t.Fatalf("explicit AVX2 cap leaked AVX-512F: %#v", avx2Features)
	}
}

func TestIntelCodegenPolicyRejectsUnsupportedOrConflictingInputs(t *testing.T) {
	profile := testIntelTargetProfile(t, false)
	if _, err := NewIntelCodegenPolicy(profile, IntelISATierAVX2); err == nil {
		t.Fatalf("NewIntelCodegenPolicy accepted AVX2 without OS vector state")
	}

	policy, err := NewIntelCodegenPolicy(profile, IntelISATierSSE41)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy(SSE4.1): %v", err)
	}
	if _, err := policy.Apply(CodegenOptions{RegisterWidthBits: 32}); err == nil {
		t.Fatalf("IntelCodegenPolicy.Apply accepted a 32-bit register target")
	}
	if _, err := policy.Apply(CodegenOptions{
		TargetFeatures: TargetFeatures{
			Source:   TargetFeatureSourceExplicit,
			Features: []TargetFeature{TargetFeatureSSE2},
		},
	}); err == nil {
		t.Fatalf("IntelCodegenPolicy.Apply overwrote explicit target features")
	}
}

func TestIntelTargetProfileChecksSelectedCodegenCompatibility(t *testing.T) {
	avx2Host := testIntelTargetProfile(t, true)
	avx2Policy, err := NewIntelCodegenPolicy(avx2Host, IntelISATierAVX2)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy(AVX2): %v", err)
	}
	avx2Options, err := avx2Policy.Apply(CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply(AVX2): %v", err)
	}
	if supported, err := avx2Host.SupportsIntelCodegenOptions(avx2Options); err != nil ||
		!supported {
		t.Fatalf("AVX2 host compatibility = %v, %v; want true, nil", supported, err)
	}

	sse41Host := testIntelTargetProfile(t, false)
	if supported, err := sse41Host.SupportsIntelCodegenOptions(avx2Options); err != nil ||
		supported {
		t.Fatalf("SSE4.1 host compatibility = %v, %v; want false, nil", supported, err)
	}
	if _, err := avx2Host.SupportsIntelCodegenOptions(CodegenOptions{
		TargetFeatures: TargetFeatures{
			Source: TargetFeatureSourceExplicit,
			Features: []TargetFeature{
				TargetFeatureSSE2,
				TargetFeatureSSE41,
				TargetFeatureAVX2,
			},
		},
	}); err == nil {
		t.Fatal("explicit feature evidence was accepted as an Intel execution contract")
	}
}

func testIntelTargetProfile(t *testing.T, osAVXState bool) IntelTargetProfile {
	t.Helper()
	leaf1ECX := cpuidLeaf1SSE41 | cpuidLeaf1XSAVE | cpuidLeaf1AVX
	xcr0 := uint64(0)
	if osAVXState {
		leaf1ECX |= cpuidLeaf1OSXSAVE
		xcr0 = xcr0AVXState
	}
	profile, err := ResolveIntelTargetProfile(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     leaf1ECX,
		Leaf1EDX:     cpuidLeaf1SSE2,
		Leaf7EBX:     cpuidLeaf7AVX2,
		XCR0:         xcr0,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	return profile
}

func testIntelAVX512FTargetProfile(t *testing.T) IntelTargetProfile {
	t.Helper()
	profile, err := ResolveIntelTargetProfile(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806f8,
		Leaf1ECX: cpuidLeaf1SSE41 | cpuidLeaf1XSAVE |
			cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX: cpuidLeaf1SSE2,
		Leaf7EBX: cpuidLeaf7AVX2 | cpuidLeaf7AVX512F,
		XCR0:     xcr0AVX512State,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile(AVX-512F): %v", err)
	}
	return profile
}
