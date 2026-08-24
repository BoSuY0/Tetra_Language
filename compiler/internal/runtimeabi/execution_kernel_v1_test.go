package runtimeabi

import (
	"testing"
	"unsafe"
)

func TestExecutionKernelV1CoreLayoutsAndDigests(t *testing.T) {
	if ExecutionKernelLayoutSHA256V1 != "6353d7d351ad72e2d3c3311867f9fa66576feb880d777c402aa116b155a91aa2" {
		t.Fatalf("layout digest = %s", ExecutionKernelLayoutSHA256V1)
	}
	if ExecutionKernelCombinedSHA256V1 != "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa" {
		t.Fatalf("combined digest = %s", ExecutionKernelCombinedSHA256V1)
	}
	for name, size := range map[string]struct{ got, want uintptr }{
		"ExecCapabilitiesV1":             {unsafe.Sizeof(ExecCapabilitiesV1{}), ExecCapabilitiesBytesV1},
		"ExecConfigV1":                   {unsafe.Sizeof(ExecConfigV1{}), ExecConfigBytesV1},
		"ExecDomainConfigV1":             {unsafe.Sizeof(ExecDomainConfigV1{}), ExecDomainConfigBytesV1},
		"ExecJobHeaderV1":                {unsafe.Sizeof(ExecJobHeaderV1{}), ExecJobHeaderBytesV1},
		"ExecResultV1":                   {unsafe.Sizeof(ExecResultV1{}), ExecResultBytesV1},
		"WorkerBindingV1":                {unsafe.Sizeof(WorkerBindingV1{}), WorkerBindingBytesV1},
		"WorkerLocalV1":                  {unsafe.Sizeof(WorkerLocalV1{}), WorkerLocalBytesV1},
		"KernelTicketSlotV1":             {unsafe.Sizeof(KernelTicketSlotV1{}), KernelTicketSlotBytesV1},
		"KernelReactorDescriptorV1":      {unsafe.Sizeof(KernelReactorDescriptorV1{}), KernelReactorDescriptorBytesV1},
		"KernelReactorCompletionV1":      {unsafe.Sizeof(KernelReactorCompletionV1{}), KernelReactorCompletionBytesV1},
		"KernelBlockingDescriptorV1":     {unsafe.Sizeof(KernelBlockingDescriptorV1{}), KernelBlockingDescriptorBytesV1},
		"KernelBlockingCompletionV1":     {unsafe.Sizeof(KernelBlockingCompletionV1{}), KernelBlockingCompletionBytesV1},
		"KernelReactorArenaV1":           {unsafe.Sizeof(KernelReactorArenaV1{}), 12582912},
		"KernelBlockingArenaV1":          {unsafe.Sizeof(KernelBlockingArenaV1{}), 98304},
		"FdCapabilityRecordV1":           {unsafe.Sizeof(FdCapabilityRecordV1{}), FdCapabilityRecordBytesV1},
		"FdCapabilityRegistryV1":         {unsafe.Sizeof(FdCapabilityRegistryV1{}), 4194304},
		"ReactorRegistrationV1":          {unsafe.Sizeof(ReactorRegistrationV1{}), ReactorRegistrationBytesV1},
		"ReactorRegistrationRegistryV1":  {unsafe.Sizeof(ReactorRegistrationRegistryV1{}), 4194304},
		"FdAdmissionRecordV1":            {unsafe.Sizeof(FdAdmissionRecordV1{}), FdAdmissionRecordBytesV1},
		"FdAdmissionRegistryV1":          {unsafe.Sizeof(FdAdmissionRegistryV1{}), 32768},
		"FdImportAuthorityV1":            {unsafe.Sizeof(FdImportAuthorityV1{}), FdImportAuthorityBytesV1},
		"FdImportAuthorityRegistryV1":    {unsafe.Sizeof(FdImportAuthorityRegistryV1{}), 2048},
		"FdBootstrapEnvelopeV1":          {unsafe.Sizeof(FdBootstrapEnvelopeV1{}), FdBootstrapEnvelopeBytesV1},
		"TransientDataFdLeaseV1":         {unsafe.Sizeof(TransientDataFdLeaseV1{}), TransientDataFdLeaseBytesV1},
		"TransientDataFdLeaseRegistryV1": {unsafe.Sizeof(TransientDataFdLeaseRegistryV1{}), 3072},
		"KernelScopeOperationBindingV1":  {unsafe.Sizeof(KernelScopeOperationBindingV1{}), KernelScopeOperationBindingBytesV1},
		"KernelDeadlineServiceHeaderV1":  {unsafe.Sizeof(KernelDeadlineServiceHeaderV1{}), KernelDeadlineHeaderBytesV1},
		"KernelDeadlineOwnerNodeV1":      {unsafe.Sizeof(KernelDeadlineOwnerNodeV1{}), KernelDeadlineOwnerNodeBytesV1},
		"KernelDeadlineServiceV1":        {unsafe.Sizeof(KernelDeadlineServiceV1{}), KernelDeadlineServiceBytesV1},
	} {
		if size.got != size.want {
			t.Fatalf("%s size = %d, want %d", name, size.got, size.want)
		}
	}
	if unsafe.Offsetof(KernelTicketSlotV1{}.Control) != 0 {
		t.Fatalf("ticket control is not at offset zero")
	}
}

func TestExecutionKernelV1ActivationClaimCompletesToNextDormantGeneration(t *testing.T) {
	ticket, err := NewKernelTicketV1(1)
	if err != nil {
		t.Fatal(err)
	}
	domain := EncodeKernelHandleV1(1, 1)
	if err := ticket.BindActivationV1(domain, 7, ActivationDescriptorDigestBytesV1()); err != nil {
		t.Fatal(err)
	}
	header := ExecJobHeaderV1{
		ABIVersion: ExecutionKernelABIVersionV1, HeaderBytes: ExecJobHeaderBytesV1,
		EntryID: 1, DomainHandle: domain, DescriptorGeneration: 7,
		DescriptorContractDigest: ActivationDescriptorDigestBytesV1(), LaneCount: 1,
	}
	handle, err := ticket.ReserveActivationV1(header)
	if err != nil {
		t.Fatal(err)
	}
	if err := ticket.PublishActivationV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := ticket.ClaimActivationV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := ticket.CancelActivationV1(handle, CancelReasonShutdownV1); err != nil {
		t.Fatal(err)
	}
	if err := ticket.CancelActivationV1(handle, CancelReasonShutdownV1); err == nil {
		t.Fatal("duplicate activation cancellation accepted")
	}
	if err := ticket.CompleteActivationV1(handle); err != nil {
		t.Fatal(err)
	}
	kind, state, generation, ok := UnpackKernelTicketControlV1(ticket.Slot.Control.Load())
	if !ok || kind != TicketKindActivationV1 ||
		state != uint16(ActivationTicketDormantV1) || generation != 2 {
		t.Fatalf("activation terminal control = %d %d %d %v", kind, state, generation, ok)
	}
}

func TestExecutionKernelV1PackedControlRejectsStateOnlyAndWrap(t *testing.T) {
	word, ok := PackKernelTicketControlV1(TicketKindActivationV1, ActivationTicketDormantV1, 9)
	if !ok {
		t.Fatal("valid activation control rejected")
	}
	kind, state, generation, ok := UnpackKernelTicketControlV1(word)
	if !ok || kind != TicketKindActivationV1 || state != uint16(ActivationTicketDormantV1) ||
		generation != 9 {
		t.Fatalf("control round trip = %d %d %d %v", kind, state, generation, ok)
	}
	if _, ok := PackKernelTicketControlV1(TicketKindActivationV1, ActivationTicketDormantV1, 0); ok {
		t.Fatal("zero generation accepted")
	}
	if ValidKernelTicketControlTransitionV1(word, word^(uint64(1)<<32)) {
		t.Fatal("generation substitution accepted as a state transition")
	}
	if !ValidKernelTicketControlTransitionV1(
		word,
		mustTicketControlV1(TicketKindActivationV1, ActivationTicketReservingV1, 9),
	) {
		t.Fatal("DORMANT -> RESERVING rejected")
	}
}

func TestExecutionKernelV1TicketBindingOwnsExclusiveState(t *testing.T) {
	ticket, err := NewKernelTicketV1(0)
	if err != nil {
		t.Fatalf("NewKernelTicketV1: %v", err)
	}
	digest := ActivationDescriptorDigestBytesV1()
	if err := ticket.BindActivationV1(0x0000000100000001, 7, digest); err != nil {
		t.Fatalf("BindActivationV1: %v", err)
	}
	if err := ticket.BindActivationV1(0x0000000100000001, 7, digest); err == nil {
		t.Fatal("second bind accepted")
	}
	if err := ticket.UnbindActivationV1(); err != nil {
		t.Fatalf("UnbindActivationV1: %v", err)
	}
	kind, state, generation, ok := UnpackKernelTicketControlV1(ticket.Slot.Control.Load())
	if !ok || kind != TicketKindActivationV1 || state != uint16(ActivationTicketUnboundV1) ||
		generation != 2 {
		t.Fatalf("unbound control = %d %d %d %v", kind, state, generation, ok)
	}
}

func TestExecutionKernelV1TopologyAndLostWakeup(t *testing.T) {
	topology, err := NewRuntimeTopologyV1(1, 4)
	if err != nil {
		t.Fatalf("NewRuntimeTopologyV1: %v", err)
	}
	if topology.LiveThreads != 6 || topology.NewClones != 5 || topology.Reactors != 1 {
		t.Fatalf("topology = %#v", topology)
	}
	if _, err := NewRuntimeTopologyV1(65, 0); err == nil {
		t.Fatal("65th CPU worker accepted")
	}
	if _, err := NewRuntimeTopologyV1(1, 5); err == nil {
		t.Fatal("fifth blocking worker accepted")
	}

	var wake RuntimeWakeStateV1
	worker := NewWorkerLocalV1(1)
	var runnable WorkerRunnableStateV1
	parked, err := TryPublishWorkerParkingV1(&wake, worker, 0, &runnable)
	if err != nil || !parked || wake.ParkingMask.Load() != 1 {
		t.Fatalf("publish parking = %v, %v, mask=%#x", parked, err, wake.ParkingMask.Load())
	}
	PublishWorkerRunnableV1(&wake, []*WorkerLocalV1{worker}, 1)
	if worker.ParkEpoch.Load() != 2 {
		t.Fatalf("park epoch = %d", worker.ParkEpoch.Load())
	}
	runnable.ReactorCompletions.Store(1)
	if WorkerCanSleepV1(&wake, worker, 0, &runnable) {
		t.Fatal("worker slept across a runnable completion")
	}
}

func TestExecutionKernelV1DomainOpenAuthenticatesExactBlockingRoot(t *testing.T) {
	kernel, err := NewExecutionKernelV1(DefaultExecConfigV1(1, ExecDomainBlockingIOV1))
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.InitializeV1(); err != nil {
		t.Fatal(err)
	}
	config := DefaultBlockingExecDomainConfigV1(1)
	wrongOwner := config
	wrongOwner.OwnerGeneration++
	if _, err := kernel.OpenDomainV1(ExecDomainKindBlockingIOV1, wrongOwner); err == nil {
		t.Fatal("caller-selected Blocking I/O root generation accepted")
	}
	wrongDigest := config
	wrongDigest.ContractDigest[0] ^= 1
	if _, err := kernel.OpenDomainV1(ExecDomainKindBlockingIOV1, wrongDigest); err == nil {
		t.Fatal("wrong Blocking I/O contract digest accepted")
	}
	if _, err := kernel.OpenDomainV1(ExecDomainKindActorV1, config); err == nil {
		t.Fatal("Blocking I/O config reused as Actor domain")
	}

	handle, err := kernel.OpenDomainV1(ExecDomainKindBlockingIOV1, config)
	if err != nil {
		t.Fatalf("OpenDomainV1: %v", err)
	}
	if handle != EncodeKernelHandleV1(1, 1) {
		t.Fatalf("domain handle = %#x", handle)
	}
	if _, err := kernel.OpenDomainV1(ExecDomainKindBlockingIOV1, config); err == nil {
		t.Fatal("second Blocking I/O domain accepted")
	}
	if err := kernel.AcquireDomainWorkV1(handle); err != nil {
		t.Fatalf("AcquireDomainWorkV1: %v", err)
	}
	if err := kernel.CloseDomainV1(handle); err == nil {
		t.Fatal("domain closed with live work")
	}
	if err := kernel.ReleaseDomainWorkV1(handle); err != nil {
		t.Fatalf("ReleaseDomainWorkV1: %v", err)
	}
	if err := kernel.CloseDomainV1(handle); err != nil {
		t.Fatalf("CloseDomainV1: %v", err)
	}
	if err := kernel.AcquireDomainWorkV1(handle); err == nil {
		t.Fatal("closed domain handle acquired work")
	}
	if err := kernel.CloseDomainV1(handle); err == nil {
		t.Fatal("domain closed twice")
	}
}

func TestExecutionKernelV1ShutdownRejectsLiveDomainAndOwnsZeroLiveClose(t *testing.T) {
	kernel, err := NewExecutionKernelV1(DefaultExecConfigV1(1, ExecDomainBlockingIOV1))
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.InitializeV1(); err != nil {
		t.Fatal(err)
	}
	handle, err := kernel.OpenDomainV1(
		ExecDomainKindBlockingIOV1,
		DefaultBlockingExecDomainConfigV1(BlockingIORootGenerationV1),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.AcquireDomainWorkV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := kernel.ShutdownV1(); err == nil {
		t.Fatal("Kernel shutdown accepted live domain work")
	}
	if err := kernel.ReleaseDomainWorkV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := kernel.ShutdownV1(); err != nil {
		t.Fatalf("zero-live owned domain shutdown: %v", err)
	}
	if err := kernel.CloseDomainV1(handle); err == nil {
		t.Fatal("shutdown-owned domain close remained externally open")
	}
}

func TestExecutionKernelV1DeadlineHeapInsertUpdateRemove(t *testing.T) {
	service := NewKernelDeadlineServiceModelV1()
	for owner, deadline := range []uint64{30, 10, 20} {
		if err := service.BindOwnerV1(uint32(owner), uint64(owner+1)); err != nil {
			t.Fatalf("BindOwnerV1(%d): %v", owner, err)
		}
		if err := service.PublishDeadlineV1(uint32(owner), uint64(owner+1), deadline); err != nil {
			t.Fatalf("PublishDeadlineV1(%d): %v", owner, err)
		}
	}
	if applied, err := service.ApplyDirtyV1(64); err != nil || applied != 3 {
		t.Fatalf("ApplyDirtyV1 = %d, %v", applied, err)
	}
	owner, deadline, ok := service.MinimumV1()
	if !ok || owner != 1 || deadline != 10 {
		t.Fatalf("minimum = %d %d %v", owner, deadline, ok)
	}
	if err := service.PublishDeadlineV1(0, 1, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplyDirtyV1(64); err != nil {
		t.Fatal(err)
	}
	owner, deadline, ok = service.MinimumV1()
	if !ok || owner != 0 || deadline != 5 {
		t.Fatalf("updated minimum = %d %d %v", owner, deadline, ok)
	}
	if err := service.DisarmDeadlineV1(0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ApplyDirtyV1(64); err != nil {
		t.Fatal(err)
	}
	owner, deadline, ok = service.MinimumV1()
	if !ok || owner != 1 || deadline != 10 {
		t.Fatalf("minimum after removal = %d %d %v", owner, deadline, ok)
	}
	if err := service.UnbindOwnerV1(0, 1); err != nil {
		t.Fatalf("UnbindOwnerV1: %v", err)
	}
	if err := service.PublishDeadlineV1(0, 1, 6); err == nil {
		t.Fatal("deadline published through stale unbound owner")
	}
}

func mustTicketControlV1(
	kind TicketKindV1,
	state interface{ ticketStateV1() uint16 },
	generation uint32,
) uint64 {
	word, ok := PackKernelTicketControlV1(kind, state, generation)
	if !ok {
		panic("invalid test ticket control")
	}
	return word
}
