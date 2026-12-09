package runtimeabi

import (
	"crypto/sha256"
	"fmt"
	"sync"
	"sync/atomic"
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
