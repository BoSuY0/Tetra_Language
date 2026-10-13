package linker

import (
	"bytes"
	"fmt"
	"reflect"
)

// ActorRetainedNativeEntrySourceV3 owns only source-emitted entry bytes. It
// has no role permit, patched output, execution route or final-origin grant.
// The actual emitter below takes no caller Code, offsets, frame or profile.
type ActorRetainedNativeEntrySourceV3 struct {
	entry actorRetainedNativeEntryStubCandidateV3
}

// ActorRetainedNativeEntryFactsV3 is a detached source view, never a patch
// proposal or authority. Every offset is recorded by the actual emitter.
type ActorRetainedNativeEntryFactsV3 struct {
	Code                                    []byte
	FrameBytes, FrameAlignment              uint32
	MainCallAt, EnterCallAt, ShutdownCallAt int
	// KernelInitCallAt is always -1: the recorded source instruction is now
	// a private E9 phase edge, not an externally bindable Kernel CALL.
	KernelInitCallAt, KernelShutdownCallAt                                         int
	OriginalKernelInitAt, PostAttachEdgeAt, PostAttachAt                           int
	WorkerAttachCallAt, WorkerDetachCallAt                                         int
	ProfileAddressAt, ConfigurationAddressAt, RuntimeGlobalAt                      int
	TypedOwnerBindCallAt                                                           [3]int
	TypedOwnerDigestAt                                                             [5]int
	DomainOpenCallAt, DomainCloseCallAt                                            int
	BridgeCallAt, CaptureCallAt, ChildrenCallAt, BindChildrenCallAt                int
	BaseBytes, OriginalDenyAt, FatalAt, NormalExitAt, PreflightAt, AdmissionDenyAt int
	AttachEdgeAt, AttachAt                                                         int
}

func BuildActorRetainedNativeEntrySourceV3() (*ActorRetainedNativeEntrySourceV3, error) {
	entry, err := emitActorRetainedNativeEntryStubCandidateV3(
		231,
		0,
		defaultKernelMemrtEntryConfigV1(),
	)
	if err != nil {
		return nil, err
	}
	return &ActorRetainedNativeEntrySourceV3{entry: entry}, nil
}

func (source *ActorRetainedNativeEntrySourceV3) VerifyV3() error {
	if source == nil {
		return fmt.Errorf("retained native source: actual emitter is absent")
	}
	want, err := BuildActorRetainedNativeEntrySourceV3()
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(source.entry, want.entry) {
		return fmt.Errorf("retained native source: source bytes or recorded geometry changed")
	}
	return source.entry.validateUnboundV3()
}

func (source *ActorRetainedNativeEntrySourceV3) FactsV3() (ActorRetainedNativeEntryFactsV3, error) {
	if err := source.VerifyV3(); err != nil {
		return ActorRetainedNativeEntryFactsV3{}, err
	}
	e, b := source.entry, source.entry.base
	return ActorRetainedNativeEntryFactsV3{
		Code:                   bytes.Clone(e.code),
		FrameBytes:             uint32(kernelMemrtEntryFrameBytesV1),
		FrameAlignment:         64,
		MainCallAt:             b.mainCallAt,
		EnterCallAt:            b.coordinatorEnterAt,
		ShutdownCallAt:         b.coordinatorShutdownAt,
		KernelInitCallAt:       -1,
		KernelShutdownCallAt:   b.kernelShutdownAt,
		OriginalKernelInitAt:   b.kernelInitAt,
		PostAttachEdgeAt:       e.postAttachEdgeAt,
		PostAttachAt:           e.postAttachAt,
		WorkerAttachCallAt:     b.workerAttachAt,
		WorkerDetachCallAt:     b.workerDetachAt,
		ProfileAddressAt:       b.profileAddressAt,
		ConfigurationAddressAt: b.configurationAddressAt,
		RuntimeGlobalAt:        b.runtimeGlobalAt,
		TypedOwnerBindCallAt:   b.typedOwnerBindAt,
		TypedOwnerDigestAt:     b.typedOwnerDigestAt,
		DomainOpenCallAt:       b.domainOpenAt,
		DomainCloseCallAt:      b.domainCloseAt,
		BridgeCallAt:           e.bridgeCallAt,
		CaptureCallAt:          e.captureCallAt,
		ChildrenCallAt:         e.childrenCallAt,
		BindChildrenCallAt:     e.bindChildrenCallAt,
		BaseBytes:              e.baseBytes,
		OriginalDenyAt:         e.originalDenyAt,
		FatalAt:                e.fatalAt,
		NormalExitAt:           e.normalExitAt,
		PreflightAt:            e.preflightAt,
		AdmissionDenyAt:        e.admissionDenyAt,
		AttachEdgeAt:           e.attachEdgeAt,
		AttachAt:               e.attachAt,
	}, nil
}
