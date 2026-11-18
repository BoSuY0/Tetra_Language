package x64core

import (
	"bytes"
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestAsyncFrameNativeV3EmitsAllClosedCallShapes(t *testing.T) {
	contract := asyncFrameNativeContractForX64TestV3(t, 3)
	tests := []struct {
		name   string
		kind   AsyncFrameNativeCallKindV3
		params int
		symbol string
	}{
		{"suspend", AsyncFrameNativeCallSuspendV3, 11,
			runtimeabi.AsyncFrameNativeSuspendV3Symbol},
		{"resume", AsyncFrameNativeCallResumeV3, 5,
			runtimeabi.AsyncFrameNativeResumeV3Symbol},
		{"fail", AsyncFrameNativeCallFailV3, 4,
			runtimeabi.AsyncFrameNativeFailV3Symbol},
		{"cancel", AsyncFrameNativeCallCancelV3, 4,
			runtimeabi.AsyncFrameNativeCancelV3Symbol},
		{"destroy", AsyncFrameNativeCallDestroyV3, 4,
			runtimeabi.AsyncFrameNativeDestroyV3Symbol},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := &x64.Emitter{}
			request := AsyncFrameNativeCallRequestV3{
				Kind: test.kind, LocalCount: test.params, StackAligned: true,
			}
			for index := 0; index < test.params; index++ {
				request.LocalSlots[index] = index
			}
			patch, err := EmitAsyncFrameNativeCallV3(e, contract, request)
			if err != nil {
				t.Fatal(err)
			}
			if patch.Name != test.symbol || patch.At == 0 ||
				int(patch.At) > len(e.Buf)-4 || e.Buf[patch.At-1] != 0xe8 {
				t.Fatalf("native call patch = %#v", patch)
			}
			hasStackArgs := bytes.Contains(
				e.Buf,
				[]byte{0x48, 0x81, 0xec, 0x30, 0x00, 0x00, 0x00},
			)
			if hasStackArgs != (test.kind == AsyncFrameNativeCallSuspendV3) {
				t.Fatalf("native stack argument reservation = %t", hasStackArgs)
			}
			hasStackRestore := bytes.Contains(
				e.Buf,
				[]byte{0x48, 0x81, 0xc4, 0x30, 0x00, 0x00, 0x00},
			)
			if hasStackRestore != (test.kind == AsyncFrameNativeCallSuspendV3) {
				t.Fatalf("native stack argument restore = %t", hasStackRestore)
			}
		})
	}
}

func TestAsyncFrameNativeV3CallEmissionRejectsUnprovedInputs(t *testing.T) {
	contract := asyncFrameNativeContractForX64TestV3(t, 0)
	valid := AsyncFrameNativeCallRequestV3{
		Kind:         AsyncFrameNativeCallResumeV3,
		LocalCount:   5,
		LocalSlots:   [11]int{0, 1, 2, 3, 4},
		StackAligned: true,
	}
	for _, test := range []struct {
		name   string
		mutate func(*AsyncFrameNativeCallRequestV3)
	}{
		{"operation", func(value *AsyncFrameNativeCallRequestV3) { value.Kind = 0 }},
		{"locals", func(value *AsyncFrameNativeCallRequestV3) { value.LocalCount = 4 }},
		{"negative", func(value *AsyncFrameNativeCallRequestV3) {
			value.LocalSlots[2] = -1
		}},
		{"out of range", func(value *AsyncFrameNativeCallRequestV3) {
			value.LocalSlots[2] = value.LocalCount
		}},
		{"duplicate", func(value *AsyncFrameNativeCallRequestV3) {
			value.LocalSlots[2] = value.LocalSlots[1]
		}},
		{"alignment", func(value *AsyncFrameNativeCallRequestV3) {
			value.StackAligned = false
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := valid
			test.mutate(&request)
			if _, err := EmitAsyncFrameNativeCallV3(
				&x64.Emitter{},
				contract,
				request,
			); err == nil {
				t.Fatal("unproved native async call was emitted")
			}
		})
	}
	if _, err := EmitAsyncFrameNativeCallV3(nil, contract, valid); err == nil {
		t.Fatal("nil native async emitter was accepted")
	}
}

func asyncFrameNativeContractForX64TestV3(
	t *testing.T,
	entries uint32,
) runtimeabi.AsyncFrameNativeContractV3 {
	t.Helper()
	digest := func(value string) [32]byte { return sha256.Sum256([]byte(value)) }
	contract, err := runtimeabi.BuildAsyncFrameNativeContractV3(
		runtimeabi.AsyncFrameNativeProofV3{
			Schema:                     runtimeabi.AsyncFrameNativeProofSchemaV3,
			FunctionID:                 "x64.fixture.async.v3",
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
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return contract
}
