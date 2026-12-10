package x64

import (
	"strings"
	"testing"
)

func TestEmittedISARequirementCanonicalParsingAndTierMapping(t *testing.T) {
	for _, tc := range []struct {
		requirement EmittedISARequirement
		tier        IntelISATier
	}{
		{EmittedISARequirementPortable, IntelISATierX64Baseline},
		{EmittedISARequirementIntelSSE41, IntelISATierSSE41},
		{EmittedISARequirementIntelAVX2, IntelISATierAVX2},
		{EmittedISARequirementIntelAVX512F, IntelISATierAVX512F},
	} {
		parsed, err := ParseEmittedISARequirement(tc.requirement.String())
		if err != nil || parsed != tc.requirement {
			t.Fatalf(
				"ParseEmittedISARequirement(%q) = %v, %v",
				tc.requirement,
				parsed,
				err,
			)
		}
		tier, err := parsed.IntelISATier()
		if err != nil || tier != tc.tier {
			t.Fatalf("requirement %q tier = %q, %v", parsed, tier, err)
		}
		covered, err := EmittedISARequirementIntelAVX512F.Covers(parsed)
		if err != nil || !covered {
			t.Fatalf("AVX-512F does not cover requirement %q: %v", parsed, err)
		}
	}

	for _, value := range []string{"", "opaque", " intel_avx2", "future"} {
		if _, err := ParseEmittedISARequirement(value); err == nil {
			t.Fatalf("ParseEmittedISARequirement(%q) succeeded", value)
		}
	}
	if _, err := EmittedISARequirement(255).IntelISATier(); err == nil {
		t.Fatal("unknown typed emitted ISA requirement mapped to an Intel tier")
	}
	if covered, err := EmittedISARequirementIntelAVX2.Covers(
		EmittedISARequirementIntelAVX512F,
	); err != nil || covered {
		t.Fatalf("AVX2 covers AVX-512F = %t, %v", covered, err)
	}
}

func TestEmitterISARequirementLedgerIsMonotonic(t *testing.T) {
	e := &Emitter{}
	if got := e.EmittedISARequirement(); got != EmittedISARequirementPortable {
		t.Fatalf("initial emitted ISA requirement = %s, want portable", got)
	}

	e.VmovdquYmm0FromR9Rcx()
	if got := e.EmittedISARequirement(); got != EmittedISARequirementIntelAVX2 {
		t.Fatalf("AVX2 emitted ISA requirement = %s, want intel_avx2", got)
	}

	e.PxorXmm0Xmm0()
	if got := e.EmittedISARequirement(); got != EmittedISARequirementIntelAVX2 {
		t.Fatalf("baseline emission lowered ISA requirement to %s", got)
	}

	e.Vmovdqu32Zmm0FromR9Rcx()
	if got := e.EmittedISARequirement(); got != EmittedISARequirementIntelAVX512F {
		t.Fatalf("AVX-512F emitted ISA requirement = %s, want intel_avx512f", got)
	}

	e.Vzeroupper()
	if got := e.EmittedISARequirement(); got != EmittedISARequirementIntelAVX512F {
		t.Fatalf("AVX2 emission lowered AVX-512F requirement to %s", got)
	}
}

func TestEmitterISARequirementRequiresSealedIntelAuthority(t *testing.T) {
	sse41Emitter := &Emitter{}
	sse41Emitter.SSE41PackedI32Mullo(0, 0, 1)
	avx2Emitter := &Emitter{}
	avx2Emitter.VmovdquYmm0FromR9Rcx()
	avx512Emitter := &Emitter{}
	avx512Emitter.Vmovdqu32Zmm0FromR9Rcx()

	explicit := CodegenOptions{TargetFeatures: TargetFeatures{
		Source: TargetFeatureSourceExplicit,
		Features: []TargetFeature{
			TargetFeatureSSE2,
			TargetFeatureSSE41,
			TargetFeatureAVX2,
			TargetFeatureAVX512F,
		},
	}}
	for name, tc := range map[string]struct {
		emitter *Emitter
		opt     CodegenOptions
	}{
		"sse41 portable":  {emitter: sse41Emitter, opt: CodegenOptions{}},
		"sse41 explicit":  {emitter: sse41Emitter, opt: explicit},
		"avx2 portable":   {emitter: avx2Emitter, opt: CodegenOptions{}},
		"avx512 portable": {emitter: avx512Emitter, opt: CodegenOptions{}},
		"avx2 explicit":   {emitter: avx2Emitter, opt: explicit},
		"avx512 explicit": {emitter: avx512Emitter, opt: explicit},
	} {
		t.Run(name, func(t *testing.T) {
			err := tc.emitter.ValidateEmittedISARequirement(tc.opt)
			if err == nil || !strings.Contains(err.Error(), "exceed sealed target features") {
				t.Fatalf("ValidateEmittedISARequirement error = %v", err)
			}
		})
	}

	sse41Opt := intelCodegenOptionsForEmitterTest(t, IntelISATierSSE41)
	if err := sse41Emitter.ValidateEmittedISARequirement(sse41Opt); err != nil {
		t.Fatalf("sealed SSE4.1 requirement: %v", err)
	}
	avx2Opt := intelCodegenOptionsForEmitterTest(t, IntelISATierAVX2)
	if err := avx2Emitter.ValidateEmittedISARequirement(avx2Opt); err != nil {
		t.Fatalf("sealed AVX2 requirement: %v", err)
	}
	if err := avx512Emitter.ValidateEmittedISARequirement(avx2Opt); err == nil {
		t.Fatalf("AVX2 authority accepted AVX-512F emission")
	}

	avx512Opt := intelCodegenOptionsForEmitterTest(t, IntelISATierAVX512F)
	if err := avx2Emitter.ValidateEmittedISARequirement(avx512Opt); err != nil {
		t.Fatalf("sealed AVX-512F authority rejected AVX2 requirement: %v", err)
	}
	if err := avx512Emitter.ValidateEmittedISARequirement(avx512Opt); err != nil {
		t.Fatalf("sealed AVX-512F requirement: %v", err)
	}
}

func intelCodegenOptionsForEmitterTest(t *testing.T, tier IntelISATier) CodegenOptions {
	t.Helper()
	profile, err := ResolveIntelTargetProfile(IntelCPUIDSnapshot{
		VendorID:     IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000806f8,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1<<5 | 1<<16,
		XCR0:         1<<0 | 1<<1 | 1<<2 | 1<<5 | 1<<6 | 1<<7,
	})
	if err != nil {
		t.Fatalf("ResolveIntelTargetProfile: %v", err)
	}
	policy, err := NewIntelCodegenPolicy(profile, tier)
	if err != nil {
		t.Fatalf("NewIntelCodegenPolicy(%s): %v", tier, err)
	}
	opt, err := policy.Apply(CodegenOptions{})
	if err != nil {
		t.Fatalf("IntelCodegenPolicy.Apply(%s): %v", tier, err)
	}
	return opt
}
