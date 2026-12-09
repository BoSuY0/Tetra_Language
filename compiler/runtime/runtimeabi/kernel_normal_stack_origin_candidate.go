package runtimeabi

import "fmt"

// These symbols describe an unselected, one-shot normal-stack origin probe.
// They do not authorize a reactor launch, shadow stack, or post-clone reclaim.
const (
	KernelNormalStackOriginGenerationSymbolV2 = "__kernel_normal_stack_generation_candidate_v2"
	KernelNormalStackOriginGenerationDataV2   = "__kernel_normal_stack_generation_state_candidate_v2"
	KernelNormalStackOriginStageSymbolV2      = "__kernel_normal_stack_origin_stage_candidate_v2"
	KernelNormalStackOriginGenerationBytesV2  = 64
	KernelNormalStackOriginGenerationSeedV2   = uint64(0x0000010000000000)
	KernelNormalStackOriginStateEmptyV2       = uint64(0)
	KernelNormalStackOriginStateClaimingV2    = uint64(1)
	KernelNormalStackOriginStateClaimedV2     = uint64(2)
)

// The producer owns this record in its protected, writable Data section.
// A caller cannot provide a generation. The high word is intentional: native
// consumers must keep the complete 64-bit value.
type KernelNormalStackOriginGenerationV2 struct {
	State      uint64
	Generation uint64
	Reserved   [6]uint64
}

func ValidateKernelNormalStackOriginGenerationV2(value KernelNormalStackOriginGenerationV2) error {
	if value.State != KernelNormalStackOriginStateEmptyV2 &&
		value.State != KernelNormalStackOriginStateClaimingV2 &&
		value.State != KernelNormalStackOriginStateClaimedV2 {
		return fmt.Errorf("normal-stack origin state is invalid")
	}
	if value.Generation != KernelNormalStackOriginGenerationSeedV2 &&
		value.Generation != KernelNormalStackOriginGenerationSeedV2+1 {
		return fmt.Errorf("normal-stack origin generation is invalid")
	}
	if value.State == KernelNormalStackOriginStateEmptyV2 &&
		value.Generation != KernelNormalStackOriginGenerationSeedV2 {
		return fmt.Errorf("empty normal-stack origin has a consumed generation")
	}
	if value.State == KernelNormalStackOriginStateClaimedV2 &&
		value.Generation != KernelNormalStackOriginGenerationSeedV2+1 {
		return fmt.Errorf("claimed normal-stack origin has no generation")
	}
	for _, word := range value.Reserved {
		if word != 0 {
			return fmt.Errorf("normal-stack origin reserved data is not zero")
		}
	}
	return nil
}
