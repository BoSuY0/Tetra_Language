package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestAsyncFrameNativeV3ContractClosesMinimalP1Input(t *testing.T) {
	proof := asyncFrameNativeProofForTestV3(3)
	contract, err := BuildAsyncFrameNativeContractV3(proof)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncFrameNativeContractV3(contract); err != nil {
		t.Fatal(err)
	}
	if contract.FrameBytesV3() != 352 || contract.DigestV3() == ([32]byte{}) ||
		contract.ProofV3() != proof {
		t.Fatal("async frame contract identity or exact layout differs")
	}
	first := contract.CanonicalBytesV3()
	first[0] ^= 1
	if bytes.Equal(first, contract.CanonicalBytesV3()) {
		t.Fatal("canonical byte getter aliases retained contract state")
	}
	if !bytes.Contains(contract.CanonicalBytesV3(), []byte(AsyncFrameNativeSelectionV3)) {
		t.Fatal("unselected status is absent from the closed contract")
	}
}

func TestAsyncFrameNativeV3ContractRejectsMissingClaimFacts(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*AsyncFrameNativeProofV3)
	}{
		{"schema", func(value *AsyncFrameNativeProofV3) { value.Schema = "" }},
		{"function", func(value *AsyncFrameNativeProofV3) { value.FunctionID = "" }},
		{"lifecycle", func(value *AsyncFrameNativeProofV3) {
			value.LifecycleCertificateDigest = [32]byte{}
		}},
		{"layout", func(value *AsyncFrameNativeProofV3) { value.FrameLayoutDigest = [32]byte{} }},
		{"cleanup", func(value *AsyncFrameNativeProofV3) { value.CleanupDigest = [32]byte{} }},
		{"logical ABI", func(value *AsyncFrameNativeProofV3) {
			value.LogicalCallABIDigest = [32]byte{}
		}},
		{"physical ABI", func(value *AsyncFrameNativeProofV3) {
			value.PhysicalCallABIDigest = [32]byte{}
		}},
		{"continuation", func(value *AsyncFrameNativeProofV3) {
			value.ContinuationDigest = [32]byte{}
		}},
		{"claim count", func(value *AsyncFrameNativeProofV3) { value.TerminalClaimants = 2 }},
		{"reader exclusion", func(value *AsyncFrameNativeProofV3) {
			value.ExcludesFrameReaders = false
		}},
		{"frame order", func(value *AsyncFrameNativeProofV3) {
			value.ReleasesFrameLast = false
		}},
		{"entry bound", func(value *AsyncFrameNativeProofV3) {
			value.EntryCount = AsyncFrameNativeMaxEntriesV3 + 1
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			proof := asyncFrameNativeProofForTestV3(1)
			test.mutate(&proof)
			if _, err := BuildAsyncFrameNativeContractV3(proof); err == nil {
				t.Fatal("incomplete async frame proof was accepted")
			}
		})
	}
}

func TestAsyncFrameNativeV3LayoutStoresNoTaskPair(t *testing.T) {
	if AsyncFrameNativeClaimBytesV3 != 96 || AsyncFrameNativeHeaderBytesV3 != 256 ||
		AsyncFrameNativeEntryBytesV3 != 32 || AsyncFrameClaimReservedOffsetV3+8 != 96 ||
		AsyncFrameReservedOffsetV3+8 != 256 || AsyncFrameNativeSuspendParamsV3 != 11 ||
		AsyncFrameNativeResumeReturnsV3 != 4 || AsyncFrameNativeTerminalParamsV3 != 4 ||
		AsyncFrameNativeResumeParamsV3 != 5 {
		t.Fatal("async frame native v3 layout changed")
	}
	if AsyncFrameClaimTaskRowOffsetV3 != 64 ||
		AsyncFrameClaimMappingGenerationOffsetV3 != 72 ||
		AsyncFrameNativeTaskOwnerQueryV3Symbol != TaskOwnerPrivateQueryV3Symbol {
		t.Fatal("Task owner interface-A projection differs")
	}
	state := PackAsyncFrameNativeStateV3(AsyncFrameNativeRunningV3, 1)
	gotState, readers := UnpackAsyncFrameNativeStateV3(state)
	if gotState != AsyncFrameNativeRunningV3 || readers != 1 {
		t.Fatal("claim state and reader count do not share one atomic word")
	}
}

func asyncFrameNativeProofForTestV3(entries uint32) AsyncFrameNativeProofV3 {
	digest := func(value string) [32]byte { return sha256.Sum256([]byte(value)) }
	return AsyncFrameNativeProofV3{
		Schema:                     AsyncFrameNativeProofSchemaV3,
		FunctionID:                 "fixture.async.native.v3",
		LifecycleCertificateDigest: digest("lifecycle"),
		FrameLayoutDigest:          digest("layout"),
		CleanupDigest:              digest("cleanup"),
		LogicalCallABIDigest:       digest("logical"),
		PhysicalCallABIDigest:      digest("physical"),
		ContinuationDigest:         digest("continuation"),
		EntryCount:                 entries,
		TerminalClaimants:          1,
		ExcludesFrameReaders:       true,
		ReleasesFrameLast:          true,
	}
}
