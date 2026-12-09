package memoryfacts

import "testing"

func TestGraphRejectsMalformedReleaseFacts(t *testing.T) {
	tests := []struct {
		name string
		fact Fact
	}{
		{
			name: "token without ordinal",
			fact: validReleaseFactForTest(ClaimReleaseTokenBinding),
		},
		{
			name: "alloc intent without allocation value",
			fact: func() Fact {
				fact := validReleaseFactForTest(ClaimReleaseTokenBinding)
				ordinal := uint32(0)
				fact.ReleaseTokenOrdinal = &ordinal
				fact.ReleaseAllocationKind = "alloc_intent"
				return fact
			}(),
		},
		{
			name: "bitset flag without state",
			fact: func() Fact {
				fact := validReleaseFactForTest(ClaimReleaseDropFlagBinding)
				fact.ReleaseDropFlagID = "initialized"
				fact.ReleaseDropFlagMode = "bitset"
				return fact
			}(),
		},
		{
			name: "early release claim without proof bit",
			fact: func() Fact {
				fact := validReleaseFactForTest(ClaimEarlyReleaseSafe)
				fact.ReleaseBindingID = ""
				fact.ReleaseBindingDigest = ""
				fact.ReleaseValueID = ""
				fact.ReleaseBirthID = ""
				return fact
			}(),
		},
		{
			name: "duplicate guards",
			fact: func() Fact {
				fact := validReleaseFactForTest(ClaimReleaseDescriptor)
				fact.ReleaseBindingID = ""
				fact.ReleaseBindingDigest = ""
				fact.ReleaseValueID = ""
				fact.ReleaseBirthID = ""
				fact.ReleaseGuardIDs = []string{"guard", "guard"}
				return fact
			}(),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := NewGraph("program")
			if _, err := graph.AddFact(test.fact); err == nil {
				t.Fatalf("AddFact accepted malformed release fact: %#v", test.fact)
			}
		})
	}
}

func validReleaseFactForTest(claim Claim) Fact {
	return Fact{
		ID:                   "release:fact",
		FunctionID:           "main",
		SourceStage:          StagePLIR,
		ProvenanceClass:      ProvenanceSafeOwned,
		UnsafeClass:          UnsafeSafe,
		Claim:                claim,
		ReleaseBindingID:     "binding:value",
		ReleaseBindingDigest: "release-binding:digest",
		ReleaseDescriptorID:  "release:descriptor",
		ReleaseValueID:       "value",
		ReleaseBirthID:       "let:value",
		ReleaseAction:        "release_allocation",
		ReleaseTokenValueID:  "token",
	}
}
