package x64

import "fmt"

// EmittedISARequirement is the highest Intel-specific ISA tier used by typed
// emitter methods. The zero value covers portable baseline emission.
type EmittedISARequirement uint8

const (
	EmittedISARequirementPortable EmittedISARequirement = iota
	EmittedISARequirementIntelSSE41
	EmittedISARequirementIntelAVX2
	EmittedISARequirementIntelAVX512F
)

const (
	emittedISARequirementPortableName     = "portable"
	emittedISARequirementIntelSSE41Name   = "intel_sse4_1"
	emittedISARequirementIntelAVX2Name    = "intel_avx2"
	emittedISARequirementIntelAVX512FName = "intel_avx512f"
)

func (r EmittedISARequirement) String() string {
	switch r {
	case EmittedISARequirementPortable:
		return emittedISARequirementPortableName
	case EmittedISARequirementIntelSSE41:
		return emittedISARequirementIntelSSE41Name
	case EmittedISARequirementIntelAVX2:
		return emittedISARequirementIntelAVX2Name
	case EmittedISARequirementIntelAVX512F:
		return emittedISARequirementIntelAVX512FName
	default:
		return fmt.Sprintf("unknown(%d)", uint8(r))
	}
}

// ParseEmittedISARequirement resolves one exact durable requirement. Empty is
// not an exact requirement; object and artifact boundaries handle it as opaque.
func ParseEmittedISARequirement(value string) (EmittedISARequirement, error) {
	switch value {
	case emittedISARequirementPortableName:
		return EmittedISARequirementPortable, nil
	case emittedISARequirementIntelSSE41Name:
		return EmittedISARequirementIntelSSE41, nil
	case emittedISARequirementIntelAVX2Name:
		return EmittedISARequirementIntelAVX2, nil
	case emittedISARequirementIntelAVX512FName:
		return EmittedISARequirementIntelAVX512F, nil
	default:
		return 0, fmt.Errorf("unsupported emitted ISA requirement %q", value)
	}
}

// IntelISATier maps an exact emitted requirement to the minimum Intel host
// tier that can execute it.
func (r EmittedISARequirement) IntelISATier() (IntelISATier, error) {
	switch r {
	case EmittedISARequirementPortable:
		return IntelISATierX64Baseline, nil
	case EmittedISARequirementIntelSSE41:
		return IntelISATierSSE41, nil
	case EmittedISARequirementIntelAVX2:
		return IntelISATierAVX2, nil
	case EmittedISARequirementIntelAVX512F:
		return IntelISATierAVX512F, nil
	default:
		return "", fmt.Errorf("unknown emitted ISA requirement %d", uint8(r))
	}
}

// Covers reports whether this exact requirement is at least as high as the
// supplied exact requirement in the canonical Intel tier order.
func (r EmittedISARequirement) Covers(
	required EmittedISARequirement,
) (bool, error) {
	actualTier, err := r.IntelISATier()
	if err != nil {
		return false, err
	}
	requiredTier, err := required.IntelISATier()
	if err != nil {
		return false, err
	}
	return intelISATierCovers(actualTier, requiredTier)
}

func (e *Emitter) requireISA(requirement EmittedISARequirement) {
	if e != nil && requirement > e.emittedISARequirement {
		e.emittedISARequirement = requirement
	}
}

func (e *Emitter) emitISA(requirement EmittedISARequirement, code ...byte) {
	e.requireISA(requirement)
	e.Emit(code...)
}

// EmittedISARequirement reports the monotonic requirement recorded by typed
// Intel-specific emitter methods.
func (e *Emitter) EmittedISARequirement() EmittedISARequirement {
	if e == nil {
		return EmittedISARequirementPortable
	}
	return e.emittedISARequirement
}

// ValidateEmittedISARequirement rejects machine code whose recorded ISA tier
// exceeds the sealed target-feature authority used for the object build.
func (e *Emitter) ValidateEmittedISARequirement(opt CodegenOptions) error {
	requirement := e.EmittedISARequirement()
	var allowed bool
	var err error
	switch requirement {
	case EmittedISARequirementPortable:
		if _, err := opt.EffectiveTargetFeatures(); err != nil {
			return fmt.Errorf("portable emitted ISA requirement: %w", err)
		}
		return nil
	case EmittedISARequirementIntelSSE41:
		allowed, err = opt.AllowsIntelSSE41Codegen()
	case EmittedISARequirementIntelAVX2:
		allowed, err = opt.AllowsIntelAVX2Codegen()
	case EmittedISARequirementIntelAVX512F:
		allowed, err = opt.AllowsIntelAVX512FCodegen()
	default:
		return fmt.Errorf("unknown emitted ISA requirement %d", uint8(requirement))
	}
	if err != nil {
		return fmt.Errorf("validate emitted %s requirement: %w", requirement, err)
	}
	if !allowed {
		return fmt.Errorf("emitted %s instructions exceed sealed target features", requirement)
	}
	return nil
}

// ValidatePersistedEmittedISARequirement checks that a durable requirement is
// covered by its canonical codegen cache variant. Empty requirement is a
// legacy or opaque boundary. Portable emission needs no Intel attestation.
func ValidatePersistedEmittedISARequirement(
	requirement string,
	codegenCacheVariant string,
) error {
	if requirement == "" {
		return nil
	}
	parsed, err := ParseEmittedISARequirement(requirement)
	if err != nil {
		return err
	}
	if parsed == EmittedISARequirementPortable {
		return nil
	}
	if codegenCacheVariant == "" {
		return fmt.Errorf(
			"%s emission has no codegen cache variant attestation",
			requirement,
		)
	}
	tier, err := IntelISATierForTargetFeatureCacheDiscriminator(codegenCacheVariant)
	if err != nil {
		return fmt.Errorf(
			"%s emission requires a canonical Intel variant: %w",
			requirement,
			err,
		)
	}
	requiredTier, err := parsed.IntelISATier()
	if err != nil {
		return err
	}
	covered, err := intelISATierCovers(tier, requiredTier)
	if err != nil {
		return err
	}
	if covered {
		return nil
	}
	return fmt.Errorf(
		"%s emission exceeds codegen variant tier %s",
		requirement,
		tier,
	)
}
