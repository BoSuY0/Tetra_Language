package x64

import (
	"strings"
	"testing"
)

func TestResolveIntelTargetProfileDerivesIdentityAndUsableFeatures(t *testing.T) {
	profile, err := ResolveIntelTargetProfile(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     cpuidLeaf1SSE41 | cpuidLeaf1XSAVE | cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX:     cpuidLeaf1SSE2,
		Leaf7EBX:     cpuidLeaf7AVX2,
		XCR0:         xcr0AVXState,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	if profile.VendorID != IntelCPUIDVendorID ||
		profile.Family != 6 || profile.Model != 158 || profile.Stepping != 10 {
		t.Fatalf("Intel identity = %#v, want family 6 model 158 stepping 10", profile)
	}
	if profile.TargetFeatures.Source != TargetFeatureSourceIntelCPUID {
		t.Fatalf("target feature source = %q, want intel_cpuid", profile.TargetFeatures.Source)
	}
	if got := strings.Join(profile.TargetFeatures.FeatureNames(), ","); got != "avx2,sse2,sse4.1" {
		t.Fatalf("Intel target features = %q, want avx2,sse2,sse4.1", got)
	}
	if !profile.HardwareHasAVX2 || !profile.AVXStateEnabled {
		t.Fatalf("AVX2 evidence = %#v, want hardware and OS state", profile)
	}
	if profile.ISATier != IntelISATierAVX2 {
		t.Fatalf("Intel ISA tier = %q, want intel_avx2", profile.ISATier)
	}
	for _, tier := range []IntelISATier{
		IntelISATierX64Baseline,
		IntelISATierSSE41,
		IntelISATierAVX2,
	} {
		if supported, err := profile.SupportsISATier(tier); err != nil || !supported {
			t.Fatalf("SupportsISATier(%q) = %v, %v; want true, nil", tier, supported, err)
		}
	}
	if _, err := profile.SupportsISATier("future_intel_tier"); err == nil {
		t.Fatalf("SupportsISATier accepted an unknown tier")
	}
	forged := IntelTargetProfile{
		VendorID: IntelCPUIDVendorID,
		ISATier:  IntelISATierAVX2,
		TargetFeatures: TargetFeatures{
			Source:   TargetFeatureSourceIntelCPUID,
			Features: []TargetFeature{TargetFeatureSSE2, TargetFeatureAVX2},
		},
	}
	if _, err := forged.SupportsISATier(IntelISATierAVX2); err == nil {
		t.Fatalf("SupportsISATier accepted a forged Intel target profile")
	}

	requested := profile.CodegenTargetFeatures()
	originalFirst := profile.TargetFeatures.Features[0]
	requested.Features[0] = TargetFeature("mutated")
	if profile.TargetFeatures.Features[0] != originalFirst {
		t.Fatalf("CodegenTargetFeatures returned an aliased feature slice")
	}
	resolved, err := (CodegenOptions{
		RegisterWidthBits: 64,
		TargetFeatures:    profile.CodegenTargetFeatures(),
	}).EffectiveTargetFeatures()
	if err != nil {
		t.Fatalf("EffectiveTargetFeatures(Intel CPUID): %v", err)
	}
	if resolved.Source != TargetFeatureSourceIntelCPUID {
		t.Fatalf("resolved source = %q, want intel_cpuid", resolved.Source)
	}

	tampered := profile.CodegenTargetFeatures()
	tampered.Features = []TargetFeature{TargetFeatureSSE2, TargetFeatureSSE41}
	if _, err := (CodegenOptions{
		RegisterWidthBits: 64,
		TargetFeatures:    tampered,
	}).EffectiveTargetFeatures(); err == nil ||
		!strings.Contains(err.Error(), "validated Intel profile") {
		t.Fatalf("tampered Intel target feature error = %v", err)
	}
}

func TestIntelISATierForTargetFeatureCacheDiscriminatorIsStrict(t *testing.T) {
	for _, tc := range []struct {
		variant string
		want    IntelISATier
	}{
		{
			variant: "x64-target-features-v1|intel_cpuid|sse2",
			want:    IntelISATierX64Baseline,
		},
		{
			variant: "x64-target-features-v1|intel_cpuid|sse2,sse4.1",
			want:    IntelISATierSSE41,
		},
		{
			variant: "x64-target-features-v1|intel_cpuid|avx2,sse2,sse4.1",
			want:    IntelISATierAVX2,
		},
		{
			variant: "x64-target-features-v1|intel_cpuid|avx2,avx512f,sse2,sse4.1",
			want:    IntelISATierAVX512F,
		},
	} {
		got, err := IntelISATierForTargetFeatureCacheDiscriminator(tc.variant)
		if err != nil || got != tc.want {
			t.Fatalf("Intel tier for %q = %q, %v; want %q", tc.variant, got, err, tc.want)
		}
		roundTrip, err := IntelTargetFeatureCacheDiscriminatorForISATier(tc.want)
		if err != nil || roundTrip != tc.variant {
			t.Fatalf("Intel variant for %q = %q, %v; want %q", tc.want, roundTrip, err, tc.variant)
		}
	}
	if _, err := IntelTargetFeatureCacheDiscriminatorForISATier("future"); err == nil {
		t.Fatal("Intel variant resolver accepted an unknown tier")
	}
	for _, variant := range []string{
		"",
		" x64-target-features-v1|intel_cpuid|sse2",
		"x64-target-features-v1|portable_baseline|sse2",
		"x64-target-features-v1|explicit|avx2,sse2,sse4.1",
		"x64-target-features-v1|intel_cpuid|sse4.1,sse2",
		"x64-target-features-v1|intel_cpuid|avx2,sse2",
		"x64-target-features-v1|intel_cpuid|avx512f,sse2,sse4.1",
		"x64-target-features-v2|intel_cpuid|sse2",
	} {
		if _, err := IntelISATierForTargetFeatureCacheDiscriminator(variant); err == nil {
			t.Fatalf("Intel tier resolver accepted %q", variant)
		}
	}
}

func TestResolveIntelTargetProfileDerivesAVX512FWithFullOSState(t *testing.T) {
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
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	if !profile.HardwareHasAVX2 || !profile.AVXStateEnabled ||
		!profile.HardwareHasAVX512F || !profile.AVX512StateEnabled {
		t.Fatalf("AVX-512F evidence = %#v, want hardware and full OS state", profile)
	}
	got := strings.Join(profile.TargetFeatures.FeatureNames(), ",")
	if got != "avx2,avx512f,sse2,sse4.1" {
		t.Fatalf("Intel AVX-512F target features = %q", got)
	}
	if profile.ISATier != IntelISATierAVX512F {
		t.Fatalf("Intel ISA tier = %q, want intel_avx512f", profile.ISATier)
	}
	for _, tier := range []IntelISATier{
		IntelISATierX64Baseline,
		IntelISATierSSE41,
		IntelISATierAVX2,
		IntelISATierAVX512F,
	} {
		if supported, err := profile.SupportsISATier(tier); err != nil || !supported {
			t.Fatalf("SupportsISATier(%q) = %v, %v", tier, supported, err)
		}
	}
}

func TestResolveIntelTargetProfileWithholdsAVX512FWithoutFullContract(t *testing.T) {
	base := IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806f8,
		Leaf1ECX: cpuidLeaf1SSE41 | cpuidLeaf1XSAVE |
			cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX: cpuidLeaf1SSE2,
		Leaf7EBX: cpuidLeaf7AVX2 | cpuidLeaf7AVX512F,
		XCR0:     xcr0AVXState,
	}
	for _, tc := range []struct {
		name   string
		mutate func(*IntelCPUIDSnapshot)
		want   IntelISATier
	}{
		{
			name:   "OS exposes only XMM and YMM state",
			mutate: func(*IntelCPUIDSnapshot) {},
			want:   IntelISATierAVX2,
		},
		{
			name: "AVX2 hardware evidence is absent",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf7EBX &^= cpuidLeaf7AVX2
				snapshot.XCR0 = xcr0AVX512State
			},
			want: IntelISATierSSE41,
		},
		{
			name: "SSE4.1 tier evidence is absent",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf1ECX &^= cpuidLeaf1SSE41
				snapshot.XCR0 = xcr0AVX512State
			},
			want: IntelISATierX64Baseline,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := base
			tc.mutate(&snapshot)
			profile, err := ResolveIntelTargetProfile(snapshot)
			if err != nil {
				t.Fatalf("ResolveIntelTargetProfile: %v", err)
			}
			if !profile.HardwareHasAVX512F || profile.TargetFeatures.Has(TargetFeatureAVX512F) {
				t.Fatalf("unsafe AVX-512F feature exposure = %#v", profile)
			}
			if profile.ISATier != tc.want {
				t.Fatalf("Intel ISA tier = %q, want %q", profile.ISATier, tc.want)
			}
			if supported, err := profile.SupportsISATier(IntelISATierAVX512F); err != nil || supported {
				t.Fatalf("SupportsISATier(intel_avx512f) = %v, %v", supported, err)
			}
		})
	}
}

func TestIntelTargetProfileValidatedCopyIsDeepAndRejectsMutation(t *testing.T) {
	profile := testIntelTargetProfile(t, true)
	copy, err := profile.ValidatedCopy()
	if err != nil {
		t.Fatalf("IntelTargetProfile.ValidatedCopy: %v", err)
	}
	originalFirst := profile.TargetFeatures.Features[0]
	copy.TargetFeatures.Features[0] = TargetFeature("mutated")
	if profile.TargetFeatures.Features[0] != originalFirst {
		t.Fatal("IntelTargetProfile.ValidatedCopy returned an aliased feature slice")
	}
	mutated := profile
	mutated.Model++
	if _, err := mutated.ValidatedCopy(); err == nil ||
		!strings.Contains(err.Error(), "full-profile proof") {
		t.Fatalf("mutated IntelTargetProfile.ValidatedCopy error = %v", err)
	}
}

func TestResolveIntelTargetProfileWithholdsAVX2WithoutOSVectorState(t *testing.T) {
	profile, err := ResolveIntelTargetProfile(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806c1,
		Leaf1ECX:     cpuidLeaf1SSE41 | cpuidLeaf1XSAVE | cpuidLeaf1AVX,
		Leaf1EDX:     cpuidLeaf1SSE2,
		Leaf7EBX:     cpuidLeaf7AVX2,
		XCR0:         0,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	if !profile.HardwareHasAVX2 || profile.AVXStateEnabled {
		t.Fatalf("AVX2 evidence = %#v, want hardware only", profile)
	}
	if profile.TargetFeatures.Has(TargetFeatureAVX2) {
		t.Fatalf("AVX2 must be withheld without OSXSAVE: %#v", profile.TargetFeatures)
	}
	if profile.ISATier != IntelISATierSSE41 {
		t.Fatalf("Intel ISA tier = %q, want intel_sse4_1", profile.ISATier)
	}
	if supported, err := profile.SupportsISATier(IntelISATierAVX2); err != nil || supported {
		t.Fatalf("SupportsISATier(intel_avx2) = %v, %v; want false, nil", supported, err)
	}
}

func TestResolveIntelTargetProfileAllowsOSXSAVEWithOnlyMandatoryX87State(t *testing.T) {
	profile, err := ResolveIntelTargetProfile(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806c1,
		Leaf1ECX: cpuidLeaf1SSE41 | cpuidLeaf1XSAVE |
			cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX: cpuidLeaf1SSE2,
		Leaf7EBX: cpuidLeaf7AVX2,
		XCR0:     xcr0X87State,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	if profile.AVXStateEnabled || profile.TargetFeatures.Has(TargetFeatureAVX2) {
		t.Fatalf("x87-only XCR0 enabled AVX2: %#v", profile)
	}
	if profile.ISATier != IntelISATierSSE41 {
		t.Fatalf("Intel ISA tier = %q, want intel_sse4_1", profile.ISATier)
	}
}

func TestResolveIntelTargetProfileWithholdsAVX2WithoutSSE41TierEvidence(t *testing.T) {
	profile, err := ResolveIntelTargetProfile(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806c1,
		Leaf1ECX:     cpuidLeaf1XSAVE | cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX:     cpuidLeaf1SSE2,
		Leaf7EBX:     cpuidLeaf7AVX2,
		XCR0:         xcr0AVXState,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	if !profile.HardwareHasAVX2 || !profile.AVXStateEnabled {
		t.Fatalf("AVX2 evidence = %#v, want hardware and OS state", profile)
	}
	if profile.TargetFeatures.Has(TargetFeatureAVX2) {
		t.Fatalf("AVX2 must be withheld without SSE4.1 tier evidence: %#v", profile)
	}
	if profile.ISATier != IntelISATierX64Baseline {
		t.Fatalf("Intel ISA tier = %q, want intel_x64_baseline", profile.ISATier)
	}
}

func TestDecodeIntelSignatureUsesBaseFamilyForExtendedFields(t *testing.T) {
	family, model, stepping := decodeIntelSignature(0x00120f34)
	if family != 16 || model != 35 || stepping != 4 {
		t.Fatalf(
			"decoded signature = family %d model %d stepping %d, want 16, 35, 4",
			family,
			model,
			stepping,
		)
	}
}

func TestResolveIntelTargetProfileRejectsUntrustedOrIncompleteSnapshots(t *testing.T) {
	_, err := ResolveTargetFeatures(64, TargetFeatures{
		Source:   TargetFeatureSourceIntelCPUID,
		Features: []TargetFeature{TargetFeatureSSE2},
	})
	if err == nil || !strings.Contains(err.Error(), "validated Intel profile") {
		t.Fatalf("forged intel_cpuid source error = %v", err)
	}

	tests := []struct {
		name     string
		snapshot IntelCPUIDSnapshot
		want     string
	}{
		{
			name: "non Intel vendor",
			snapshot: IntelCPUIDSnapshot{
				VendorID:     "OtherVendor",
				MaxBasicLeaf: 7,
				Leaf1EDX:     cpuidLeaf1SSE2,
			},
			want: "unsupported CPU vendor",
		},
		{
			name: "missing leaf 1",
			snapshot: IntelCPUIDSnapshot{
				VendorID: IntelCPUIDVendorID,
			},
			want: "leaf 1 is unavailable",
		},
		{
			name: "missing x64 baseline",
			snapshot: IntelCPUIDSnapshot{
				VendorID:     IntelCPUIDVendorID,
				MaxBasicLeaf: 1,
			},
			want: "baseline feature sse2 is unavailable",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveIntelTargetProfile(tc.snapshot)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ResolveIntelTargetProfile error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveIntelTargetProfileRejectsInconsistentCPUIDEvidence(t *testing.T) {
	valid := IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX: cpuidLeaf1SSE41 | cpuidLeaf1XSAVE |
			cpuidLeaf1OSXSAVE | cpuidLeaf1AVX,
		Leaf1EDX: cpuidLeaf1SSE2,
		Leaf7EBX: cpuidLeaf7AVX2 | cpuidLeaf7AVX512F,
		XCR0:     xcr0AVX512State,
	}
	for _, tc := range []struct {
		name   string
		mutate func(*IntelCPUIDSnapshot)
		want   string
	}{
		{
			name: "leaf 7 below maximum leaf",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.MaxBasicLeaf = 1
			},
			want: "leaf 7 evidence is present but the leaf is unavailable",
		},
		{
			name: "XCR0 without OSXSAVE",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf1ECX &^= cpuidLeaf1OSXSAVE
			},
			want: "XCR0 evidence is present without OSXSAVE",
		},
		{
			name: "OSXSAVE without XSAVE",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf1ECX &^= cpuidLeaf1XSAVE
			},
			want: "OSXSAVE evidence is present without XSAVE",
		},
		{
			name: "OSXSAVE without mandatory x87 state",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.XCR0 &^= xcr0X87State
			},
			want: "OSXSAVE evidence is present without mandatory x87 XCR0 state",
		},
		{
			name: "AVX without XSAVE",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf1ECX &^= cpuidLeaf1XSAVE | cpuidLeaf1OSXSAVE
				snapshot.XCR0 = 0
			},
			want: "AVX evidence is present without XSAVE",
		},
		{
			name: "AVX2 without AVX",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf1ECX &^= cpuidLeaf1AVX
			},
			want: "AVX2 evidence is present without AVX",
		},
		{
			name: "AVX-512F without AVX",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf1ECX &^= cpuidLeaf1AVX
				snapshot.Leaf7EBX &^= cpuidLeaf7AVX2
			},
			want: "AVX-512F evidence is present without AVX",
		},
		{
			name: "YMM without XMM",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.XCR0 = xcr0X87State | xcr0YMMState
			},
			want: "XCR0 enables YMM state without XMM state",
		},
		{
			name: "YMM without AVX",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf1ECX &^= cpuidLeaf1AVX
				snapshot.Leaf7EBX &^= cpuidLeaf7AVX2 | cpuidLeaf7AVX512F
			},
			want: "XCR0 enables YMM state without AVX evidence",
		},
		{
			name: "incomplete AVX-512 state",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.XCR0 = xcr0AVXState | xcr0OpmaskState
			},
			want: "incomplete AVX-512 state",
		},
		{
			name: "AVX-512 state without XMM and YMM",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.XCR0 = xcr0X87State | xcr0AVX512OnlyState
			},
			want: "AVX-512 state without XMM and YMM state",
		},
		{
			name: "AVX-512 state without AVX-512F",
			mutate: func(snapshot *IntelCPUIDSnapshot) {
				snapshot.Leaf7EBX &^= cpuidLeaf7AVX512F
			},
			want: "AVX-512 state without AVX-512F evidence",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := valid
			tc.mutate(&snapshot)
			_, err := ResolveIntelTargetProfile(snapshot)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ResolveIntelTargetProfile error = %v, want %q", err, tc.want)
			}
		})
	}
}
