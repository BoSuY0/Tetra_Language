package x64

import (
	"encoding/binary"
	"fmt"
	"strings"
)

const IntelCPUIDVendorID = "GenuineIntel"

type IntelISATier string

const (
	IntelISATierX64Baseline IntelISATier = "intel_x64_baseline"
	IntelISATierSSE41       IntelISATier = "intel_sse4_1"
	IntelISATierAVX2        IntelISATier = "intel_avx2"
	IntelISATierAVX512F     IntelISATier = "intel_avx512f"
)

// IntelISATierForTargetFeatureCacheDiscriminator resolves only the four
// canonical persisted Intel codegen variants. It derives an artifact
// requirement; it does not inspect a host or choose its maximum tier.
func IntelISATierForTargetFeatureCacheDiscriminator(
	discriminator string,
) (IntelISATier, error) {
	for _, tier := range []IntelISATier{
		IntelISATierX64Baseline,
		IntelISATierSSE41,
		IntelISATierAVX2,
		IntelISATierAVX512F,
	} {
		candidate, err := IntelTargetFeatureCacheDiscriminatorForISATier(tier)
		if err != nil {
			return "", err
		}
		if discriminator == candidate {
			return tier, nil
		}
	}
	return "", fmt.Errorf(
		"Intel codegen variant %q is not a canonical supported ISA tier",
		discriminator,
	)
}

// IntelTargetFeatureCacheDiscriminatorForISATier derives the persisted wire
// identity through the same sealed target-feature path used by codegen.
func IntelTargetFeatureCacheDiscriminatorForISATier(
	tier IntelISATier,
) (string, error) {
	features, err := intelTierTargetFeatures(tier)
	if err != nil {
		return "", err
	}
	return (CodegenOptions{
		RegisterWidthBits: 64,
		TargetFeatures:    features,
	}).TargetFeatureCacheDiscriminator()
}

const (
	cpuidLeaf1SSE2    uint32 = 1 << 26
	cpuidLeaf1SSE41   uint32 = 1 << 19
	cpuidLeaf1XSAVE   uint32 = 1 << 26
	cpuidLeaf1OSXSAVE uint32 = 1 << 27
	cpuidLeaf1AVX     uint32 = 1 << 28
	cpuidLeaf7AVX2    uint32 = 1 << 5
	cpuidLeaf7AVX512F uint32 = 1 << 16
	xcr0X87State      uint64 = 1 << 0
	xcr0XMMState      uint64 = 1 << 1
	xcr0YMMState      uint64 = 1 << 2
	xcr0OpmaskState   uint64 = 1 << 5
	xcr0ZMMHi256State uint64 = 1 << 6
	xcr0Hi16ZMMState  uint64 = 1 << 7
	xcr0AVXState      uint64 = xcr0X87State | xcr0XMMState | xcr0YMMState
	xcr0AVX512State   uint64 = xcr0AVXState |
		xcr0OpmaskState | xcr0ZMMHi256State | xcr0Hi16ZMMState
	xcr0AVX512OnlyState uint64 = xcr0OpmaskState |
		xcr0ZMMHi256State | xcr0Hi16ZMMState
)

// IntelCPUIDSnapshot is the deterministic input boundary for Intel target
// detection. Host probing and target-feature policy stay separate so callers
// can validate captured evidence without reading the current machine again.
type IntelCPUIDSnapshot struct {
	VendorID     string `json:"vendor_id"`
	MaxBasicLeaf uint32 `json:"max_basic_leaf"`
	Leaf1EAX     uint32 `json:"leaf_1_eax"`
	Leaf1ECX     uint32 `json:"leaf_1_ecx"`
	Leaf1EDX     uint32 `json:"leaf_1_edx"`
	Leaf7EBX     uint32 `json:"leaf_7_ebx"`
	XCR0         uint64 `json:"xcr0"`
}

// IntelTargetProfile records the Intel identity and the features that are
// safe for generated code on the captured host. AVX2 and AVX-512F are usable
// only when the processor and operating system preserve their vector state.
type IntelTargetProfile struct {
	VendorID           string         `json:"vendor_id"`
	Family             uint32         `json:"family"`
	Model              uint32         `json:"model"`
	Stepping           uint32         `json:"stepping"`
	MaxBasicLeaf       uint32         `json:"max_basic_leaf"`
	AVXStateEnabled    bool           `json:"avx_state_enabled"`
	HardwareHasAVX2    bool           `json:"hardware_has_avx2"`
	AVX512StateEnabled bool           `json:"avx512_state_enabled"`
	HardwareHasAVX512F bool           `json:"hardware_has_avx512f"`
	ISATier            IntelISATier   `json:"isa_tier"`
	TargetFeatures     TargetFeatures `json:"target_features"`
	profileProof       string
}

// ResolveIntelTargetProfile converts captured CPUID state into a guarded
// Intel target profile. It rejects all non-Intel vendors and incomplete x64
// baselines instead of silently selecting machine-specific code.
func ResolveIntelTargetProfile(snapshot IntelCPUIDSnapshot) (IntelTargetProfile, error) {
	if snapshot.VendorID != IntelCPUIDVendorID {
		return IntelTargetProfile{}, fmt.Errorf(
			"intel target detection: unsupported CPU vendor %q",
			snapshot.VendorID,
		)
	}
	if snapshot.MaxBasicLeaf < 1 {
		return IntelTargetProfile{}, fmt.Errorf(
			"intel target detection: CPUID leaf 1 is unavailable",
		)
	}
	if snapshot.Leaf1EDX&cpuidLeaf1SSE2 == 0 {
		return IntelTargetProfile{}, fmt.Errorf(
			"intel target detection: portable x64 baseline feature sse2 is unavailable",
		)
	}
	if err := validateIntelCPUIDSnapshotConsistency(snapshot); err != nil {
		return IntelTargetProfile{}, err
	}

	family, model, stepping := decodeIntelSignature(snapshot.Leaf1EAX)
	features := []TargetFeature{TargetFeatureSSE2}
	if snapshot.Leaf1ECX&cpuidLeaf1SSE41 != 0 {
		features = append(features, TargetFeatureSSE41)
	}
	hardwareHasAVX2 := snapshot.MaxBasicLeaf >= 7 &&
		snapshot.Leaf7EBX&cpuidLeaf7AVX2 != 0
	avxStateEnabled := snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1AVX != 0 &&
		snapshot.XCR0&xcr0AVXState == xcr0AVXState
	if hardwareHasAVX2 && avxStateEnabled && snapshot.Leaf1ECX&cpuidLeaf1SSE41 != 0 {
		features = append(features, TargetFeatureAVX2)
	}
	hardwareHasAVX512F := snapshot.MaxBasicLeaf >= 7 &&
		snapshot.Leaf7EBX&cpuidLeaf7AVX512F != 0
	avx512StateEnabled := avxStateEnabled &&
		snapshot.XCR0&xcr0AVX512State == xcr0AVX512State
	if hardwareHasAVX512F && avx512StateEnabled &&
		hardwareHasAVX2 && snapshot.Leaf1ECX&cpuidLeaf1SSE41 != 0 {
		features = append(features, TargetFeatureAVX512F)
	}

	resolved, err := validatedIntelTargetFeatures(features)
	if err != nil {
		return IntelTargetProfile{}, err
	}
	profile := IntelTargetProfile{
		VendorID:           snapshot.VendorID,
		Family:             family,
		Model:              model,
		Stepping:           stepping,
		MaxBasicLeaf:       snapshot.MaxBasicLeaf,
		AVXStateEnabled:    avxStateEnabled,
		HardwareHasAVX2:    hardwareHasAVX2,
		AVX512StateEnabled: avx512StateEnabled,
		HardwareHasAVX512F: hardwareHasAVX512F,
		ISATier:            intelISATier(resolved),
		TargetFeatures:     resolved,
	}
	profile.profileProof = intelTargetProfileProof(profile)
	return profile, nil
}

func validateIntelCPUIDSnapshotConsistency(snapshot IntelCPUIDSnapshot) error {
	if snapshot.MaxBasicLeaf < 7 && snapshot.Leaf7EBX != 0 {
		return fmt.Errorf(
			"intel target detection: CPUID leaf 7 evidence is present but the leaf is unavailable",
		)
	}
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE == 0 && snapshot.XCR0 != 0 {
		return fmt.Errorf(
			"intel target detection: XCR0 evidence is present without OSXSAVE",
		)
	}
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1XSAVE == 0 {
		return fmt.Errorf(
			"intel target detection: OSXSAVE evidence is present without XSAVE",
		)
	}
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0 &&
		snapshot.XCR0&xcr0X87State == 0 {
		return fmt.Errorf(
			"intel target detection: OSXSAVE evidence is present without mandatory x87 XCR0 state",
		)
	}
	if snapshot.Leaf1ECX&cpuidLeaf1AVX != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1XSAVE == 0 {
		return fmt.Errorf(
			"intel target detection: AVX evidence is present without XSAVE",
		)
	}
	if snapshot.Leaf7EBX&cpuidLeaf7AVX2 != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1AVX == 0 {
		return fmt.Errorf(
			"intel target detection: AVX2 evidence is present without AVX",
		)
	}
	if snapshot.Leaf7EBX&cpuidLeaf7AVX512F != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1AVX == 0 {
		return fmt.Errorf(
			"intel target detection: AVX-512F evidence is present without AVX",
		)
	}
	if snapshot.XCR0&xcr0YMMState != 0 && snapshot.XCR0&xcr0XMMState == 0 {
		return fmt.Errorf(
			"intel target detection: XCR0 enables YMM state without XMM state",
		)
	}
	if snapshot.XCR0&xcr0YMMState != 0 && snapshot.Leaf1ECX&cpuidLeaf1AVX == 0 {
		return fmt.Errorf(
			"intel target detection: XCR0 enables YMM state without AVX evidence",
		)
	}
	avx512State := snapshot.XCR0 & xcr0AVX512OnlyState
	if avx512State != 0 && avx512State != xcr0AVX512OnlyState {
		return fmt.Errorf(
			"intel target detection: XCR0 has incomplete AVX-512 state",
		)
	}
	if avx512State != 0 &&
		snapshot.XCR0&(xcr0XMMState|xcr0YMMState) != xcr0XMMState|xcr0YMMState {
		return fmt.Errorf(
			"intel target detection: XCR0 enables AVX-512 state without XMM and YMM state",
		)
	}
	if avx512State != 0 && snapshot.Leaf7EBX&cpuidLeaf7AVX512F == 0 {
		return fmt.Errorf(
			"intel target detection: XCR0 enables AVX-512 state without AVX-512F evidence",
		)
	}
	return nil
}

// DetectHostIntelTargetProfile captures the current amd64 host and resolves it
// through the same deterministic policy used for stored CPUID evidence.
func DetectHostIntelTargetProfile() (IntelTargetProfile, error) {
	evidence, err := CaptureHostIntelTargetEvidence()
	if err != nil {
		return IntelTargetProfile{}, err
	}
	return evidence.Profile()
}

// CodegenTargetFeatures returns a copy that can be passed to CodegenOptions.
func (p IntelTargetProfile) CodegenTargetFeatures() TargetFeatures {
	return TargetFeatures{
		Source:          p.TargetFeatures.Source,
		Features:        append([]TargetFeature(nil), p.TargetFeatures.Features...),
		intelCPUIDProof: p.TargetFeatures.intelCPUIDProof,
	}
}

// ValidatedCopy verifies the full-profile proof and returns a deep copy whose
// target-feature slice does not alias the caller's profile.
func (p IntelTargetProfile) ValidatedCopy() (IntelTargetProfile, error) {
	if _, err := p.SupportsISATier(p.ISATier); err != nil {
		return IntelTargetProfile{}, err
	}
	cloned := p
	cloned.TargetFeatures = p.CodegenTargetFeatures()
	return cloned, nil
}

// SupportsISATier reports whether this validated profile meets an internal
// Intel code-generation tier. It rejects unknown tiers instead of falling
// back to a weaker or stronger machine contract.
func (p IntelTargetProfile) SupportsISATier(tier IntelISATier) (bool, error) {
	if p.profileProof == "" || p.profileProof != intelTargetProfileProof(p) {
		return false, fmt.Errorf(
			"intel target profile: full-profile proof does not match identity and feature evidence",
		)
	}
	resolvedFeatures, err := ResolveTargetFeatures(64, p.TargetFeatures)
	if err != nil || resolvedFeatures.Source != TargetFeatureSourceIntelCPUID {
		return false, fmt.Errorf("intel target profile: ISA tier requires validated CPUID evidence")
	}
	if resolved := intelISATier(resolvedFeatures); p.ISATier != resolved {
		return false, fmt.Errorf(
			"intel target profile: ISA tier %q does not match resolved tier %q",
			p.ISATier,
			resolved,
		)
	}
	covered, err := intelISATierCovers(p.ISATier, tier)
	if err != nil {
		return false, fmt.Errorf("intel target profile: %w", err)
	}
	return covered, nil
}

func intelISATierCovers(actual, required IntelISATier) (bool, error) {
	actualRank, actualKnown := intelISATierRank(actual)
	if !actualKnown {
		return false, fmt.Errorf("unknown resolved ISA tier %q", actual)
	}
	requiredRank, requiredKnown := intelISATierRank(required)
	if !requiredKnown {
		return false, fmt.Errorf("unknown requested ISA tier %q", required)
	}
	return actualRank >= requiredRank, nil
}

func intelISATierRank(tier IntelISATier) (int, bool) {
	switch tier {
	case IntelISATierX64Baseline:
		return 0, true
	case IntelISATierSSE41:
		return 1, true
	case IntelISATierAVX2:
		return 2, true
	case IntelISATierAVX512F:
		return 3, true
	default:
		return 0, false
	}
}

func intelTargetProfileProof(profile IntelTargetProfile) string {
	return fmt.Sprintf(
		("intel-target-profile-v2|%s|%d|%d|%d|%d|%t|%t|%t|%t|%s|%s|%s|%s"),
		profile.VendorID,
		profile.Family,
		profile.Model,
		profile.Stepping,
		profile.MaxBasicLeaf,
		profile.AVXStateEnabled,
		profile.HardwareHasAVX2,
		profile.AVX512StateEnabled,
		profile.HardwareHasAVX512F,
		profile.ISATier,
		profile.TargetFeatures.Source,
		strings.Join(profile.TargetFeatures.FeatureNames(), ","),
		profile.TargetFeatures.intelCPUIDProof,
	)
}

// SupportsIntelCodegenOptions reports whether this validated host profile can
// execute machine code produced for a sealed Intel target-feature policy.
func (p IntelTargetProfile) SupportsIntelCodegenOptions(
	opt CodegenOptions,
) (bool, error) {
	required, err := opt.EffectiveTargetFeatures()
	if err != nil {
		return false, err
	}
	if required.Source != TargetFeatureSourceIntelCPUID {
		return false, fmt.Errorf(
			"intel target profile: codegen options require validated Intel CPUID policy",
		)
	}
	return p.SupportsISATier(intelISATier(required))
}

func intelISATier(features TargetFeatures) IntelISATier {
	if features.Has(TargetFeatureAVX512F) {
		return IntelISATierAVX512F
	}
	if features.Has(TargetFeatureAVX2) {
		return IntelISATierAVX2
	}
	if features.Has(TargetFeatureSSE41) {
		return IntelISATierSSE41
	}
	return IntelISATierX64Baseline
}

func decodeIntelSignature(signature uint32) (family, model, stepping uint32) {
	stepping = signature & 0x0f
	model = (signature >> 4) & 0x0f
	baseFamily := (signature >> 8) & 0x0f
	family = baseFamily
	extendedModel := (signature >> 16) & 0x0f
	extendedFamily := (signature >> 20) & 0xff
	if baseFamily == 0x0f {
		family += extendedFamily
	}
	if baseFamily == 0x06 || baseFamily == 0x0f {
		model += extendedModel << 4
	}
	return family, model, stepping
}

func cpuidVendorID(ebx, edx, ecx uint32) string {
	raw := make([]byte, 12)
	binary.LittleEndian.PutUint32(raw[0:4], ebx)
	binary.LittleEndian.PutUint32(raw[4:8], edx)
	binary.LittleEndian.PutUint32(raw[8:12], ecx)
	return string(raw)
}
