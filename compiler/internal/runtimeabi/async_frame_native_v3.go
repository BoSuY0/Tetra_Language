package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
)

const (
	AsyncFrameNativeProofSchemaV3 = "tetra.async-frame-native-proof.v3"
	AsyncFrameNativeSelectionV3   = "NONE"

	AsyncFrameNativeABIVersionV3      = 3
	AsyncFrameNativeClaimBytesV3      = 96
	AsyncFrameNativeHeaderBytesV3     = 256
	AsyncFrameNativeEntryBytesV3      = 32
	AsyncFrameNativeMaxEntriesV3      = 16
	AsyncFrameNativeSuspendParamsV3   = 11
	AsyncFrameNativeSuspendReturnsV3  = 1
	AsyncFrameNativeResumeParamsV3    = 5
	AsyncFrameNativeResumeReturnsV3   = 4
	AsyncFrameNativeTerminalParamsV3  = 4
	AsyncFrameNativeTerminalReturnsV3 = 1

	// Suspend inputs are claim, frame, allocation token, usable bytes, frame
	// generation, owner handle, owner generation, Task row, mapping generation,
	// current Task domain, and current Task authority.
	AsyncFrameNativeSuspendV3Symbol = "__tetra_async_frame_suspend_v3"
	// Resume and terminal inputs are claim, frame generation, current Task
	// domain, and current Task authority. Resume also takes the child's
	// committed 8-byte Int as its fifth input and returns status, domain,
	// authority, and the value read back from the result cell in the first four
	// result slots. A non-OK resume returns a zero domain, authority, and value
	// and does not read or write the result cell.
	AsyncFrameNativeResumeV3Symbol  = "__tetra_async_frame_resume_v3"
	AsyncFrameNativeFailV3Symbol    = "__tetra_async_frame_fail_v3"
	AsyncFrameNativeCancelV3Symbol  = "__tetra_async_frame_cancel_v3"
	AsyncFrameNativeDestroyV3Symbol = "__tetra_async_frame_destroy_v3"

	AsyncFrameNativeCleanupEntryV3Symbol   = "__tetra_async_frame_cleanup_entry_v3"
	AsyncFrameNativeTaskOwnerQueryV3Symbol = "__tetra_task_owner_private_binding_query_v3"
)

const (
	AsyncFrameClaimHeaderOffsetV3            = 0
	AsyncFrameClaimStateReadersOffsetV3      = 8
	AsyncFrameClaimGenerationOffsetV3        = 16
	AsyncFrameClaimFramePointerOffsetV3      = 24
	AsyncFrameClaimAllocationTokenOffsetV3   = 32
	AsyncFrameClaimUsableBytesOffsetV3       = 40
	AsyncFrameClaimOwnerHandleOffsetV3       = 48
	AsyncFrameClaimOwnerGenerationOffsetV3   = 56
	AsyncFrameClaimTaskRowOffsetV3           = 64
	AsyncFrameClaimMappingGenerationOffsetV3 = 72
	AsyncFrameClaimLastStatusOffsetV3        = 80
	AsyncFrameClaimReservedOffsetV3          = 88
)

const (
	AsyncFrameHeaderOffsetV3            = 0
	AsyncFrameGenerationOffsetV3        = 8
	AsyncFrameOwnerHandleOffsetV3       = 16
	AsyncFrameOwnerGenerationOffsetV3   = 24
	AsyncFrameTaskRowOffsetV3           = 32
	AsyncFrameMappingGenerationOffsetV3 = 40
	AsyncFrameLifecycleDigestOffsetV3   = 48
	AsyncFrameLayoutDigestOffsetV3      = 80
	AsyncFrameCleanupDigestOffsetV3     = 112
	AsyncFrameLogicalABIDigestOffsetV3  = 144
	AsyncFramePhysicalABIDigestOffsetV3 = 176
	AsyncFrameContinuationOffsetV3      = 208
	AsyncFrameEntryCountOffsetV3        = 240
	AsyncFrameReservedOffsetV3          = 248
)

const (
	AsyncFrameEntryLiveOffsetV3       = 0
	AsyncFrameEntryValueOffsetV3      = 8
	AsyncFrameEntryTokenOffsetV3      = 16
	AsyncFrameEntryDescriptorOffsetV3 = 24
)

// AsyncFrameNativeStatusV3 uses the Package-A status values from interface-A.
type AsyncFrameNativeStatusV3 uint64

const (
	AsyncFrameNativeOKV3 AsyncFrameNativeStatusV3 = iota
	AsyncFrameNativeInvalidArgumentV3
	AsyncFrameNativeInvalidStateV3
	AsyncFrameNativeStaleLeaseV3
	AsyncFrameNativeIdentityMismatchV3
	AsyncFrameNativeAllocationFailedV3
	AsyncFrameNativeRollbackFailedV3
	AsyncFrameNativeCorruptV3
)

type AsyncFrameNativeStateV3 uint32

const (
	AsyncFrameNativeVirginV3 AsyncFrameNativeStateV3 = iota
	AsyncFrameNativeSuspendClaimedV3
	AsyncFrameNativeSuspendedV3
	AsyncFrameNativeResumeClaimedV3
	AsyncFrameNativeRunningV3
	AsyncFrameNativeFailClaimedV3
	AsyncFrameNativeCancelClaimedV3
	AsyncFrameNativeDestroyClaimedV3
	AsyncFrameNativeFinalizingV3
	AsyncFrameNativeReleasedV3
	AsyncFrameNativePoisonedV3
)

type AsyncFrameNativeOperationV3 uint32

const (
	AsyncFrameNativeOperationResumeV3 AsyncFrameNativeOperationV3 = iota + 1
	AsyncFrameNativeOperationFailV3
	AsyncFrameNativeOperationCancelV3
	AsyncFrameNativeOperationDestroyV3
)

// AsyncFrameNativeProofV3 is the closed cross-package projection of P1 facts.
// The execution-kernel adapter accepts the concrete PLIR certificate type.
type AsyncFrameNativeProofV3 struct {
	Schema                     string
	FunctionID                 string
	LifecycleCertificateDigest [32]byte
	FrameLayoutDigest          [32]byte
	CleanupDigest              [32]byte
	LogicalCallABIDigest       [32]byte
	PhysicalCallABIDigest      [32]byte
	ContinuationDigest         [32]byte
	EntryCount                 uint32
	TerminalClaimants          uint32
	ExcludesFrameReaders       bool
	ReleasesFrameLast          bool
}

// AsyncFrameNativeContractV3 is unselected construction input. Its private
// fields prevent a caller from replacing the validated proof after creation.
type AsyncFrameNativeContractV3 struct {
	proof      AsyncFrameNativeProofV3
	frameBytes uint32
	canonical  []byte
	digest     [32]byte
}

func BuildAsyncFrameNativeContractV3(
	proof AsyncFrameNativeProofV3,
) (AsyncFrameNativeContractV3, error) {
	if proof.Schema != AsyncFrameNativeProofSchemaV3 {
		return AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: proof schema %q is invalid",
			proof.Schema,
		)
	}
	if strings.TrimSpace(proof.FunctionID) == "" ||
		strings.ContainsRune(proof.FunctionID, '\x00') || len(proof.FunctionID) > 1024 {
		return AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: function identity is invalid",
		)
	}
	for name, digest := range map[string][32]byte{
		"lifecycle certificate": proof.LifecycleCertificateDigest,
		"frame layout":          proof.FrameLayoutDigest,
		"cleanup":               proof.CleanupDigest,
		"logical CallABI":       proof.LogicalCallABIDigest,
		"physical CallABI":      proof.PhysicalCallABIDigest,
		"continuation":          proof.ContinuationDigest,
	} {
		if digest == ([32]byte{}) {
			return AsyncFrameNativeContractV3{}, fmt.Errorf(
				"async frame native v3: %s digest is absent",
				name,
			)
		}
	}
	if proof.EntryCount > AsyncFrameNativeMaxEntriesV3 {
		return AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: entry count %d exceeds %d",
			proof.EntryCount,
			AsyncFrameNativeMaxEntriesV3,
		)
	}
	if proof.TerminalClaimants != 1 || !proof.ExcludesFrameReaders ||
		!proof.ReleasesFrameLast {
		return AsyncFrameNativeContractV3{}, fmt.Errorf(
			"async frame native v3: terminal claim proof is incomplete",
		)
	}
	frameBytes := AsyncFrameNativeHeaderBytesV3 +
		int(proof.EntryCount)*AsyncFrameNativeEntryBytesV3
	canonical := asyncFrameNativeCanonicalV3(proof, uint32(frameBytes))
	return AsyncFrameNativeContractV3{
		proof:      proof,
		frameBytes: uint32(frameBytes),
		canonical:  canonical,
		digest:     sha256.Sum256(canonical),
	}, nil
}

func ValidateAsyncFrameNativeContractV3(contract AsyncFrameNativeContractV3) error {
	rebuilt, err := BuildAsyncFrameNativeContractV3(contract.proof)
	if err != nil {
		return err
	}
	if contract.frameBytes != rebuilt.frameBytes || contract.digest != rebuilt.digest ||
		!bytes.Equal(contract.canonical, rebuilt.canonical) {
		return fmt.Errorf("async frame native v3: contract replay differs")
	}
	return nil
}

func (contract AsyncFrameNativeContractV3) ProofV3() AsyncFrameNativeProofV3 {
	return contract.proof
}

func (contract AsyncFrameNativeContractV3) FrameBytesV3() uint32 {
	return contract.frameBytes
}

func (contract AsyncFrameNativeContractV3) DigestV3() [32]byte {
	return contract.digest
}

func (contract AsyncFrameNativeContractV3) CanonicalBytesV3() []byte {
	return append([]byte(nil), contract.canonical...)
}

func AsyncFrameNativeHeaderWordV3(bytes uint32) uint64 {
	return uint64(bytes)<<32 | AsyncFrameNativeABIVersionV3
}

func PackAsyncFrameNativeStateV3(state AsyncFrameNativeStateV3, readers uint32) uint64 {
	return uint64(readers)<<32 | uint64(state)
}

func UnpackAsyncFrameNativeStateV3(value uint64) (AsyncFrameNativeStateV3, uint32) {
	return AsyncFrameNativeStateV3(uint32(value)), uint32(value >> 32)
}

func AsyncFrameNativeEntryOffsetV3(index uint32) (uint32, bool) {
	if index >= AsyncFrameNativeMaxEntriesV3 {
		return 0, false
	}
	return AsyncFrameNativeHeaderBytesV3 + index*AsyncFrameNativeEntryBytesV3, true
}

func asyncFrameNativeCanonicalV3(
	proof AsyncFrameNativeProofV3,
	frameBytes uint32,
) []byte {
	var out bytes.Buffer
	asyncFrameNativeWriteStringV3(&out, AsyncFrameNativeProofSchemaV3)
	asyncFrameNativeWriteStringV3(&out, AsyncFrameNativeSelectionV3)
	asyncFrameNativeWriteStringV3(&out, proof.FunctionID)
	for _, digest := range [][32]byte{
		proof.LifecycleCertificateDigest,
		proof.FrameLayoutDigest,
		proof.CleanupDigest,
		proof.LogicalCallABIDigest,
		proof.PhysicalCallABIDigest,
		proof.ContinuationDigest,
	} {
		_, _ = out.Write(digest[:])
	}
	for _, value := range []uint32{
		AsyncFrameNativeABIVersionV3,
		AsyncFrameNativeClaimBytesV3,
		AsyncFrameNativeHeaderBytesV3,
		AsyncFrameNativeEntryBytesV3,
		AsyncFrameNativeMaxEntriesV3,
		proof.EntryCount,
		frameBytes,
		proof.TerminalClaimants,
		AsyncFrameNativeSuspendParamsV3,
		AsyncFrameNativeSuspendReturnsV3,
		AsyncFrameNativeResumeParamsV3,
		AsyncFrameNativeResumeReturnsV3,
		AsyncFrameNativeTerminalParamsV3,
		AsyncFrameNativeTerminalReturnsV3,
		AsyncFrameClaimHeaderOffsetV3,
		AsyncFrameClaimStateReadersOffsetV3,
		AsyncFrameClaimGenerationOffsetV3,
		AsyncFrameClaimFramePointerOffsetV3,
		AsyncFrameClaimAllocationTokenOffsetV3,
		AsyncFrameClaimUsableBytesOffsetV3,
		AsyncFrameClaimOwnerHandleOffsetV3,
		AsyncFrameClaimOwnerGenerationOffsetV3,
		AsyncFrameClaimTaskRowOffsetV3,
		AsyncFrameClaimMappingGenerationOffsetV3,
		AsyncFrameClaimLastStatusOffsetV3,
		AsyncFrameClaimReservedOffsetV3,
		AsyncFrameHeaderOffsetV3,
		AsyncFrameGenerationOffsetV3,
		AsyncFrameOwnerHandleOffsetV3,
		AsyncFrameOwnerGenerationOffsetV3,
		AsyncFrameTaskRowOffsetV3,
		AsyncFrameMappingGenerationOffsetV3,
		AsyncFrameLifecycleDigestOffsetV3,
		AsyncFrameLayoutDigestOffsetV3,
		AsyncFrameCleanupDigestOffsetV3,
		AsyncFrameLogicalABIDigestOffsetV3,
		AsyncFramePhysicalABIDigestOffsetV3,
		AsyncFrameContinuationOffsetV3,
		AsyncFrameEntryCountOffsetV3,
		AsyncFrameReservedOffsetV3,
		AsyncFrameEntryLiveOffsetV3,
		AsyncFrameEntryValueOffsetV3,
		AsyncFrameEntryTokenOffsetV3,
		AsyncFrameEntryDescriptorOffsetV3,
		uint32(AsyncFrameNativeVirginV3),
		uint32(AsyncFrameNativeSuspendClaimedV3),
		uint32(AsyncFrameNativeSuspendedV3),
		uint32(AsyncFrameNativeResumeClaimedV3),
		uint32(AsyncFrameNativeRunningV3),
		uint32(AsyncFrameNativeFailClaimedV3),
		uint32(AsyncFrameNativeCancelClaimedV3),
		uint32(AsyncFrameNativeDestroyClaimedV3),
		uint32(AsyncFrameNativeFinalizingV3),
		uint32(AsyncFrameNativeReleasedV3),
		uint32(AsyncFrameNativePoisonedV3),
		uint32(AsyncFrameNativeOperationResumeV3),
		uint32(AsyncFrameNativeOperationFailV3),
		uint32(AsyncFrameNativeOperationCancelV3),
		uint32(AsyncFrameNativeOperationDestroyV3),
	} {
		_ = binary.Write(&out, binary.LittleEndian, value)
	}
	for _, status := range []AsyncFrameNativeStatusV3{
		AsyncFrameNativeOKV3,
		AsyncFrameNativeInvalidArgumentV3,
		AsyncFrameNativeInvalidStateV3,
		AsyncFrameNativeStaleLeaseV3,
		AsyncFrameNativeIdentityMismatchV3,
		AsyncFrameNativeAllocationFailedV3,
		AsyncFrameNativeRollbackFailedV3,
		AsyncFrameNativeCorruptV3,
	} {
		_ = binary.Write(&out, binary.LittleEndian, uint64(status))
	}
	flags := uint32(0)
	if proof.ExcludesFrameReaders {
		flags |= 1
	}
	if proof.ReleasesFrameLast {
		flags |= 2
	}
	_ = binary.Write(&out, binary.LittleEndian, flags)
	for _, symbol := range []string{
		AsyncFrameNativeSuspendV3Symbol,
		AsyncFrameNativeResumeV3Symbol,
		AsyncFrameNativeFailV3Symbol,
		AsyncFrameNativeCancelV3Symbol,
		AsyncFrameNativeDestroyV3Symbol,
		AsyncFrameNativeTaskOwnerQueryV3Symbol,
		MemoryRuntimeDropBeginV2Symbol,
		MemoryRuntimeDropFinishV2Symbol,
		AsyncFrameNativeCleanupEntryV3Symbol,
	} {
		asyncFrameNativeWriteStringV3(&out, symbol)
	}
	asyncFrameResultCanonicalV3(&out, frameBytes)
	return out.Bytes()
}

func asyncFrameNativeWriteStringV3(out *bytes.Buffer, value string) {
	_ = binary.Write(out, binary.LittleEndian, uint32(len(value)))
	_, _ = out.WriteString(value)
}
