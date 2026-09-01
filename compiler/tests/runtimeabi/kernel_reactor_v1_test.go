package runtimeabi_test

import (
	"crypto/sha256"
	"os"
	"syscall"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

func newSealedMemfdV1(t *testing.T, size int64) int {
	t.Helper()
	name := []byte("tetra-v1-transient\x00")
	rawFD, _, errno := syscall.Syscall(319, uintptr(unsafe.Pointer(&name[0])), 3, 0)
	if errno != 0 {
		t.Fatalf("memfd_create: %v", errno)
	}
	fd := int(rawFD)
	if err := syscall.Ftruncate(fd, size); err != nil {
		_ = syscall.Close(fd)
		t.Fatalf("ftruncate memfd: %v", err)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, rawFD, 1033, 0x0f); errno != 0 {
		_ = syscall.Close(fd)
		t.Fatalf("F_ADD_SEALS: %v", errno)
	}
	return fd
}

func TestKernelReactorPacketAndAncillaryProfilesAreClosed(t *testing.T) {
	for _, tc := range []struct {
		profile runtimeabi.IPCPacketProfileV1
		body    uint64
		packet  uint64
		staging uint64
	}{
		{runtimeabi.IPCPacketNoneV1, 0, 0, 0},
		{runtimeabi.IPCPacketHandshakeV1, 144, 224, 256},
		{runtimeabi.IPCPacketSurfaceControlV1, 4096, 4208, 8192},
		{runtimeabi.IPCPacketSurfaceBulkV1, 1048576, 1048688, 1052672},
		{runtimeabi.IPCPacketActorLocalV1, 65796, 65908, 66048},
		{runtimeabi.IPCPacketLauncherControlV1, 128, 240, 256},
	} {
		profile, ok := runtimeabi.IPCPacketProfileContractV1(tc.profile)
		if !ok || profile.BodyCapacity != tc.body || profile.PacketCapacity != tc.packet ||
			profile.StagingBytes != tc.staging {
			t.Fatalf("packet profile %d = %#v, %v", tc.profile, profile, ok)
		}
	}
	if _, ok := runtimeabi.IPCPacketProfileContractV1(6); ok {
		t.Fatal("unknown packet profile accepted")
	}
	for profile, capacity := range map[runtimeabi.IPCAncillaryProfileV1]uint32{
		runtimeabi.IPCAncillaryNoneV1:                    0,
		runtimeabi.IPCAncillaryReceiveCredentialsOnlyV1:  32,
		runtimeabi.IPCAncillaryReceiveCredentialsOneFDV1: 52,
		runtimeabi.IPCAncillaryReceiveExactOneFDOnlyV1:   20,
		runtimeabi.IPCAncillarySendExactOneFDV1:          20,
	} {
		got, ok := runtimeabi.IPCAncillaryControlCapacityV1(profile)
		if !ok || got != capacity {
			t.Fatalf("ancillary profile %d = %d, %v", profile, got, ok)
		}
	}
}

func TestKernelReactorFdCapabilityUsesFullControlCAS(t *testing.T) {
	capability, err := runtimeabi.NewFdCapabilityV1(
		3,
		runtimeabi.FdCapabilityClassStreamV1,
		runtimeabi.FdCapabilityAccessReadWriteV1,
		1,
	)
	if err != nil {
		t.Fatalf("NewFdCapabilityV1: %v", err)
	}
	if err := capability.AcquireRefV1(); err != nil {
		t.Fatal(err)
	}
	if err := capability.PrepareCloseV1(); err == nil {
		t.Fatal("close with a live reference accepted")
	}
	if err := capability.ReleaseRefV1(); err != nil {
		t.Fatal(err)
	}
	if err := capability.PrepareCloseV1(); err != nil {
		t.Fatal(err)
	}
	if err := capability.ObserveCloseReturnV1(syscall.EINTR); err != nil {
		t.Fatal(err)
	}
	if err := capability.ObserveCloseReturnV1(nil); err == nil {
		t.Fatal("close retried after EINTR")
	}
	if err := capability.ConsumeCloseV1(); err != nil {
		t.Fatal(err)
	}
	state, refs, generation, ok := runtimeabi.UnpackFdCapabilityControlV1(
		capability.Record.Control.Load(),
	)
	if !ok || state != runtimeabi.FdCapabilityFreeV1 || refs != 0 || generation != 2 ||
		capability.Record.RawFD != -1 {
		t.Fatalf(
			"consumed close = %d %d %d %v fd=%d",
			state,
			refs,
			generation,
			ok,
			capability.Record.RawFD,
		)
	}
	if _, err := runtimeabi.NewFdCapabilitySlotModelV1(
		runtimeabi.FdCapabilityCapacityV1,
		3,
		runtimeabi.FdCapabilityClassStreamV1,
		runtimeabi.FdCapabilityAccessReadWriteV1,
		1,
	); err == nil {
		t.Fatal("65,537th fd capability accepted")
	}
	full, err := runtimeabi.NewFdCapabilityV1(
		4,
		runtimeabi.FdCapabilityClassStreamV1,
		runtimeabi.FdCapabilityAccessReadWriteV1,
		9,
	)
	if err != nil {
		t.Fatal(err)
	}
	fullControl, ok := runtimeabi.PackFdCapabilityControlV1(
		runtimeabi.FdCapabilityOpenV1,
		runtimeabi.FdCapabilityMaximumRefsV1,
		9,
	)
	if !ok {
		t.Fatal("maximum reference control did not pack")
	}
	full.Record.Control.Store(fullControl)
	if err := full.AcquireRefV1(); err == nil || full.Record.Control.Load() != fullControl {
		t.Fatal("32,769th fd reference was accepted or mutated packed control")
	}
}

func TestKernelReactorPackedControlLifecycleCompletesAndRecyclesOnce(t *testing.T) {
	model, err := runtimeabi.NewKernelReactorDescriptorModelV1(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	template := &runtimeabi.KernelReactorDescriptorV1{
		OperationKind:     uint32(runtimeabi.ReactorOperationShadowMapV1),
		DomainHandle:      runtimeabi.EncodeKernelHandleV1(1, 2),
		ActorSlotPtr:      0x5000,
		ActorGeneration:   7,
		NodeEpoch:         9,
		OwnerWorkerHandle: runtimeabi.EncodeKernelHandleV1(1, 1),
		ResultPtr:         0x1000,
		ResultBytes:       32,
		OperationCookie:   11,
		ContractDigest:    runtimeabi.KernelReactorContractDigestBytesV1(),
	}
	handle, err := model.PrepareV1(template)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	result := runtimeabi.KernelReactorSyscallResultV1{
		Status:         runtimeabi.ExecStatusOKV1,
		CompletedBytes: 32,
		Output:         make([]byte, 32),
	}
	wrongResult := result
	wrongResult.Output = wrongResult.Output[:31]
	if err := model.CompleteV1(handle, wrongResult); err == nil {
		t.Fatal("shadow completion accepted a mismatched result extent")
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelReactorSyscallResultV1{
		Status: runtimeabi.ExecStatusBusyV1,
	}); err == nil {
		t.Fatal("reactor syscall completion accepted provider-only BUSY")
	}
	if err := model.CompleteV1(handle, result); err != nil {
		t.Fatal(err)
	}
	if err := model.CompleteV1(handle, result); err == nil {
		t.Fatal("descriptor completion published twice")
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	state, generation, ok := runtimeabi.UnpackNativeDescriptorControlV1(
		model.Descriptor.Control.Load(),
	)
	if !ok || runtimeabi.NativeDescriptorStateV1(state) != runtimeabi.ReactorDescriptorFreeV1 ||
		generation != 2 {
		t.Fatalf("recycled descriptor = state %d generation %d valid %v", state, generation, ok)
	}
	if err := model.SubmitV1(handle); err == nil {
		t.Fatal("stale generation handle accepted after recycle")
	}
	if _, err := runtimeabi.NewKernelReactorDescriptorModelV1(runtimeabi.ReactorCapacityV1, 1); err == nil {
		t.Fatal("32,769th reactor descriptor accepted")
	}
}

func TestKernelReactorPackedControlCancelForbidsEAGAINRearm(t *testing.T) {
	model, err := runtimeabi.NewKernelReactorDescriptorModelV1(1, 9)
	if err != nil {
		t.Fatal(err)
	}
	template := &runtimeabi.KernelReactorDescriptorV1{
		OperationKind:     uint32(runtimeabi.ReactorOperationShadowUnmapV1),
		DomainHandle:      runtimeabi.EncodeKernelHandleV1(1, 2),
		ActorSlotPtr:      0x6000,
		ActorGeneration:   3,
		NodeEpoch:         4,
		OwnerWorkerHandle: runtimeabi.EncodeKernelHandleV1(1, 1),
		ResultPtr:         0x2000,
		ResultBytes:       32,
		OperationCookie:   12,
		ContractDigest:    runtimeabi.KernelReactorContractDigestBytesV1(),
	}
	handle, err := model.PrepareV1(template)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.CancelV1(handle, runtimeabi.CancelReasonDeadlineV1); err != nil {
		t.Fatal(err)
	}
	if err := model.RearmAfterEAGAINV1(handle); err == nil {
		t.Fatal("closed cancel word rearmed EAGAIN descriptor")
	}
	if err := model.PublishCanceledV1(handle); err != nil {
		t.Fatal(err)
	}
	if got := runtimeabi.ExecStatusV1(model.Completion.Status); got != runtimeabi.ExecStatusDeadlineExceededV1 {
		t.Fatalf("cancellation status = %d", got)
	}
}

func TestKernelReactorCapabilityBoundNetworkLifecycleDetachesBeforeCompletion(t *testing.T) {
	owner := runtimeabi.EncodeKernelHandleV1(3, 4)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		0,
		7,
		runtimeabi.FdCapabilityClassStreamV1,
		runtimeabi.FdCapabilityAccessReadV1,
		5,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(owner, [32]byte{1}, 0); err != nil {
		t.Fatal(err)
	}
	registration, err := runtimeabi.NewReactorRegistrationModelV1(7, 2, capability.HandleV1())
	if err != nil {
		t.Fatal(err)
	}
	model, err := runtimeabi.NewKernelReactorDescriptorModelV1(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	template := &runtimeabi.KernelReactorDescriptorV1{
		OperationKind:      uint32(runtimeabi.ReactorOperationNetworkReadV1),
		DomainHandle:       owner,
		ActorSlotPtr:       0x7000,
		ActorGeneration:    8,
		NodeEpoch:          9,
		FD:                 7,
		Events:             0x40002019,
		PinnedBufferPtr:    0x8000,
		PinnedBufferBytes:  64,
		ResultPtr:          0x9000,
		ResultBytes:        runtimeabi.KernelReactorCompletionBytesV1,
		OperationCookie:    15,
		PinnedLeaseHandle:  runtimeabi.EncodeKernelHandleV1(1, 6),
		ContractDigest:     runtimeabi.KernelReactorContractDigestBytesV1(),
		FDCapabilityHandle: capability.HandleV1(),
	}
	handle, err := model.PrepareWithCapabilityV1(template, capability, registration)
	if err != nil {
		t.Fatal(err)
	}
	collision, err := runtimeabi.NewKernelReactorDescriptorModelV1(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collision.PrepareWithCapabilityV1(template, capability, registration); err == nil {
		t.Fatal("same-direction collision reached descriptor publication")
	}
	if state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); !ok ||
		state != runtimeabi.FdCapabilityOpenV1 ||
		refs != 1 {
		t.Fatalf("same-direction rollback = state %d refs %d valid %v", state, refs, ok)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	eventToken := runtimeabi.EncodeReactorEventTokenV1(2, 1)
	if err := model.AttachRegistrationV1(handle, runtimeabi.ReactorEpollCtlObservationV1{
		Operation:  runtimeabi.ReactorEpollAddV1,
		RawFD:      7,
		Mask:       0x40002019,
		EventToken: eventToken,
	}); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelReactorSyscallResultV1{
		Status: runtimeabi.ExecStatusOKV1,
	}); err == nil {
		t.Fatal("network completion published before epoll detach")
	}
	if err := model.CompleteRegisteredV1(
		handle,
		runtimeabi.KernelReactorSyscallResultV1{Status: runtimeabi.ExecStatusOKV1},
		runtimeabi.ReactorEpollCtlObservationV1{
			Operation:  runtimeabi.ReactorEpollDelV1,
			RawFD:      7,
			Mask:       0,
			EventToken: eventToken,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load())
	if !ok || state != runtimeabi.FdCapabilityOpenV1 || refs != 0 {
		t.Fatalf("fd ref after completion = state %d refs %d valid %v", state, refs, ok)
	}
}

func TestKernelReactorFirstEpollAddFailurePublishesOneTerminalCompletion(t *testing.T) {
	owner := runtimeabi.EncodeKernelHandleV1(3, 4)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		6,
		71,
		runtimeabi.FdCapabilityClassStreamV1,
		runtimeabi.FdCapabilityAccessReadV1,
		5,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(owner, sha256.Sum256([]byte("epoll-add-failure")), 0); err != nil {
		t.Fatal(err)
	}
	registration, err := runtimeabi.NewReactorRegistrationModelV1(71, 8, capability.HandleV1())
	if err != nil {
		t.Fatal(err)
	}
	model, err := runtimeabi.NewKernelReactorDescriptorModelV1(7, 3)
	if err != nil {
		t.Fatal(err)
	}
	template := networkReadTemplateV1(owner, capability.HandleV1(), 71, 27)
	handle, err := model.PrepareWithCapabilityV1(template, capability, registration)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	token := runtimeabi.EncodeReactorEventTokenV1(8, 7)
	if err := model.AttachRegistrationV1(handle, runtimeabi.ReactorEpollCtlObservationV1{
		Operation:     runtimeabi.ReactorEpollAddV1,
		RawFD:         71,
		Mask:          template.Events,
		EventToken:    token,
		PositiveErrno: uint32(syscall.EPERM),
	}); err != nil {
		t.Fatalf("handled first ADD failure: %v", err)
	}
	state, generation, ok := runtimeabi.UnpackNativeDescriptorControlV1(
		model.Descriptor.Control.Load(),
	)
	completionState, completionGeneration, completionOK := runtimeabi.UnpackNativeCompletionControlV1(
		model.Completion.Control.Load(),
	)
	if !ok || !completionOK || generation != 3 || completionGeneration != 3 ||
		runtimeabi.NativeDescriptorStateV1(state) != runtimeabi.ReactorDescriptorCompletedV1 ||
		completionState != runtimeabi.NativeCompletionReadyV1 ||
		model.Completion.Status != int32(runtimeabi.ExecStatusOSErrorV1) ||
		model.Completion.Detail != uint32(syscall.EPERM) {
		t.Fatalf(
			"failed ADD terminal state = descriptor %d/%d completion %d/%d status %d detail %d",
			state,
			generation,
			completionState,
			completionGeneration,
			model.Completion.Status,
			model.Completion.Detail,
		)
	}
	if err := model.ClaimV1(handle); err == nil {
		t.Fatal("failed epoll ADD descriptor was still claimable")
	}
	if err := registration.ValidateCloseProofV1(capability.HandleV1(), 71); err != nil {
		t.Fatalf("failed ADD retained a direction: %v", err)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	if _, refs, _, _ := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); refs != 0 {
		t.Fatalf("failed ADD retained fd reference after consumption: %d", refs)
	}
}

func TestKernelReactorEAGAINRearmCancelRaceDetachesBeforeTerminal(t *testing.T) {
	owner := runtimeabi.EncodeKernelHandleV1(4, 4)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		7,
		72,
		runtimeabi.FdCapabilityClassStreamV1,
		runtimeabi.FdCapabilityAccessReadV1,
		6,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(owner, sha256.Sum256([]byte("eagain-cancel")), 0); err != nil {
		t.Fatal(err)
	}
	registration, err := runtimeabi.NewReactorRegistrationModelV1(72, 9, capability.HandleV1())
	if err != nil {
		t.Fatal(err)
	}
	model, err := runtimeabi.NewKernelReactorDescriptorModelV1(8, 4)
	if err != nil {
		t.Fatal(err)
	}
	template := networkReadTemplateV1(owner, capability.HandleV1(), 72, 28)
	handle, err := model.PrepareWithCapabilityV1(template, capability, registration)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	eventToken := runtimeabi.EncodeReactorEventTokenV1(9, 8)
	if err := model.AttachRegistrationV1(handle, runtimeabi.ReactorEpollCtlObservationV1{
		Operation:  runtimeabi.ReactorEpollAddV1,
		RawFD:      72,
		Mask:       template.Events,
		EventToken: eventToken,
	}); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	rearmToken, err := model.PrepareRegisteredRearmAfterEAGAINV1(handle)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.CancelV1(handle, runtimeabi.CancelReasonDeadlineV1); err != nil {
		t.Fatal(err)
	}
	if err := model.CommitRegisteredRearmAfterEAGAINV1(
		rearmToken,
		runtimeabi.ReactorEpollCtlObservationV1{
			Operation:  runtimeabi.ReactorEpollModV1,
			RawFD:      72,
			Mask:       template.Events,
			EventToken: eventToken,
		},
	); err == nil {
		t.Fatal("EAGAIN rearm revived ARMED after cancellation won")
	}
	if err := model.PublishRegisteredCanceledV1(handle, &runtimeabi.ReactorEpollCtlObservationV1{
		Operation:  runtimeabi.ReactorEpollDelV1,
		RawFD:      72,
		Mask:       0,
		EventToken: eventToken,
	}); err != nil {
		t.Fatal(err)
	}
	if model.Completion.Status != int32(runtimeabi.ExecStatusDeadlineExceededV1) {
		t.Fatalf("EAGAIN cancellation completion status = %d", model.Completion.Status)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
}

func networkReadTemplateV1(
	owner uint64,
	capabilityHandle uint64,
	rawFD int32,
	cookie uint64,
) *runtimeabi.KernelReactorDescriptorV1 {
	return &runtimeabi.KernelReactorDescriptorV1{
		OperationKind:      uint32(runtimeabi.ReactorOperationNetworkReadV1),
		DomainHandle:       owner,
		ActorSlotPtr:       0x7000,
		ActorGeneration:    8,
		NodeEpoch:          9,
		FD:                 rawFD,
		Events:             0x40002019,
		PinnedBufferPtr:    0x8000,
		PinnedBufferBytes:  64,
		ResultPtr:          0x9000,
		ResultBytes:        runtimeabi.KernelReactorCompletionBytesV1,
		OperationCookie:    cookie,
		PinnedLeaseHandle:  runtimeabi.EncodeKernelHandleV1(1, 6),
		ContractDigest:     runtimeabi.KernelReactorContractDigestBytesV1(),
		FDCapabilityHandle: capabilityHandle,
	}
}

func TestKernelBlockingIOPackedControlPreservesActualResultAfterCancel(t *testing.T) {
	model, err := runtimeabi.NewKernelBlockingDescriptorModelV1(0, 4)
	if err != nil {
		t.Fatal(err)
	}
	domainHandle := runtimeabi.EncodeKernelHandleV1(1, 2)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		4,
		43,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessReadV1,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(domainHandle, sha256.Sum256([]byte("pread-cancel")), 0); err != nil {
		t.Fatal(err)
	}
	template := &runtimeabi.KernelBlockingDescriptorV1{
		OperationKind:         uint32(runtimeabi.BlockingOperationPreadV1),
		Flags:                 uint32(runtimeabi.BlockingFlagReadOnlyV1),
		DomainHandle:          domainHandle,
		ActorSlotPtr:          0x7000,
		ActorGeneration:       5,
		ScopeGeneration:       6,
		DirFD:                 -1,
		FD:                    -1,
		BufferPtr:             0x8000,
		BufferBytes:           64,
		RequestedBytes:        64,
		ResultPtr:             0x3000,
		ResultBytes:           runtimeabi.KernelBlockingCompletionBytesV1,
		PinnedLeaseHandle:     runtimeabi.EncodeKernelHandleV1(1, 4),
		OperationCookie:       13,
		ContractDigest:        runtimeabi.KernelBlockingContractDigestBytesV1(),
		FDCapabilityHandle:    capability.HandleV1(),
		DirFDCapabilityHandle: 0,
	}
	handle, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		File: capability,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.CancelV1(handle, runtimeabi.CancelReasonUserV1); err != nil {
		t.Fatal(err)
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status: runtimeabi.ExecStatusBusyV1,
	}); err == nil {
		t.Fatal("blocking syscall completion accepted provider-only BUSY")
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status:         runtimeabi.ExecStatusOKV1,
		CompletedBytes: 7,
	}); err == nil {
		t.Fatal("partial PREAD completion accepted without the exact output bytes")
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status:         runtimeabi.ExecStatusOKV1,
		CompletedBytes: 7,
		ResultBytes:    make([]byte, 7),
	}); err != nil {
		t.Fatal(err)
	}
	wantFlags := uint32(runtimeabi.BlockingCompletionSyscallEnteredV1 |
		runtimeabi.BlockingCompletionCancellationObservedV1 |
		runtimeabi.BlockingCompletionPartialResultV1)
	if model.Completion.Status != int32(runtimeabi.ExecStatusOKV1) ||
		model.Completion.CompletedBytes != 7 || model.Completion.Flags != wantFlags {
		t.Fatalf(
			"actual completion was rewritten: status=%d bytes=%d flags=%d",
			model.Completion.Status,
			model.Completion.CompletedBytes,
			model.Completion.Flags,
		)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	if _, err := runtimeabi.NewKernelBlockingDescriptorModelV1(runtimeabi.BlockingQueueCapacityV1, 1); err == nil {
		t.Fatal("257th blocking descriptor accepted")
	}
}

func TestKernelBlockingPwriteHashesOnlyTheObservedWrittenPrefix(t *testing.T) {
	domainHandle := runtimeabi.EncodeKernelHandleV1(7, 2)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		5,
		45,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessWriteV1,
		3,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(
		domainHandle,
		sha256.Sum256([]byte("pwrite-capability")),
		0,
	); err != nil {
		t.Fatal(err)
	}
	input := []byte("authenticated-pwrite-input")
	template := &runtimeabi.KernelBlockingDescriptorV1{
		OperationKind:      uint32(runtimeabi.BlockingOperationPwriteV1),
		Flags:              uint32(runtimeabi.BlockingFlagWriteExistingV1),
		DomainHandle:       domainHandle,
		ScopeGeneration:    12,
		DirFD:              -1,
		FD:                 -1,
		BufferPtr:          0x8000,
		BufferBytes:        uint64(len(input)),
		RequestedBytes:     uint64(len(input)),
		ResultPtr:          0x4000,
		ResultBytes:        runtimeabi.KernelBlockingCompletionBytesV1,
		OwnerWorkerHandle:  runtimeabi.EncodeKernelHandleV1(1, 1),
		PinnedLeaseHandle:  runtimeabi.EncodeKernelHandleV1(1, 4),
		OperationCookie:    17,
		ContractDigest:     runtimeabi.KernelBlockingContractDigestBytesV1(),
		InputDigest:        sha256.Sum256(input),
		FDCapabilityHandle: capability.HandleV1(),
	}
	model, err := runtimeabi.NewKernelBlockingDescriptorModelV1(5, 4)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		File:  capability,
		Input: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status:         runtimeabi.ExecStatusOKV1,
		CompletedBytes: 7,
		ResultBytes:    []byte("forged!"),
	}); err == nil {
		t.Fatal("PWRITE accepted caller-supplied result bytes")
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status:         runtimeabi.ExecStatusOKV1,
		CompletedBytes: 7,
	}); err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256(input[:7]); model.Completion.ResultDigest != want ||
		model.Completion.Flags != uint32(
			runtimeabi.BlockingCompletionSyscallEnteredV1|runtimeabi.BlockingCompletionPartialResultV1,
		) {
		t.Fatalf(
			"PWRITE prefix proof = digest %x flags %d",
			model.Completion.ResultDigest,
			model.Completion.Flags,
		)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
}

func TestKernelBlockingIOPreRunCancelPublishesOneCompletion(t *testing.T) {
	model, err := runtimeabi.NewKernelBlockingDescriptorModelV1(1, 2)
	if err != nil {
		t.Fatal(err)
	}
	domainHandle := runtimeabi.EncodeKernelHandleV1(1, 2)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		4,
		44,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessWriteV1,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(domainHandle, sha256.Sum256([]byte("fsync-cancel")), 0); err != nil {
		t.Fatal(err)
	}
	template := &runtimeabi.KernelBlockingDescriptorV1{
		OperationKind:      uint32(runtimeabi.BlockingOperationFsyncV1),
		DomainHandle:       domainHandle,
		ScopeGeneration:    6,
		DirFD:              -1,
		FD:                 -1,
		OwnerWorkerHandle:  runtimeabi.EncodeKernelHandleV1(1, 1),
		ResultPtr:          0x4000,
		ResultBytes:        runtimeabi.KernelBlockingCompletionBytesV1,
		PinnedLeaseHandle:  runtimeabi.EncodeKernelHandleV1(1, 4),
		OperationCookie:    14,
		ContractDigest:     runtimeabi.KernelBlockingContractDigestBytesV1(),
		FDCapabilityHandle: capability.HandleV1(),
	}
	handle, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		File: capability,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.CancelV1(handle, runtimeabi.CancelReasonShutdownV1); err != nil {
		t.Fatal(err)
	}
	if err := model.CancelV1(handle, runtimeabi.CancelReasonShutdownV1); err == nil {
		t.Fatal("duplicate cancellation accepted")
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
}

func TestKernelBlockingIORequiresCapabilityBoundAuthorityAndRetainsRefUntilConsumption(
	t *testing.T,
) {
	domainHandle := runtimeabi.EncodeKernelHandleV1(3, 2)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		4,
		41,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessReadV1,
		7,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(domainHandle, sha256.Sum256([]byte("pread-capability")), 0); err != nil {
		t.Fatal(err)
	}
	template := &runtimeabi.KernelBlockingDescriptorV1{
		OperationKind:      uint32(runtimeabi.BlockingOperationPreadV1),
		Flags:              uint32(runtimeabi.BlockingFlagReadOnlyV1),
		DomainHandle:       domainHandle,
		ActorSlotPtr:       0x7000,
		ActorGeneration:    5,
		ScopeGeneration:    6,
		DirFD:              -1,
		FD:                 -1,
		BufferPtr:          0x8000,
		BufferBytes:        64,
		RequestedBytes:     64,
		ResultPtr:          0x3000,
		ResultBytes:        runtimeabi.KernelBlockingCompletionBytesV1,
		PinnedLeaseHandle:  runtimeabi.EncodeKernelHandleV1(1, 4),
		OperationCookie:    13,
		ContractDigest:     runtimeabi.KernelBlockingContractDigestBytesV1(),
		FDCapabilityHandle: capability.HandleV1(),
	}
	model, err := runtimeabi.NewKernelBlockingDescriptorModelV1(2, 4)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.PrepareV1(template); err == nil {
		t.Fatal("blocking descriptor accepted an unresolved raw fd without capability authority")
	}
	handle, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		File: capability,
	})
	if err != nil {
		t.Fatal(err)
	}
	if model.Descriptor.FD != 41 {
		t.Fatalf(
			"blocking descriptor did not resolve the authenticated raw fd: %d",
			model.Descriptor.FD,
		)
	}
	if state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); !ok ||
		state != runtimeabi.FdCapabilityOpenV1 ||
		refs != 1 {
		t.Fatalf("prepared capability = state %d refs %d valid %v", state, refs, ok)
	}
	if err := model.CancelV1(handle, runtimeabi.CancelReasonShutdownV1); err != nil {
		t.Fatal(err)
	}
	if _, refs, _, _ := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); refs != 1 {
		t.Fatalf("pre-run cancel released capability before CPU completion consumption: %d", refs)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	if state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); !ok ||
		state != runtimeabi.FdCapabilityOpenV1 ||
		refs != 0 {
		t.Fatalf("consumed capability = state %d refs %d valid %v", state, refs, ok)
	}
}

func TestKernelBlockingOpenat2InstallsOnlyAuthenticatedReservedCapability(t *testing.T) {
	domainHandle := runtimeabi.EncodeKernelHandleV1(4, 2)
	directory, err := runtimeabi.NewFdCapabilitySlotModelV1(
		8,
		17,
		runtimeabi.FdCapabilityClassDirectoryV1,
		runtimeabi.FdCapabilityAccessReadV1,
		2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := directory.BindAuthorityV1(domainHandle, sha256.Sum256([]byte("directory")), 0); err != nil {
		t.Fatal(err)
	}
	output, err := runtimeabi.NewFreeFdCapabilitySlotModelV1(
		9,
		11,
	)
	if err != nil {
		t.Fatal(err)
	}
	outputRegistration, err := runtimeabi.NewFreeReactorRegistrationModelV1(4, output.HandleV1())
	if err != nil {
		t.Fatal(err)
	}
	path := []byte("assets/config.tetra")
	template := &runtimeabi.KernelBlockingDescriptorV1{
		OperationKind: uint32(runtimeabi.BlockingOperationOpenat2V1),
		Flags: uint32(
			runtimeabi.BlockingFlagNofollowV1 | runtimeabi.BlockingFlagDirectoryBeneathV1 | runtimeabi.BlockingFlagReadOnlyV1,
		),
		DomainHandle:          domainHandle,
		ScopeGeneration:       9,
		DirFD:                 -1,
		FD:                    -1,
		PathPtr:               0x9000,
		PathBytes:             uint64(len(path)),
		ResultPtr:             0x4000,
		ResultBytes:           runtimeabi.KernelBlockingCompletionBytesV1,
		OwnerWorkerHandle:     runtimeabi.EncodeKernelHandleV1(1, 1),
		PinnedLeaseHandle:     runtimeabi.EncodeKernelHandleV1(1, 4),
		OperationCookie:       19,
		ContractDigest:        runtimeabi.KernelBlockingContractDigestBytesV1(),
		InputDigest:           sha256.Sum256(path),
		DirFDCapabilityHandle: directory.HandleV1(),
		FDCapabilityHandle:    output.HandleV1(),
	}
	model, err := runtimeabi.NewKernelBlockingDescriptorModelV1(3, 5)
	if err != nil {
		t.Fatal(err)
	}
	wrongPath := append([]byte(nil), path...)
	wrongPath[0] ^= 1
	if _, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		Directory:    directory,
		File:         output,
		Registration: outputRegistration,
		Input:        wrongPath,
	}); err == nil {
		t.Fatal("OPENAT2 accepted substituted path bytes")
	}
	for _, badPath := range [][]byte{
		{},
		[]byte("/absolute"),
		[]byte{'a', 0, 'b'},
		[]byte("assets/../secret"),
	} {
		template.PathBytes = uint64(len(badPath))
		template.InputDigest = sha256.Sum256(badPath)
		if _, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
			Directory:    directory,
			File:         output,
			Registration: outputRegistration,
			Input:        badPath,
		}); err == nil {
			t.Fatalf("OPENAT2 accepted non-beneath path %q", badPath)
		}
	}
	template.PathBytes = uint64(len(path))
	template.InputDigest = sha256.Sum256(path)
	handle, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		Directory:    directory,
		File:         output,
		Registration: outputRegistration,
		Input:        path,
	})
	if err != nil {
		t.Fatal(err)
	}
	if model.Descriptor.DirFD != 17 || model.Descriptor.FD != -1 {
		t.Fatalf(
			"OPENAT2 resolved fds = dir %d output %d",
			model.Descriptor.DirFD,
			model.Descriptor.FD,
		)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status:           runtimeabi.ExecStatusOKV1,
		ResultValue:      int64(output.HandleV1()),
		OpenedRawFD:      55,
		OpenedRawFDValid: true,
	}); err != nil {
		t.Fatal(err)
	}
	if state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(output.Record.Control.Load()); !ok ||
		state != runtimeabi.FdCapabilityOpenV1 ||
		refs != 0 ||
		output.Record.RawFD != 55 {
		t.Fatalf(
			"installed output = state %d refs %d valid %v raw fd %d",
			state,
			refs,
			ok,
			output.Record.RawFD,
		)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	if _, refs, _, _ := runtimeabi.UnpackFdCapabilityControlV1(directory.Record.Control.Load()); refs != 0 {
		t.Fatalf("OPENAT2 directory ref retained after consumption: %d", refs)
	}
}

func TestKernelBlockingCloseRevokesOnEINTRAndCannotRaceRegistrationAttach(t *testing.T) {
	domainHandle := runtimeabi.EncodeKernelHandleV1(5, 2)
	capability, err := runtimeabi.NewFdCapabilitySlotModelV1(
		12,
		61,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessReadV1,
		6,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := capability.BindAuthorityV1(domainHandle, sha256.Sum256([]byte("close-file")), 0); err != nil {
		t.Fatal(err)
	}
	registration, err := runtimeabi.NewReactorRegistrationModelV1(61, 3, capability.HandleV1())
	if err != nil {
		t.Fatal(err)
	}
	template := &runtimeabi.KernelBlockingDescriptorV1{
		OperationKind:      uint32(runtimeabi.BlockingOperationCloseV1),
		DomainHandle:       domainHandle,
		ScopeGeneration:    10,
		DirFD:              -1,
		FD:                 -1,
		OwnerWorkerHandle:  runtimeabi.EncodeKernelHandleV1(1, 1),
		ResultPtr:          0x5000,
		ResultBytes:        runtimeabi.KernelBlockingCompletionBytesV1,
		PinnedLeaseHandle:  runtimeabi.EncodeKernelHandleV1(1, 4),
		OperationCookie:    23,
		ContractDigest:     runtimeabi.KernelBlockingContractDigestBytesV1(),
		FDCapabilityHandle: capability.HandleV1(),
	}
	model, err := runtimeabi.NewKernelBlockingDescriptorModelV1(4, 7)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		File:         capability,
		Registration: registration,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registration.AttachV1(
		runtimeabi.ReactorDirectionReadV1,
		runtimeabi.EncodeKernelHandleV1(1, 99),
		0x40000019,
		runtimeabi.ReactorEpollCtlObservationV1{},
	); err == nil {
		t.Fatal("registration attach raced a prepared CLOSE")
	}
	if err := model.CancelV1(handle, runtimeabi.CancelReasonUserV1); err != nil {
		t.Fatal(err)
	}
	if state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); !ok ||
		state != runtimeabi.FdCapabilityOpenV1 ||
		refs != 0 {
		t.Fatalf(
			"pre-run CLOSE cancel did not restore OPEN(0): state %d refs %d valid %v",
			state,
			refs,
			ok,
		)
	}
	if err := registration.ValidateCloseProofV1(capability.HandleV1(), 61); err != nil {
		t.Fatalf("pre-run CLOSE cancel did not restore registration: %v", err)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	handle, err = model.PrepareWithAuthorityV1(template, runtimeabi.KernelBlockingAuthorityV1{
		File:         capability,
		Registration: registration,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SubmitV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.ClaimV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status:        runtimeabi.ExecStatusOSErrorV1,
		PositiveErrno: uint32(syscall.EINTR),
	}); err != nil {
		t.Fatal(err)
	}
	if state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); !ok ||
		state != runtimeabi.FdCapabilityRevokedV1 ||
		refs != 1 ||
		capability.Record.RawFD != 61 {
		t.Fatalf(
			"close return = state %d refs %d valid %v raw fd %d",
			state,
			refs,
			ok,
			capability.Record.RawFD,
		)
	}
	if err := model.CompleteV1(handle, runtimeabi.KernelBlockingSyscallResultV1{
		Status: runtimeabi.ExecStatusOKV1,
	}); err == nil {
		t.Fatal("CLOSE retried after EINTR")
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	if state, refs, generation, ok := runtimeabi.UnpackFdCapabilityControlV1(capability.Record.Control.Load()); !ok ||
		state != runtimeabi.FdCapabilityFreeV1 ||
		refs != 0 ||
		generation != 7 ||
		capability.Record.RawFD != -1 {
		t.Fatalf(
			"consumed CLOSE = state %d refs %d generation %d valid %v raw fd %d",
			state,
			refs,
			generation,
			ok,
			capability.Record.RawFD,
		)
	}
}

func TestKernelReactorRegistrationRejectsSameDirectionAndNumericFdABA(t *testing.T) {
	fdCapabilityHandle := runtimeabi.EncodeKernelHandleV1(9, 11)
	registration, err := runtimeabi.NewReactorRegistrationModelV1(7, 2, fdCapabilityHandle)
	if err != nil {
		t.Fatal(err)
	}
	eventToken := runtimeabi.EncodeReactorEventTokenV1(2, 11)
	if err := registration.AttachV1(
		runtimeabi.ReactorDirectionReadV1,
		0x0000000100000001,
		0x40002019,
		runtimeabi.ReactorEpollCtlObservationV1{
			Operation:  runtimeabi.ReactorEpollAddV1,
			RawFD:      7,
			Mask:       0x40002019,
			EventToken: eventToken,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := registration.AttachV1(
		runtimeabi.ReactorDirectionReadV1,
		0x0000000100000002,
		0x40002019,
		runtimeabi.ReactorEpollCtlObservationV1{},
	); err == nil {
		t.Fatal("second read waiter accepted")
	}
	if err := registration.AttachV1(
		runtimeabi.ReactorDirectionWriteV1,
		0x0000000100000003,
		0x4000001c,
		runtimeabi.ReactorEpollCtlObservationV1{
			Operation:  runtimeabi.ReactorEpollModV1,
			RawFD:      7,
			Mask:       0x4000201d,
			EventToken: eventToken,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := registration.ValidateEventTokenV1(eventToken); err != nil {
		t.Fatal(err)
	}
	if err := registration.ValidateEventTokenV1(runtimeabi.EncodeReactorEventTokenV1(1, 11)); err == nil {
		t.Fatal("stale registration generation accepted")
	}
	if err := registration.DetachV1(
		runtimeabi.ReactorDirectionReadV1,
		runtimeabi.ReactorEpollCtlObservationV1{
			Operation:  runtimeabi.ReactorEpollModV1,
			RawFD:      7,
			Mask:       0x4000001c,
			EventToken: eventToken,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := registration.DetachV1(
		runtimeabi.ReactorDirectionWriteV1,
		runtimeabi.ReactorEpollCtlObservationV1{
			Operation:  runtimeabi.ReactorEpollDelV1,
			RawFD:      7,
			Mask:       0,
			EventToken: eventToken,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err := registration.ValidateEventTokenV1(eventToken); err == nil {
		t.Fatal("last-direction DEL left the old epoll token live")
	}
	if err := registration.ValidateEventTokenV1(runtimeabi.EncodeReactorEventTokenV1(3, 11)); err != nil {
		t.Fatal(err)
	}
	if err := registration.ValidateCloseProofV1(fdCapabilityHandle, 7); err != nil {
		t.Fatal(err)
	}
	if err := registration.UnbindV1(fdCapabilityHandle, 7); err != nil {
		t.Fatal(err)
	}
}

func TestKernelReactorSCMRightsGuardClosesExactlyOnce(t *testing.T) {
	readFile, writeFile, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writeFile.Close()
	fd := int(readFile.Fd())
	guard, err := runtimeabi.NewReceivedFdGuardV1(fd)
	if err != nil {
		t.Fatal(err)
	}
	if err := guard.CloseOnceV1(); err != nil {
		t.Fatalf("CloseOnceV1: %v", err)
	}
	if err := guard.CloseOnceV1(); err == nil {
		t.Fatal("second close accepted")
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), uintptr(syscall.F_GETFD), 0); errno == 0 {
		t.Fatal("guard did not close observed right")
	}
	_ = readFile.Close()
}

func TestKernelReactorSCMRightsProfilesRejectMissingDuplicateMalformedAndTruncated(t *testing.T) {
	credentials := runtimeabi.IPCAncillaryRecordV1{
		Level:        runtimeabi.IPCSocketLevelV1,
		Type:         runtimeabi.IPCSCMCredentialsTypeV1,
		PayloadBytes: runtimeabi.IPCCredentialsBytesV1,
		Credentials:  runtimeabi.IPCCredentialsV1{PID: 7, UID: 8, GID: 9},
	}
	right := runtimeabi.IPCAncillaryRecordV1{
		Level:        runtimeabi.IPCSocketLevelV1,
		Type:         runtimeabi.IPCSCMRightsTypeV1,
		PayloadBytes: runtimeabi.IPCSingleFDBytesV1,
		FD:           11,
	}
	valid := runtimeabi.IPCAncillaryObservationV1{
		Profile:         runtimeabi.IPCAncillaryReceiveCredentialsOneFDV1,
		ControlCapacity: 52,
		Records:         []runtimeabi.IPCAncillaryRecordV1{credentials, right},
	}
	if result, err := runtimeabi.ValidateIPCAncillaryObservationV1(valid); err != nil ||
		!result.HasCredentials || !result.HasReceivedFD || result.ReceivedFD != 11 {
		t.Fatalf("valid ancillary profile = %#v, %v", result, err)
	}
	mutations := []runtimeabi.IPCAncillaryObservationV1{
		{Profile: runtimeabi.IPCAncillaryReceiveCredentialsOnlyV1, ControlCapacity: 32},
		{
			Profile:         runtimeabi.IPCAncillaryReceiveExactOneFDOnlyV1,
			ControlCapacity: 20,
			Records:         []runtimeabi.IPCAncillaryRecordV1{right, right},
		},
		{
			Profile:         runtimeabi.IPCAncillaryReceiveExactOneFDOnlyV1,
			ControlCapacity: 20,
			Records: []runtimeabi.IPCAncillaryRecordV1{
				{Level: 1, Type: 1, PayloadBytes: 8, FD: 11},
			},
		},
		{
			Profile:         runtimeabi.IPCAncillaryReceiveCredentialsOnlyV1,
			ControlCapacity: 32,
			OutputFlags:     runtimeabi.IPCControlTruncatedV1,
			Records:         []runtimeabi.IPCAncillaryRecordV1{credentials},
		},
		{
			Profile:         runtimeabi.IPCAncillaryReceiveCredentialsOneFDV1,
			ControlCapacity: 20,
			Records:         []runtimeabi.IPCAncillaryRecordV1{credentials},
		},
	}
	for index, mutation := range mutations {
		if _, err := runtimeabi.ValidateIPCAncillaryObservationV1(mutation); err == nil {
			t.Fatalf("ancillary mutation %d accepted", index)
		}
	}
}

func TestKernelReactorSCMRightsImportAuthorityIsPreReadyBoundAndReplayClosed(t *testing.T) {
	owner := runtimeabi.EncodeKernelHandleV1(1, 3)
	authority, err := runtimeabi.NewFdImportAuthorityModelV1(
		0,
		1,
		runtimeabi.EncodeKernelHandleV1(1, 4),
		owner,
		7,
		8,
		runtimeabi.FdImportAllowStreamV1,
		[32]byte{1},
		[32]byte{2},
		runtimeabi.FdImportAuthenticationV1{
			KernelCreatedBootstrapSeqpacket: true,
			PeerCredentialsMatch:            true,
			PIDFDLive:                       true,
			PeerExecutableDigestMatch:       true,
			ChallengeChannelBindingMatch:    true,
			BeforeKernelReady:               true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	envelope := runtimeabi.FdBootstrapEnvelopeV1{
		ABIVersion:           1,
		StructBytes:          runtimeabi.FdBootstrapEnvelopeBytesV1,
		AuthorityHandle:      authority.HandleV1(),
		Sequence:             1,
		OwnerDomainHandle:    owner,
		Class:                uint32(runtimeabi.FdCapabilityClassStreamV1),
		Access:               uint32(runtimeabi.FdCapabilityAccessReadWriteV1),
		ImportNonce:          [32]byte{3},
		PeerIdentityDigest:   [32]byte{1},
		ChannelBindingDigest: [32]byte{2},
	}
	readFile, writeFile, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writeFile.Close()
	fd := int32(readFile.Fd())
	guard, err := authority.AuthorizeEnvelopeV1(
		envelope,
		runtimeabi.IPCAncillaryObservationV1{
			Profile:         runtimeabi.IPCAncillaryReceiveExactOneFDOnlyV1,
			ControlCapacity: 20,
			Records: []runtimeabi.IPCAncillaryRecordV1{{
				Level: 1, Type: 1, PayloadBytes: 4, FD: fd,
			}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if transferred, err := guard.TransferV1(); err != nil || transferred != int(fd) {
		t.Fatalf("transferred imported right = %d, %v", transferred, err)
	}
	if err := authority.CompleteImportV1(1); err != nil {
		t.Fatal(err)
	}
	if err := readFile.Close(); err != nil {
		t.Fatal(err)
	}

	replayRead, replayWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer replayWrite.Close()
	replayFD := int32(replayRead.Fd())
	if _, err := authority.AuthorizeEnvelopeV1(
		envelope,
		runtimeabi.IPCAncillaryObservationV1{
			Profile:         runtimeabi.IPCAncillaryReceiveExactOneFDOnlyV1,
			ControlCapacity: 20,
			Records: []runtimeabi.IPCAncillaryRecordV1{{
				Level: 1, Type: 1, PayloadBytes: 4, FD: replayFD,
			}},
		},
	); err == nil {
		t.Fatal("replayed import sequence accepted")
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(replayFD), uintptr(syscall.F_GETFD), 0); errno == 0 {
		t.Fatal("rejected replay did not close its observed right")
	}
	_ = replayRead.Close()
	if err := authority.RevokeBeforeReadyV1(); err != nil {
		t.Fatal(err)
	}
}

func TestKernelReactorFdAdmissionUsesClosedCallsitesAndGenerationRecycle(t *testing.T) {
	model, err := runtimeabi.NewFdAdmissionModelV1(0, 1)
	if err != nil {
		t.Fatal(err)
	}
	owner := runtimeabi.EncodeKernelHandleV1(1, 2)
	if _, err := model.ReserveV1(
		runtimeabi.FdAdmissionKernelSignalfdV1,
		runtimeabi.FdCapabilityClassStreamV1,
		runtimeabi.FdCapabilityAccessReadV1,
		owner,
		0,
		0,
		7,
		0,
	); err == nil {
		t.Fatal("raw fd class/callsite substitution accepted")
	}
	handle, err := model.ReserveV1(
		runtimeabi.FdAdmissionKernelSignalfdV1,
		runtimeabi.FdCapabilityClassSignalfdV1,
		runtimeabi.FdCapabilityAccessReadV1,
		owner,
		0,
		0,
		7,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.ValidateV1(handle, [32]byte{1}, [32]byte{}); err != nil {
		t.Fatal(err)
	}
	if err := model.InstallV1(handle, runtimeabi.EncodeKernelHandleV1(1, 1)); err != nil {
		t.Fatal(err)
	}
	if err := model.ConsumeV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := model.ConsumeV1(handle); err == nil {
		t.Fatal("stale admission handle consumed a recycled slot")
	}
	var processBudget runtimeabi.FdImportProcessBudgetV1
	for index := uint32(0); index < runtimeabi.FdAdmissionCapacityV1; index++ {
		if err := processBudget.AdmitV1(); err != nil {
			t.Fatalf("process import %d rejected: %v", index, err)
		}
	}
	if err := processBudget.AdmitV1(); err == nil || processBudget.CountV1() != 256 {
		t.Fatal("257th process-wide import accepted")
	}
	for index, flags := range []runtimeabi.FdInternalSourceFlagV1{
		0,
		runtimeabi.FdInternalDeadlineTimerV1,
	} {
		timerAdmission, err := runtimeabi.NewFdAdmissionModelV1(uint32(index+1), 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := timerAdmission.ReserveV1(
			runtimeabi.FdAdmissionKernelTimerfdV1,
			runtimeabi.FdCapabilityClassTimerfdV1,
			runtimeabi.FdCapabilityAccessReadV1,
			owner,
			0,
			0,
			int32(8+index),
			flags,
		); err != nil {
			t.Fatalf("timer source flags %d rejected: %v", flags, err)
		}
	}
	wrongInternalUse, err := runtimeabi.NewFdAdmissionModelV1(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrongInternalUse.ReserveV1(
		runtimeabi.FdAdmissionKernelTimerfdV1,
		runtimeabi.FdCapabilityClassTimerfdV1,
		runtimeabi.FdCapabilityAccessReadV1,
		owner,
		0,
		0,
		10,
		runtimeabi.FdInternalDeadlineControlV1,
	); err == nil {
		t.Fatal("deadline-control eventfd authority substituted for a timerfd")
	}
}

func TestKernelReactorTransientFdOneSendAfterEntered(t *testing.T) {
	contentDigest := sha256.Sum256(make([]byte, 4096))
	lease, err := runtimeabi.NewTransientDataFdLeaseModelV1(
		0,
		1,
		runtimeabi.TransientDataFdSurfaceFrameV1,
		runtimeabi.EncodeKernelHandleV1(1, 9),
		runtimeabi.EncodeKernelHandleV1(1, 11),
		4096,
		4096,
		contentDigest,
		[32]byte{2},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lease.ReserveSendV1(); err == nil {
		t.Fatal("BUILDING transient lease published before a real sealed memfd")
	}
	rawFD := newSealedMemfdV1(t, 4096)
	if err := lease.PublishSealedV1(rawFD); err != nil {
		t.Fatal(err)
	}
	handle, err := lease.ReserveSendV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.EnterSendV1(handle); err != nil {
		t.Fatal(err)
	}
	if _, err := lease.CompleteSendV1(handle, -int64(syscall.EAGAIN), 240); err != nil {
		t.Fatal(err)
	}
	if err := lease.EnterSendV1(handle); err == nil {
		t.Fatal("transient fd send rearmed after SEND_ENTERED")
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(rawFD), uintptr(syscall.F_GETFD), 0); errno == 0 {
		t.Fatal("negative send result did not close the local transient fd")
	}
	if _, err := runtimeabi.NewTransientDataFdLeaseModelV1(
		8,
		1,
		runtimeabi.TransientDataFdSurfaceFrameV1,
		runtimeabi.EncodeKernelHandleV1(1, 9),
		runtimeabi.EncodeKernelHandleV1(1, 11),
		4096,
		4096,
		contentDigest,
		[32]byte{2},
	); err == nil {
		t.Fatal("Surface frame lease escaped its eight-slot partition")
	}
}

func TestKernelReactorSignalAuxCloneZeroTLSAndClearTid(t *testing.T) {
	mappingBase := uint64(0x0000000200000000)
	start, err := runtimeabi.NewKernelThreadStartV1(
		runtimeabi.KernelThreadClassReactorV1,
		runtimeabi.WorkerShadowReactorRowV1,
		1,
		mappingBase,
		1,
		0,
		0x0000000300000000,
	)
	if err != nil {
		t.Fatal(err)
	}
	clone, err := execkernel.NewLinuxX64CloneArgsV1(start, 0x4000, 0x5000, 0)
	if err != nil {
		t.Fatal(err)
	}
	if clone.Flags != execkernel.LinuxX64CloneFlagsV1 || clone.TLS != 0 ||
		clone.ChildTID == clone.ParentTID {
		t.Fatalf("aux clone = %#v", clone)
	}
	child, err := execkernel.BuildLinuxX64FirstChildV1(runtimeabi.KernelThreadClassReactorV1)
	if err != nil {
		t.Fatal(err)
	}
	if len(child.Code) < 3 || string(child.Code[:3]) != string([]byte{0x4d, 0x31, 0xff}) {
		t.Fatalf("first child prefix = %x", child.Code)
	}
	lifecycle, err := execkernel.NewLinuxX64ChildTIDLifecycleV1(0, 1, clone, start)
	if err != nil {
		t.Fatal(err)
	}
	handle := lifecycle.HandleV1()
	if err := lifecycle.ReclaimStackV1(handle, clone.Stack, clone.StackSize); err == nil {
		t.Fatal("auxiliary stack reclaimed before CHILD_CLEARTID")
	}
	if err := lifecycle.ObserveCloneTIDV1(handle, 701, 701); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.ObserveChildClearTIDFutexV1(handle, clone.ChildTID, 0, false); err == nil {
		t.Fatal("zero child-tid word accepted without the generation-bound futex wait")
	}
	if err := lifecycle.ObserveChildClearTIDFutexV1(handle, clone.ChildTID, 0, true); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.ReclaimStackV1(handle, clone.Stack, clone.StackSize); err != nil {
		t.Fatal(err)
	}
	nextHandle, err := lifecycle.PrepareNextGenerationV1(handle, clone, start)
	if err != nil {
		t.Fatal(err)
	}
	if nextHandle == handle {
		t.Fatal("reused child-tid row aliased the prior generation")
	}
	if err := lifecycle.ObserveCloneTIDV1(handle, 702, 702); err == nil {
		t.Fatal("stale child-tid generation accepted after stack-row reuse")
	}
	if _, err := execkernel.NewLinuxX64ChildTIDLifecycleV1(
		runtimeabi.MaximumNewKernelClonesV1,
		1,
		clone,
		start,
	); err == nil {
		t.Fatal("69th newly-cloned helper accepted")
	}
}

func TestKernelSurfaceHostPlanIsClosedAndNoRestart(t *testing.T) {
	plan := execkernel.SurfaceHostLaunchPlanV1{
		ControlFD:                3,
		TicketFD:                 4,
		ELFFD:                    5,
		ControlSocketType:        execkernel.SurfaceHostSocketSeqpacketV1,
		TicketSealed:             true,
		ELFCloseOnExec:           true,
		EmbeddedELFSHA256:        [32]byte{1},
		LaunchedBeforeMemrt:      true,
		LaunchedBeforeWorkers:    true,
		AuthenticatedBeforeReady: true,
		Environment: execkernel.SurfaceHostEnvironmentV1(
			"/run/user/1000",
			"wayland-0",
			"unix:path=/run/user/1000/bus",
		),
	}
	if err := execkernel.ValidateSurfaceHostLaunchPlanV1(plan); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"xdg-traversal", "display-injection", "dbus-escape"} {
		bad := plan
		switch name {
		case "xdg-traversal":
			bad.Environment = execkernel.SurfaceHostEnvironmentV1(
				"/run/user/1000/../0",
				"wayland-0",
				"unix:path=/run/user/0/bus",
			)
		case "display-injection":
			bad.Environment = execkernel.SurfaceHostEnvironmentV1(
				"/run/user/1000",
				"wayland-0\nLD_PRELOAD=x",
				"unix:path=/run/user/1000/bus",
			)
		case "dbus-escape":
			bad.Environment = execkernel.SurfaceHostEnvironmentV1(
				"/run/user/1000",
				"wayland-0",
				"unix:path=/run/user/1000/../../tmp/bus",
			)
		}
		if err := execkernel.ValidateSurfaceHostLaunchPlanV1(bad); err == nil {
			t.Fatalf("%s Host environment injection accepted", name)
		}
	}
	lifecycle := execkernel.NewSurfaceHostLifecycleV1()
	if err := lifecycle.TransitionV1(execkernel.SurfaceHostSpawningV1); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.TransitionV1(execkernel.SurfaceHostDeadV1); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.TransitionV1(execkernel.SurfaceHostSpawningV1); err == nil {
		t.Fatal("dead Host restarted")
	}
}
