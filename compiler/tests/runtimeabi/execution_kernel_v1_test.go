package runtimeabi_test

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelTicketPackedControlLifecycleAndGeneration(t *testing.T) {
	ticket, err := runtimeabi.NewKernelTicketV1(runtimeabi.ActivationTicketCapacityV1)
	if err != nil {
		t.Fatalf("NewKernelTicketV1: %v", err)
	}
	var header runtimeabi.ExecJobHeaderV1
	header.ABIVersion = 1
	header.HeaderBytes = runtimeabi.ExecJobHeaderBytesV1
	header.DomainHandle = runtimeabi.EncodeKernelHandleV1(1, 1)
	header.DescriptorGeneration = 1
	header.LaneCount = 1
	header.EntryID = 1
	header.DescriptorContractDigest[0] = 1
	handle, err := ticket.PrepareBatchV1(header, 1)
	if err != nil {
		t.Fatalf("PrepareBatchV1: %v", err)
	}
	if err := ticket.SubmitBatchV1(handle); err != nil {
		t.Fatalf("SubmitBatchV1: %v", err)
	}
	if err := ticket.ClaimBatchV1(handle); err != nil {
		t.Fatalf("ClaimBatchV1: %v", err)
	}
	result := runtimeabi.ExecResultV1{
		ABIVersion:           1,
		StructBytes:          runtimeabi.ExecResultBytesV1,
		FirstErrorLane:       ^uint32(0),
		CompletedLanes:       1,
		SubmittedLanes:       1,
		TicketHandle:         handle,
		DescriptorGeneration: 1,
	}
	if err := ticket.CompleteBatchV1(handle, result); err != nil {
		t.Fatalf("CompleteBatchV1: %v", err)
	}
	if _, err := ticket.ConsumeBatchResultV1(handle); err != nil {
		t.Fatalf("ConsumeBatchResultV1: %v", err)
	}
	if err := ticket.SubmitBatchV1(handle); err == nil {
		t.Fatal("stale generation accepted")
	}
}

func TestKernelTicketCancelIsGenerationBoundAndSinglePublication(t *testing.T) {
	ticket, err := runtimeabi.NewKernelTicketV1(runtimeabi.ActivationTicketCapacityV1 + 1)
	if err != nil {
		t.Fatal(err)
	}
	header := runtimeabi.ExecJobHeaderV1{
		ABIVersion: 1, HeaderBytes: runtimeabi.ExecJobHeaderBytesV1,
		DomainHandle: runtimeabi.EncodeKernelHandleV1(1, 1), DescriptorGeneration: 2,
		EntryID: 1, LaneCount: 2, DescriptorContractDigest: [32]byte{1},
	}
	handle, err := ticket.PrepareBatchV1(header, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := ticket.SubmitBatchV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := ticket.CancelBatchV1(handle, runtimeabi.CancelReasonUserV1); err != nil {
		t.Fatal(err)
	}
	if err := ticket.CancelBatchV1(handle, runtimeabi.CancelReasonUserV1); err == nil {
		t.Fatal("duplicate batch cancellation accepted")
	}
	result, err := ticket.ConsumeBatchResultV1(handle)
	if err != nil {
		t.Fatal(err)
	}
	if runtimeabi.ExecStatusV1(result.Status) != runtimeabi.ExecStatusCanceledV1 ||
		result.CanceledLanes != 2 || result.SubmittedLanes != 2 {
		t.Fatalf("canceled result = %#v", result)
	}
	if err := ticket.SubmitBatchV1(handle); err == nil {
		t.Fatal("stale canceled handle accepted")
	}
}

func TestKernelLostWakeupRecheckAndBoundedBroadcast(t *testing.T) {
	var wake runtimeabi.RuntimeWakeStateV1
	workers := []*runtimeabi.WorkerLocalV1{
		runtimeabi.NewWorkerLocalV1(1),
		runtimeabi.NewWorkerLocalV1(2),
	}
	runnable := []*runtimeabi.WorkerRunnableStateV1{{}, {}}
	for slot, worker := range workers {
		parked, err := runtimeabi.TryPublishWorkerParkingV1(
			&wake,
			worker,
			uint32(slot),
			runnable[slot],
		)
		if err != nil || !parked {
			t.Fatalf("park worker %d = %v, %v", slot, parked, err)
		}
	}
	for _, state := range runnable {
		state.ShutdownWork.Store(true)
	}
	woken := runtimeabi.PublishWorkerRunnableV1(&wake, workers, 0b11)
	if woken != 2 || wake.ParkingMask.Load() != 0 {
		t.Fatalf("woken=%d mask=%#x", woken, wake.ParkingMask.Load())
	}
	for slot, worker := range workers {
		if runtimeabi.WorkerCanSleepV1(&wake, worker, uint32(slot), runnable[slot]) {
			t.Fatalf("worker %d slept across the live runnable recheck", slot)
		}
	}
}

func TestKernelP1LifecycleRejectsSecondPoolAndCloneAfterReady(t *testing.T) {
	kernel, err := runtimeabi.NewExecutionKernelV1(runtimeabi.DefaultExecConfigV1(1, 0))
	if err != nil {
		t.Fatalf("NewExecutionKernelV1: %v", err)
	}
	if err := kernel.InitializeV1(); err != nil {
		t.Fatalf("InitializeV1: %v", err)
	}
	if got := kernel.TopologyV1(); got.CPUWorkers != 1 || got.Reactors != 1 || got.LiveThreads != 2 {
		t.Fatalf("P=1 topology = %#v", got)
	}
	if err := kernel.CreateSecondPoolV1(); err == nil {
		t.Fatal("second pool accepted")
	}
	if err := kernel.CreateSecondReactorV1(); err == nil {
		t.Fatal("second reactor accepted")
	}
	if err := kernel.CreateSecondDeadlineServiceV1(); err == nil {
		t.Fatal("second deadline service accepted")
	}
	if service, err := kernel.DeadlineServiceV1(); err != nil || service == nil {
		t.Fatalf("singleton deadline service = %p, %v", service, err)
	}
	if err := kernel.CloneAfterReadyV1(); err == nil {
		t.Fatal("clone after READY accepted")
	}
	if err := kernel.ShutdownV1(); err != nil {
		t.Fatalf("ShutdownV1: %v", err)
	}
}

func TestKernelP1LifecycleDoesNotStartSurfaceOrActorDomains(t *testing.T) {
	for _, domain := range []runtimeabi.ExecDomainFlagV1{
		runtimeabi.ExecDomainSurfaceV1,
		runtimeabi.ExecDomainActorV1,
	} {
		if _, err := runtimeabi.NewExecutionKernelV1(runtimeabi.DefaultExecConfigV1(1, domain)); err == nil {
			t.Fatalf("V1-041 started domain flag %#x", domain)
		}
	}
}

func TestKernelP1BlockingDomainUsesAuthenticatedRootAndZeroLiveClose(t *testing.T) {
	kernel, err := runtimeabi.NewExecutionKernelV1(
		runtimeabi.DefaultExecConfigV1(1, runtimeabi.ExecDomainBlockingIOV1),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.InitializeV1(); err != nil {
		t.Fatal(err)
	}
	config := runtimeabi.DefaultBlockingExecDomainConfigV1(
		runtimeabi.BlockingIORootGenerationV1,
	)
	handle, err := kernel.OpenDomainV1(runtimeabi.ExecDomainKindBlockingIOV1, config)
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.AcquireDomainWorkV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := kernel.CloseDomainV1(handle); err == nil {
		t.Fatal("live Blocking I/O domain closed")
	}
	if err := kernel.ReleaseDomainWorkV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := kernel.CloseDomainV1(handle); err != nil {
		t.Fatal(err)
	}
	if err := kernel.ShutdownV1(); err != nil {
		t.Fatal(err)
	}
}
