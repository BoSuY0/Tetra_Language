package memoryfacts

import "testing"

func TestContainsClaimVocabulariesRemainCanonical(t *testing.T) {
	vocabularies := map[string][]string{
		"report":                reportClaims,
		"island":                islandKernelEvidenceClaims,
		"unsafe_unknown":        unsafeUnknownOptimizationClaims,
		"dynamic_raw":           dynamicRawRuntimeCheckClaims,
		"unsafe_checked":        unsafeCheckedAllowedClaims,
		"unsafe_verified_root":  unsafeVerifiedRootAllowedClaims,
		"cap_mem":               capMemProofPromotionClaims,
		"conservative_noalias":  conservativeNoaliasBoundaryClaims,
		"parent_required":       parentRequiredClaims,
		"zero_cost":             zeroCostProvenClaims,
		"dynamic_check":         dynamicCheckRequiredClaims,
		"conservative_fallback": conservativeFallbackClaims,
		"unsupported":           unsupportedRejectedClaims,
	}
	for name, values := range vocabularies {
		for index, value := range values {
			if value == "" || normalizeClaim(value) != value {
				t.Fatalf("%s claim %d is not canonical: %q", name, index, value)
			}
		}
	}
	if !containsClaim(reportClaims, "  "+reportClaims[0]+"  ") {
		t.Fatal("imported claim normalization was lost")
	}
}
