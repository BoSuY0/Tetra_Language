package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
)

const (
	KernelReactorDescriptorBytesV1  = 256
	KernelReactorDescriptorAlignV1  = 64
	KernelReactorCompletionBytesV1  = 128
	KernelReactorCompletionAlignV1  = 64
	KernelBlockingDescriptorBytesV1 = 256
	KernelBlockingDescriptorAlignV1 = 64
	KernelBlockingCompletionBytesV1 = 128
	KernelBlockingCompletionAlignV1 = 64

	KernelReactorContractSHA256V1       = "c1320254029143649b2d599b046028b17dd0174f969feb0ed423bd9d633cf6fd"
	KernelReactorLayoutContractSHA256V1 = "e42ccc00bace28fe844ccff407c4bf6605845f7e457dc1977e3c4d28636662b2"
	KernelBlockingContractSHA256V1      = "b1546d3042ac825adb88ff193266b70c756acc7f195f8f119993f2dc48c29c0d"

	FdCapabilityCapacityV1        = 65536
	FdCapabilityRecordBytesV1     = 64
	FdCapabilityRecordAlignV1     = 64
	FdCapabilityMaximumRefsV1     = 32768
	ReactorRegistrationCapacityV1 = 65536
	ReactorRegistrationBytesV1    = 64
	ReactorRegistrationAlignV1    = 64
	FdAdmissionCapacityV1         = 256
	FdAdmissionRecordBytesV1      = 128
	FdImportAuthorityCapacityV1   = 16
	FdImportAuthorityBytesV1      = 128
	FdBootstrapEnvelopeBytesV1    = 160

	KernelScopeOperationBindingCountV1 = 33024
	KernelScopeOperationBindingBytesV1 = 64
	KernelScopeOperationMappingBytesV1 = 2113536

	KernelDeadlineServiceBytesV1   = 548864
	KernelDeadlineServiceAlignV1   = 4096
	KernelDeadlineHeaderBytesV1    = 4096
	KernelDeadlineOwnerCountV1     = 4097
	KernelDeadlineOwnerNodeBytesV1 = 128
	KernelDeadlineHeapEntriesV1    = 4112
	KernelDeadlineHeapActiveV1     = 4097
	KernelDeadlineTailBytesV1      = 3904
	KernelDeadlineBitmapWordsV1    = 65
	KernelDeadlineEventFDFlagsV1   = 0x00080800
)

func KernelReactorContractDigestBytesV1() [32]byte {
	return mustExecutionKernelDigestV1(KernelReactorContractSHA256V1)
}

func KernelBlockingContractDigestBytesV1() [32]byte {
	return mustExecutionKernelDigestV1(KernelBlockingContractSHA256V1)
}

type NativeDescriptorStateV1 uint8

const (
	ReactorDescriptorFreeV1 NativeDescriptorStateV1 = iota
	ReactorDescriptorReservedV1
	ReactorDescriptorArmedV1
	ReactorDescriptorCompletingV1
	ReactorDescriptorCompletedV1
	ReactorDescriptorCancelingV1
	ReactorDescriptorCanceledV1
	ReactorDescriptorRetiredV1
	ReactorDescriptorCancelRequestedV1
)

type NativeCompletionStateV1 uint8

const (
	NativeCompletionFreeV1 NativeCompletionStateV1 = iota
	NativeCompletionBuildingV1
	NativeCompletionReadyV1
	NativeCompletionClaimedV1
	NativeCompletionConsumedV1
	NativeCompletionRetiredV1
)

type ReactorOperationKindV1 uint32

const (
	ReactorOperationSignalV1 ReactorOperationKindV1 = iota + 1
	ReactorOperationTimerV1
	ReactorOperationNetworkReadV1
	ReactorOperationNetworkWriteV1
	ReactorOperationFileWatchV1
	ReactorOperationHostIPCReadV1
	ReactorOperationHostIPCWriteV1
	ReactorOperationShadowMapV1
	ReactorOperationShadowUnmapV1
)

type ReactorCompletionFlagV1 uint32

const (
	ReactorCompletionCancellationObservedV1 ReactorCompletionFlagV1 = 1 << iota
	ReactorCompletionPartialResultV1
)

type BlockingCompletionFlagV1 uint32

const (
	BlockingCompletionCancellationObservedV1 BlockingCompletionFlagV1 = 1 << iota
	BlockingCompletionSyscallEnteredV1
	BlockingCompletionPartialResultV1
)

type BlockingDescriptorStateV1 uint8

const (
	BlockingDescriptorFreeV1 BlockingDescriptorStateV1 = iota
	BlockingDescriptorReservedV1
	BlockingDescriptorQueuedV1
	BlockingDescriptorRunningV1
	BlockingDescriptorCompletingV1
	BlockingDescriptorCompletedV1
	BlockingDescriptorCancelRequestedV1
	BlockingDescriptorCanceledV1
	BlockingDescriptorRetiredV1
)

type BlockingOperationKindV1 uint32

const (
	BlockingOperationOpenat2V1 BlockingOperationKindV1 = iota + 1
	BlockingOperationPreadV1
	BlockingOperationPwriteV1
	BlockingOperationFsyncV1
	BlockingOperationFstatV1
	BlockingOperationCloseV1
)

type BlockingFlagV1 uint32

const (
	BlockingFlagNofollowV1 BlockingFlagV1 = 1 << iota
	BlockingFlagDirectoryBeneathV1
	BlockingFlagReadOnlyV1
	BlockingFlagWriteExistingV1
)

type IPCPacketProfileV1 uint32

const (
	IPCPacketNoneV1 IPCPacketProfileV1 = iota
	IPCPacketHandshakeV1
	IPCPacketSurfaceControlV1
	IPCPacketSurfaceBulkV1
	IPCPacketActorLocalV1
	IPCPacketLauncherControlV1
)

type IPCPacketProfileLimitsV1 struct {
	BodyCapacity   uint64
	PacketCapacity uint64
	StagingBytes   uint64
}

func IPCPacketProfileContractV1(profile IPCPacketProfileV1) (IPCPacketProfileLimitsV1, bool) {
	switch profile {
	case IPCPacketNoneV1:
		return IPCPacketProfileLimitsV1{}, true
	case IPCPacketHandshakeV1:
		return IPCPacketProfileLimitsV1{144, 224, 256}, true
	case IPCPacketSurfaceControlV1:
		return IPCPacketProfileLimitsV1{4096, 4208, 8192}, true
	case IPCPacketSurfaceBulkV1:
		return IPCPacketProfileLimitsV1{1048576, 1048688, 1052672}, true
	case IPCPacketActorLocalV1:
		return IPCPacketProfileLimitsV1{65796, 65908, 66048}, true
	case IPCPacketLauncherControlV1:
		return IPCPacketProfileLimitsV1{128, 240, 256}, true
	default:
		return IPCPacketProfileLimitsV1{}, false
	}
}

type IPCAncillaryProfileV1 uint32

const (
	IPCAncillaryNoneV1 IPCAncillaryProfileV1 = iota
	IPCAncillaryReceiveCredentialsOnlyV1
	IPCAncillaryReceiveCredentialsOneFDV1
	IPCAncillaryReceiveExactOneFDOnlyV1
	IPCAncillarySendExactOneFDV1
)

func IPCAncillaryControlCapacityV1(profile IPCAncillaryProfileV1) (uint32, bool) {
	switch profile {
	case IPCAncillaryNoneV1:
		return 0, true
	case IPCAncillaryReceiveCredentialsOnlyV1:
		return 32, true
	case IPCAncillaryReceiveCredentialsOneFDV1:
		return 52, true
	case IPCAncillaryReceiveExactOneFDOnlyV1, IPCAncillarySendExactOneFDV1:
		return 20, true
	default:
		return 0, false
	}
}

type IPCRightsPolicyV1 uint32

const (
	IPCRightsForbidV1 IPCRightsPolicyV1 = iota
	IPCRightsTransientSealedDataV1
)

type IPCTransferDispositionV1 uint32

const (
	IPCTransferNoneV1 IPCTransferDispositionV1 = iota
	IPCTransferNotTransferredV1
	IPCTransferRemoteOwnedV1
	IPCTransferOwnershipUncertainV1
)

const (
	IPCSocketLevelV1        = 1
	IPCSCMRightsTypeV1      = 1
	IPCSCMCredentialsTypeV1 = 2
	IPCCredentialsBytesV1   = 12
	IPCSingleFDBytesV1      = 4
	IPCMessageTruncatedV1   = 0x20
	IPCControlTruncatedV1   = 0x08
)

type IPCCredentialsV1 struct {
	PID int32
	UID uint32
	GID uint32
}

type IPCAncillaryRecordV1 struct {
	Level        int32
	Type         int32
	PayloadBytes uint32
	Credentials  IPCCredentialsV1
	FD           int32
}

type IPCAncillaryObservationV1 struct {
	Profile         IPCAncillaryProfileV1
	ControlCapacity uint32
	OutputFlags     uint32
	Records         []IPCAncillaryRecordV1
}

type IPCAncillaryResultV1 struct {
	Credentials    IPCCredentialsV1
	HasCredentials bool
	ReceivedFD     int32
	HasReceivedFD  bool
}

// ValidateIPCAncillaryObservationV1 validates the already-destructively
// received fixed control slot. It never accepts a second right or allocates
// from an attacker-controlled ancillary length.
func ValidateIPCAncillaryObservationV1(
	observation IPCAncillaryObservationV1,
) (IPCAncillaryResultV1, error) {
	wantCapacity, ok := IPCAncillaryControlCapacityV1(observation.Profile)
	if !ok || observation.ControlCapacity != wantCapacity {
		return IPCAncillaryResultV1{}, fmt.Errorf(
			"KIPC1001 ancillary control-capacity substitution",
		)
	}
	if observation.OutputFlags&(IPCMessageTruncatedV1|IPCControlTruncatedV1) != 0 {
		return IPCAncillaryResultV1{}, fmt.Errorf("KIPC1002 destructive receive was truncated")
	}
	result := IPCAncillaryResultV1{ReceivedFD: -1}
	for _, record := range observation.Records {
		if record.Level != IPCSocketLevelV1 {
			return IPCAncillaryResultV1{}, fmt.Errorf("KIPC1003 non-SOL_SOCKET ancillary record")
		}
		switch record.Type {
		case IPCSCMCredentialsTypeV1:
			if result.HasCredentials || record.PayloadBytes != IPCCredentialsBytesV1 ||
				record.Credentials.PID <= 0 || record.FD != 0 {
				return IPCAncillaryResultV1{}, fmt.Errorf(
					"KIPC1004 malformed or duplicate credentials",
				)
			}
			result.Credentials = record.Credentials
			result.HasCredentials = true
		case IPCSCMRightsTypeV1:
			if result.HasReceivedFD || record.PayloadBytes != IPCSingleFDBytesV1 ||
				record.FD < 0 || record.Credentials != (IPCCredentialsV1{}) {
				return IPCAncillaryResultV1{}, fmt.Errorf(
					"KIPC1005 malformed, duplicate or multi-fd rights",
				)
			}
			result.ReceivedFD = record.FD
			result.HasReceivedFD = true
		default:
			return IPCAncillaryResultV1{}, fmt.Errorf("KIPC1006 unknown ancillary record")
		}
	}
	switch observation.Profile {
	case IPCAncillaryNoneV1:
		if result.HasCredentials || result.HasReceivedFD {
			return IPCAncillaryResultV1{}, fmt.Errorf(
				"KIPC1007 NONE profile observed ancillary data",
			)
		}
	case IPCAncillaryReceiveCredentialsOnlyV1:
		if !result.HasCredentials || result.HasReceivedFD {
			return IPCAncillaryResultV1{}, fmt.Errorf("KIPC1008 credentials-only profile mismatch")
		}
	case IPCAncillaryReceiveCredentialsOneFDV1:
		if !result.HasCredentials {
			return IPCAncillaryResultV1{}, fmt.Errorf(
				"KIPC1009 credentials-plus-optional-fd profile is missing credentials",
			)
		}
	case IPCAncillaryReceiveExactOneFDOnlyV1, IPCAncillarySendExactOneFDV1:
		if result.HasCredentials || !result.HasReceivedFD {
			return IPCAncillaryResultV1{}, fmt.Errorf("KIPC1010 exact-one-fd profile mismatch")
		}
	default:
		return IPCAncillaryResultV1{}, fmt.Errorf("KIPC1011 unknown ancillary profile")
	}
	return result, nil
}

type KernelReactorDescriptorV1 struct {
	Control                atomic.Uint64
	OperationKind          uint32
	Flags                  uint32
	DomainHandle           uint64
	ActorSlotPtr           uint64
	ActorGeneration        uint64
	NodeEpoch              uint64
	FD                     int32
	Events                 uint32
	DeadlineNS             uint64
	OwnerWorkerHandle      uint64
	PinnedBufferPtr        uint64
	PinnedBufferBytes      uint64
	ResultPtr              uint64
	ResultBytes            uint64
	OperationCookie        uint64
	PinnedLeaseHandle      uint64
	ContractDigest         [32]byte
	PayloadDigest          [32]byte
	CancelWord             atomic.Uint64
	FDCapabilityHandle     uint64
	IPCSessionHandle       uint64
	IPCStagingSlotHandle   uint64
	IPCPacketCapacity      uint64
	IPCPacketProfile       uint32
	IPCAncillaryProfile    uint32
	IPCControlCapacity     uint32
	IPCRightsPolicy        uint32
	TransientFDLeaseHandle uint64
	TransferObjectHandle   uint64
}

type KernelReactorCompletionV1 struct {
	Control                atomic.Uint64
	DescriptorHandle       uint64
	Status                 int32
	Detail                 uint32
	Flags                  uint32
	ReservedZero0          uint32
	CompletedBytes         uint64
	OperationCookie        uint64
	ActorGeneration        uint64
	OwnerWorkerHandle      uint64
	OutputDigest           [32]byte
	IPCTransferDisposition uint32
	IPCAncillaryCount      uint32
	IPCSessionHandle       uint64
	TransientFDLeaseHandle uint64
	TransferObjectHandle   uint64
}

type KernelBlockingDescriptorV1 struct {
	Control               atomic.Uint64
	OperationKind         uint32
	Flags                 uint32
	DomainHandle          uint64
	ActorSlotPtr          uint64
	ActorGeneration       uint64
	ScopeGeneration       uint64
	DirFD                 int32
	FD                    int32
	PathPtr               uint64
	PathBytes             uint64
	FileOffset            uint64
	BufferPtr             uint64
	BufferBytes           uint64
	RequestedBytes        uint64
	ResultPtr             uint64
	ResultBytes           uint64
	DeadlineNS            uint64
	OwnerWorkerHandle     uint64
	PinnedLeaseHandle     uint64
	OperationCookie       uint64
	ContractDigest        [32]byte
	InputDigest           [32]byte
	CancelWord            atomic.Uint64
	DirFDCapabilityHandle uint64
	FDCapabilityHandle    uint64
	ReservedZero1         [16]byte
}

type KernelBlockingCompletionV1 struct {
	Control           atomic.Uint64
	DescriptorHandle  uint64
	Status            int32
	Flags             uint32
	PositiveErrno     uint32
	ReservedZero0     uint32
	CompletedBytes    uint64
	ResultValue       int64
	OperationCookie   uint64
	ActorGeneration   uint64
	OwnerWorkerHandle uint64
	ResultDigest      [32]byte
	ReservedZero1     [24]byte
}

// KernelReactorSyscallResultV1 is the reactor-owned result before it is
// reduced to the immutable 128-byte completion. Output contains exactly the
// bytes produced by read-like operations; write digests are taken from the
// authenticated descriptor payload instead of trusting a second copy.
type KernelReactorSyscallResultV1 struct {
	Status                 ExecStatusV1
	Detail                 uint32
	CompletedBytes         uint64
	Output                 []byte
	IPCTransferDisposition IPCTransferDispositionV1
	IPCAncillaryCount      uint32
}

// KernelBlockingSyscallResultV1 is the one raw-syscall observation owned by a
// blocking worker. ResultBytes contains only read-like syscall output. PWRITE
// result digests are derived from the immutable input retained at prepare.
type KernelBlockingSyscallResultV1 struct {
	Status           ExecStatusV1
	PositiveErrno    uint32
	CompletedBytes   uint64
	ResultValue      int64
	ResultBytes      []byte
	OpenedRawFD      int32
	OpenedRawFDValid bool
}

// Fixed registry layouts make the release capacities part of the Go type
// system. Runtime owners map one instance of each; no slice growth or second
// arena can silently extend an authority boundary.
type KernelReactorArenaV1 struct {
	Descriptors [ReactorCapacityV1]KernelReactorDescriptorV1
	Completions [ReactorCapacityV1]KernelReactorCompletionV1
}

type KernelBlockingArenaV1 struct {
	Descriptors [BlockingQueueCapacityV1]KernelBlockingDescriptorV1
	Completions [BlockingQueueCapacityV1]KernelBlockingCompletionV1
}

func PackNativeDescriptorControlV1(state uint8, generation uint32) (uint64, bool) {
	if state > uint8(BlockingDescriptorRetiredV1) || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func UnpackNativeDescriptorControlV1(word uint64) (state uint8, generation uint32, ok bool) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = uint8(word)
	generation = uint32(word >> 32)
	return state, generation, generation != 0 && state <= uint8(BlockingDescriptorRetiredV1)
}

func PackCancelWordV1(generation uint32, reason CancelReasonV1) (uint64, bool) {
	if generation == 0 || reason > CancelReasonDeadlineV1 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(reason), true
}

func UnpackCancelWordV1(word uint64) (generation uint32, reason CancelReasonV1, ok bool) {
	if word&0xffffffff00000000 == 0 || word&0x00000000ffffff00 != 0 {
		return 0, 0, false
	}
	generation = uint32(word >> 32)
	reason = CancelReasonV1(word)
	return generation, reason, reason <= CancelReasonDeadlineV1
}

func PackNativeCompletionControlV1(
	state NativeCompletionStateV1,
	generation uint32,
) (uint64, bool) {
	if state > NativeCompletionRetiredV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func UnpackNativeCompletionControlV1(word uint64) (
	state NativeCompletionStateV1,
	generation uint32,
	ok bool,
) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = NativeCompletionStateV1(word)
	generation = uint32(word >> 32)
	return state, generation, generation != 0 && state <= NativeCompletionRetiredV1
}

func ValidateKernelReactorDescriptorTemplateV1(value *KernelReactorDescriptorV1) error {
	if value == nil {
		return fmt.Errorf("KREACTOR1001 missing descriptor")
	}
	if value.Control.Load() != 0 || value.CancelWord.Load() != 0 || value.Flags != 0 {
		return fmt.Errorf("KREACTOR1002 descriptor control, cancel or flags are nonzero")
	}
	if value.OperationKind < uint32(ReactorOperationSignalV1) ||
		value.OperationKind > uint32(ReactorOperationShadowUnmapV1) {
		return fmt.Errorf("KREACTOR1003 unknown operation kind")
	}
	if value.ContractDigest != mustExecutionKernelDigestV1(KernelReactorContractSHA256V1) {
		return fmt.Errorf("KREACTOR1004 descriptor contract digest mismatch")
	}
	if _, _, ok := DecodeKernelHandleV1(value.DomainHandle); !ok {
		return fmt.Errorf("KREACTOR1005 invalid domain handle")
	}
	if value.OperationCookie == 0 || value.ResultPtr == 0 {
		return fmt.Errorf("KREACTOR1006 result or operation cookie mismatch")
	}
	if value.DeadlineNS == ^uint64(0) {
		return fmt.Errorf("KREACTOR1007 invalid absolute deadline")
	}
	kind := ReactorOperationKindV1(value.OperationKind)
	if kind != ReactorOperationShadowMapV1 && kind != ReactorOperationShadowUnmapV1 {
		if _, _, ok := DecodeKernelHandleV1(value.FDCapabilityHandle); !ok {
			return fmt.Errorf("KREACTOR1008 invalid fd capability handle")
		}
		if value.FD < 0 || value.PinnedLeaseHandle == 0 {
			return fmt.Errorf("KREACTOR1009 unresolved fd or pin lease")
		}
	} else if value.FD != 0 || value.Events != 0 || value.DeadlineNS != 0 ||
		value.PinnedLeaseHandle != 0 || value.FDCapabilityHandle != 0 {
		return fmt.Errorf("KREACTOR1010 shadow operation contains fd, event, deadline or pin authority")
	}
	actorOwner := value.ActorSlotPtr != 0 && value.ActorGeneration != 0 &&
		value.OwnerWorkerHandle == 0
	coordinatorOwner := value.ActorSlotPtr == 0 && value.ActorGeneration == 0 &&
		value.OwnerWorkerHandle != 0
	shadowOwner := value.ActorSlotPtr != 0 && value.ActorGeneration != 0 &&
		value.OwnerWorkerHandle != 0
	switch kind {
	case ReactorOperationSignalV1, ReactorOperationHostIPCReadV1, ReactorOperationHostIPCWriteV1:
		if !coordinatorOwner {
			return fmt.Errorf("KREACTOR1011 coordinator operation owner profile mismatch")
		}
	case ReactorOperationNetworkReadV1, ReactorOperationNetworkWriteV1, ReactorOperationFileWatchV1:
		if !actorOwner {
			return fmt.Errorf("KREACTOR1012 Actor operation owner profile mismatch")
		}
	case ReactorOperationTimerV1:
		if !actorOwner && !coordinatorOwner {
			return fmt.Errorf("KREACTOR1013 TIMER owner profile mismatch")
		}
	case ReactorOperationShadowMapV1, ReactorOperationShadowUnmapV1:
		if !shadowOwner {
			return fmt.Errorf("KREACTOR1014 shadow operation owner profile mismatch")
		}
	}
	networkOperation := kind == ReactorOperationNetworkReadV1 ||
		kind == ReactorOperationNetworkWriteV1
	shadowOperation := kind == ReactorOperationShadowMapV1 || kind == ReactorOperationShadowUnmapV1
	if (networkOperation || shadowOperation) != (value.NodeEpoch != 0) {
		return fmt.Errorf("KREACTOR1015 route epoch profile mismatch")
	}
	if shadowOperation {
		if value.ResultPtr%8 != 0 || value.ResultBytes != 32 {
			return fmt.Errorf("KREACTOR1030 shadow result must be the exact 32-byte aligned tuple")
		}
	} else if value.ResultPtr%64 != 0 || value.ResultBytes != KernelReactorCompletionBytesV1 {
		return fmt.Errorf("KREACTOR1031 completion storage must be exact and 64-byte aligned")
	}
	wantEvents, ok := reactorOperationEventsV1(kind)
	if !ok || value.Events != wantEvents {
		return fmt.Errorf("KREACTOR1016 event mask substitution")
	}
	if err := validateReactorBufferProfileV1(value, kind); err != nil {
		return err
	}
	if kind == ReactorOperationHostIPCReadV1 || kind == ReactorOperationHostIPCWriteV1 {
		packet, ok := IPCPacketProfileContractV1(IPCPacketProfileV1(value.IPCPacketProfile))
		if !ok || value.IPCPacketProfile == uint32(IPCPacketNoneV1) ||
			value.IPCPacketCapacity != packet.PacketCapacity ||
			value.IPCStagingSlotHandle == 0 || value.IPCSessionHandle == 0 {
			return fmt.Errorf("KREACTOR1017 IPC packet profile mismatch")
		}
		control, ok := IPCAncillaryControlCapacityV1(
			IPCAncillaryProfileV1(value.IPCAncillaryProfile),
		)
		if !ok || value.IPCControlCapacity != control {
			return fmt.Errorf("KREACTOR1018 IPC ancillary profile mismatch")
		}
		ancillary := IPCAncillaryProfileV1(value.IPCAncillaryProfile)
		if kind == ReactorOperationHostIPCReadV1 {
			if ancillary != IPCAncillaryReceiveCredentialsOnlyV1 &&
				ancillary != IPCAncillaryReceiveCredentialsOneFDV1 &&
				ancillary != IPCAncillaryReceiveExactOneFDOnlyV1 {
				return fmt.Errorf(
					"KREACTOR1019 receive ancillary profile is not destructive-receive compatible",
				)
			}
		} else if ancillary != IPCAncillaryNoneV1 && ancillary != IPCAncillarySendExactOneFDV1 {
			return fmt.Errorf("KREACTOR1020 send ancillary profile mismatch")
		}
		withTransientRight := ancillary == IPCAncillarySendExactOneFDV1 ||
			ancillary == IPCAncillaryReceiveCredentialsOneFDV1 ||
			ancillary == IPCAncillaryReceiveExactOneFDOnlyV1
		if withTransientRight {
			if IPCRightsPolicyV1(value.IPCRightsPolicy) != IPCRightsTransientSealedDataV1 ||
				value.TransientFDLeaseHandle == 0 || value.TransferObjectHandle == 0 {
				return fmt.Errorf("KREACTOR1021 transient right authority mismatch")
			}
		} else if IPCRightsPolicyV1(value.IPCRightsPolicy) != IPCRightsForbidV1 ||
			value.TransientFDLeaseHandle != 0 || value.TransferObjectHandle != 0 {
			return fmt.Errorf("KREACTOR1022 forbidden-right profile contains transfer authority")
		}
	} else if value.IPCSessionHandle != 0 || value.IPCStagingSlotHandle != 0 ||
		value.IPCPacketCapacity != 0 || value.IPCPacketProfile != 0 ||
		value.IPCAncillaryProfile != 0 || value.IPCControlCapacity != 0 ||
		value.IPCRightsPolicy != 0 || value.TransientFDLeaseHandle != 0 ||
		value.TransferObjectHandle != 0 {
		return fmt.Errorf("KREACTOR1023 non-IPC descriptor contains IPC fields")
	}
	readLike := kind == ReactorOperationSignalV1 || kind == ReactorOperationTimerV1 ||
		kind == ReactorOperationNetworkReadV1 || kind == ReactorOperationFileWatchV1 ||
		kind == ReactorOperationHostIPCReadV1 || shadowOperation
	writeLike := kind == ReactorOperationNetworkWriteV1 || kind == ReactorOperationHostIPCWriteV1
	if (readLike && value.PayloadDigest != ([32]byte{})) ||
		(writeLike && value.PayloadDigest == ([32]byte{})) {
		return fmt.Errorf("KREACTOR1032 per-kind payload digest profile mismatch")
	}
	return nil
}

func reactorOperationEventsV1(kind ReactorOperationKindV1) (uint32, bool) {
	switch kind {
	case ReactorOperationSignalV1, ReactorOperationTimerV1, ReactorOperationFileWatchV1:
		return 0x40000019, true
	case ReactorOperationNetworkReadV1, ReactorOperationHostIPCReadV1:
		return 0x40002019, true
	case ReactorOperationNetworkWriteV1, ReactorOperationHostIPCWriteV1:
		return 0x4000001c, true
	case ReactorOperationShadowMapV1, ReactorOperationShadowUnmapV1:
		return 0, true
	default:
		return 0, false
	}
}

func validateReactorBufferProfileV1(
	value *KernelReactorDescriptorV1,
	kind ReactorOperationKindV1,
) error {
	switch kind {
	case ReactorOperationSignalV1:
		if value.PinnedBufferPtr == 0 || value.PinnedBufferBytes != 128 {
			return fmt.Errorf("KREACTOR1024 SIGNAL buffer must be exactly 128 bytes")
		}
	case ReactorOperationTimerV1:
		if value.PinnedBufferPtr == 0 || value.PinnedBufferBytes != 8 || value.DeadlineNS == 0 {
			return fmt.Errorf("KREACTOR1025 TIMER buffer or deadline mismatch")
		}
	case ReactorOperationNetworkReadV1, ReactorOperationNetworkWriteV1:
		if value.PinnedBufferPtr == 0 || value.PinnedBufferBytes == 0 ||
			value.PinnedBufferBytes > 65536 {
			return fmt.Errorf("KREACTOR1026 network buffer is outside 1..65536")
		}
	case ReactorOperationFileWatchV1:
		if value.PinnedBufferPtr == 0 || value.PinnedBufferBytes < 16 ||
			value.PinnedBufferBytes > 65536 {
			return fmt.Errorf("KREACTOR1027 file-watch buffer is outside 16..65536")
		}
	case ReactorOperationHostIPCReadV1, ReactorOperationHostIPCWriteV1:
		if value.PinnedBufferPtr != 0 || value.PinnedBufferBytes != 0 {
			return fmt.Errorf("KREACTOR1028 Host IPC must use its reserved staging slot")
		}
	case ReactorOperationShadowMapV1, ReactorOperationShadowUnmapV1:
		if value.PinnedBufferPtr != 0 || value.PinnedBufferBytes != 0 {
			return fmt.Errorf("KREACTOR1029 shadow operation cannot carry a pinned buffer")
		}
	}
	return nil
}

func ValidateKernelBlockingDescriptorTemplateV1(value *KernelBlockingDescriptorV1) error {
	if value == nil {
		return fmt.Errorf("KBLOCK1001 missing descriptor")
	}
	if value.Control.Load() != 0 || value.CancelWord.Load() != 0 {
		return fmt.Errorf("KBLOCK1002 descriptor control is nonzero")
	}
	if value.OperationKind < uint32(BlockingOperationOpenat2V1) ||
		value.OperationKind > uint32(BlockingOperationCloseV1) {
		return fmt.Errorf("KBLOCK1003 unknown operation kind")
	}
	if BlockingFlagV1(value.Flags)&^(BlockingFlagNofollowV1|BlockingFlagDirectoryBeneathV1|
		BlockingFlagReadOnlyV1|BlockingFlagWriteExistingV1) != 0 {
		return fmt.Errorf("KBLOCK1004 unknown descriptor flag")
	}
	if value.ContractDigest != mustExecutionKernelDigestV1(KernelBlockingContractSHA256V1) {
		return fmt.Errorf("KBLOCK1005 descriptor contract digest mismatch")
	}
	if _, _, ok := DecodeKernelHandleV1(value.DomainHandle); !ok {
		return fmt.Errorf("KBLOCK1006 invalid domain handle")
	}
	actorOwner := value.ActorSlotPtr != 0 && value.ActorGeneration != 0 &&
		value.OwnerWorkerHandle == 0
	coordinatorOwner := value.ActorSlotPtr == 0 && value.ActorGeneration == 0 &&
		value.OwnerWorkerHandle != 0
	if !actorOwner && !coordinatorOwner {
		return fmt.Errorf("KBLOCK1007 owner profile mismatch")
	}
	if value.OperationCookie == 0 || value.ScopeGeneration == 0 || value.PinnedLeaseHandle == 0 ||
		value.ResultPtr == 0 || value.ResultPtr%64 != 0 ||
		value.ResultBytes != KernelBlockingCompletionBytesV1 {
		return fmt.Errorf("KBLOCK1008 descriptor identity or result mismatch")
	}
	if value.DeadlineNS == ^uint64(0) || value.DirFD != -1 || value.FD != -1 {
		return fmt.Errorf("KBLOCK1009 deadline or unresolved raw-fd template mismatch")
	}
	if value.ReservedZero1 != ([16]byte{}) {
		return fmt.Errorf("KBLOCK1010 reserved bytes are nonzero")
	}
	if err := validateBlockingOperationProfileV1(value, BlockingOperationKindV1(value.OperationKind)); err != nil {
		return err
	}
	return nil
}

func validateBlockingOperationProfileV1(
	value *KernelBlockingDescriptorV1,
	kind BlockingOperationKindV1,
) error {
	validHandle := func(handle uint64) bool {
		_, _, ok := DecodeKernelHandleV1(handle)
		return ok
	}
	pathZero := value.PathPtr == 0 && value.PathBytes == 0
	bufferZero := value.BufferPtr == 0 && value.BufferBytes == 0 && value.RequestedBytes == 0
	switch kind {
	case BlockingOperationOpenat2V1:
		if (value.Flags != 7 && value.Flags != 11) || !validHandle(value.DirFDCapabilityHandle) ||
			!validHandle(value.FDCapabilityHandle) || value.PathPtr == 0 ||
			value.PathBytes == 0 || value.PathBytes > 4095 || !bufferZero || value.FileOffset != 0 ||
			value.InputDigest == ([32]byte{}) {
			return fmt.Errorf("KBLOCK1011 OPENAT2 operation profile mismatch")
		}
	case BlockingOperationPreadV1:
		if value.Flags != uint32(BlockingFlagReadOnlyV1) || value.DirFDCapabilityHandle != 0 ||
			!validHandle(value.FDCapabilityHandle) || !pathZero || value.BufferPtr == 0 ||
			value.BufferBytes == 0 || value.BufferBytes > 67108864 || value.RequestedBytes == 0 ||
			value.RequestedBytes > value.BufferBytes || value.InputDigest != ([32]byte{}) {
			return fmt.Errorf("KBLOCK1012 PREAD operation profile mismatch")
		}
	case BlockingOperationPwriteV1:
		if value.Flags != uint32(BlockingFlagWriteExistingV1) || value.DirFDCapabilityHandle != 0 ||
			!validHandle(value.FDCapabilityHandle) || !pathZero || value.BufferPtr == 0 ||
			value.BufferBytes == 0 || value.BufferBytes > 67108864 || value.RequestedBytes == 0 ||
			value.RequestedBytes > value.BufferBytes || value.InputDigest == ([32]byte{}) {
			return fmt.Errorf("KBLOCK1013 PWRITE operation profile mismatch")
		}
	case BlockingOperationFsyncV1:
		if value.Flags != 0 || value.DirFDCapabilityHandle != 0 ||
			!validHandle(value.FDCapabilityHandle) || !pathZero || !bufferZero ||
			value.FileOffset != 0 || value.InputDigest != ([32]byte{}) {
			return fmt.Errorf("KBLOCK1014 FSYNC operation profile mismatch")
		}
	case BlockingOperationFstatV1:
		if value.Flags != 0 || value.DirFDCapabilityHandle != 0 ||
			!validHandle(value.FDCapabilityHandle) || !pathZero || value.FileOffset != 0 ||
			value.BufferPtr == 0 || value.BufferBytes != 64 || value.RequestedBytes != 64 ||
			value.InputDigest != ([32]byte{}) {
			return fmt.Errorf("KBLOCK1015 FSTAT operation profile mismatch")
		}
	case BlockingOperationCloseV1:
		if value.Flags != 0 || value.DirFDCapabilityHandle != 0 ||
			!validHandle(value.FDCapabilityHandle) || !pathZero || !bufferZero ||
			value.FileOffset != 0 || value.InputDigest != ([32]byte{}) {
			return fmt.Errorf("KBLOCK1016 CLOSE operation profile mismatch")
		}
	default:
		return fmt.Errorf("KBLOCK1017 unknown Blocking I/O operation")
	}
	return nil
}

// KernelReactorDescriptorModelV1 owns one fixed Reactor descriptor/completion
// pair. All lifecycle arbitration is performed with the complete packed
// control word; generation and state are never mutated independently.
type KernelReactorDescriptorModelV1 struct {
	Descriptor        KernelReactorDescriptorV1
	Completion        KernelReactorCompletionV1
	slot              uint32
	capability        *FdCapabilitySlotModelV1
	registration      *ReactorRegistrationModelV1
	capabilityRefHeld bool
	directionReserved bool
	directionAttached bool
	direction         ReactorDirectionV1
	mu                sync.Mutex
}

func NewKernelReactorDescriptorModelV1(
	slot uint32,
	generation uint32,
) (*KernelReactorDescriptorModelV1, error) {
	if slot >= ReactorCapacityV1 || generation == 0 {
		return nil, fmt.Errorf("KREACTOR1101 descriptor slot or generation exceeds the fixed arena")
	}
	model := &KernelReactorDescriptorModelV1{slot: slot}
	control, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorFreeV1), generation)
	completion, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	cancel, _ := PackCancelWordV1(generation, 0)
	model.Descriptor.Control.Store(control)
	model.Descriptor.CancelWord.Store(cancel)
	model.Completion.Control.Store(completion)
	return model, nil
}

func (model *KernelReactorDescriptorModelV1) PrepareV1(
	template *KernelReactorDescriptorV1,
) (uint64, error) {
	if model == nil {
		return 0, fmt.Errorf("KREACTOR1102 missing descriptor model")
	}
	if err := ValidateKernelReactorDescriptorTemplateV1(template); err != nil {
		return 0, err
	}
	kind := ReactorOperationKindV1(template.OperationKind)
	if kind != ReactorOperationShadowMapV1 && kind != ReactorOperationShadowUnmapV1 {
		return 0, fmt.Errorf("KREACTOR1145 fd operation requires capability-bound preparation")
	}
	return model.prepareValidatedV1(template, nil, nil)
}

func (model *KernelReactorDescriptorModelV1) PrepareWithCapabilityV1(
	template *KernelReactorDescriptorV1,
	capability *FdCapabilitySlotModelV1,
	registration *ReactorRegistrationModelV1,
) (uint64, error) {
	if model == nil || capability == nil || capability.FdCapabilityV1 == nil ||
		registration == nil {
		return 0, fmt.Errorf("KREACTOR1146 missing fd authority")
	}
	if err := ValidateKernelReactorDescriptorTemplateV1(template); err != nil {
		return 0, err
	}
	kind := ReactorOperationKindV1(template.OperationKind)
	if kind == ReactorOperationShadowMapV1 || kind == ReactorOperationShadowUnmapV1 {
		return 0, fmt.Errorf("KREACTOR1147 shadow operation cannot acquire fd authority")
	}
	direction, ok := reactorOperationDirectionV1(kind)
	if !ok {
		return 0, fmt.Errorf("KREACTOR1155 operation has no epoll direction")
	}
	if err := capability.AcquireRefV1(); err != nil {
		return 0, err
	}
	release := true
	defer func() {
		if release {
			_ = capability.ReleaseRefV1()
		}
	}()
	if err := validateReactorCapabilityProfileV1(template, capability); err != nil {
		return 0, err
	}
	if err := registration.ValidateCapabilityBindingV1(
		template.FDCapabilityHandle,
		template.FD,
	); err != nil {
		return 0, err
	}
	handle, err := model.prepareValidatedV1(template, capability, registration)
	if err != nil {
		return 0, err
	}
	if err := model.reserveDirectionV1(handle, direction); err != nil {
		if rollbackErr := model.rollbackUnpublishedPreparationV1(handle); rollbackErr != nil {
			return 0, fmt.Errorf(
				"KREACTOR1168 direction reservation failed and rollback was corrupt: %v; %w",
				rollbackErr,
				err,
			)
		}
		return 0, err
	}
	release = false
	return handle, nil
}

func (model *KernelReactorDescriptorModelV1) reserveDirectionV1(
	handle uint64,
	direction ReactorDirectionV1,
) error {
	model.mu.Lock()
	defer model.mu.Unlock()
	if !model.capabilityRefHeld || model.registration == nil || model.directionReserved ||
		model.directionAttached {
		return fmt.Errorf("KREACTOR1169 fd direction cannot be reserved")
	}
	if _, err := model.validateHandleStateV1(handle, ReactorDescriptorReservedV1); err != nil {
		return err
	}
	if err := model.registration.ReserveDirectionV1(
		direction,
		handle,
		model.Descriptor.Events,
	); err != nil {
		return err
	}
	model.direction = direction
	model.directionReserved = true
	return nil
}

func (model *KernelReactorDescriptorModelV1) rollbackUnpublishedPreparationV1(
	handle uint64,
) error {
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleStateV1(handle, ReactorDescriptorReservedV1)
	if err != nil {
		return err
	}
	reserved, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorReservedV1), generation)
	free, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorFreeV1), generation)
	clearKernelReactorDescriptorPayloadV1(&model.Descriptor)
	cancel, _ := PackCancelWordV1(generation, 0)
	model.Descriptor.CancelWord.Store(cancel)
	model.capability = nil
	model.registration = nil
	model.capabilityRefHeld = false
	model.direction = 0
	if !model.Descriptor.Control.CompareAndSwap(reserved, free) {
		return fmt.Errorf("KREACTOR1170 unpublished RESERVED rollback CAS lost")
	}
	return nil
}

func (model *KernelReactorDescriptorModelV1) prepareValidatedV1(
	template *KernelReactorDescriptorV1,
	capability *FdCapabilitySlotModelV1,
	registration *ReactorRegistrationModelV1,
) (uint64, error) {
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.capabilityRefHeld || model.directionReserved || model.directionAttached {
		return 0, fmt.Errorf("KREACTOR1148 descriptor retained stale fd authority")
	}
	old := model.Descriptor.Control.Load()
	state, generation, ok := UnpackNativeDescriptorControlV1(old)
	if !ok || NativeDescriptorStateV1(state) != ReactorDescriptorFreeV1 {
		return 0, fmt.Errorf("KREACTOR1103 descriptor is not FREE")
	}
	freeCompletion, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	if model.Completion.Control.Load() != freeCompletion {
		return 0, fmt.Errorf("KREACTOR1104 completion is not FREE at the descriptor generation")
	}
	reserved, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorReservedV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(old, reserved) {
		return 0, fmt.Errorf("KREACTOR1105 FREE to RESERVED full-control CAS lost")
	}
	copyKernelReactorDescriptorPayloadV1(&model.Descriptor, template)
	cancel, _ := PackCancelWordV1(generation, 0)
	model.Descriptor.CancelWord.Store(cancel)
	model.capability = capability
	model.registration = registration
	model.capabilityRefHeld = capability != nil
	return EncodeKernelHandleV1(generation, model.slot+1), nil
}

func validateReactorCapabilityProfileV1(
	descriptor *KernelReactorDescriptorV1,
	capability *FdCapabilitySlotModelV1,
) error {
	if descriptor == nil || capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KREACTOR1149 fd capability handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	if !ok || state != FdCapabilityOpenV1 || refs == 0 || record.RawFD != descriptor.FD ||
		record.OwnerDomainHandle != descriptor.DomainHandle || record.IdentityDigest == ([32]byte{}) {
		return fmt.Errorf("KREACTOR1150 fd capability identity is not live and bound")
	}
	kind := ReactorOperationKindV1(descriptor.OperationKind)
	class := FdCapabilityClassV1(record.Class)
	access := FdCapabilityAccessV1(record.Access)
	readable := access == FdCapabilityAccessReadV1 || access == FdCapabilityAccessReadWriteV1
	writable := access == FdCapabilityAccessWriteV1 || access == FdCapabilityAccessReadWriteV1
	valid := false
	switch kind {
	case ReactorOperationSignalV1:
		valid = class == FdCapabilityClassSignalfdV1 && readable
	case ReactorOperationTimerV1:
		valid = class == FdCapabilityClassTimerfdV1 && readable &&
			FdInternalSourceFlagV1(record.Flags) != FdInternalDeadlineTimerV1
	case ReactorOperationNetworkReadV1:
		valid = class == FdCapabilityClassStreamV1 && readable
	case ReactorOperationNetworkWriteV1:
		valid = class == FdCapabilityClassStreamV1 && writable
	case ReactorOperationFileWatchV1:
		valid = class == FdCapabilityClassInotifyV1 && readable
	case ReactorOperationHostIPCReadV1:
		valid = class == FdCapabilityClassSeqpacketV1 && readable
	case ReactorOperationHostIPCWriteV1:
		valid = class == FdCapabilityClassSeqpacketV1 && writable
	}
	if !valid {
		return fmt.Errorf("KREACTOR1151 wrong fd class, access or structured-deadline authority")
	}
	return nil
}

func (model *KernelReactorDescriptorModelV1) SubmitV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1106 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.capabilityRefHeld && (!model.directionReserved || model.registration == nil ||
		model.directionAttached) {
		return fmt.Errorf("KREACTOR1152 fd operation lacks its prepublished direction reservation")
	}
	return model.transitionV1(handle, ReactorDescriptorReservedV1, ReactorDescriptorArmedV1)
}

func (model *KernelReactorDescriptorModelV1) AttachRegistrationV1(
	handle uint64,
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1153 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if !model.capabilityRefHeld || model.capability == nil || model.registration == nil ||
		!model.directionReserved || model.directionAttached {
		return fmt.Errorf("KREACTOR1154 fd authority is not prepared exactly once")
	}
	if _, err := model.validateHandleStateV1(handle, ReactorDescriptorArmedV1); err != nil {
		return err
	}
	if err := model.validateReactorAuthorityV1(handle, false); err != nil {
		return fmt.Errorf("KREACTOR1175 pre-attach authority validation failed: %w", err)
	}
	if err := model.registration.AttachV1(
		model.direction,
		handle,
		model.Descriptor.Events,
		observation,
	); err != nil {
		if failure, ok := err.(*reactorEpollAttachFailureV1); ok && !failure.fatal {
			model.directionReserved = false
			model.direction = 0
			return model.publishAttachFailureV1(handle, failure.positiveErrno)
		}
		return err
	}
	model.directionAttached = true
	return nil
}

func (model *KernelReactorDescriptorModelV1) publishAttachFailureV1(
	handle uint64,
	positiveErrno uint32,
) error {
	if positiveErrno == 0 {
		return fmt.Errorf("KREACTOR1176 epoll ADD failure lacks a positive errno")
	}
	generation, err := model.validateHandleStateV1(handle, ReactorDescriptorArmedV1)
	if err != nil {
		return err
	}
	building, err := beginNativeCompletionV1(&model.Completion.Control, generation)
	if err != nil {
		return err
	}
	armed, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorArmedV1), generation)
	completing, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorCompletingV1), generation)
	completed, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorCompletedV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(armed, completing) ||
		!model.Descriptor.Control.CompareAndSwap(completing, completed) {
		free, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
		model.Completion.Control.CompareAndSwap(building, free)
		return fmt.Errorf("KREACTOR1177 failed epoll ADD did not own the terminal transition")
	}
	model.Completion.DescriptorHandle = handle
	model.Completion.Status = int32(ExecStatusOSErrorV1)
	model.Completion.Detail = positiveErrno
	model.Completion.OperationCookie = model.Descriptor.OperationCookie
	model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
	model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
	model.Completion.IPCSessionHandle = model.Descriptor.IPCSessionHandle
	model.Completion.TransientFDLeaseHandle = model.Descriptor.TransientFDLeaseHandle
	model.Completion.TransferObjectHandle = model.Descriptor.TransferObjectHandle
	return publishNativeCompletionV1(&model.Completion.Control, building, generation)
}

func reactorOperationDirectionV1(kind ReactorOperationKindV1) (ReactorDirectionV1, bool) {
	switch kind {
	case ReactorOperationSignalV1, ReactorOperationTimerV1, ReactorOperationNetworkReadV1,
		ReactorOperationFileWatchV1, ReactorOperationHostIPCReadV1:
		return ReactorDirectionReadV1, true
	case ReactorOperationNetworkWriteV1, ReactorOperationHostIPCWriteV1:
		return ReactorDirectionWriteV1, true
	default:
		return 0, false
	}
}

func (model *KernelReactorDescriptorModelV1) ClaimV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1107 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if model.capabilityRefHeld {
		if err := model.validateReactorAuthorityV1(handle, true); err != nil {
			return fmt.Errorf("KREACTOR1172 pre-syscall authority validation failed: %w", err)
		}
	}
	if _, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load()); !ok || reason != 0 {
		return fmt.Errorf("KREACTOR1108 descriptor cancellation closed before claim")
	}
	if err := model.transitionV1(handle, ReactorDescriptorArmedV1, ReactorDescriptorCompletingV1); err != nil {
		return err
	}
	if cancelGeneration, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load()); !ok ||
		cancelGeneration != generation ||
		reason != 0 {
		completing, _ := PackNativeDescriptorControlV1(
			uint8(ReactorDescriptorCompletingV1),
			generation,
		)
		canceling, _ := PackNativeDescriptorControlV1(
			uint8(ReactorDescriptorCancelingV1),
			generation,
		)
		if !model.Descriptor.Control.CompareAndSwap(completing, canceling) {
			requested, _ := PackNativeDescriptorControlV1(
				uint8(ReactorDescriptorCancelRequestedV1),
				generation,
			)
			if !model.Descriptor.Control.CompareAndSwap(requested, canceling) {
				return fmt.Errorf("KREACTOR1109 post-claim cancellation arbitration failed")
			}
		}
		return fmt.Errorf("KREACTOR1110 descriptor canceled before syscall entry")
	}
	return nil
}

func (model *KernelReactorDescriptorModelV1) CancelV1(
	handle uint64,
	reason CancelReasonV1,
) error {
	if model == nil || reason < CancelReasonUserV1 || reason > CancelReasonDeadlineV1 {
		return fmt.Errorf("KREACTOR1111 invalid cancellation request")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if model.capabilityRefHeld {
		if err := model.validateReactorAuthorityV1(handle, true); err != nil {
			return fmt.Errorf("KREACTOR1173 pre-completion authority validation failed: %w", err)
		}
	}
	open, _ := PackCancelWordV1(generation, 0)
	closed, _ := PackCancelWordV1(generation, reason)
	if !model.Descriptor.CancelWord.CompareAndSwap(open, closed) {
		return fmt.Errorf("KREACTOR1112 cancellation reason already published")
	}
	for {
		old := model.Descriptor.Control.Load()
		state, currentGeneration, ok := UnpackNativeDescriptorControlV1(old)
		if !ok || currentGeneration != generation {
			return fmt.Errorf("KREACTOR1113 stale cancellation generation")
		}
		var next NativeDescriptorStateV1
		switch NativeDescriptorStateV1(state) {
		case ReactorDescriptorReservedV1, ReactorDescriptorArmedV1:
			next = ReactorDescriptorCancelingV1
		case ReactorDescriptorCompletingV1:
			next = ReactorDescriptorCancelRequestedV1
		case ReactorDescriptorCancelingV1, ReactorDescriptorCancelRequestedV1:
			return nil
		default:
			return fmt.Errorf("KREACTOR1114 descriptor state is not cancelable")
		}
		nextControl, _ := PackNativeDescriptorControlV1(uint8(next), generation)
		if model.Descriptor.Control.CompareAndSwap(old, nextControl) {
			return nil
		}
	}
}

func (model *KernelReactorDescriptorModelV1) RearmAfterEAGAINV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1115 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.capabilityRefHeld {
		return fmt.Errorf("KREACTOR1160 fd operation requires generation-bound epoll rearm")
	}
	return model.rearmAfterEAGAINV1(handle, nil)
}

func (model *KernelReactorDescriptorModelV1) RearmRegisteredAfterEAGAINV1(
	handle uint64,
	observation ReactorEpollCtlObservationV1,
) error {
	token, err := model.PrepareRegisteredRearmAfterEAGAINV1(handle)
	if err != nil {
		return err
	}
	return model.CommitRegisteredRearmAfterEAGAINV1(token, observation)
}

// ReactorEAGAINRearmTokenV1 authenticates the exact descriptor/registration
// pair across the sole reactor's epoll MOD. Cancellation may linearize between
// Prepare and Commit; Commit then preserves CANCEL_REQUESTED for detach and
// terminal publication instead of reviving ARMED.
type ReactorEAGAINRearmTokenV1 struct {
	DescriptorHandle   uint64
	FDCapabilityHandle uint64
	EventToken         uint64
	RawFD              int32
	Mask               uint32
	Direction          ReactorDirectionV1
}

func (model *KernelReactorDescriptorModelV1) PrepareRegisteredRearmAfterEAGAINV1(
	handle uint64,
) (ReactorEAGAINRearmTokenV1, error) {
	if model == nil {
		return ReactorEAGAINRearmTokenV1{}, fmt.Errorf("KREACTOR1161 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if !model.capabilityRefHeld || !model.directionAttached || model.registration == nil {
		return ReactorEAGAINRearmTokenV1{}, fmt.Errorf(
			"KREACTOR1162 fd operation lacks an attached registration",
		)
	}
	generation, err := model.validateHandleStateV1(handle, ReactorDescriptorCompletingV1)
	if err != nil {
		return ReactorEAGAINRearmTokenV1{}, err
	}
	cancelGeneration, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load())
	if !ok || cancelGeneration != generation || reason != 0 {
		return ReactorEAGAINRearmTokenV1{}, fmt.Errorf(
			"KREACTOR1117 closed cancellation forbids EAGAIN rearm",
		)
	}
	if err := model.validateReactorAuthorityV1(handle, true); err != nil {
		return ReactorEAGAINRearmTokenV1{}, fmt.Errorf(
			"KREACTOR1178 pre-rearm authority validation failed: %w",
			err,
		)
	}
	return ReactorEAGAINRearmTokenV1{
		DescriptorHandle:   handle,
		FDCapabilityHandle: model.Descriptor.FDCapabilityHandle,
		EventToken:         model.registration.Record.EventToken,
		RawFD:              model.Descriptor.FD,
		Mask:               model.Descriptor.Events,
		Direction:          model.direction,
	}, nil
}

func (model *KernelReactorDescriptorModelV1) CommitRegisteredRearmAfterEAGAINV1(
	token ReactorEAGAINRearmTokenV1,
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1179 missing descriptor model")
	}
	model.mu.Lock()
	if err := model.validateRearmTokenV1(token); err != nil {
		model.mu.Unlock()
		return err
	}
	registration := model.registration
	model.mu.Unlock()
	if err := registration.RearmV1(observation); err != nil {
		return err
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if err := model.validateRearmTokenV1(token); err != nil {
		return err
	}
	generation, _, _ := DecodeKernelHandleV1(token.DescriptorHandle)
	completing, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorCompletingV1), generation)
	armed, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorArmedV1), generation)
	if model.Descriptor.Control.CompareAndSwap(completing, armed) {
		return nil
	}
	state, currentGeneration, ok := UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	cancelGeneration, reason, cancelOK := UnpackCancelWordV1(model.Descriptor.CancelWord.Load())
	if ok && currentGeneration == generation &&
		NativeDescriptorStateV1(state) == ReactorDescriptorCancelRequestedV1 &&
		cancelOK &&
		cancelGeneration == generation &&
		reason != 0 {
		return fmt.Errorf("KREACTOR1181 EAGAIN rearm lost to cancellation; detach is required")
	}
	return fmt.Errorf("KREACTOR1182 EAGAIN rearm lost to an invalid descriptor state")
}

func (model *KernelReactorDescriptorModelV1) validateRearmTokenV1(
	token ReactorEAGAINRearmTokenV1,
) error {
	if token.DescriptorHandle == 0 || token.FDCapabilityHandle == 0 || token.EventToken == 0 ||
		token.RawFD < 0 || token.Mask == 0 || token.Direction == 0 ||
		model.registration == nil || model.capability == nil || !model.capabilityRefHeld ||
		!model.directionAttached || !model.directionReserved ||
		token.FDCapabilityHandle != model.Descriptor.FDCapabilityHandle ||
		token.EventToken != model.registration.Record.EventToken || token.RawFD != model.Descriptor.FD ||
		token.Mask != model.Descriptor.Events || token.Direction != model.direction {
		return fmt.Errorf("KREACTOR1180 EAGAIN rearm token substitution")
	}
	if _, err := model.validateHandleV1(token.DescriptorHandle); err != nil {
		return err
	}
	return model.validateReactorAuthorityV1(token.DescriptorHandle, true)
}

func (model *KernelReactorDescriptorModelV1) rearmAfterEAGAINV1(
	handle uint64,
	observation *ReactorEpollCtlObservationV1,
) error {
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	cancelGeneration, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load())
	if !ok || cancelGeneration != generation {
		return fmt.Errorf("KREACTOR1116 cancel-word generation substitution")
	}
	if reason != 0 {
		for _, state := range []NativeDescriptorStateV1{
			ReactorDescriptorCompletingV1,
			ReactorDescriptorCancelRequestedV1,
		} {
			old, _ := PackNativeDescriptorControlV1(uint8(state), generation)
			canceling, _ := PackNativeDescriptorControlV1(
				uint8(ReactorDescriptorCancelingV1),
				generation,
			)
			if model.Descriptor.Control.CompareAndSwap(old, canceling) {
				return fmt.Errorf("KREACTOR1117 closed cancellation forbids EAGAIN rearm")
			}
		}
		return fmt.Errorf("KREACTOR1118 EAGAIN cancellation state mismatch")
	}
	if observation != nil {
		if err := model.registration.RearmV1(*observation); err != nil {
			return err
		}
	}
	return model.transitionV1(handle, ReactorDescriptorCompletingV1, ReactorDescriptorArmedV1)
}

func (model *KernelReactorDescriptorModelV1) CompleteV1(
	handle uint64,
	result KernelReactorSyscallResultV1,
) error {
	return model.completeV1(handle, result, nil)
}

func (model *KernelReactorDescriptorModelV1) CompleteRegisteredV1(
	handle uint64,
	result KernelReactorSyscallResultV1,
	detachObservation ReactorEpollCtlObservationV1,
) error {
	return model.completeV1(handle, result, &detachObservation)
}

func (model *KernelReactorDescriptorModelV1) completeV1(
	handle uint64,
	result KernelReactorSyscallResultV1,
	detachObservation *ReactorEpollCtlObservationV1,
) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1119 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	flags, outputDigest, err := validateKernelReactorSyscallResultV1(
		&model.Descriptor,
		result,
	)
	if err != nil {
		return err
	}
	if model.capabilityRefHeld &&
		(model.registration == nil || !model.directionAttached || detachObservation == nil) {
		return fmt.Errorf(
			"KREACTOR1158 terminal fd completion lacks detach-before-publication proof",
		)
	}
	if !model.capabilityRefHeld && detachObservation != nil {
		return fmt.Errorf("KREACTOR1159 shadow completion supplied an epoll detach")
	}
	if model.capabilityRefHeld {
		if err := model.registration.DetachV1(model.direction, *detachObservation); err != nil {
			return err
		}
		model.directionReserved = false
		model.directionAttached = false
	}
	building, err := beginNativeCompletionV1(&model.Completion.Control, generation)
	if err != nil {
		return err
	}
	var predecessor NativeDescriptorStateV1
	for _, state := range []NativeDescriptorStateV1{
		ReactorDescriptorCompletingV1,
		ReactorDescriptorCancelRequestedV1,
	} {
		old, _ := PackNativeDescriptorControlV1(uint8(state), generation)
		completed, _ := PackNativeDescriptorControlV1(
			uint8(ReactorDescriptorCompletedV1),
			generation,
		)
		if model.Descriptor.Control.CompareAndSwap(old, completed) {
			predecessor = state
			break
		}
	}
	if predecessor == 0 {
		free, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
		model.Completion.Control.CompareAndSwap(building, free)
		return fmt.Errorf("KREACTOR1120 descriptor is not COMPLETING or CANCEL_REQUESTED")
	}
	if predecessor == ReactorDescriptorCancelRequestedV1 {
		flags |= ReactorCompletionCancellationObservedV1
	}
	model.Completion.DescriptorHandle = handle
	model.Completion.Status = int32(result.Status)
	model.Completion.Detail = result.Detail
	model.Completion.Flags = uint32(flags)
	model.Completion.CompletedBytes = result.CompletedBytes
	model.Completion.OperationCookie = model.Descriptor.OperationCookie
	model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
	model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
	model.Completion.OutputDigest = outputDigest
	model.Completion.IPCTransferDisposition = uint32(result.IPCTransferDisposition)
	model.Completion.IPCAncillaryCount = result.IPCAncillaryCount
	model.Completion.IPCSessionHandle = model.Descriptor.IPCSessionHandle
	model.Completion.TransientFDLeaseHandle = model.Descriptor.TransientFDLeaseHandle
	model.Completion.TransferObjectHandle = model.Descriptor.TransferObjectHandle
	return publishNativeCompletionV1(&model.Completion.Control, building, generation)
}

func (model *KernelReactorDescriptorModelV1) validateReactorAuthorityV1(
	handle uint64,
	attached bool,
) error {
	if model.capability == nil || model.capability.FdCapabilityV1 == nil ||
		model.registration == nil || !model.capabilityRefHeld || !model.directionReserved ||
		model.directionAttached != attached {
		return fmt.Errorf("KREACTOR1174 retained fd authority mismatch")
	}
	if err := validateReactorCapabilityProfileV1(&model.Descriptor, model.capability); err != nil {
		return err
	}
	if err := model.registration.ValidateCapabilityBindingV1(
		model.Descriptor.FDCapabilityHandle,
		model.Descriptor.FD,
	); err != nil {
		return err
	}
	return model.registration.ValidateDirectionV1(
		model.direction,
		handle,
		model.Descriptor.Events,
		attached,
	)
}

func validateKernelReactorSyscallResultV1(
	descriptor *KernelReactorDescriptorV1,
	result KernelReactorSyscallResultV1,
) (ReactorCompletionFlagV1, [32]byte, error) {
	if descriptor == nil ||
		(result.Status != ExecStatusOKV1 && result.Status != ExecStatusOSErrorV1) ||
		(result.Status == ExecStatusOSErrorV1) != (result.Detail != 0) {
		return 0, [32]byte{}, fmt.Errorf("KREACTOR1128 invalid status or errno detail")
	}
	kind := ReactorOperationKindV1(descriptor.OperationKind)
	isOK := result.Status == ExecStatusOKV1
	if !isOK && (result.CompletedBytes != 0 || len(result.Output) != 0) {
		return 0, [32]byte{}, fmt.Errorf("KREACTOR1129 failing result exposes partial bytes")
	}
	flags := ReactorCompletionFlagV1(0)
	outputDigest := [32]byte{}
	noIPC := func() bool {
		return result.IPCTransferDisposition == IPCTransferNoneV1 && result.IPCAncillaryCount == 0
	}
	readResult := func(exact uint64, allowZero, allowPartial bool) error {
		if !isOK {
			return nil
		}
		if uint64(len(result.Output)) != result.CompletedBytes ||
			(!allowZero && result.CompletedBytes == 0) || result.CompletedBytes > exact {
			return fmt.Errorf("KREACTOR1130 read completion byte count mismatch")
		}
		if !allowPartial && result.CompletedBytes != exact &&
			!(allowZero && result.CompletedBytes == 0) {
			return fmt.Errorf("KREACTOR1131 forbidden partial read completion")
		}
		if allowPartial && result.CompletedBytes > 0 && result.CompletedBytes < exact {
			flags |= ReactorCompletionPartialResultV1
		}
		outputDigest = sha256.Sum256(result.Output)
		return nil
	}
	switch kind {
	case ReactorOperationSignalV1:
		if !noIPC() || (isOK && (result.CompletedBytes != 128 || len(result.Output) != 128)) {
			return 0, [32]byte{}, fmt.Errorf(
				"KREACTOR1132 SIGNAL completion must contain one exact signalfd record",
			)
		}
		if isOK {
			outputDigest = sha256.Sum256(result.Output)
		}
	case ReactorOperationTimerV1:
		if !noIPC() || (isOK && (result.CompletedBytes != 8 || len(result.Output) != 8)) {
			return 0, [32]byte{}, fmt.Errorf(
				"KREACTOR1133 TIMER completion must contain one exact timerfd record",
			)
		}
		if isOK {
			outputDigest = sha256.Sum256(result.Output)
		}
	case ReactorOperationNetworkReadV1:
		if !noIPC() {
			return 0, [32]byte{}, fmt.Errorf(
				"KREACTOR1134 NETWORK_READ contains IPC completion fields",
			)
		}
		if err := readResult(descriptor.PinnedBufferBytes, true, true); err != nil {
			return 0, [32]byte{}, err
		}
	case ReactorOperationNetworkWriteV1:
		if !noIPC() || len(result.Output) != 0 ||
			(isOK && (result.CompletedBytes == 0 || result.CompletedBytes > descriptor.PinnedBufferBytes)) {
			return 0, [32]byte{}, fmt.Errorf("KREACTOR1135 NETWORK_WRITE completion mismatch")
		}
		if isOK && result.CompletedBytes < descriptor.PinnedBufferBytes {
			flags |= ReactorCompletionPartialResultV1
		}
		outputDigest = descriptor.PayloadDigest
	case ReactorOperationFileWatchV1:
		if !noIPC() || (isOK && (uint64(len(result.Output)) != result.CompletedBytes ||
			!validInotifyRecordsV1(result.Output))) {
			return 0, [32]byte{}, fmt.Errorf(
				"KREACTOR1136 FILE_WATCH completion is not whole inotify records",
			)
		}
		if isOK {
			outputDigest = sha256.Sum256(result.Output)
		}
	case ReactorOperationHostIPCReadV1:
		if result.IPCTransferDisposition != IPCTransferNoneV1 ||
			(isOK && (result.CompletedBytes > descriptor.IPCPacketCapacity ||
				uint64(len(result.Output)) != result.CompletedBytes)) ||
			(!isOK && result.IPCAncillaryCount != 0) {
			return 0, [32]byte{}, fmt.Errorf("KREACTOR1137 HOST_IPC_READ completion mismatch")
		}
		if isOK {
			if !validIPCAncillaryCountV1(
				IPCAncillaryProfileV1(descriptor.IPCAncillaryProfile),
				result.CompletedBytes,
				result.IPCAncillaryCount,
			) {
				return 0, [32]byte{}, fmt.Errorf(
					"KREACTOR1138 HOST_IPC_READ ancillary count mismatch",
				)
			}
			outputDigest = sha256.Sum256(result.Output)
		}
	case ReactorOperationHostIPCWriteV1:
		if len(result.Output) != 0 {
			return 0, [32]byte{}, fmt.Errorf("KREACTOR1139 HOST_IPC_WRITE exposed output bytes")
		}
		withRight := IPCAncillaryProfileV1(
			descriptor.IPCAncillaryProfile,
		) == IPCAncillarySendExactOneFDV1
		if withRight {
			if result.IPCAncillaryCount != 1 ||
				(isOK && (result.CompletedBytes == 0 || result.CompletedBytes > descriptor.IPCPacketCapacity)) ||
				(!isOK && result.CompletedBytes != 0) {
				return 0, [32]byte{}, fmt.Errorf(
					"KREACTOR1140 transient HOST_IPC_WRITE completion mismatch",
				)
			}
			wantDisposition := IPCTransferNotTransferredV1
			if isOK && result.CompletedBytes == descriptor.IPCPacketCapacity {
				wantDisposition = IPCTransferRemoteOwnedV1
			} else if isOK {
				wantDisposition = IPCTransferOwnershipUncertainV1
			}
			if result.IPCTransferDisposition != wantDisposition {
				return 0, [32]byte{}, fmt.Errorf(
					"KREACTOR1141 transient transfer disposition mismatch",
				)
			}
		} else if result.IPCAncillaryCount != 0 || result.IPCTransferDisposition != IPCTransferNoneV1 ||
			(isOK && result.CompletedBytes != descriptor.IPCPacketCapacity) ||
			(!isOK && result.CompletedBytes != 0) {
			return 0, [32]byte{}, fmt.Errorf("KREACTOR1142 plain HOST_IPC_WRITE must be one exact packet")
		}
		outputDigest = descriptor.PayloadDigest
	case ReactorOperationShadowMapV1, ReactorOperationShadowUnmapV1:
		if !noIPC() || (isOK && (result.CompletedBytes != 32 || len(result.Output) != 32)) {
			return 0, [32]byte{}, fmt.Errorf(
				"KREACTOR1143 shadow completion must contain the exact result tuple",
			)
		}
		if isOK {
			outputDigest = sha256.Sum256(result.Output)
		}
	default:
		return 0, [32]byte{}, fmt.Errorf("KREACTOR1144 unknown operation kind")
	}
	return flags, outputDigest, nil
}

func validIPCAncillaryCountV1(
	profile IPCAncillaryProfileV1,
	completedBytes uint64,
	count uint32,
) bool {
	if completedBytes == 0 {
		return count == 0
	}
	switch profile {
	case IPCAncillaryNoneV1:
		return count == 0
	case IPCAncillaryReceiveCredentialsOnlyV1:
		return count == 1
	case IPCAncillaryReceiveCredentialsOneFDV1:
		return count == 1 || count == 2
	case IPCAncillaryReceiveExactOneFDOnlyV1:
		return count == 1
	default:
		return false
	}
}

func validInotifyRecordsV1(value []byte) bool {
	if len(value) < 16 {
		return false
	}
	for len(value) != 0 {
		if len(value) < 16 {
			return false
		}
		nameBytes := uint64(binary.LittleEndian.Uint32(value[12:16]))
		if nameBytes%4 != 0 || nameBytes > uint64(len(value)-16) {
			return false
		}
		value = value[16+int(nameBytes):]
	}
	return true
}

func (model *KernelReactorDescriptorModelV1) PublishCanceledV1(handle uint64) error {
	return model.publishCanceledV1(handle, nil, false)
}

func (model *KernelReactorDescriptorModelV1) PublishRegisteredCanceledV1(
	handle uint64,
	detachObservation *ReactorEpollCtlObservationV1,
) error {
	return model.publishCanceledV1(handle, detachObservation, true)
}

func (model *KernelReactorDescriptorModelV1) publishCanceledV1(
	handle uint64,
	detachObservation *ReactorEpollCtlObservationV1,
	requireCapability bool,
) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1121 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	cancelGeneration, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load())
	if !ok || cancelGeneration != generation || reason == 0 {
		return fmt.Errorf("KREACTOR1122 cancellation reason is not closed")
	}
	if requireCapability != model.capabilityRefHeld {
		return fmt.Errorf("KREACTOR1163 cancellation authority namespace mismatch")
	}
	if model.directionAttached {
		if model.registration == nil || detachObservation == nil {
			return fmt.Errorf("KREACTOR1164 attached cancellation lacks epoll detach proof")
		}
	} else if detachObservation != nil {
		return fmt.Errorf("KREACTOR1165 unattached cancellation supplied epoll evidence")
	}
	if model.directionAttached {
		if err := model.registration.DetachV1(model.direction, *detachObservation); err != nil {
			return err
		}
		model.directionReserved = false
		model.directionAttached = false
	} else if model.capabilityRefHeld && model.directionReserved {
		if model.registration == nil {
			return fmt.Errorf("KREACTOR1171 unattached cancellation lost its registration")
		}
		if err := model.registration.ReleaseReservedDirectionV1(model.direction, handle); err != nil {
			return err
		}
		model.directionReserved = false
	}
	requested, _ := PackNativeDescriptorControlV1(
		uint8(ReactorDescriptorCancelRequestedV1),
		generation,
	)
	canceling, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorCancelingV1), generation)
	if model.Descriptor.Control.Load() == requested &&
		!model.Descriptor.Control.CompareAndSwap(requested, canceling) {
		return fmt.Errorf("KREACTOR1183 EAGAIN cancellation handoff CAS lost")
	}
	building, err := beginNativeCompletionV1(&model.Completion.Control, generation)
	if err != nil {
		return err
	}
	canceled, _ := PackNativeDescriptorControlV1(uint8(ReactorDescriptorCanceledV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(canceling, canceled) {
		free, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
		model.Completion.Control.CompareAndSwap(building, free)
		return fmt.Errorf("KREACTOR1123 descriptor is not CANCELING")
	}
	status := ExecStatusCanceledV1
	if reason == CancelReasonDeadlineV1 {
		status = ExecStatusDeadlineExceededV1
	}
	model.Completion.DescriptorHandle = handle
	model.Completion.Status = int32(status)
	model.Completion.Flags = uint32(ReactorCompletionCancellationObservedV1)
	model.Completion.OperationCookie = model.Descriptor.OperationCookie
	model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
	model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
	model.Completion.IPCSessionHandle = model.Descriptor.IPCSessionHandle
	model.Completion.TransientFDLeaseHandle = model.Descriptor.TransientFDLeaseHandle
	model.Completion.TransferObjectHandle = model.Descriptor.TransferObjectHandle
	return publishNativeCompletionV1(&model.Completion.Control, building, generation)
}

func (model *KernelReactorDescriptorModelV1) ConsumeV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KREACTOR1124 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if model.directionAttached || model.directionReserved {
		return fmt.Errorf("KREACTOR1166 completion cannot consume before direction release")
	}
	err = consumeNativeDescriptorV1(
		&model.Descriptor.Control,
		&model.Completion.Control,
		&model.Descriptor.CancelWord,
		generation,
		[]NativeDescriptorStateV1{ReactorDescriptorCompletedV1, ReactorDescriptorCanceledV1},
		ReactorDescriptorRetiredV1,
		func() error {
			if !model.capabilityRefHeld {
				return nil
			}
			if model.capability == nil || model.capability.FdCapabilityV1 == nil {
				return fmt.Errorf("KREACTOR1167 retained fd reference lost its capability")
			}
			return model.capability.ReleaseRefV1()
		},
		func() {
			clearKernelReactorDescriptorPayloadV1(&model.Descriptor)
			clearKernelReactorCompletionPayloadV1(&model.Completion)
		},
	)
	if err != nil {
		return err
	}
	model.capability = nil
	model.registration = nil
	model.capabilityRefHeld = false
	model.directionReserved = false
	model.directionAttached = false
	model.direction = 0
	return nil
}

func (model *KernelReactorDescriptorModelV1) validateHandleV1(handle uint64) (uint32, error) {
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != model.slot+1 {
		return 0, fmt.Errorf("KREACTOR1125 stale or foreign descriptor handle")
	}
	_, currentGeneration, valid := UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	if !valid || currentGeneration != generation {
		return 0, fmt.Errorf("KREACTOR1126 descriptor generation mismatch")
	}
	return generation, nil
}

func (model *KernelReactorDescriptorModelV1) validateHandleStateV1(
	handle uint64,
	want NativeDescriptorStateV1,
) (uint32, error) {
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return 0, err
	}
	state, _, ok := UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	if !ok || NativeDescriptorStateV1(state) != want {
		return 0, fmt.Errorf("KREACTOR1157 descriptor state mismatch")
	}
	return generation, nil
}

func (model *KernelReactorDescriptorModelV1) transitionV1(
	handle uint64,
	from NativeDescriptorStateV1,
	to NativeDescriptorStateV1,
) error {
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	old, _ := PackNativeDescriptorControlV1(uint8(from), generation)
	next, _ := PackNativeDescriptorControlV1(uint8(to), generation)
	if !model.Descriptor.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("KREACTOR1127 invalid full-control transition %d to %d", from, to)
	}
	return nil
}

// KernelBlockingDescriptorModelV1 owns one fixed Blocking I/O descriptor and
// its one-to-one completion record.
type KernelBlockingDescriptorModelV1 struct {
	Descriptor       KernelBlockingDescriptorV1
	Completion       KernelBlockingCompletionV1
	slot             uint32
	directory        *FdCapabilitySlotModelV1
	file             *FdCapabilitySlotModelV1
	registration     *ReactorRegistrationModelV1
	directoryRefHeld bool
	fileRefHeld      bool
	outputReserved   bool
	outputInstalled  bool
	closePrepared    bool
	closeObserved    bool
	input            []byte
	mu               sync.Mutex
}

// KernelBlockingAuthorityV1 contains the already-authenticated authority
// records consumed while resolving one raw Blocking I/O descriptor. Input is
// the exact path or write prefix whose digest is frozen into the template.
type KernelBlockingAuthorityV1 struct {
	Directory    *FdCapabilitySlotModelV1
	File         *FdCapabilitySlotModelV1
	Registration *ReactorRegistrationModelV1
	Input        []byte
}

func NewKernelBlockingDescriptorModelV1(
	slot uint32,
	generation uint32,
) (*KernelBlockingDescriptorModelV1, error) {
	if slot >= BlockingQueueCapacityV1 || generation == 0 {
		return nil, fmt.Errorf("KBLOCK1101 descriptor slot or generation exceeds the fixed queue")
	}
	model := &KernelBlockingDescriptorModelV1{slot: slot}
	control, _ := PackNativeDescriptorControlV1(uint8(BlockingDescriptorFreeV1), generation)
	completion, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	cancel, _ := PackCancelWordV1(generation, 0)
	model.Descriptor.Control.Store(control)
	model.Descriptor.CancelWord.Store(cancel)
	model.Completion.Control.Store(completion)
	return model, nil
}

func (model *KernelBlockingDescriptorModelV1) PrepareV1(
	template *KernelBlockingDescriptorV1,
) (uint64, error) {
	if model == nil {
		return 0, fmt.Errorf("KBLOCK1102 missing descriptor model")
	}
	if err := ValidateKernelBlockingDescriptorTemplateV1(template); err != nil {
		return 0, err
	}
	return 0, fmt.Errorf("KBLOCK1130 blocking operation requires capability-bound preparation")
}

func (model *KernelBlockingDescriptorModelV1) PrepareWithAuthorityV1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if model == nil {
		return 0, fmt.Errorf("KBLOCK1131 missing descriptor model")
	}
	if err := ValidateKernelBlockingDescriptorTemplateV1(template); err != nil {
		return 0, err
	}
	if err := validateKernelBlockingInputV1(template, authority.Input); err != nil {
		return 0, err
	}
	kind := BlockingOperationKindV1(template.OperationKind)
	switch kind {
	case BlockingOperationOpenat2V1:
		return model.prepareOpenat2V1(template, authority)
	case BlockingOperationPreadV1, BlockingOperationPwriteV1,
		BlockingOperationFsyncV1, BlockingOperationFstatV1:
		return model.prepareRegularOperationV1(template, authority)
	case BlockingOperationCloseV1:
		return model.prepareCloseV1(template, authority)
	default:
		return 0, fmt.Errorf("KBLOCK1132 unknown Blocking I/O authority profile")
	}
}

func validateKernelBlockingInputV1(
	template *KernelBlockingDescriptorV1,
	input []byte,
) error {
	kind := BlockingOperationKindV1(template.OperationKind)
	switch kind {
	case BlockingOperationOpenat2V1:
		if uint64(len(input)) != template.PathBytes ||
			sha256.Sum256(input) != template.InputDigest {
			return fmt.Errorf("KBLOCK1133 OPENAT2 path digest substitution")
		}
		if len(input) == 0 || input[0] == '/' || bytes.IndexByte(input, 0) >= 0 {
			return fmt.Errorf("KBLOCK1161 OPENAT2 path is empty, absolute or contains NUL")
		}
		for _, component := range bytes.Split(input, []byte{'/'}) {
			if bytes.Equal(component, []byte("..")) {
				return fmt.Errorf("KBLOCK1162 OPENAT2 path contains a parent component")
			}
		}
	case BlockingOperationPwriteV1:
		if uint64(len(input)) != template.RequestedBytes ||
			sha256.Sum256(input) != template.InputDigest {
			return fmt.Errorf("KBLOCK1134 PWRITE input digest substitution")
		}
	default:
		if len(input) != 0 {
			return fmt.Errorf("KBLOCK1135 input bytes supplied to a non-input operation")
		}
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) prepareOpenat2V1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if authority.Directory == nil || authority.File == nil || authority.Registration == nil {
		return 0, fmt.Errorf("KBLOCK1136 OPENAT2 authority set mismatch")
	}
	if err := authority.Directory.AcquireRefV1(); err != nil {
		return 0, err
	}
	releaseDirectory := true
	defer func() {
		if releaseDirectory {
			_ = authority.Directory.ReleaseRefV1()
		}
	}()
	if err := validateBlockingOpenat2DirectoryV1(template, authority.Directory); err != nil {
		return 0, err
	}
	if err := validateBlockingFreeOutputV1(template, authority.File); err != nil {
		return 0, err
	}
	if err := validateBlockingFreeOutputRegistrationV1(template, authority.Registration); err != nil {
		return 0, err
	}
	wantAccess := FdCapabilityAccessReadV1
	if BlockingFlagV1(template.Flags)&BlockingFlagWriteExistingV1 != 0 {
		wantAccess = FdCapabilityAccessWriteV1
	}
	if err := authority.File.ReserveOpenat2OutputV1(
		template.DirFDCapabilityHandle,
		template.OperationCookie,
		wantAccess,
		template.DomainHandle,
		template.InputDigest,
	); err != nil {
		return 0, err
	}
	releaseOutput := true
	defer func() {
		if releaseOutput {
			_ = authority.File.ReleaseReservedV1()
		}
	}()
	if err := validateBlockingReservedOutputV1(template, authority.File); err != nil {
		return 0, err
	}
	handle, err := model.prepareValidatedV1(
		template,
		authority.Directory.Record.RawFD,
		-1,
		authority.Directory,
		authority.File,
		authority.Registration,
		authority.Input,
		true,
		false,
		true,
		false,
	)
	if err != nil {
		return 0, err
	}
	releaseOutput = false
	releaseDirectory = false
	return handle, nil
}

func (model *KernelBlockingDescriptorModelV1) prepareRegularOperationV1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if authority.Directory != nil || authority.File == nil || authority.Registration != nil {
		return 0, fmt.Errorf("KBLOCK1137 regular-file authority set mismatch")
	}
	if err := authority.File.AcquireRefV1(); err != nil {
		return 0, err
	}
	releaseFile := true
	defer func() {
		if releaseFile {
			_ = authority.File.ReleaseRefV1()
		}
	}()
	if err := validateBlockingRegularFileV1(template, authority.File, true); err != nil {
		return 0, err
	}
	handle, err := model.prepareValidatedV1(
		template,
		-1,
		authority.File.Record.RawFD,
		nil,
		authority.File,
		nil,
		authority.Input,
		false,
		true,
		false,
		false,
	)
	if err != nil {
		return 0, err
	}
	releaseFile = false
	return handle, nil
}

func (model *KernelBlockingDescriptorModelV1) prepareCloseV1(
	template *KernelBlockingDescriptorV1,
	authority KernelBlockingAuthorityV1,
) (uint64, error) {
	if authority.Directory != nil || authority.File == nil || authority.Registration == nil {
		return 0, fmt.Errorf("KBLOCK1138 CLOSE authority set mismatch")
	}
	if err := validateBlockingRegularFileV1(template, authority.File, false); err != nil {
		return 0, err
	}
	rawFD := authority.File.Record.RawFD
	if err := authority.File.PrepareCloseV1(); err != nil {
		return 0, err
	}
	rollbackCapability := true
	defer func() {
		if rollbackCapability {
			_ = authority.File.CancelCloseV1()
		}
	}()
	if err := authority.Registration.PrepareCloseV1(template.FDCapabilityHandle, rawFD); err != nil {
		return 0, err
	}
	rollbackRegistration := true
	defer func() {
		if rollbackRegistration {
			_ = authority.Registration.CancelCloseV1(template.FDCapabilityHandle, rawFD)
		}
	}()
	handle, err := model.prepareValidatedV1(
		template,
		-1,
		rawFD,
		nil,
		authority.File,
		authority.Registration,
		nil,
		false,
		false,
		false,
		true,
	)
	if err != nil {
		return 0, err
	}
	rollbackRegistration = false
	rollbackCapability = false
	return handle, nil
}

func (model *KernelBlockingDescriptorModelV1) prepareValidatedV1(
	template *KernelBlockingDescriptorV1,
	resolvedDirFD int32,
	resolvedFD int32,
	directory *FdCapabilitySlotModelV1,
	file *FdCapabilitySlotModelV1,
	registration *ReactorRegistrationModelV1,
	input []byte,
	directoryRefHeld bool,
	fileRefHeld bool,
	outputReserved bool,
	closePrepared bool,
) (uint64, error) {
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.directory != nil || model.file != nil || model.registration != nil ||
		model.directoryRefHeld || model.fileRefHeld || model.outputReserved ||
		model.outputInstalled || model.closePrepared || model.closeObserved || len(model.input) != 0 {
		return 0, fmt.Errorf("KBLOCK1139 descriptor retained stale fd authority")
	}
	old := model.Descriptor.Control.Load()
	state, generation, ok := UnpackNativeDescriptorControlV1(old)
	if !ok || BlockingDescriptorStateV1(state) != BlockingDescriptorFreeV1 {
		return 0, fmt.Errorf("KBLOCK1103 descriptor is not FREE")
	}
	freeCompletion, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	if model.Completion.Control.Load() != freeCompletion {
		return 0, fmt.Errorf("KBLOCK1104 completion is not FREE at the descriptor generation")
	}
	reserved, _ := PackNativeDescriptorControlV1(uint8(BlockingDescriptorReservedV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(old, reserved) {
		return 0, fmt.Errorf("KBLOCK1105 FREE to RESERVED full-control CAS lost")
	}
	copyKernelBlockingDescriptorPayloadV1(&model.Descriptor, template)
	model.Descriptor.DirFD = resolvedDirFD
	model.Descriptor.FD = resolvedFD
	cancel, _ := PackCancelWordV1(generation, 0)
	model.Descriptor.CancelWord.Store(cancel)
	model.directory = directory
	model.file = file
	model.registration = registration
	model.directoryRefHeld = directoryRefHeld
	model.fileRefHeld = fileRefHeld
	model.outputReserved = outputReserved
	model.closePrepared = closePrepared
	model.input = append(model.input[:0], input...)
	return EncodeKernelHandleV1(generation, model.slot+1), nil
}

func validateBlockingOpenat2DirectoryV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.DirFDCapabilityHandle {
		return fmt.Errorf("KBLOCK1140 OPENAT2 directory capability handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	access := FdCapabilityAccessV1(record.Access)
	if !ok || state != FdCapabilityOpenV1 || refs == 0 || record.RawFD < 0 ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassDirectoryV1 ||
		(access != FdCapabilityAccessReadV1 && access != FdCapabilityAccessReadWriteV1) ||
		record.OwnerDomainHandle != descriptor.DomainHandle || record.IdentityDigest == ([32]byte{}) {
		return fmt.Errorf("KBLOCK1141 OPENAT2 directory authority is not live and bound")
	}
	return nil
}

func validateBlockingReservedOutputV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1142 OPENAT2 output capability handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	wantAccess := FdCapabilityAccessReadV1
	if BlockingFlagV1(descriptor.Flags)&BlockingFlagWriteExistingV1 != 0 {
		wantAccess = FdCapabilityAccessWriteV1
	}
	if !ok || state != FdCapabilityReservedV1 || refs != 0 || record.RawFD != -1 ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassRegularV1 ||
		FdCapabilityAccessV1(record.Access) != wantAccess ||
		record.OwnerDomainHandle != descriptor.DomainHandle ||
		record.IdentityDigest != openat2OutputIdentityDigestV1(
			mustKernelHandleGenerationV1(descriptor.DirFDCapabilityHandle),
			descriptor.OperationCookie,
			wantAccess,
			descriptor.InputDigest,
		) {
		return fmt.Errorf("KBLOCK1143 OPENAT2 output is not authenticated RESERVED")
	}
	return nil
}

func validateBlockingFreeOutputV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1156 OPENAT2 free output handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	if !ok || state != FdCapabilityFreeV1 || refs != 0 || record.RawFD != -1 ||
		record.Class != 0 || record.Access != 0 || record.Flags != 0 ||
		record.OwnerDomainHandle != 0 || record.IdentityDigest != ([32]byte{}) {
		return fmt.Errorf("KBLOCK1157 OPENAT2 output slot is not exact FREE")
	}
	return nil
}

func validateBlockingFreeOutputRegistrationV1(
	descriptor *KernelBlockingDescriptorV1,
	registration *ReactorRegistrationModelV1,
) error {
	if registration == nil || registration.fdCapabilityHandle != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1158 OPENAT2 output registration handle substitution")
	}
	registration.mu.Lock()
	defer registration.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		registration.Record.Control.Load(),
	)
	_, slotPlusOne, handleOK := DecodeKernelHandleV1(descriptor.FDCapabilityHandle)
	if registration.poisoned || !ok || !handleOK || state != ReactorRegistrationFreeV1 ||
		attached != 0 || generation != registration.generation ||
		registration.slotPlusOne != slotPlusOne || registration.Record.FDCapabilityHandle != 0 ||
		registration.Record.RawFD != -1 || registration.Record.CurrentMask != 0 ||
		registration.Record.ReadDescriptorHandle.Load() != 0 ||
		registration.Record.WriteDescriptorHandle.Load() != 0 ||
		registration.Record.ReadMask != 0 || registration.Record.WriteMask != 0 ||
		registration.Record.EventToken != 0 {
		return fmt.Errorf("KBLOCK1159 OPENAT2 output registration is not exact FREE")
	}
	return nil
}

func mustKernelHandleGenerationV1(handle uint64) uint32 {
	generation, _, _ := DecodeKernelHandleV1(handle)
	return generation
}

func validateBlockingRegularFileV1(
	descriptor *KernelBlockingDescriptorV1,
	capability *FdCapabilitySlotModelV1,
	referenceHeld bool,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil ||
		capability.HandleV1() != descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1144 regular-file capability handle substitution")
	}
	record := &capability.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	if !ok || state != FdCapabilityOpenV1 || record.RawFD < 0 ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassRegularV1 ||
		record.OwnerDomainHandle != descriptor.DomainHandle || record.IdentityDigest == ([32]byte{}) ||
		(referenceHeld && refs == 0) || (!referenceHeld && refs != 0) {
		return fmt.Errorf("KBLOCK1145 regular-file authority is not live and bound")
	}
	access := FdCapabilityAccessV1(record.Access)
	readable := access == FdCapabilityAccessReadV1 || access == FdCapabilityAccessReadWriteV1
	writable := access == FdCapabilityAccessWriteV1 || access == FdCapabilityAccessReadWriteV1
	validAccess := false
	switch BlockingOperationKindV1(descriptor.OperationKind) {
	case BlockingOperationPreadV1:
		validAccess = readable
	case BlockingOperationPwriteV1, BlockingOperationFsyncV1:
		validAccess = writable
	case BlockingOperationFstatV1, BlockingOperationCloseV1:
		validAccess = readable || writable
	}
	if !validAccess {
		return fmt.Errorf("KBLOCK1146 regular-file access substitution")
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) validateBlockingAuthorityV1() error {
	switch BlockingOperationKindV1(model.Descriptor.OperationKind) {
	case BlockingOperationOpenat2V1:
		if !model.directoryRefHeld || model.directory == nil || model.file == nil ||
			model.registration == nil || !model.outputReserved || model.outputInstalled {
			return fmt.Errorf("KBLOCK1165 OPENAT2 retained authority mismatch")
		}
		if err := validateBlockingOpenat2DirectoryV1(&model.Descriptor, model.directory); err != nil {
			return err
		}
		if model.directory.Record.RawFD != model.Descriptor.DirFD {
			return fmt.Errorf("KBLOCK1166 OPENAT2 resolved directory raw-fd substitution")
		}
		if err := validateBlockingReservedOutputV1(&model.Descriptor, model.file); err != nil {
			return err
		}
		return validateBlockingFreeOutputRegistrationV1(&model.Descriptor, model.registration)
	case BlockingOperationPreadV1, BlockingOperationPwriteV1,
		BlockingOperationFsyncV1, BlockingOperationFstatV1:
		if !model.fileRefHeld || model.file == nil || model.directory != nil ||
			model.registration != nil {
			return fmt.Errorf("KBLOCK1167 regular-file retained authority mismatch")
		}
		if err := validateBlockingRegularFileV1(&model.Descriptor, model.file, true); err != nil {
			return err
		}
		if model.file.Record.RawFD != model.Descriptor.FD {
			return fmt.Errorf("KBLOCK1168 resolved regular-file raw-fd substitution")
		}
		return nil
	case BlockingOperationCloseV1:
		return model.validatePreparedCloseV1()
	default:
		return fmt.Errorf("KBLOCK1169 unknown retained authority operation")
	}
}

func (model *KernelBlockingDescriptorModelV1) validatePreparedCloseV1() error {
	if model.file == nil || model.file.FdCapabilityV1 == nil || model.registration == nil ||
		!model.closePrepared || model.closeObserved ||
		model.file.HandleV1() != model.Descriptor.FDCapabilityHandle {
		return fmt.Errorf("KBLOCK1170 CLOSE retained authority mismatch")
	}
	record := &model.file.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	access := FdCapabilityAccessV1(record.Access)
	if !ok || state != FdCapabilityClosingV1 || refs != 1 ||
		record.RawFD != model.Descriptor.FD ||
		FdCapabilityClassV1(record.Class) != FdCapabilityClassRegularV1 ||
		(access != FdCapabilityAccessReadV1 && access != FdCapabilityAccessWriteV1 &&
			access != FdCapabilityAccessReadWriteV1) ||
		record.OwnerDomainHandle != model.Descriptor.DomainHandle || record.IdentityDigest == ([32]byte{}) {
		return fmt.Errorf("KBLOCK1171 CLOSE capability is not exact CLOSING(1)")
	}
	model.registration.mu.Lock()
	defer model.registration.mu.Unlock()
	registrationState, attached, generation, registrationOK := unpackReactorRegistrationControlV1(
		model.registration.Record.Control.Load(),
	)
	if model.registration.poisoned || !registrationOK ||
		registrationState != ReactorRegistrationUnbindingV1 ||
		generation != model.registration.generation || attached != 0 ||
		model.registration.Record.FDCapabilityHandle != model.Descriptor.FDCapabilityHandle ||
		model.registration.Record.RawFD != model.Descriptor.FD ||
		model.registration.Record.ReadDescriptorHandle.Load() != 0 ||
		model.registration.Record.WriteDescriptorHandle.Load() != 0 ||
		model.registration.Record.ReadMask != 0 || model.registration.Record.WriteMask != 0 ||
		model.registration.Record.CurrentMask != 0 {
		return fmt.Errorf("KBLOCK1172 CLOSE registration is not exact UNBINDING-empty")
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) validateInstalledOpenat2OutputV1(rawFD int32) error {
	if model.file == nil || model.registration == nil || !model.outputInstalled || rawFD < 0 {
		return fmt.Errorf("KBLOCK1173 OPENAT2 installed authority mismatch")
	}
	record := &model.file.Record
	state, refs, _, ok := UnpackFdCapabilityControlV1(record.Control.Load())
	if !ok || state != FdCapabilityOpenV1 || refs != 0 || record.RawFD != rawFD {
		return fmt.Errorf("KBLOCK1174 OPENAT2 output is not exact OPEN(0)")
	}
	return model.registration.ValidateCapabilityBindingV1(
		model.Descriptor.FDCapabilityHandle,
		rawFD,
	)
}

func (model *KernelBlockingDescriptorModelV1) validateObservedCloseV1() error {
	if model.file == nil || !model.closeObserved || !model.file.closeObserved.Load() {
		return fmt.Errorf("KBLOCK1175 CLOSE return was not observed exactly once")
	}
	state, refs, _, ok := UnpackFdCapabilityControlV1(model.file.Record.Control.Load())
	if !ok || state != FdCapabilityRevokedV1 || refs != 1 ||
		model.file.Record.RawFD != model.Descriptor.FD {
		return fmt.Errorf("KBLOCK1176 CLOSE return did not select REVOKED(1)")
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) SubmitV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1106 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	return model.transitionV1(handle, BlockingDescriptorReservedV1, BlockingDescriptorQueuedV1)
}

func (model *KernelBlockingDescriptorModelV1) ClaimV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1107 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if cancelGeneration, reason, ok := UnpackCancelWordV1(model.Descriptor.CancelWord.Load()); !ok ||
		cancelGeneration != generation ||
		reason != 0 {
		return fmt.Errorf("KBLOCK1108 descriptor cancellation closed before worker claim")
	}
	if err := model.transitionV1(handle, BlockingDescriptorQueuedV1, BlockingDescriptorRunningV1); err != nil {
		return err
	}
	if _, err := beginNativeCompletionV1(&model.Completion.Control, generation); err != nil {
		return err
	}
	if err := model.validateBlockingAuthorityV1(); err != nil {
		return fmt.Errorf("KBLOCK1163 pre-syscall authority validation failed: %w", err)
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) CancelV1(
	handle uint64,
	reason CancelReasonV1,
) error {
	if model == nil || reason < CancelReasonUserV1 || reason > CancelReasonDeadlineV1 {
		return fmt.Errorf("KBLOCK1109 invalid cancellation request")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	open, _ := PackCancelWordV1(generation, 0)
	closed, _ := PackCancelWordV1(generation, reason)
	if !model.Descriptor.CancelWord.CompareAndSwap(open, closed) {
		return fmt.Errorf("KBLOCK1110 cancellation reason already published")
	}
	for {
		old := model.Descriptor.Control.Load()
		state, currentGeneration, ok := UnpackNativeDescriptorControlV1(old)
		if !ok || currentGeneration != generation {
			return fmt.Errorf("KBLOCK1111 stale cancellation generation")
		}
		switch BlockingDescriptorStateV1(state) {
		case BlockingDescriptorReservedV1, BlockingDescriptorQueuedV1:
			if model.closePrepared && !model.closeObserved {
				if err := model.rollbackPreparedCloseV1(); err != nil {
					return err
				}
			}
			canceled, _ := PackNativeDescriptorControlV1(
				uint8(BlockingDescriptorCanceledV1),
				generation,
			)
			if !model.Descriptor.Control.CompareAndSwap(old, canceled) {
				continue
			}
			building, err := beginNativeCompletionV1(&model.Completion.Control, generation)
			if err != nil {
				return err
			}
			status := ExecStatusCanceledV1
			if reason == CancelReasonDeadlineV1 {
				status = ExecStatusDeadlineExceededV1
			}
			model.Completion.DescriptorHandle = handle
			model.Completion.Status = int32(status)
			model.Completion.Flags = uint32(BlockingCompletionCancellationObservedV1)
			model.Completion.OperationCookie = model.Descriptor.OperationCookie
			model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
			model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
			return publishNativeCompletionV1(&model.Completion.Control, building, generation)
		case BlockingDescriptorRunningV1:
			requested, _ := PackNativeDescriptorControlV1(
				uint8(BlockingDescriptorCancelRequestedV1),
				generation,
			)
			if model.Descriptor.Control.CompareAndSwap(old, requested) {
				return nil
			}
		case BlockingDescriptorCancelRequestedV1:
			return nil
		default:
			return fmt.Errorf("KBLOCK1112 descriptor state is not cancelable")
		}
	}
}

func (model *KernelBlockingDescriptorModelV1) rollbackPreparedCloseV1() error {
	if model.file == nil || model.file.FdCapabilityV1 == nil || model.registration == nil ||
		!model.closePrepared || model.closeObserved {
		return fmt.Errorf("KBLOCK1147 CLOSE rollback authority mismatch")
	}
	if err := model.file.CancelCloseV1(); err != nil {
		return err
	}
	if err := model.registration.CancelCloseV1(
		model.Descriptor.FDCapabilityHandle,
		model.Descriptor.FD,
	); err != nil {
		return err
	}
	model.file = nil
	model.registration = nil
	model.closePrepared = false
	return nil
}

func (model *KernelBlockingDescriptorModelV1) CompleteV1(
	handle uint64,
	result KernelBlockingSyscallResultV1,
) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1113 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	if err := model.validateBlockingAuthorityV1(); err != nil {
		return fmt.Errorf("KBLOCK1164 pre-completion authority validation failed: %w", err)
	}
	flags, resultDigest, err := validateKernelBlockingSyscallResultV1(
		&model.Descriptor,
		result,
		model.input,
	)
	if err != nil {
		return err
	}
	building, _ := PackNativeCompletionControlV1(NativeCompletionBuildingV1, generation)
	if model.Completion.Control.Load() != building {
		return fmt.Errorf("KBLOCK1114 worker did not claim completion before syscall")
	}
	var predecessor BlockingDescriptorStateV1
	for _, state := range []BlockingDescriptorStateV1{
		BlockingDescriptorRunningV1,
		BlockingDescriptorCancelRequestedV1,
	} {
		old, _ := PackNativeDescriptorControlV1(uint8(state), generation)
		completing, _ := PackNativeDescriptorControlV1(
			uint8(BlockingDescriptorCompletingV1),
			generation,
		)
		if model.Descriptor.Control.CompareAndSwap(old, completing) {
			predecessor = state
			break
		}
	}
	if predecessor == 0 {
		return fmt.Errorf("KBLOCK1115 descriptor is not RUNNING or CANCEL_REQUESTED")
	}
	switch BlockingOperationKindV1(model.Descriptor.OperationKind) {
	case BlockingOperationOpenat2V1:
		if result.Status == ExecStatusOKV1 {
			if model.file == nil || model.registration == nil || !model.outputReserved ||
				model.outputInstalled {
				return fmt.Errorf("KBLOCK1148 OPENAT2 output authority is not singly installable")
			}
			if err := model.registration.BindV1(
				result.OpenedRawFD,
				model.Descriptor.FDCapabilityHandle,
			); err != nil {
				_ = closeRuntimeFD(int(result.OpenedRawFD))
				return fmt.Errorf("KBLOCK1149 OPENAT2 registration bind failed: %w", err)
			}
			if err := model.file.InstallReservedV1(result.OpenedRawFD, 0); err != nil {
				_ = model.registration.UnbindV1(
					model.Descriptor.FDCapabilityHandle,
					result.OpenedRawFD,
				)
				_ = closeRuntimeFD(int(result.OpenedRawFD))
				return fmt.Errorf("KBLOCK1160 OPENAT2 output install failed: %w", err)
			}
			model.outputInstalled = true
			if err := model.validateInstalledOpenat2OutputV1(result.OpenedRawFD); err != nil {
				return err
			}
		}
	case BlockingOperationCloseV1:
		if model.file == nil || model.registration == nil || !model.closePrepared ||
			model.closeObserved {
			return fmt.Errorf("KBLOCK1150 CLOSE return lacks prepared authority")
		}
		var closeErr error
		if result.Status == ExecStatusOSErrorV1 {
			closeErr = syscall.Errno(result.PositiveErrno)
		}
		if err := model.file.ObserveCloseReturnV1(closeErr); err != nil {
			return err
		}
		model.closeObserved = true
		if err := model.validateObservedCloseV1(); err != nil {
			return err
		}
	}
	completing, _ := PackNativeDescriptorControlV1(
		uint8(BlockingDescriptorCompletingV1),
		generation,
	)
	completed, _ := PackNativeDescriptorControlV1(uint8(BlockingDescriptorCompletedV1), generation)
	if !model.Descriptor.Control.CompareAndSwap(completing, completed) {
		return fmt.Errorf("KBLOCK1116 COMPLETING to COMPLETED full-control CAS lost")
	}
	flags |= BlockingCompletionSyscallEnteredV1
	if predecessor == BlockingDescriptorCancelRequestedV1 {
		flags |= BlockingCompletionCancellationObservedV1
	}
	model.Completion.DescriptorHandle = handle
	model.Completion.Status = int32(result.Status)
	model.Completion.Flags = uint32(flags)
	model.Completion.PositiveErrno = result.PositiveErrno
	model.Completion.CompletedBytes = result.CompletedBytes
	model.Completion.ResultValue = result.ResultValue
	model.Completion.OperationCookie = model.Descriptor.OperationCookie
	model.Completion.ActorGeneration = model.Descriptor.ActorGeneration
	model.Completion.OwnerWorkerHandle = model.Descriptor.OwnerWorkerHandle
	model.Completion.ResultDigest = resultDigest
	return publishNativeCompletionV1(&model.Completion.Control, building, generation)
}

func validateKernelBlockingSyscallResultV1(
	descriptor *KernelBlockingDescriptorV1,
	result KernelBlockingSyscallResultV1,
	input []byte,
) (BlockingCompletionFlagV1, [32]byte, error) {
	if descriptor == nil ||
		(result.Status != ExecStatusOKV1 && result.Status != ExecStatusOSErrorV1) ||
		(result.Status == ExecStatusOSErrorV1) != (result.PositiveErrno != 0) {
		return 0, [32]byte{}, fmt.Errorf("KBLOCK1121 invalid status or positive errno")
	}
	isOK := result.Status == ExecStatusOKV1
	if !isOK &&
		(result.CompletedBytes != 0 || result.ResultValue != 0 || len(result.ResultBytes) != 0) {
		return 0, [32]byte{}, fmt.Errorf(
			"KBLOCK1122 failing syscall result exposes bytes or a value",
		)
	}
	flags := BlockingCompletionFlagV1(0)
	resultDigest := [32]byte{}
	kind := BlockingOperationKindV1(descriptor.OperationKind)
	if kind != BlockingOperationOpenat2V1 && (result.OpenedRawFDValid || result.OpenedRawFD != 0) {
		return 0, [32]byte{}, fmt.Errorf("KBLOCK1151 non-OPENAT2 result contains a raw fd")
	}
	switch kind {
	case BlockingOperationOpenat2V1:
		if len(result.ResultBytes) != 0 || result.CompletedBytes != 0 ||
			(isOK && (uint64(result.ResultValue) != descriptor.FDCapabilityHandle ||
				!result.OpenedRawFDValid || result.OpenedRawFD < 0)) ||
			(!isOK && (result.OpenedRawFDValid || result.OpenedRawFD != 0)) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1123 OPENAT2 completion capability mismatch")
		}
	case BlockingOperationPreadV1:
		if isOK && (result.CompletedBytes > descriptor.RequestedBytes ||
			uint64(len(result.ResultBytes)) != result.CompletedBytes || result.ResultValue != 0) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1124 PREAD completion byte count mismatch")
		}
		if isOK {
			if result.CompletedBytes > 0 && result.CompletedBytes < descriptor.RequestedBytes {
				flags |= BlockingCompletionPartialResultV1
			}
			resultDigest = sha256.Sum256(result.ResultBytes)
		}
	case BlockingOperationPwriteV1:
		if isOK &&
			(result.CompletedBytes == 0 || result.CompletedBytes > descriptor.RequestedBytes ||
				len(result.ResultBytes) != 0 || result.ResultValue != 0 ||
				uint64(len(input)) != descriptor.RequestedBytes ||
				sha256.Sum256(input) != descriptor.InputDigest) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1125 PWRITE completion byte count mismatch")
		}
		if isOK {
			if result.CompletedBytes < descriptor.RequestedBytes {
				flags |= BlockingCompletionPartialResultV1
			}
			resultDigest = sha256.Sum256(input[:int(result.CompletedBytes)])
		}
	case BlockingOperationFsyncV1:
		if isOK &&
			(result.CompletedBytes != 0 || result.ResultValue != 0 || len(result.ResultBytes) != 0) {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1126 FSYNC completion must be empty")
		}
	case BlockingOperationFstatV1:
		if isOK && (result.CompletedBytes != 64 || len(result.ResultBytes) != 64 ||
			result.ResultValue != int64(binary.LittleEndian.Uint64(result.ResultBytes[:8])) ||
			binary.LittleEndian.Uint32(result.ResultBytes[32:36]) >= 1_000_000_000 ||
			binary.LittleEndian.Uint64(result.ResultBytes[56:64]) != 0) {
			return 0, [32]byte{}, fmt.Errorf(
				"KBLOCK1127 FSTAT completion is not an exact TetraFileStatV1",
			)
		}
		if isOK {
			resultDigest = sha256.Sum256(result.ResultBytes)
		}
	case BlockingOperationCloseV1:
		if result.CompletedBytes != 0 || result.ResultValue != 0 || len(result.ResultBytes) != 0 {
			return 0, [32]byte{}, fmt.Errorf("KBLOCK1128 CLOSE completion must be empty")
		}
	default:
		return 0, [32]byte{}, fmt.Errorf("KBLOCK1129 unknown operation kind")
	}
	return flags, resultDigest, nil
}

func (model *KernelBlockingDescriptorModelV1) ConsumeV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("KBLOCK1117 missing descriptor model")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	err = consumeNativeDescriptorV1(
		&model.Descriptor.Control,
		&model.Completion.Control,
		&model.Descriptor.CancelWord,
		generation,
		[]NativeDescriptorStateV1{
			NativeDescriptorStateV1(BlockingDescriptorCompletedV1),
			NativeDescriptorStateV1(BlockingDescriptorCanceledV1),
		},
		NativeDescriptorStateV1(BlockingDescriptorRetiredV1),
		model.finalizeAuthorityAfterConsumptionV1,
		func() {
			clearKernelBlockingDescriptorPayloadV1(&model.Descriptor)
			clearKernelBlockingCompletionPayloadV1(&model.Completion)
		},
	)
	if err != nil {
		return err
	}
	model.directory = nil
	model.file = nil
	model.registration = nil
	model.directoryRefHeld = false
	model.fileRefHeld = false
	model.outputReserved = false
	model.outputInstalled = false
	model.closePrepared = false
	model.closeObserved = false
	model.input = nil
	return nil
}

func (model *KernelBlockingDescriptorModelV1) finalizeAuthorityAfterConsumptionV1() error {
	if model.directoryRefHeld {
		if model.directory == nil || model.directory.FdCapabilityV1 == nil {
			return fmt.Errorf("KBLOCK1152 retained directory reference lost its capability")
		}
		if err := model.directory.ReleaseRefV1(); err != nil {
			return err
		}
	}
	if model.fileRefHeld {
		if model.file == nil || model.file.FdCapabilityV1 == nil {
			return fmt.Errorf("KBLOCK1153 retained file reference lost its capability")
		}
		if err := model.file.ReleaseRefV1(); err != nil {
			return err
		}
	}
	if model.outputReserved && !model.outputInstalled {
		if model.file == nil || model.file.FdCapabilityV1 == nil {
			return fmt.Errorf("KBLOCK1154 reserved output lost its capability")
		}
		if err := model.file.ReleaseReservedV1(); err != nil {
			return err
		}
	}
	if model.closePrepared {
		if !model.closeObserved || model.file == nil || model.file.FdCapabilityV1 == nil ||
			model.registration == nil {
			return fmt.Errorf("KBLOCK1155 CLOSE completion lacks observed authority")
		}
		if err := model.registration.ConsumeCloseV1(
			model.Descriptor.FDCapabilityHandle,
			model.Descriptor.FD,
		); err != nil {
			return err
		}
		if err := model.file.ConsumeCloseV1(); err != nil {
			return err
		}
	}
	return nil
}

func (model *KernelBlockingDescriptorModelV1) validateHandleV1(handle uint64) (uint32, error) {
	generation, slotPlusOne, ok := DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != model.slot+1 {
		return 0, fmt.Errorf("KBLOCK1118 stale or foreign descriptor handle")
	}
	_, currentGeneration, valid := UnpackNativeDescriptorControlV1(model.Descriptor.Control.Load())
	if !valid || currentGeneration != generation {
		return 0, fmt.Errorf("KBLOCK1119 descriptor generation mismatch")
	}
	return generation, nil
}

func (model *KernelBlockingDescriptorModelV1) transitionV1(
	handle uint64,
	from BlockingDescriptorStateV1,
	to BlockingDescriptorStateV1,
) error {
	generation, err := model.validateHandleV1(handle)
	if err != nil {
		return err
	}
	old, _ := PackNativeDescriptorControlV1(uint8(from), generation)
	next, _ := PackNativeDescriptorControlV1(uint8(to), generation)
	if !model.Descriptor.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("KBLOCK1120 invalid full-control transition %d to %d", from, to)
	}
	return nil
}

func beginNativeCompletionV1(control *atomic.Uint64, generation uint32) (uint64, error) {
	free, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, generation)
	building, _ := PackNativeCompletionControlV1(NativeCompletionBuildingV1, generation)
	if !control.CompareAndSwap(free, building) {
		return 0, fmt.Errorf("KCOMP1001 completion is not FREE at the descriptor generation")
	}
	return building, nil
}

func publishNativeCompletionV1(control *atomic.Uint64, building uint64, generation uint32) error {
	ready, _ := PackNativeCompletionControlV1(NativeCompletionReadyV1, generation)
	if !control.CompareAndSwap(building, ready) {
		return fmt.Errorf("KCOMP1002 BUILDING to READY full-control CAS lost")
	}
	return nil
}

func consumeNativeDescriptorV1(
	descriptorControl *atomic.Uint64,
	completionControl *atomic.Uint64,
	cancelWord *atomic.Uint64,
	generation uint32,
	terminalStates []NativeDescriptorStateV1,
	retiredState NativeDescriptorStateV1,
	finalize func() error,
	clear func(),
) error {
	var descriptorTerminal uint64
	for _, state := range terminalStates {
		candidate, _ := PackNativeDescriptorControlV1(uint8(state), generation)
		if descriptorControl.Load() == candidate {
			descriptorTerminal = candidate
			break
		}
	}
	if descriptorTerminal == 0 {
		return fmt.Errorf("KCOMP1003 descriptor is not terminal")
	}
	ready, _ := PackNativeCompletionControlV1(NativeCompletionReadyV1, generation)
	claimed, _ := PackNativeCompletionControlV1(NativeCompletionClaimedV1, generation)
	consumed, _ := PackNativeCompletionControlV1(NativeCompletionConsumedV1, generation)
	if !completionControl.CompareAndSwap(ready, claimed) ||
		!completionControl.CompareAndSwap(claimed, consumed) {
		return fmt.Errorf("KCOMP1004 completion is not singly consumable")
	}
	if finalize != nil {
		if err := finalize(); err != nil {
			return fmt.Errorf("KCOMP1009 completion authority finalization failed: %w", err)
		}
	}
	clear()
	if generation == ^uint32(0) {
		completionRetired, _ := PackNativeCompletionControlV1(NativeCompletionRetiredV1, generation)
		descriptorRetired, _ := PackNativeDescriptorControlV1(uint8(retiredState), generation)
		if !completionControl.CompareAndSwap(consumed, completionRetired) {
			return fmt.Errorf("KCOMP1005 completion retire CAS lost")
		}
		cancel, _ := PackCancelWordV1(generation, CancelReasonShutdownV1)
		cancelWord.Store(cancel)
		if !descriptorControl.CompareAndSwap(descriptorTerminal, descriptorRetired) {
			return fmt.Errorf("KCOMP1006 descriptor retire CAS lost")
		}
		return nil
	}
	nextGeneration := generation + 1
	completionFree, _ := PackNativeCompletionControlV1(NativeCompletionFreeV1, nextGeneration)
	descriptorFree, _ := PackNativeDescriptorControlV1(
		uint8(ReactorDescriptorFreeV1),
		nextGeneration,
	)
	if !completionControl.CompareAndSwap(consumed, completionFree) {
		return fmt.Errorf("KCOMP1007 completion recycle CAS lost")
	}
	cancel, _ := PackCancelWordV1(nextGeneration, 0)
	cancelWord.Store(cancel)
	if !descriptorControl.CompareAndSwap(descriptorTerminal, descriptorFree) {
		return fmt.Errorf("KCOMP1008 descriptor recycle CAS lost")
	}
	return nil
}

func copyKernelReactorDescriptorPayloadV1(
	out *KernelReactorDescriptorV1,
	in *KernelReactorDescriptorV1,
) {
	out.OperationKind = in.OperationKind
	out.Flags = in.Flags
	out.DomainHandle = in.DomainHandle
	out.ActorSlotPtr = in.ActorSlotPtr
	out.ActorGeneration = in.ActorGeneration
	out.NodeEpoch = in.NodeEpoch
	out.FD = in.FD
	out.Events = in.Events
	out.DeadlineNS = in.DeadlineNS
	out.OwnerWorkerHandle = in.OwnerWorkerHandle
	out.PinnedBufferPtr = in.PinnedBufferPtr
	out.PinnedBufferBytes = in.PinnedBufferBytes
	out.ResultPtr = in.ResultPtr
	out.ResultBytes = in.ResultBytes
	out.OperationCookie = in.OperationCookie
	out.PinnedLeaseHandle = in.PinnedLeaseHandle
	out.ContractDigest = in.ContractDigest
	out.PayloadDigest = in.PayloadDigest
	out.FDCapabilityHandle = in.FDCapabilityHandle
	out.IPCSessionHandle = in.IPCSessionHandle
	out.IPCStagingSlotHandle = in.IPCStagingSlotHandle
	out.IPCPacketCapacity = in.IPCPacketCapacity
	out.IPCPacketProfile = in.IPCPacketProfile
	out.IPCAncillaryProfile = in.IPCAncillaryProfile
	out.IPCControlCapacity = in.IPCControlCapacity
	out.IPCRightsPolicy = in.IPCRightsPolicy
	out.TransientFDLeaseHandle = in.TransientFDLeaseHandle
	out.TransferObjectHandle = in.TransferObjectHandle
}

func copyKernelBlockingDescriptorPayloadV1(
	out *KernelBlockingDescriptorV1,
	in *KernelBlockingDescriptorV1,
) {
	out.OperationKind = in.OperationKind
	out.Flags = in.Flags
	out.DomainHandle = in.DomainHandle
	out.ActorSlotPtr = in.ActorSlotPtr
	out.ActorGeneration = in.ActorGeneration
	out.ScopeGeneration = in.ScopeGeneration
	out.DirFD = in.DirFD
	out.FD = in.FD
	out.PathPtr = in.PathPtr
	out.PathBytes = in.PathBytes
	out.FileOffset = in.FileOffset
	out.BufferPtr = in.BufferPtr
	out.BufferBytes = in.BufferBytes
	out.RequestedBytes = in.RequestedBytes
	out.ResultPtr = in.ResultPtr
	out.ResultBytes = in.ResultBytes
	out.DeadlineNS = in.DeadlineNS
	out.OwnerWorkerHandle = in.OwnerWorkerHandle
	out.PinnedLeaseHandle = in.PinnedLeaseHandle
	out.OperationCookie = in.OperationCookie
	out.ContractDigest = in.ContractDigest
	out.InputDigest = in.InputDigest
	out.DirFDCapabilityHandle = in.DirFDCapabilityHandle
	out.FDCapabilityHandle = in.FDCapabilityHandle
	out.ReservedZero1 = in.ReservedZero1
}

func clearKernelReactorDescriptorPayloadV1(out *KernelReactorDescriptorV1) {
	out.OperationKind = 0
	out.Flags = 0
	out.DomainHandle = 0
	out.ActorSlotPtr = 0
	out.ActorGeneration = 0
	out.NodeEpoch = 0
	out.FD = 0
	out.Events = 0
	out.DeadlineNS = 0
	out.OwnerWorkerHandle = 0
	out.PinnedBufferPtr = 0
	out.PinnedBufferBytes = 0
	out.ResultPtr = 0
	out.ResultBytes = 0
	out.OperationCookie = 0
	out.PinnedLeaseHandle = 0
	out.ContractDigest = [32]byte{}
	out.PayloadDigest = [32]byte{}
	out.FDCapabilityHandle = 0
	out.IPCSessionHandle = 0
	out.IPCStagingSlotHandle = 0
	out.IPCPacketCapacity = 0
	out.IPCPacketProfile = 0
	out.IPCAncillaryProfile = 0
	out.IPCControlCapacity = 0
	out.IPCRightsPolicy = 0
	out.TransientFDLeaseHandle = 0
	out.TransferObjectHandle = 0
}

func clearKernelReactorCompletionPayloadV1(out *KernelReactorCompletionV1) {
	out.DescriptorHandle = 0
	out.Status = 0
	out.Detail = 0
	out.Flags = 0
	out.ReservedZero0 = 0
	out.CompletedBytes = 0
	out.OperationCookie = 0
	out.ActorGeneration = 0
	out.OwnerWorkerHandle = 0
	out.OutputDigest = [32]byte{}
	out.IPCTransferDisposition = 0
	out.IPCAncillaryCount = 0
	out.IPCSessionHandle = 0
	out.TransientFDLeaseHandle = 0
	out.TransferObjectHandle = 0
}

func clearKernelBlockingDescriptorPayloadV1(out *KernelBlockingDescriptorV1) {
	out.OperationKind = 0
	out.Flags = 0
	out.DomainHandle = 0
	out.ActorSlotPtr = 0
	out.ActorGeneration = 0
	out.ScopeGeneration = 0
	out.DirFD = 0
	out.FD = 0
	out.PathPtr = 0
	out.PathBytes = 0
	out.FileOffset = 0
	out.BufferPtr = 0
	out.BufferBytes = 0
	out.RequestedBytes = 0
	out.ResultPtr = 0
	out.ResultBytes = 0
	out.DeadlineNS = 0
	out.OwnerWorkerHandle = 0
	out.PinnedLeaseHandle = 0
	out.OperationCookie = 0
	out.ContractDigest = [32]byte{}
	out.InputDigest = [32]byte{}
	out.DirFDCapabilityHandle = 0
	out.FDCapabilityHandle = 0
	out.ReservedZero1 = [16]byte{}
}

func clearKernelBlockingCompletionPayloadV1(out *KernelBlockingCompletionV1) {
	out.DescriptorHandle = 0
	out.Status = 0
	out.Flags = 0
	out.PositiveErrno = 0
	out.ReservedZero0 = 0
	out.CompletedBytes = 0
	out.ResultValue = 0
	out.OperationCookie = 0
	out.ActorGeneration = 0
	out.OwnerWorkerHandle = 0
	out.ResultDigest = [32]byte{}
	out.ReservedZero1 = [24]byte{}
}

type FdCapabilityStateV1 uint8

const (
	FdCapabilityFreeV1 FdCapabilityStateV1 = iota
	FdCapabilityReservedV1
	FdCapabilityOpenV1
	FdCapabilityClosingV1
	FdCapabilityRevokedV1
	FdCapabilityRetiredV1
)

type FdCapabilityClassV1 uint32

const (
	FdCapabilityClassDirectoryV1 FdCapabilityClassV1 = iota + 1
	FdCapabilityClassRegularV1
	FdCapabilityClassStreamV1
	FdCapabilityClassSeqpacketV1
	FdCapabilityClassSignalfdV1
	FdCapabilityClassTimerfdV1
	FdCapabilityClassInotifyV1
	FdCapabilityClassEventfdV1
)

type FdCapabilityAccessV1 uint32

const (
	FdCapabilityAccessReadV1 FdCapabilityAccessV1 = iota + 1
	FdCapabilityAccessWriteV1
	FdCapabilityAccessReadWriteV1
)

type FdCapabilityRecordV1 struct {
	Control           atomic.Uint64
	RawFD             int32
	Class             uint32
	Access            uint32
	Flags             uint32
	OwnerDomainHandle uint64
	IdentityDigest    [32]byte
}

type FdCapabilityRegistryV1 struct {
	Records [FdCapabilityCapacityV1]FdCapabilityRecordV1
}

func PackFdCapabilityControlV1(
	state FdCapabilityStateV1,
	refs uint32,
	generation uint32,
) (uint64, bool) {
	if state > FdCapabilityRetiredV1 || refs > FdCapabilityMaximumRefsV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(refs)<<8 | uint64(state), true
}

func UnpackFdCapabilityControlV1(word uint64) (
	state FdCapabilityStateV1,
	refs uint32,
	generation uint32,
	ok bool,
) {
	state = FdCapabilityStateV1(word & 0xff)
	refs = uint32(word>>8) & 0xffffff
	generation = uint32(word >> 32)
	if state > FdCapabilityRetiredV1 || refs > FdCapabilityMaximumRefsV1 || generation == 0 {
		return 0, 0, 0, false
	}
	return state, refs, generation, true
}

type FdCapabilityV1 struct {
	Record        FdCapabilityRecordV1
	closeObserved atomic.Bool
	closeConsumed atomic.Bool
	mu            sync.Mutex
}

type FdCapabilitySlotModelV1 struct {
	*FdCapabilityV1
	slot uint32
}

func NewFdCapabilitySlotModelV1(
	slot uint32,
	rawFD int32,
	class FdCapabilityClassV1,
	access FdCapabilityAccessV1,
	generation uint32,
) (*FdCapabilitySlotModelV1, error) {
	if slot >= FdCapabilityCapacityV1 {
		return nil, fmt.Errorf("FDCAP1019 fd capability registry is full")
	}
	capability, err := NewFdCapabilityV1(rawFD, class, access, generation)
	if err != nil {
		return nil, err
	}
	return &FdCapabilitySlotModelV1{FdCapabilityV1: capability, slot: slot}, nil
}

func NewFreeFdCapabilitySlotModelV1(
	slot uint32,
	generation uint32,
) (*FdCapabilitySlotModelV1, error) {
	if slot >= FdCapabilityCapacityV1 || generation == 0 {
		return nil, fmt.Errorf("FDCAP1023 invalid free capability slot")
	}
	capability := &FdCapabilityV1{}
	capability.Record.RawFD = -1
	control, _ := PackFdCapabilityControlV1(FdCapabilityFreeV1, 0, generation)
	capability.Record.Control.Store(control)
	return &FdCapabilitySlotModelV1{FdCapabilityV1: capability, slot: slot}, nil
}

func (capability *FdCapabilitySlotModelV1) ReserveOpenat2OutputV1(
	directoryCapabilityHandle uint64,
	operationCookie uint64,
	access FdCapabilityAccessV1,
	ownerDomainHandle uint64,
	pathDigest [32]byte,
) error {
	if capability == nil || capability.FdCapabilityV1 == nil || operationCookie == 0 ||
		(access != FdCapabilityAccessReadV1 && access != FdCapabilityAccessWriteV1) ||
		pathDigest == ([32]byte{}) {
		return fmt.Errorf("FDCAP1024 invalid OPENAT2 output reservation")
	}
	directoryGeneration, _, directoryOK := DecodeKernelHandleV1(directoryCapabilityHandle)
	if directoryGeneration == 0 || !directoryOK {
		return fmt.Errorf("FDCAP1024 invalid OPENAT2 directory generation")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return fmt.Errorf("FDCAP1024 invalid reserved output owner")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityFreeV1 || refs != 0 || capability.Record.RawFD != -1 ||
		capability.Record.Class != 0 || capability.Record.Access != 0 || capability.Record.Flags != 0 ||
		capability.Record.OwnerDomainHandle != 0 || capability.Record.IdentityDigest != ([32]byte{}) {
		return fmt.Errorf("FDCAP1025 output capability is not exact FREE")
	}
	reserved, _ := PackFdCapabilityControlV1(FdCapabilityReservedV1, 0, generation)
	if !capability.Record.Control.CompareAndSwap(old, reserved) {
		return fmt.Errorf("FDCAP1026 FREE to RESERVED full-control CAS lost")
	}
	capability.Record.Class = uint32(FdCapabilityClassRegularV1)
	capability.Record.Access = uint32(access)
	capability.Record.OwnerDomainHandle = ownerDomainHandle
	capability.Record.IdentityDigest = openat2OutputIdentityDigestV1(
		directoryGeneration,
		operationCookie,
		access,
		pathDigest,
	)
	return nil
}

func openat2OutputIdentityDigestV1(
	directoryGeneration uint32,
	operationCookie uint64,
	access FdCapabilityAccessV1,
	pathDigest [32]byte,
) [32]byte {
	var preimage [48]byte
	binary.LittleEndian.PutUint32(preimage[0:4], directoryGeneration)
	binary.LittleEndian.PutUint64(preimage[4:12], operationCookie)
	binary.LittleEndian.PutUint32(preimage[12:16], uint32(access))
	copy(preimage[16:], pathDigest[:])
	return sha256.Sum256(preimage[:])
}

func (capability *FdCapabilitySlotModelV1) HandleV1() uint64 {
	if capability == nil || capability.FdCapabilityV1 == nil {
		return 0
	}
	_, _, generation, ok := UnpackFdCapabilityControlV1(capability.Record.Control.Load())
	if !ok {
		return 0
	}
	return EncodeKernelHandleV1(generation, capability.slot+1)
}

func (capability *FdCapabilitySlotModelV1) InstallReservedV1(rawFD int32, flags uint32) error {
	if capability == nil || capability.FdCapabilityV1 == nil || rawFD < 0 {
		return fmt.Errorf("FDCAP1027 invalid reserved capability install")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityReservedV1 || refs != 0 || capability.Record.RawFD != -1 ||
		capability.Record.IdentityDigest == ([32]byte{}) || capability.Record.OwnerDomainHandle == 0 {
		return fmt.Errorf("FDCAP1028 output capability is not authenticated RESERVED")
	}
	capability.Record.RawFD = rawFD
	capability.Record.Flags = flags
	opened, _ := PackFdCapabilityControlV1(FdCapabilityOpenV1, 0, generation)
	if !capability.Record.Control.CompareAndSwap(old, opened) {
		capability.Record.RawFD = -1
		capability.Record.Flags = 0
		return fmt.Errorf("FDCAP1029 RESERVED to OPEN full-control CAS lost")
	}
	return nil
}

func (capability *FdCapabilitySlotModelV1) ReleaseReservedV1() error {
	if capability == nil || capability.FdCapabilityV1 == nil {
		return fmt.Errorf("FDCAP1030 missing reserved capability")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityReservedV1 || refs != 0 || capability.Record.RawFD != -1 {
		return fmt.Errorf("FDCAP1031 capability is not releasable RESERVED")
	}
	capability.Record.Class = 0
	capability.Record.Access = 0
	capability.Record.Flags = 0
	capability.Record.OwnerDomainHandle = 0
	capability.Record.IdentityDigest = [32]byte{}
	if generation == ^uint32(0) {
		retired, _ := PackFdCapabilityControlV1(FdCapabilityRetiredV1, 0, generation)
		if !capability.Record.Control.CompareAndSwap(old, retired) {
			return fmt.Errorf("FDCAP1032 reserved capability retirement CAS lost")
		}
		return nil
	}
	free, _ := PackFdCapabilityControlV1(FdCapabilityFreeV1, 0, generation+1)
	if !capability.Record.Control.CompareAndSwap(old, free) {
		return fmt.Errorf("FDCAP1033 reserved capability recycle CAS lost")
	}
	return nil
}

func NewFdCapabilityV1(
	rawFD int32,
	class FdCapabilityClassV1,
	access FdCapabilityAccessV1,
	generation uint32,
) (*FdCapabilityV1, error) {
	if rawFD < 0 || class < FdCapabilityClassDirectoryV1 || class > FdCapabilityClassEventfdV1 ||
		access < FdCapabilityAccessReadV1 || access > FdCapabilityAccessReadWriteV1 || generation == 0 {
		return nil, fmt.Errorf("FDCAP1001 invalid fd capability identity")
	}
	value := &FdCapabilityV1{}
	value.Record.RawFD = rawFD
	value.Record.Class = uint32(class)
	value.Record.Access = uint32(access)
	control, _ := PackFdCapabilityControlV1(FdCapabilityOpenV1, 0, generation)
	value.Record.Control.Store(control)
	return value, nil
}

func (capability *FdCapabilityV1) BindAuthorityV1(
	ownerDomainHandle uint64,
	identityDigest [32]byte,
	flags uint32,
) error {
	if capability == nil || identityDigest == ([32]byte{}) {
		return fmt.Errorf("FDCAP1020 missing capability authority")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return fmt.Errorf("FDCAP1021 invalid capability owner domain")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	state, refs, _, ok := UnpackFdCapabilityControlV1(capability.Record.Control.Load())
	if !ok || state != FdCapabilityOpenV1 || refs != 0 ||
		capability.Record.OwnerDomainHandle != 0 || capability.Record.IdentityDigest != ([32]byte{}) {
		return fmt.Errorf("FDCAP1022 capability authority is already published or in use")
	}
	capability.Record.OwnerDomainHandle = ownerDomainHandle
	capability.Record.IdentityDigest = identityDigest
	capability.Record.Flags = flags
	return nil
}

func (capability *FdCapabilityV1) AcquireRefV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1002 missing capability")
	}
	for {
		old := capability.Record.Control.Load()
		state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
		if !ok || state != FdCapabilityOpenV1 || refs >= FdCapabilityMaximumRefsV1 {
			return fmt.Errorf("FDCAP1003 capability cannot acquire a reference")
		}
		next, _ := PackFdCapabilityControlV1(state, refs+1, generation)
		if capability.Record.Control.CompareAndSwap(old, next) {
			return nil
		}
	}
}

func (capability *FdCapabilityV1) ReleaseRefV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1004 missing capability")
	}
	for {
		old := capability.Record.Control.Load()
		state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
		if !ok || state != FdCapabilityOpenV1 || refs == 0 {
			return fmt.Errorf("FDCAP1005 capability has no releasable reference")
		}
		next, _ := PackFdCapabilityControlV1(state, refs-1, generation)
		if capability.Record.Control.CompareAndSwap(old, next) {
			return nil
		}
	}
}

func (capability *FdCapabilityV1) PrepareCloseV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1006 missing capability")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityOpenV1 || refs != 0 {
		return fmt.Errorf("FDCAP1007 close requires OPEN(0)")
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityClosingV1, 1, generation)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1008 close prepare CAS lost")
	}
	return nil
}

func (capability *FdCapabilityV1) CancelCloseV1() error {
	if capability == nil || capability.closeObserved.Load() {
		return fmt.Errorf("FDCAP1009 close cannot be canceled")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityClosingV1 || refs != 1 {
		return fmt.Errorf("FDCAP1010 close is not prepared")
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityOpenV1, 0, generation)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1011 close cancel CAS lost")
	}
	return nil
}

func (capability *FdCapabilityV1) ObserveCloseReturnV1(_ error) error {
	if capability == nil {
		return fmt.Errorf("FDCAP1012 missing capability")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	if capability.closeObserved.Load() {
		return fmt.Errorf("FDCAP1012 Linux close return was already observed")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityClosingV1 || refs != 1 {
		return fmt.Errorf("FDCAP1013 close return without CLOSING(1)")
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityRevokedV1, 1, generation)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1014 close return CAS lost")
	}
	capability.closeObserved.Store(true)
	return nil
}

func (capability *FdCapabilityV1) ConsumeCloseV1() error {
	if capability == nil {
		return fmt.Errorf("FDCAP1015 missing capability")
	}
	capability.mu.Lock()
	defer capability.mu.Unlock()
	if !capability.closeObserved.Load() || capability.closeConsumed.Load() {
		return fmt.Errorf("FDCAP1015 close return was not observed")
	}
	old := capability.Record.Control.Load()
	state, refs, generation, ok := UnpackFdCapabilityControlV1(old)
	if !ok || state != FdCapabilityRevokedV1 || refs != 1 {
		return fmt.Errorf("FDCAP1016 close completion is not consumable")
	}
	capability.Record.RawFD = -1
	capability.Record.Class = 0
	capability.Record.Access = 0
	capability.Record.Flags = 0
	capability.Record.OwnerDomainHandle = 0
	capability.Record.IdentityDigest = [32]byte{}
	if generation == ^uint32(0) {
		next, _ := PackFdCapabilityControlV1(FdCapabilityRetiredV1, 0, generation)
		if !capability.Record.Control.CompareAndSwap(old, next) {
			return fmt.Errorf("FDCAP1017 fd capability retire CAS lost")
		}
		capability.closeConsumed.Store(true)
		return nil
	}
	next, _ := PackFdCapabilityControlV1(FdCapabilityFreeV1, 0, generation+1)
	if !capability.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDCAP1018 fd capability recycle CAS lost")
	}
	capability.closeConsumed.Store(true)
	return nil
}

type ReactorRegistrationStateV1 uint8

const (
	ReactorRegistrationFreeV1 ReactorRegistrationStateV1 = iota
	ReactorRegistrationBindingV1
	ReactorRegistrationBoundV1
	ReactorRegistrationUnbindingV1
	ReactorRegistrationRetiredV1
)

type ReactorDirectionV1 uint32

const (
	ReactorDirectionReadV1 ReactorDirectionV1 = iota + 1
	ReactorDirectionWriteV1
)

type ReactorRegistrationV1 struct {
	Control               atomic.Uint64
	FDCapabilityHandle    uint64
	RawFD                 int32
	CurrentMask           uint32
	ReadDescriptorHandle  atomic.Uint64
	WriteDescriptorHandle atomic.Uint64
	ReadMask              uint32
	WriteMask             uint32
	EventToken            uint64
	ReservedZero          [8]byte
}

type ReactorRegistrationRegistryV1 struct {
	Records [ReactorRegistrationCapacityV1]ReactorRegistrationV1
}

func packReactorRegistrationControlV1(
	state ReactorRegistrationStateV1,
	attached uint8,
	generation uint32,
) uint64 {
	return uint64(generation)<<32 | uint64(attached&3)<<4 | uint64(state)
}

func unpackReactorRegistrationControlV1(word uint64) (
	state ReactorRegistrationStateV1,
	attached uint8,
	generation uint32,
	ok bool,
) {
	if word&0x00000000ffffffc0 != 0 {
		return 0, 0, 0, false
	}
	state = ReactorRegistrationStateV1(word & 0xf)
	attached = uint8(word>>4) & 3
	generation = uint32(word >> 32)
	return state, attached, generation,
		state <= ReactorRegistrationRetiredV1 && generation != 0
}

type ReactorRegistrationModelV1 struct {
	Record             ReactorRegistrationV1
	generation         uint32
	slotPlusOne        uint32
	fdCapabilityHandle uint64
	poisoned           bool
	mu                 sync.Mutex
}

type ReactorEpollOperationV1 uint32

const (
	ReactorEpollAddV1 ReactorEpollOperationV1 = iota + 1
	ReactorEpollModV1
	ReactorEpollDelV1
)

type ReactorEpollCtlObservationV1 struct {
	Operation     ReactorEpollOperationV1
	RawFD         int32
	Mask          uint32
	EventToken    uint64
	PositiveErrno uint32
}

type reactorEpollAttachFailureV1 struct {
	positiveErrno uint32
	fatal         bool
}

func (failure *reactorEpollAttachFailureV1) Error() string {
	if failure.fatal {
		return fmt.Sprintf(
			"RREG1009 attached-direction epoll MOD failure is fatal: errno %d",
			failure.positiveErrno,
		)
	}
	return fmt.Sprintf(
		"RREG1008 first-direction epoll ADD failed with errno %d",
		failure.positiveErrno,
	)
}

func NewReactorRegistrationModelV1(
	rawFD int32,
	registrationGeneration uint32,
	fdCapabilityHandle uint64,
) (*ReactorRegistrationModelV1, error) {
	model, err := NewFreeReactorRegistrationModelV1(
		registrationGeneration,
		fdCapabilityHandle,
	)
	if err != nil {
		return nil, err
	}
	if err := model.BindV1(rawFD, fdCapabilityHandle); err != nil {
		return nil, err
	}
	return model, nil
}

func NewFreeReactorRegistrationModelV1(
	registrationGeneration uint32,
	fdCapabilityHandle uint64,
) (*ReactorRegistrationModelV1, error) {
	fdGeneration, fdCapabilitySlotPlusOne, ok := DecodeKernelHandleV1(fdCapabilityHandle)
	model := &ReactorRegistrationModelV1{
		generation:         registrationGeneration,
		slotPlusOne:        fdCapabilitySlotPlusOne,
		fdCapabilityHandle: fdCapabilityHandle,
	}
	if registrationGeneration == 0 || !ok || fdGeneration == 0 ||
		fdCapabilitySlotPlusOne > ReactorRegistrationCapacityV1 {
		return nil, fmt.Errorf("RREG1001 invalid registration identity")
	}
	model.Record.RawFD = -1
	model.Record.Control.Store(packReactorRegistrationControlV1(
		ReactorRegistrationFreeV1,
		0,
		registrationGeneration,
	))
	return model, nil
}

func (model *ReactorRegistrationModelV1) BindV1(
	rawFD int32,
	fdCapabilityHandle uint64,
) error {
	if model == nil || rawFD < 0 || fdCapabilityHandle != model.fdCapabilityHandle {
		return fmt.Errorf("RREG1043 invalid registration binding")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationFreeV1 || attached != 0 ||
		generation != model.generation || model.Record.FDCapabilityHandle != 0 ||
		model.Record.RawFD != -1 || model.Record.CurrentMask != 0 ||
		model.Record.ReadDescriptorHandle.Load() != 0 || model.Record.WriteDescriptorHandle.Load() != 0 ||
		model.Record.ReadMask != 0 || model.Record.WriteMask != 0 || model.Record.EventToken != 0 {
		return fmt.Errorf("RREG1044 registration record is not exact FREE")
	}
	binding := packReactorRegistrationControlV1(
		ReactorRegistrationBindingV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(old, binding) {
		return fmt.Errorf("RREG1045 FREE to BINDING full-control CAS lost")
	}
	model.Record.FDCapabilityHandle = fdCapabilityHandle
	model.Record.RawFD = rawFD
	model.Record.EventToken = EncodeReactorEventTokenV1(model.generation, model.slotPlusOne)
	bound := packReactorRegistrationControlV1(
		ReactorRegistrationBoundV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(binding, bound) {
		return fmt.Errorf("RREG1046 BINDING to BOUND publication CAS lost")
	}
	return nil
}

func EncodeReactorEventTokenV1(generation, fdCapabilitySlotPlusOne uint32) uint64 {
	if generation == 0 || fdCapabilitySlotPlusOne == 0 {
		return 0
	}
	return uint64(generation)<<32 | uint64(fdCapabilitySlotPlusOne)
}

func (model *ReactorRegistrationModelV1) ReserveDirectionV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
	mask uint32,
) error {
	if model == nil || descriptorHandle == 0 || !validReactorDirectionMaskV1(direction, mask) {
		return fmt.Errorf("RREG1047 invalid direction reservation")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation {
		return fmt.Errorf("RREG1048 registration cannot reserve a direction")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	switch direction {
	case ReactorDirectionReadV1:
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	case ReactorDirectionWriteV1:
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	default:
		return fmt.Errorf("RREG1049 unknown direction")
	}
	if attached&attachedBit != 0 || *directionMask != 0 ||
		!directionHandle.CompareAndSwap(0, descriptorHandle) {
		return fmt.Errorf("RREG1050 direction is occupied")
	}
	*directionMask = mask
	return nil
}

func (model *ReactorRegistrationModelV1) ReleaseReservedDirectionV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
) error {
	if model == nil || descriptorHandle == 0 {
		return fmt.Errorf("RREG1051 invalid reserved direction release")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation {
		return fmt.Errorf("RREG1052 registration cannot release a reserved direction")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	if direction == ReactorDirectionReadV1 {
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	} else if direction == ReactorDirectionWriteV1 {
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	} else {
		return fmt.Errorf("RREG1053 unknown direction")
	}
	if attached&attachedBit != 0 || *directionMask == 0 ||
		!directionHandle.CompareAndSwap(descriptorHandle, 0) {
		return fmt.Errorf("RREG1054 direction is not an exact unattached reservation")
	}
	*directionMask = 0
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateDirectionV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
	mask uint32,
	wantAttached bool,
) error {
	if model == nil || descriptorHandle == 0 || !validReactorDirectionMaskV1(direction, mask) {
		return fmt.Errorf("RREG1055 invalid direction validation")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation {
		return fmt.Errorf("RREG1056 registration is not live BOUND")
	}
	var handle uint64
	var storedMask uint32
	var attachedBit uint8
	if direction == ReactorDirectionReadV1 {
		handle = model.Record.ReadDescriptorHandle.Load()
		storedMask = model.Record.ReadMask
		attachedBit = 1
	} else if direction == ReactorDirectionWriteV1 {
		handle = model.Record.WriteDescriptorHandle.Load()
		storedMask = model.Record.WriteMask
		attachedBit = 2
	} else {
		return fmt.Errorf("RREG1057 unknown direction")
	}
	isAttached := attached&attachedBit != 0
	if handle != descriptorHandle || storedMask != mask || isAttached != wantAttached ||
		(wantAttached && model.Record.CurrentMask&mask != mask) {
		return fmt.Errorf("RREG1058 descriptor direction binding mismatch")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) AttachV1(
	direction ReactorDirectionV1,
	descriptorHandle uint64,
	mask uint32,
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil || descriptorHandle == 0 || !validReactorDirectionMaskV1(direction, mask) {
		return fmt.Errorf("RREG1002 invalid direction reservation")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.poisoned {
		return fmt.Errorf("RREG1003 registration is retained after fatal epoll_ctl ambiguity")
	}
	oldControl := model.Record.Control.Load()
	state, attachedBefore, generation, ok := unpackReactorRegistrationControlV1(oldControl)
	if !ok || state != ReactorRegistrationBoundV1 || generation != model.generation {
		return fmt.Errorf("RREG1004 registration is not generation-bound BOUND")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	switch direction {
	case ReactorDirectionReadV1:
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	case ReactorDirectionWriteV1:
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	default:
		return fmt.Errorf("RREG1005 unknown direction")
	}
	reservedHere := false
	if directionHandle.Load() == 0 {
		if !directionHandle.CompareAndSwap(0, descriptorHandle) {
			return fmt.Errorf("RREG1006 direction is occupied")
		}
		*directionMask = mask
		reservedHere = true
	} else if directionHandle.Load() != descriptorHandle || *directionMask != mask {
		return fmt.Errorf("RREG1006 direction is occupied")
	}
	if attachedBefore&attachedBit != 0 {
		if reservedHere {
			directionHandle.Store(0)
			*directionMask = 0
		}
		return fmt.Errorf("RREG1006 direction is already attached")
	}
	attached := attachedBefore | attachedBit
	currentMask := model.Record.CurrentMask | mask
	wantOperation := ReactorEpollAddV1
	if attachedBefore != 0 {
		wantOperation = ReactorEpollModV1
	}
	if observation.Operation != wantOperation || observation.RawFD != model.Record.RawFD ||
		observation.Mask != currentMask || observation.EventToken != model.Record.EventToken {
		if reservedHere {
			directionHandle.Store(0)
			*directionMask = 0
		}
		return fmt.Errorf("RREG1007 epoll ADD/MOD observation substitution")
	}
	if observation.PositiveErrno != 0 {
		if wantOperation == ReactorEpollAddV1 {
			directionHandle.Store(0)
			*directionMask = 0
			return &reactorEpollAttachFailureV1{positiveErrno: observation.PositiveErrno}
		}
		model.poisoned = true
		return &reactorEpollAttachFailureV1{
			positiveErrno: observation.PositiveErrno,
			fatal:         true,
		}
	}
	nextControl := packReactorRegistrationControlV1(
		ReactorRegistrationBoundV1,
		attached,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(oldControl, nextControl) {
		if reservedHere {
			directionHandle.Store(0)
			*directionMask = 0
		}
		return fmt.Errorf("RREG1010 registration attach full-control CAS lost")
	}
	model.Record.CurrentMask = currentMask
	return nil
}

func (model *ReactorRegistrationModelV1) DetachV1(
	direction ReactorDirectionV1,
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil {
		return fmt.Errorf("RREG1011 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.poisoned {
		return fmt.Errorf("RREG1012 registration is retained after fatal epoll_ctl ambiguity")
	}
	oldControl := model.Record.Control.Load()
	state, attachedBefore, generation, ok := unpackReactorRegistrationControlV1(oldControl)
	if !ok || state != ReactorRegistrationBoundV1 || generation != model.generation {
		return fmt.Errorf("RREG1013 registration is not generation-bound BOUND")
	}
	var directionHandle *atomic.Uint64
	var directionMask *uint32
	var attachedBit uint8
	switch direction {
	case ReactorDirectionReadV1:
		directionHandle = &model.Record.ReadDescriptorHandle
		directionMask = &model.Record.ReadMask
		attachedBit = 1
	case ReactorDirectionWriteV1:
		directionHandle = &model.Record.WriteDescriptorHandle
		directionMask = &model.Record.WriteMask
		attachedBit = 2
	default:
		return fmt.Errorf("RREG1014 unknown direction")
	}
	handle := directionHandle.Load()
	if handle == 0 || attachedBefore&attachedBit == 0 {
		return fmt.Errorf("RREG1015 direction is empty")
	}
	oldMask := *directionMask
	oldCurrentMask := model.Record.CurrentMask
	attached := attachedBefore &^ attachedBit
	nextMask := uint32(0)
	if attached&1 != 0 {
		nextMask |= model.Record.ReadMask
	}
	if attached&2 != 0 {
		nextMask |= model.Record.WriteMask
	}
	wantOperation := ReactorEpollDelV1
	if attached != 0 {
		wantOperation = ReactorEpollModV1
	}
	if observation.Operation != wantOperation || observation.RawFD != model.Record.RawFD ||
		observation.Mask != nextMask || observation.EventToken != model.Record.EventToken {
		return fmt.Errorf("RREG1016 epoll MOD/DEL observation substitution")
	}
	if observation.PositiveErrno != 0 {
		model.poisoned = true
		return fmt.Errorf("RREG1017 attached epoll MOD/DEL failure is fatal")
	}
	if !directionHandle.CompareAndSwap(handle, 0) {
		return fmt.Errorf("RREG1018 direction changed before detach publication")
	}
	*directionMask = 0
	model.Record.CurrentMask = nextMask
	nextGeneration := model.generation
	nextState := ReactorRegistrationBoundV1
	if attached == 0 {
		if model.generation == ^uint32(0) {
			nextState = ReactorRegistrationRetiredV1
			model.Record.EventToken = 0
		} else {
			nextGeneration++
			model.Record.EventToken = EncodeReactorEventTokenV1(nextGeneration, model.slotPlusOne)
		}
	}
	nextControl := packReactorRegistrationControlV1(
		nextState,
		attached,
		nextGeneration,
	)
	if !model.Record.Control.CompareAndSwap(oldControl, nextControl) {
		directionHandle.Store(handle)
		*directionMask = oldMask
		model.Record.CurrentMask = oldCurrentMask
		model.Record.EventToken = EncodeReactorEventTokenV1(model.generation, model.slotPlusOne)
		return fmt.Errorf("RREG1019 registration detach full-control CAS lost")
	}
	model.generation = nextGeneration
	return nil
}

func (model *ReactorRegistrationModelV1) RearmV1(
	observation ReactorEpollCtlObservationV1,
) error {
	if model == nil {
		return fmt.Errorf("RREG1029 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation || attached == 0 || model.Record.CurrentMask == 0 {
		return fmt.Errorf("RREG1030 registration cannot rearm")
	}
	if observation.Operation != ReactorEpollModV1 || observation.RawFD != model.Record.RawFD ||
		observation.Mask != model.Record.CurrentMask || observation.EventToken != model.Record.EventToken {
		return fmt.Errorf("RREG1031 epoll MOD rearm observation substitution")
	}
	if observation.PositiveErrno != 0 {
		model.poisoned = true
		return fmt.Errorf("RREG1032 epoll MOD rearm failure is fatal")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateEventTokenV1(token uint64) error {
	if model == nil || token != EncodeReactorEventTokenV1(model.generation, model.slotPlusOne) ||
		token != model.Record.EventToken {
		return fmt.Errorf("RREG1020 stale registration generation or numeric-fd ABA")
	}
	state, _, generation, ok := unpackReactorRegistrationControlV1(model.Record.Control.Load())
	if !ok || state != ReactorRegistrationBoundV1 || generation != model.generation ||
		model.Record.FDCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.RawFD < 0 {
		return fmt.Errorf("RREG1021 event token does not bind the current fd capability")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateCapabilityBindingV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1022 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, _, generation, ok := unpackReactorRegistrationControlV1(model.Record.Control.Load())
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation || fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD {
		return fmt.Errorf("RREG1023 registration/capability generation or raw-fd mismatch")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ValidateCloseProofV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1024 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(
		model.Record.Control.Load(),
	)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 || generation != model.generation ||
		attached != 0 || fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD ||
		model.Record.ReadDescriptorHandle.Load() != 0 ||
		model.Record.WriteDescriptorHandle.Load() != 0 ||
		model.Record.ReadMask != 0 ||
		model.Record.WriteMask != 0 ||
		model.Record.CurrentMask != 0 {
		return fmt.Errorf("RREG1025 close lacks an empty generation-bound registration proof")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) PrepareCloseV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1033 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationBoundV1 ||
		generation != model.generation || attached != 0 ||
		fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD ||
		model.Record.ReadDescriptorHandle.Load() != 0 || model.Record.WriteDescriptorHandle.Load() != 0 ||
		model.Record.ReadMask != 0 || model.Record.WriteMask != 0 || model.Record.CurrentMask != 0 {
		return fmt.Errorf("RREG1034 close lacks an empty generation-bound registration proof")
	}
	unbinding := packReactorRegistrationControlV1(
		ReactorRegistrationUnbindingV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(old, unbinding) {
		return fmt.Errorf("RREG1035 close registration reservation CAS lost")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) CancelCloseV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1036 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationUnbindingV1 ||
		generation != model.generation || attached != 0 ||
		fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD {
		return fmt.Errorf("RREG1037 close registration is not cancelable")
	}
	bound := packReactorRegistrationControlV1(
		ReactorRegistrationBoundV1,
		0,
		model.generation,
	)
	if !model.Record.Control.CompareAndSwap(old, bound) {
		return fmt.Errorf("RREG1038 close registration cancel CAS lost")
	}
	return nil
}

func (model *ReactorRegistrationModelV1) ConsumeCloseV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if model == nil {
		return fmt.Errorf("RREG1039 missing registration")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	old := model.Record.Control.Load()
	state, attached, generation, ok := unpackReactorRegistrationControlV1(old)
	if model.poisoned || !ok || state != ReactorRegistrationUnbindingV1 ||
		generation != model.generation || attached != 0 ||
		fdCapabilityHandle != model.fdCapabilityHandle ||
		model.Record.FDCapabilityHandle != fdCapabilityHandle || rawFD != model.Record.RawFD {
		return fmt.Errorf("RREG1040 close registration is not consumable")
	}
	model.Record.FDCapabilityHandle = 0
	model.Record.RawFD = -1
	model.Record.EventToken = 0
	if model.generation == ^uint32(0) {
		retired := packReactorRegistrationControlV1(
			ReactorRegistrationRetiredV1,
			0,
			model.generation,
		)
		if !model.Record.Control.CompareAndSwap(old, retired) {
			return fmt.Errorf("RREG1041 close registration retirement CAS lost")
		}
		return nil
	}
	nextGeneration := model.generation + 1
	free := packReactorRegistrationControlV1(
		ReactorRegistrationFreeV1,
		0,
		nextGeneration,
	)
	if !model.Record.Control.CompareAndSwap(old, free) {
		return fmt.Errorf("RREG1042 close registration recycle CAS lost")
	}
	model.generation = nextGeneration
	return nil
}

func (model *ReactorRegistrationModelV1) UnbindV1(
	fdCapabilityHandle uint64,
	rawFD int32,
) error {
	if err := model.PrepareCloseV1(fdCapabilityHandle, rawFD); err != nil {
		return err
	}
	return model.ConsumeCloseV1(fdCapabilityHandle, rawFD)
}

func validReactorDirectionMaskV1(direction ReactorDirectionV1, mask uint32) bool {
	switch direction {
	case ReactorDirectionReadV1:
		return mask == 0x40000019 || mask == 0x40002019
	case ReactorDirectionWriteV1:
		return mask == 0x4000001c
	default:
		return false
	}
}

type FdAdmissionRecordV1 struct {
	Control               atomic.Uint64
	SourceKind            uint32
	Class                 uint32
	Access                uint32
	Flags                 uint32
	OwnerDomainHandle     uint64
	ImportAuthorityHandle uint64
	SourceSequence        uint64
	RawFD                 int32
	ReservedZero0         uint32
	CapabilityHandle      uint64
	IdentityDigest        [32]byte
	ChannelBindingDigest  [32]byte
}

type FdImportAuthorityV1 struct {
	Control                 atomic.Uint64
	ChannelCapabilityHandle uint64
	OwnerDomainHandle       uint64
	PeerPID                 uint32
	PeerUID                 uint32
	ImportedCount           atomic.Uint32
	InflightCount           atomic.Uint32
	MaxImports              uint32
	AllowedClasses          uint32
	PeerIdentityDigest      [32]byte
	ChannelBindingDigest    [32]byte
	NextSequence            atomic.Uint64
	ReservedZero            [8]byte
}

type FdBootstrapEnvelopeV1 struct {
	ABIVersion           uint32
	StructBytes          uint32
	AuthorityHandle      uint64
	Sequence             uint64
	OwnerDomainHandle    uint64
	Class                uint32
	Access               uint32
	ImportNonce          [32]byte
	PeerIdentityDigest   [32]byte
	ChannelBindingDigest [32]byte
	ReservedZero         [24]byte
}

type FdAdmissionRegistryV1 struct {
	Records [FdAdmissionCapacityV1]FdAdmissionRecordV1
}

type FdImportAuthorityRegistryV1 struct {
	Records [FdImportAuthorityCapacityV1]FdImportAuthorityV1
}

type FdAdmissionStateV1 uint8

const (
	FdAdmissionFreeV1 FdAdmissionStateV1 = iota
	FdAdmissionReservedV1
	FdAdmissionValidatingV1
	FdAdmissionInstallingV1
	FdAdmissionInstalledV1
	FdAdmissionConsumedV1
	FdAdmissionRetiredV1
)

type FdAdmissionSourceV1 uint32

const (
	FdAdmissionKernelSignalfdV1 FdAdmissionSourceV1 = iota + 1
	FdAdmissionKernelTimerfdV1
	FdAdmissionKernelInotifyV1
	FdAdmissionKernelBootstrapSeqpacketV1
	FdAdmissionAuthenticatedSCMRightsV1
	FdAdmissionKernelEventfdV1
)

type FdInternalSourceFlagV1 uint32

const (
	FdInternalDeadlineControlV1 FdInternalSourceFlagV1 = 1 << iota
	FdInternalDeadlineTimerV1
)

type FdImportAuthorityStateV1 uint8

const (
	FdImportAuthorityFreeV1 FdImportAuthorityStateV1 = iota
	FdImportAuthorityAuthenticatingV1
	FdImportAuthorityAuthenticatedV1
	FdImportAuthorityRevokingV1
	FdImportAuthorityRevokedV1
	FdImportAuthorityRetiredV1
)

type FdImportAllowedClassV1 uint32

const (
	FdImportAllowDirectoryV1 FdImportAllowedClassV1 = 1 << iota
	FdImportAllowStreamV1
	FdImportAllowSeqpacketV1
)

const FdImportMaximumPerAuthorityV1 = 64

func PackFdAdmissionControlV1(state FdAdmissionStateV1, generation uint32) (uint64, bool) {
	if state > FdAdmissionRetiredV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func UnpackFdAdmissionControlV1(word uint64) (
	state FdAdmissionStateV1,
	generation uint32,
	ok bool,
) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = FdAdmissionStateV1(word)
	generation = uint32(word >> 32)
	return state, generation, state <= FdAdmissionRetiredV1 && generation != 0
}

func PackFdImportAuthorityControlV1(
	state FdImportAuthorityStateV1,
	generation uint32,
) (uint64, bool) {
	if state > FdImportAuthorityRetiredV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func UnpackFdImportAuthorityControlV1(word uint64) (
	state FdImportAuthorityStateV1,
	generation uint32,
	ok bool,
) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = FdImportAuthorityStateV1(word)
	generation = uint32(word >> 32)
	return state, generation, state <= FdImportAuthorityRetiredV1 && generation != 0
}

type FdAdmissionModelV1 struct {
	Record     FdAdmissionRecordV1
	slot       uint32
	generation uint32
	mu         sync.Mutex
}

func NewFdAdmissionModelV1(slot, generation uint32) (*FdAdmissionModelV1, error) {
	if slot >= FdAdmissionCapacityV1 || generation == 0 {
		return nil, fmt.Errorf("FDADM1001 admission slot or generation exceeds the fixed registry")
	}
	model := &FdAdmissionModelV1{slot: slot, generation: generation}
	control, _ := PackFdAdmissionControlV1(FdAdmissionFreeV1, generation)
	model.Record.Control.Store(control)
	model.Record.RawFD = -1
	return model, nil
}

func (model *FdAdmissionModelV1) ReserveV1(
	source FdAdmissionSourceV1,
	class FdCapabilityClassV1,
	access FdCapabilityAccessV1,
	ownerDomainHandle uint64,
	importAuthorityHandle uint64,
	sourceSequence uint64,
	rawFD int32,
	flags FdInternalSourceFlagV1,
) (uint64, error) {
	if model == nil || rawFD < 0 || source < FdAdmissionKernelSignalfdV1 ||
		source > FdAdmissionKernelEventfdV1 || class < FdCapabilityClassDirectoryV1 ||
		class > FdCapabilityClassEventfdV1 || access < FdCapabilityAccessReadV1 ||
		access > FdCapabilityAccessReadWriteV1 {
		return 0, fmt.Errorf("FDADM1002 invalid admission tuple")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return 0, fmt.Errorf("FDADM1003 invalid admission owner")
	}
	if flags&^(FdInternalDeadlineControlV1|FdInternalDeadlineTimerV1) != 0 ||
		flags == FdInternalDeadlineControlV1|FdInternalDeadlineTimerV1 {
		return 0, fmt.Errorf("FDADM1004 internal source flag mismatch")
	}
	if source == FdAdmissionAuthenticatedSCMRightsV1 {
		if _, _, ok := DecodeKernelHandleV1(importAuthorityHandle); !ok || sourceSequence == 0 ||
			flags != 0 {
			return 0, fmt.Errorf("FDADM1005 SCM_RIGHTS admission lacks authenticated authority")
		}
	} else if importAuthorityHandle != 0 || sourceSequence != 0 {
		return 0, fmt.Errorf("FDADM1006 Kernel-created admission contains import authority")
	}
	if !fdAdmissionSourceMatchesClassV1(source, class, flags) {
		return 0, fmt.Errorf("FDADM1007 source, class or internal-use substitution")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	free, _ := PackFdAdmissionControlV1(FdAdmissionFreeV1, model.generation)
	reserved, _ := PackFdAdmissionControlV1(FdAdmissionReservedV1, model.generation)
	if !model.Record.Control.CompareAndSwap(free, reserved) {
		return 0, fmt.Errorf("FDADM1008 admission record is not FREE")
	}
	model.Record.SourceKind = uint32(source)
	model.Record.Class = uint32(class)
	model.Record.Access = uint32(access)
	model.Record.Flags = uint32(flags)
	model.Record.OwnerDomainHandle = ownerDomainHandle
	model.Record.ImportAuthorityHandle = importAuthorityHandle
	model.Record.SourceSequence = sourceSequence
	model.Record.RawFD = rawFD
	return EncodeKernelHandleV1(model.generation, model.slot+1), nil
}

func (model *FdAdmissionModelV1) ValidateV1(
	handle uint64,
	identityDigest [32]byte,
	channelBindingDigest [32]byte,
) error {
	if model == nil || identityDigest == ([32]byte{}) {
		return fmt.Errorf("FDADM1009 missing verified admission identity")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if FdAdmissionSourceV1(model.Record.SourceKind) == FdAdmissionAuthenticatedSCMRightsV1 {
		if channelBindingDigest == ([32]byte{}) {
			return fmt.Errorf("FDADM1010 imported fd lacks channel binding")
		}
	} else if channelBindingDigest != ([32]byte{}) {
		return fmt.Errorf("FDADM1011 Kernel-created fd contains channel binding")
	}
	if err := model.transitionV1(handle, FdAdmissionReservedV1, FdAdmissionValidatingV1); err != nil {
		return err
	}
	model.Record.IdentityDigest = identityDigest
	model.Record.ChannelBindingDigest = channelBindingDigest
	return nil
}

func (model *FdAdmissionModelV1) InstallV1(handle, capabilityHandle uint64) error {
	if model == nil {
		return fmt.Errorf("FDADM1012 missing admission record")
	}
	if _, _, ok := DecodeKernelHandleV1(capabilityHandle); !ok {
		return fmt.Errorf("FDADM1013 invalid installed capability handle")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.Record.IdentityDigest == ([32]byte{}) {
		return fmt.Errorf("FDADM1014 unvalidated admission cannot install")
	}
	if err := model.transitionV1(handle, FdAdmissionValidatingV1, FdAdmissionInstallingV1); err != nil {
		return err
	}
	model.Record.CapabilityHandle = capabilityHandle
	return model.transitionV1(handle, FdAdmissionInstallingV1, FdAdmissionInstalledV1)
}

func (model *FdAdmissionModelV1) ConsumeV1(handle uint64) error {
	if model == nil {
		return fmt.Errorf("FDADM1015 missing admission record")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if err := model.transitionV1(handle, FdAdmissionInstalledV1, FdAdmissionConsumedV1); err != nil {
		return err
	}
	model.Record.SourceKind = 0
	model.Record.Class = 0
	model.Record.Access = 0
	model.Record.Flags = 0
	model.Record.OwnerDomainHandle = 0
	model.Record.ImportAuthorityHandle = 0
	model.Record.SourceSequence = 0
	model.Record.RawFD = -1
	model.Record.ReservedZero0 = 0
	model.Record.CapabilityHandle = 0
	model.Record.IdentityDigest = [32]byte{}
	model.Record.ChannelBindingDigest = [32]byte{}
	consumed, _ := PackFdAdmissionControlV1(FdAdmissionConsumedV1, model.generation)
	if model.generation == ^uint32(0) {
		retired, _ := PackFdAdmissionControlV1(FdAdmissionRetiredV1, model.generation)
		if !model.Record.Control.CompareAndSwap(consumed, retired) {
			return fmt.Errorf("FDADM1016 admission retire CAS lost")
		}
		return nil
	}
	next := model.generation + 1
	free, _ := PackFdAdmissionControlV1(FdAdmissionFreeV1, next)
	if !model.Record.Control.CompareAndSwap(consumed, free) {
		return fmt.Errorf("FDADM1017 admission recycle CAS lost")
	}
	model.generation = next
	return nil
}

func (model *FdAdmissionModelV1) transitionV1(
	handle uint64,
	from, to FdAdmissionStateV1,
) error {
	if handle != EncodeKernelHandleV1(model.generation, model.slot+1) {
		return fmt.Errorf("FDADM1018 stale admission handle")
	}
	old, _ := PackFdAdmissionControlV1(from, model.generation)
	next, _ := PackFdAdmissionControlV1(to, model.generation)
	if !model.Record.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("FDADM1019 invalid admission full-control transition")
	}
	return nil
}

func fdAdmissionSourceMatchesClassV1(
	source FdAdmissionSourceV1,
	class FdCapabilityClassV1,
	flags FdInternalSourceFlagV1,
) bool {
	switch source {
	case FdAdmissionKernelSignalfdV1:
		return class == FdCapabilityClassSignalfdV1 && flags == 0
	case FdAdmissionKernelTimerfdV1:
		return class == FdCapabilityClassTimerfdV1 &&
			(flags == 0 || flags == FdInternalDeadlineTimerV1)
	case FdAdmissionKernelInotifyV1:
		return class == FdCapabilityClassInotifyV1 && flags == 0
	case FdAdmissionKernelBootstrapSeqpacketV1:
		return class == FdCapabilityClassSeqpacketV1 && flags == 0
	case FdAdmissionAuthenticatedSCMRightsV1:
		return (class == FdCapabilityClassDirectoryV1 || class == FdCapabilityClassStreamV1 ||
			class == FdCapabilityClassSeqpacketV1) && flags == 0
	case FdAdmissionKernelEventfdV1:
		return class == FdCapabilityClassEventfdV1 &&
			(flags == 0 || flags == FdInternalDeadlineControlV1)
	default:
		return false
	}
}

type FdImportAuthenticationV1 struct {
	KernelCreatedBootstrapSeqpacket bool
	PeerCredentialsMatch            bool
	PIDFDLive                       bool
	PeerExecutableDigestMatch       bool
	ChallengeChannelBindingMatch    bool
	BeforeKernelReady               bool
}

type FdImportAuthorityModelV1 struct {
	Authority  FdImportAuthorityV1
	slot       uint32
	generation uint32
	inflight   map[uint64]struct{}
	mu         sync.Mutex
}

type FdImportProcessBudgetV1 struct {
	admitted atomic.Uint32
}

func (budget *FdImportProcessBudgetV1) AdmitV1() error {
	if budget == nil {
		return fmt.Errorf("FDIMPORT1020 missing process import budget")
	}
	for {
		old := budget.admitted.Load()
		if old >= FdAdmissionCapacityV1 {
			return fmt.Errorf("FDIMPORT1021 process import limit reached")
		}
		if budget.admitted.CompareAndSwap(old, old+1) {
			return nil
		}
	}
}

func (budget *FdImportProcessBudgetV1) CountV1() uint32 {
	if budget == nil {
		return 0
	}
	return budget.admitted.Load()
}

func NewFdImportAuthorityModelV1(
	slot, generation uint32,
	channelCapabilityHandle uint64,
	ownerDomainHandle uint64,
	peerPID, peerUID uint32,
	allowedClasses FdImportAllowedClassV1,
	peerIdentityDigest [32]byte,
	channelBindingDigest [32]byte,
	authentication FdImportAuthenticationV1,
) (*FdImportAuthorityModelV1, error) {
	if slot >= FdImportAuthorityCapacityV1 || generation == 0 || peerPID == 0 ||
		allowedClasses == 0 || allowedClasses&^(FdImportAllowDirectoryV1|FdImportAllowStreamV1|
		FdImportAllowSeqpacketV1) != 0 || peerIdentityDigest == ([32]byte{}) ||
		channelBindingDigest == ([32]byte{}) {
		return nil, fmt.Errorf("FDIMPORT1001 invalid import authority identity")
	}
	if _, _, ok := DecodeKernelHandleV1(channelCapabilityHandle); !ok {
		return nil, fmt.Errorf("FDIMPORT1002 invalid bootstrap channel capability")
	}
	if _, _, ok := DecodeKernelHandleV1(ownerDomainHandle); !ok {
		return nil, fmt.Errorf("FDIMPORT1003 invalid import owner domain")
	}
	if !authentication.KernelCreatedBootstrapSeqpacket || !authentication.PeerCredentialsMatch ||
		!authentication.PIDFDLive || !authentication.PeerExecutableDigestMatch ||
		!authentication.ChallengeChannelBindingMatch || !authentication.BeforeKernelReady {
		return nil, fmt.Errorf("FDIMPORT1004 incomplete pre-READY peer authentication")
	}
	model := &FdImportAuthorityModelV1{
		slot: slot, generation: generation, inflight: make(map[uint64]struct{}),
	}
	free, _ := PackFdImportAuthorityControlV1(FdImportAuthorityFreeV1, generation)
	model.Authority.Control.Store(free)
	authenticating, _ := PackFdImportAuthorityControlV1(
		FdImportAuthorityAuthenticatingV1,
		generation,
	)
	if !model.Authority.Control.CompareAndSwap(free, authenticating) {
		return nil, fmt.Errorf("FDIMPORT1005 authority authentication CAS lost")
	}
	model.Authority.ChannelCapabilityHandle = channelCapabilityHandle
	model.Authority.OwnerDomainHandle = ownerDomainHandle
	model.Authority.PeerPID = peerPID
	model.Authority.PeerUID = peerUID
	model.Authority.MaxImports = FdImportMaximumPerAuthorityV1
	model.Authority.AllowedClasses = uint32(allowedClasses)
	model.Authority.PeerIdentityDigest = peerIdentityDigest
	model.Authority.ChannelBindingDigest = channelBindingDigest
	model.Authority.NextSequence.Store(1)
	authenticated, _ := PackFdImportAuthorityControlV1(FdImportAuthorityAuthenticatedV1, generation)
	if !model.Authority.Control.CompareAndSwap(authenticating, authenticated) {
		return nil, fmt.Errorf("FDIMPORT1006 authority publication CAS lost")
	}
	return model, nil
}

func (model *FdImportAuthorityModelV1) HandleV1() uint64 {
	if model == nil {
		return 0
	}
	return EncodeKernelHandleV1(model.generation, model.slot+1)
}

func (model *FdImportAuthorityModelV1) AuthorizeEnvelopeV1(
	envelope FdBootstrapEnvelopeV1,
	observation IPCAncillaryObservationV1,
) (*ReceivedFdGuardV1, error) {
	if model == nil {
		return nil, fmt.Errorf("FDIMPORT1007 missing import authority")
	}
	if observation.Profile != IPCAncillaryReceiveExactOneFDOnlyV1 {
		closeObservedAncillaryRightsV1(observation.Records)
		return nil, fmt.Errorf("FDIMPORT1011 import requires exact-one-fd-only ancillary profile")
	}
	result, err := ValidateIPCAncillaryObservationV1(observation)
	if err != nil || !result.HasReceivedFD {
		closeObservedAncillaryRightsV1(observation.Records)
		return nil, fmt.Errorf("FDIMPORT1012 imported SCM_RIGHTS record rejected: %w", err)
	}
	guard, err := NewReceivedFdGuardV1(int(result.ReceivedFD))
	if err != nil {
		closeObservedAncillaryRightsV1(observation.Records)
		return nil, err
	}
	reject := func(err error) (*ReceivedFdGuardV1, error) {
		_ = guard.CloseOnceV1()
		return nil, err
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	authenticated, _ := PackFdImportAuthorityControlV1(
		FdImportAuthorityAuthenticatedV1,
		model.generation,
	)
	if model.Authority.Control.Load() != authenticated {
		return reject(fmt.Errorf("FDIMPORT1008 import authority is closed"))
	}
	sequence := model.Authority.NextSequence.Load()
	if sequence == 0 || sequence == ^uint64(0) ||
		envelope.ABIVersion != ExecutionKernelABIVersionV1 ||
		envelope.StructBytes != FdBootstrapEnvelopeBytesV1 ||
		envelope.AuthorityHandle != model.HandleV1() || envelope.Sequence != sequence ||
		envelope.OwnerDomainHandle != model.Authority.OwnerDomainHandle ||
		envelope.PeerIdentityDigest != model.Authority.PeerIdentityDigest ||
		envelope.ChannelBindingDigest != model.Authority.ChannelBindingDigest ||
		envelope.ImportNonce == ([32]byte{}) || envelope.ReservedZero != ([24]byte{}) {
		return reject(fmt.Errorf("FDIMPORT1009 envelope identity, sequence or digest mismatch"))
	}
	class := FdCapabilityClassV1(envelope.Class)
	if !model.classAllowedV1(class) || envelope.Access < uint32(FdCapabilityAccessReadV1) ||
		envelope.Access > uint32(FdCapabilityAccessReadWriteV1) ||
		model.Authority.ImportedCount.Load()+model.Authority.InflightCount.Load() >=
			model.Authority.MaxImports {
		return reject(fmt.Errorf("FDIMPORT1010 import class, access or bounded credit rejected"))
	}
	model.inflight[sequence] = struct{}{}
	model.Authority.InflightCount.Add(1)
	model.Authority.NextSequence.Store(sequence + 1)
	return guard, nil
}

func closeObservedAncillaryRightsV1(records []IPCAncillaryRecordV1) {
	for _, record := range records {
		if record.Level == IPCSocketLevelV1 && record.Type == IPCSCMRightsTypeV1 && record.FD >= 0 {
			// One close syscall per observed right. Never retry, including EINTR.
			_ = closeRuntimeFD(int(record.FD))
		}
	}
}

func (model *FdImportAuthorityModelV1) CompleteImportV1(sequence uint64) error {
	if model == nil {
		return fmt.Errorf("FDIMPORT1013 missing import authority")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if _, ok := model.inflight[sequence]; !ok {
		return fmt.Errorf("FDIMPORT1014 replayed or unknown import sequence")
	}
	delete(model.inflight, sequence)
	model.Authority.InflightCount.Add(^uint32(0))
	model.Authority.ImportedCount.Add(1)
	return nil
}

func (model *FdImportAuthorityModelV1) AbortImportV1(sequence uint64) error {
	if model == nil {
		return fmt.Errorf("FDIMPORT1015 missing import authority")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if _, ok := model.inflight[sequence]; !ok {
		return fmt.Errorf("FDIMPORT1016 replayed or unknown import sequence")
	}
	delete(model.inflight, sequence)
	model.Authority.InflightCount.Add(^uint32(0))
	return nil
}

func (model *FdImportAuthorityModelV1) RevokeBeforeReadyV1() error {
	if model == nil {
		return fmt.Errorf("FDIMPORT1017 missing import authority")
	}
	model.mu.Lock()
	defer model.mu.Unlock()
	if model.Authority.InflightCount.Load() != 0 || len(model.inflight) != 0 {
		return fmt.Errorf("FDIMPORT1018 import authority still has in-flight rights")
	}
	authenticated, _ := PackFdImportAuthorityControlV1(
		FdImportAuthorityAuthenticatedV1,
		model.generation,
	)
	revoking, _ := PackFdImportAuthorityControlV1(FdImportAuthorityRevokingV1, model.generation)
	revoked, _ := PackFdImportAuthorityControlV1(FdImportAuthorityRevokedV1, model.generation)
	if !model.Authority.Control.CompareAndSwap(authenticated, revoking) ||
		!model.Authority.Control.CompareAndSwap(revoking, revoked) {
		return fmt.Errorf("FDIMPORT1019 authority revoke full-control CAS failed")
	}
	return nil
}

func (model *FdImportAuthorityModelV1) classAllowedV1(class FdCapabilityClassV1) bool {
	var bit FdImportAllowedClassV1
	switch class {
	case FdCapabilityClassDirectoryV1:
		bit = FdImportAllowDirectoryV1
	case FdCapabilityClassStreamV1:
		bit = FdImportAllowStreamV1
	case FdCapabilityClassSeqpacketV1:
		bit = FdImportAllowSeqpacketV1
	default:
		return false
	}
	return FdImportAllowedClassV1(model.Authority.AllowedClasses)&bit != 0
}

type ScopeRefV1 struct {
	OwnerMajorOrdinalPlusOne uint32
	ReservedZero             uint32
	Generation               uint64
}

type KernelScopeOperationBindingV1 struct {
	Control          atomic.Uint64
	DescriptorHandle uint64
	OperationCookie  uint64
	OwnerGeneration  uint64
	ScopeRef         ScopeRefV1
	PreviousHandle   uint64
	NextHandle       uint64
}

type KernelDeadlineServiceStateV1 uint8

const (
	KernelDeadlineUninitializedV1 KernelDeadlineServiceStateV1 = iota
	KernelDeadlineInitializingV1
	KernelDeadlineReadyV1
	KernelDeadlineQuiescingV1
	KernelDeadlineQuiescedV1
	KernelDeadlineRetiredV1
)

type KernelDeadlineNodeStateV1 uint8

const (
	KernelDeadlineNodeUnboundV1 KernelDeadlineNodeStateV1 = iota
	KernelDeadlineNodeBindingV1
	KernelDeadlineNodeBoundV1
	KernelDeadlineNodeQuiescingV1
	KernelDeadlineNodeQuiescedV1
	KernelDeadlineNodeRetiredV1
)

type KernelDeadlineServiceHeaderV1 struct {
	Control                          atomic.Uint64
	TimerFDCapabilityHandle          uint64
	ReactorRegistrationHandle        uint64
	HeapCount                        atomic.Uint32
	ReservedZero0                    uint32
	ProgrammedDeadlineNS             atomic.Uint64
	ProgramSequence                  atomic.Uint64
	DirtyScanCursor                  atomic.Uint32
	ReadyScanCursor                  atomic.Uint32
	LayoutDigest                     [32]byte
	DirtyBits                        [KernelDeadlineBitmapWordsV1]atomic.Uint64
	ReadyBits                        [KernelDeadlineBitmapWordsV1]atomic.Uint64
	ControlEventFDCapabilityHandle   uint64
	ControlEventFDRegistrationHandle uint64
	ControlEventFDRawFD              int32
	ControlEventFDFlags              uint32
	BacklogFlags                     atomic.Uint32
	ReservedZero2                    uint32
	EventFDWakeSequence              atomic.Uint64
	EventFDDrainSequence             atomic.Uint64
	ReadyDrainControl                atomic.Uint64
	ReservedZero3                    [2912]byte
}

type KernelDeadlineOwnerNodeV1 struct {
	NodeControl               atomic.Uint64
	DesiredControl            atomic.Uint64
	Desired0OwnerGeneration   atomic.Uint64
	Desired0DeadlineNS        atomic.Uint64
	Desired1OwnerGeneration   atomic.Uint64
	Desired1DeadlineNS        atomic.Uint64
	AppliedControl            atomic.Uint64
	AppliedOwnerGeneration    atomic.Uint64
	AppliedDeadlineNS         atomic.Uint64
	HeapIndexPlusOne          atomic.Uint32
	ReactorState              atomic.Uint32
	EventBits                 atomic.Uint32
	ReservedZero0             uint32
	CompletionControl         atomic.Uint64
	CompletionOwnerGeneration atomic.Uint64
	CompletionRequestControl  atomic.Uint64
	CompletionObservedNowNS   atomic.Uint64
	BoundOwnerGeneration      atomic.Uint64
}

type KernelDeadlineServiceV1 struct {
	Header KernelDeadlineServiceHeaderV1
	Nodes  [KernelDeadlineOwnerCountV1]KernelDeadlineOwnerNodeV1
	Heap   [KernelDeadlineHeapEntriesV1]uint32
	Tail   [KernelDeadlineTailBytesV1]byte
}

type KernelDeadlineServiceModelV1 struct {
	Layout *KernelDeadlineServiceV1
	mu     sync.Mutex
}

func NewKernelDeadlineServiceModelV1() *KernelDeadlineServiceModelV1 {
	layout := &KernelDeadlineServiceV1{}
	layout.Header.LayoutDigest = mustExecutionKernelDigestV1(ExecutionKernelLayoutSHA256V1)
	layout.Header.ControlEventFDFlags = KernelDeadlineEventFDFlagsV1
	layout.Header.Control.Store(uint64(1)<<16 | uint64(KernelDeadlineReadyV1))
	layout.Header.EventFDWakeSequence.Store(1)
	layout.Header.EventFDDrainSequence.Store(1)
	return &KernelDeadlineServiceModelV1{Layout: layout}
}

func (service *KernelDeadlineServiceModelV1) BindOwnerV1(
	owner uint32,
	ownerGeneration uint64,
) error {
	if service == nil || service.Layout == nil || owner >= KernelDeadlineOwnerCountV1 ||
		ownerGeneration == 0 {
		return fmt.Errorf("KDEADLINE1001 invalid owner binding")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	node := &service.Layout.Nodes[owner]
	old := node.NodeControl.Load()
	state := KernelDeadlineNodeStateV1(old & 0xff)
	epoch := old >> 8
	if old != 0 && (state != KernelDeadlineNodeUnboundV1 || epoch == 0) {
		return fmt.Errorf("KDEADLINE1002 owner node is not UNBOUND")
	}
	if epoch == ^uint64(0)>>8 {
		retired := epoch<<8 | uint64(KernelDeadlineNodeRetiredV1)
		if !node.NodeControl.CompareAndSwap(old, retired) {
			return fmt.Errorf("KDEADLINE1002 owner retire CAS lost")
		}
		return fmt.Errorf("KDEADLINE1002 owner node epoch exhausted")
	}
	epoch++
	binding := epoch<<8 | uint64(KernelDeadlineNodeBindingV1)
	if !node.NodeControl.CompareAndSwap(old, binding) {
		return fmt.Errorf("KDEADLINE1002 owner bind CAS lost")
	}
	node.BoundOwnerGeneration.Store(ownerGeneration)
	bound := epoch<<8 | uint64(KernelDeadlineNodeBoundV1)
	if !node.NodeControl.CompareAndSwap(binding, bound) {
		return fmt.Errorf("KDEADLINE1002 exclusive BINDING state was corrupted")
	}
	return nil
}

func (service *KernelDeadlineServiceModelV1) UnbindOwnerV1(
	owner uint32,
	ownerGeneration uint64,
) error {
	if service == nil || service.Layout == nil || owner >= KernelDeadlineOwnerCountV1 ||
		ownerGeneration == 0 {
		return fmt.Errorf("KDEADLINE1011 invalid owner unbind")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	node := &service.Layout.Nodes[owner]
	old := node.NodeControl.Load()
	epoch := old >> 8
	if KernelDeadlineNodeStateV1(old&0xff) != KernelDeadlineNodeBoundV1 || epoch == 0 ||
		node.BoundOwnerGeneration.Load() != ownerGeneration ||
		node.HeapIndexPlusOne.Load() != 0 || node.AppliedDeadlineNS.Load() != 0 ||
		node.DesiredControl.Load()&2 != 0 {
		return fmt.Errorf("KDEADLINE1012 owner is not quiescent BOUND")
	}
	quiescing := epoch<<8 | uint64(KernelDeadlineNodeQuiescingV1)
	if !node.NodeControl.CompareAndSwap(old, quiescing) {
		return fmt.Errorf("KDEADLINE1013 owner quiesce CAS lost")
	}
	quiesced := epoch<<8 | uint64(KernelDeadlineNodeQuiescedV1)
	if !node.NodeControl.CompareAndSwap(quiescing, quiesced) {
		return fmt.Errorf("KDEADLINE1014 owner quiesce acknowledgement lost")
	}
	node.DesiredControl.Store(0)
	node.Desired0OwnerGeneration.Store(0)
	node.Desired0DeadlineNS.Store(0)
	node.Desired1OwnerGeneration.Store(0)
	node.Desired1DeadlineNS.Store(0)
	node.AppliedControl.Store(0)
	node.AppliedOwnerGeneration.Store(0)
	node.CompletionControl.Store(0)
	node.CompletionOwnerGeneration.Store(0)
	node.CompletionRequestControl.Store(0)
	node.CompletionObservedNowNS.Store(0)
	node.EventBits.Store(0)
	node.ReactorState.Store(0)
	node.BoundOwnerGeneration.Store(0)
	unbound := epoch<<8 | uint64(KernelDeadlineNodeUnboundV1)
	if !node.NodeControl.CompareAndSwap(quiesced, unbound) {
		return fmt.Errorf("KDEADLINE1015 owner unbind CAS lost")
	}
	return nil
}

func (service *KernelDeadlineServiceModelV1) PublishDeadlineV1(
	owner uint32,
	ownerGeneration uint64,
	deadlineNS uint64,
) error {
	if deadlineNS == 0 {
		return fmt.Errorf("KDEADLINE1003 zero deadline cannot be armed")
	}
	return service.publishDesiredV1(owner, ownerGeneration, deadlineNS, true)
}

func (service *KernelDeadlineServiceModelV1) DisarmDeadlineV1(
	owner uint32,
	ownerGeneration uint64,
) error {
	return service.publishDesiredV1(owner, ownerGeneration, 0, false)
}

func (service *KernelDeadlineServiceModelV1) publishDesiredV1(
	owner uint32,
	ownerGeneration uint64,
	deadlineNS uint64,
	armed bool,
) error {
	if service == nil || service.Layout == nil || owner >= KernelDeadlineOwnerCountV1 ||
		ownerGeneration == 0 {
		return fmt.Errorf("KDEADLINE1004 invalid desired deadline owner")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	node := &service.Layout.Nodes[owner]
	if KernelDeadlineNodeStateV1(node.NodeControl.Load()&0xff) != KernelDeadlineNodeBoundV1 ||
		node.BoundOwnerGeneration.Load() != ownerGeneration {
		return fmt.Errorf("KDEADLINE1005 stale or unbound deadline owner")
	}
	old := node.DesiredControl.Load()
	sequence := old >> 2
	if sequence == (uint64(1)<<62)-1 {
		return fmt.Errorf("KDEADLINE1006 deadline request sequence exhausted")
	}
	sequence++
	selector := (old & 1) ^ 1
	if selector == 0 {
		node.Desired0OwnerGeneration.Store(ownerGeneration)
		node.Desired0DeadlineNS.Store(deadlineNS)
	} else {
		node.Desired1OwnerGeneration.Store(ownerGeneration)
		node.Desired1DeadlineNS.Store(deadlineNS)
	}
	control := sequence<<2 | selector
	if armed {
		control |= 2
	}
	node.DesiredControl.Store(control)
	word := owner / 64
	bit := uint64(1) << (owner % 64)
	for {
		oldBits := service.Layout.Header.DirtyBits[word].Load()
		if oldBits&bit != 0 ||
			service.Layout.Header.DirtyBits[word].CompareAndSwap(oldBits, oldBits|bit) {
			break
		}
	}
	return nil
}

func (service *KernelDeadlineServiceModelV1) ApplyDirtyV1(limit uint32) (uint32, error) {
	if service == nil || service.Layout == nil || limit == 0 || limit > 64 {
		return 0, fmt.Errorf("KDEADLINE1007 apply budget must be 1..64")
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	var applied uint32
	for owner := uint32(0); owner < KernelDeadlineOwnerCountV1 && applied < limit; owner++ {
		word := owner / 64
		bit := uint64(1) << (owner % 64)
		if service.Layout.Header.DirtyBits[word].Load()&bit == 0 {
			continue
		}
		clearAtomicBitV1(&service.Layout.Header.DirtyBits[word], bit)
		node := &service.Layout.Nodes[owner]
		control := node.DesiredControl.Load()
		selector := control & 1
		armed := control&2 != 0
		var ownerGeneration, deadlineNS uint64
		if selector == 0 {
			ownerGeneration = node.Desired0OwnerGeneration.Load()
			deadlineNS = node.Desired0DeadlineNS.Load()
		} else {
			ownerGeneration = node.Desired1OwnerGeneration.Load()
			deadlineNS = node.Desired1DeadlineNS.Load()
		}
		if node.DesiredControl.Load() != control || ownerGeneration == 0 ||
			ownerGeneration != node.BoundOwnerGeneration.Load() || (armed && deadlineNS == 0) ||
			(!armed && deadlineNS != 0) {
			return applied, fmt.Errorf("KDEADLINE1008 unstable or substituted desired tuple")
		}
		oldAppliedOwnerGeneration := node.AppliedOwnerGeneration.Load()
		oldAppliedDeadlineNS := node.AppliedDeadlineNS.Load()
		node.AppliedOwnerGeneration.Store(ownerGeneration)
		node.AppliedDeadlineNS.Store(deadlineNS)
		if err := service.applyOwnerV1(owner, ownerGeneration, deadlineNS, armed); err != nil {
			node.AppliedOwnerGeneration.Store(oldAppliedOwnerGeneration)
			node.AppliedDeadlineNS.Store(oldAppliedDeadlineNS)
			return applied, err
		}
		node.AppliedControl.Store(control)
		applied++
	}
	return applied, nil
}

func (service *KernelDeadlineServiceModelV1) MinimumV1() (
	owner uint32,
	deadlineNS uint64,
	ok bool,
) {
	if service == nil || service.Layout == nil {
		return 0, 0, false
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.Layout.Header.HeapCount.Load() == 0 {
		return 0, 0, false
	}
	owner = service.Layout.Heap[0]
	return owner, service.Layout.Nodes[owner].AppliedDeadlineNS.Load(), true
}

func (service *KernelDeadlineServiceModelV1) applyOwnerV1(
	owner uint32,
	ownerGeneration uint64,
	deadlineNS uint64,
	armed bool,
) error {
	node := &service.Layout.Nodes[owner]
	indexPlusOne := node.HeapIndexPlusOne.Load()
	if !armed {
		if indexPlusOne != 0 {
			service.removeHeapIndexV1(indexPlusOne - 1)
		}
		return nil
	}
	if ownerGeneration != node.BoundOwnerGeneration.Load() {
		return fmt.Errorf("KDEADLINE1009 stale owner generation")
	}
	if indexPlusOne == 0 {
		count := service.Layout.Header.HeapCount.Load()
		if count >= KernelDeadlineHeapActiveV1 {
			return fmt.Errorf("KDEADLINE1010 deadline heap capacity exceeded")
		}
		service.Layout.Heap[count] = owner
		node.HeapIndexPlusOne.Store(count + 1)
		service.Layout.Header.HeapCount.Store(count + 1)
		service.siftUpV1(count)
		return nil
	}
	index := indexPlusOne - 1
	service.siftUpV1(index)
	service.siftDownV1(service.Layout.Nodes[owner].HeapIndexPlusOne.Load() - 1)
	return nil
}

func (service *KernelDeadlineServiceModelV1) removeHeapIndexV1(index uint32) {
	count := service.Layout.Header.HeapCount.Load()
	removed := service.Layout.Heap[index]
	lastIndex := count - 1
	last := service.Layout.Heap[lastIndex]
	service.Layout.Heap[lastIndex] = 0
	service.Layout.Header.HeapCount.Store(lastIndex)
	service.Layout.Nodes[removed].HeapIndexPlusOne.Store(0)
	if index == lastIndex {
		return
	}
	service.Layout.Heap[index] = last
	service.Layout.Nodes[last].HeapIndexPlusOne.Store(index + 1)
	service.siftUpV1(index)
	service.siftDownV1(service.Layout.Nodes[last].HeapIndexPlusOne.Load() - 1)
}

func (service *KernelDeadlineServiceModelV1) siftUpV1(index uint32) {
	for index != 0 {
		parent := (index - 1) / 2
		if !service.heapLessV1(index, parent) {
			return
		}
		service.swapHeapV1(index, parent)
		index = parent
	}
}

func (service *KernelDeadlineServiceModelV1) siftDownV1(index uint32) {
	count := service.Layout.Header.HeapCount.Load()
	for {
		left := index*2 + 1
		if left >= count {
			return
		}
		smallest := left
		right := left + 1
		if right < count && service.heapLessV1(right, left) {
			smallest = right
		}
		if !service.heapLessV1(smallest, index) {
			return
		}
		service.swapHeapV1(index, smallest)
		index = smallest
	}
}

func (service *KernelDeadlineServiceModelV1) heapLessV1(left, right uint32) bool {
	leftOwner := service.Layout.Heap[left]
	rightOwner := service.Layout.Heap[right]
	leftDeadline := service.Layout.Nodes[leftOwner].AppliedDeadlineNS.Load()
	rightDeadline := service.Layout.Nodes[rightOwner].AppliedDeadlineNS.Load()
	return leftDeadline < rightDeadline || (leftDeadline == rightDeadline && leftOwner < rightOwner)
}

func (service *KernelDeadlineServiceModelV1) swapHeapV1(left, right uint32) {
	leftOwner := service.Layout.Heap[left]
	rightOwner := service.Layout.Heap[right]
	service.Layout.Heap[left], service.Layout.Heap[right] = rightOwner, leftOwner
	service.Layout.Nodes[leftOwner].HeapIndexPlusOne.Store(right + 1)
	service.Layout.Nodes[rightOwner].HeapIndexPlusOne.Store(left + 1)
}

func clearAtomicBitV1(word *atomic.Uint64, bit uint64) {
	for {
		old := word.Load()
		if old&bit == 0 || word.CompareAndSwap(old, old&^bit) {
			return
		}
	}
}
