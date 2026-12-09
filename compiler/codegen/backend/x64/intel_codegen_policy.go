package x64

import "fmt"

// IntelCodegenPolicy binds a validated Intel host profile to one explicit ISA
// tier. It does not select a tier from public build options or from the host
// implicitly.
type IntelCodegenPolicy struct {
	profile IntelTargetProfile
	tier    IntelISATier
}

// NewIntelCodegenPolicy rejects a tier that the validated Intel profile cannot
// execute. A caller can request a tier below the host maximum for reproducible
// output.
func NewIntelCodegenPolicy(
	profile IntelTargetProfile,
	tier IntelISATier,
) (IntelCodegenPolicy, error) {
	sealedProfile, err := profile.ValidatedCopy()
	if err != nil {
		return IntelCodegenPolicy{}, err
	}
	supported, err := sealedProfile.SupportsISATier(tier)
	if err != nil {
		return IntelCodegenPolicy{}, err
	}
	if !supported {
		return IntelCodegenPolicy{}, fmt.Errorf(
			"intel codegen policy: requested ISA tier %q exceeds host tier %q",
			tier,
			sealedProfile.ISATier,
		)
	}
	return IntelCodegenPolicy{profile: sealedProfile, tier: tier}, nil
}

func (p IntelCodegenPolicy) ISATier() IntelISATier {
	return p.tier
}

// Apply sets the guarded Intel target features on an x64 code-generation
// option value. Existing feature input is rejected instead of overwritten.
func (p IntelCodegenPolicy) Apply(opt CodegenOptions) (CodegenOptions, error) {
	validated, err := NewIntelCodegenPolicy(p.profile, p.tier)
	if err != nil {
		return CodegenOptions{}, err
	}
	if opt.EffectiveRegisterWidthBits() != 64 {
		return CodegenOptions{}, fmt.Errorf(
			"intel codegen policy: register width must be 64 bits, got %d",
			opt.EffectiveRegisterWidthBits(),
		)
	}
	if opt.TargetFeatures.Source != "" || len(opt.TargetFeatures.Features) != 0 {
		return CodegenOptions{}, fmt.Errorf(
			"intel codegen policy: target features are already configured",
		)
	}
	features, err := intelTierTargetFeatures(validated.tier)
	if err != nil {
		return CodegenOptions{}, err
	}
	opt.TargetFeatures = features
	return opt, nil
}

func intelTierTargetFeatures(tier IntelISATier) (TargetFeatures, error) {
	features := []TargetFeature{TargetFeatureSSE2}
	switch tier {
	case IntelISATierX64Baseline:
	case IntelISATierSSE41:
		features = append(features, TargetFeatureSSE41)
	case IntelISATierAVX2:
		features = append(features, TargetFeatureSSE41, TargetFeatureAVX2)
	case IntelISATierAVX512F:
		features = append(
			features,
			TargetFeatureSSE41,
			TargetFeatureAVX2,
			TargetFeatureAVX512F,
		)
	default:
		return TargetFeatures{}, fmt.Errorf(
			"intel codegen policy: unknown ISA tier %q",
			tier,
		)
	}
	return validatedIntelTargetFeatures(features)
}
