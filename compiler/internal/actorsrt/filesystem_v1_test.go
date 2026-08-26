package actorsrt

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

const filesystemTestOwnerGenerationV1 = structuredTestOwnerGenerationV1

func TestFilesystemV1TopologyAndSourceRequestCloseRawFDAuthority(t *testing.T) {
	_, filesystem, _ := newFilesystemRuntimeForTestV1(t)
	snapshot := filesystem.SnapshotV1()
	if snapshot.WorkerCount != runtimeabi.MaximumBlockingWorkersV1 ||
		snapshot.DescriptorCapacity != runtimeabi.BlockingQueueCapacityV1 ||
		snapshot.CapabilityCapacity != runtimeabi.FdCapabilityCapacityV1 ||
		snapshot.QuiescenceTimeoutNS != FilesystemQuiescenceTimeoutNSV1 {
		t.Fatalf("filesystem topology = %+v", snapshot)
	}
	for _, worker := range snapshot.Workers {
		if !worker.Persistent || worker.FSBase != 0 || worker.R15 != 0 ||
			worker.WorkerBinding != 0 || worker.MemrtAttached {
			t.Fatalf("auxiliary worker has execution authority: %+v", worker)
		}
	}
	if err := ValidateFilesystemTopologyV1(5, runtimeabi.BlockingQueueCapacityV1); err == nil {
		t.Fatal("fifth blocking worker accepted")
	}
	if err := ValidateFilesystemTopologyV1(
		runtimeabi.MaximumBlockingWorkersV1,
		runtimeabi.BlockingQueueCapacityV1+1,
	); err == nil {
		t.Fatal("257th blocking descriptor accepted")
	}

	requestType := reflect.TypeOf(FilesystemRequestV1{})
	for index := 0; index < requestType.NumField(); index++ {
		name := strings.ToLower(requestType.Field(index).Name)
		if name == "fd" || name == "dirfd" || strings.Contains(name, "rawfd") {
			t.Fatalf("source request exposes raw fd field %q", requestType.Field(index).Name)
		}
	}
}

func TestFilesystemV1OpenPreadAndCloseLifecycle(t *testing.T) {
	_, filesystem, root := newFilesystemRuntimeForTestV1(t)
	domain := runtimeabi.EncodeKernelHandleV1(3, 2)
	directory := bindFilesystemCapabilityForTestV1(
		t,
		filesystem,
		8,
		17,
		runtimeabi.FdCapabilityClassDirectoryV1,
		runtimeabi.FdCapabilityAccessReadV1,
		2,
		domain,
		"directory",
	)
	output, err := filesystem.ReserveOutputCapabilityV1(9, 11)
	if err != nil {
		t.Fatal(err)
	}
	path := []byte("assets/config.tetra")
	opened, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope:                   root,
		OwnerGeneration:         filesystemTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		OperationKind:           runtimeabi.BlockingOperationOpenat2V1,
		DomainHandle:            domain,
		ActorSlotPtr:            0x7000,
		ActorGeneration:         5,
		DirectoryCapability:     directory,
		FileCapability:          output,
		Path:                    path,
		Access:                  runtimeabi.FdCapabilityAccessReadV1,
		ResultPtr:               0x4000,
		OperationCookie:         19,
	})
	if err != nil {
		t.Fatal(err)
	}
	claimed := claimFilesystemOperationForTestV1(t, filesystem, 1)
	if claimed != opened {
		t.Fatalf("claimed OPENAT2 = %+v, want %+v", claimed, opened)
	}
	model := filesystem.descriptors[opened.DescriptorSlot]
	if model.Descriptor.DirFD != 17 || model.Descriptor.FD != -1 ||
		model.Descriptor.InputDigest != sha256.Sum256(path) {
		t.Fatalf(
			"OPENAT2 authority = dirfd %d fd %d digest %x",
			model.Descriptor.DirFD,
			model.Descriptor.FD,
			model.Descriptor.InputDigest,
		)
	}
	if err := filesystem.CompleteClaimedV1(opened, 1, runtimeabi.KernelBlockingSyscallResultV1{
		Status:           runtimeabi.ExecStatusOKV1,
		ResultValue:      int64(output),
		OpenedRawFD:      55,
		OpenedRawFDValid: true,
	}); err != nil {
		t.Fatal(err)
	}
	openResult, err := filesystem.ConsumeV1(opened, filesystemTestOwnerGenerationV1)
	if err != nil || openResult.Completion.ResultValue != int64(output) ||
		openResult.Completion.OperationCookie != 19 {
		t.Fatalf("OPENAT2 result = %+v, %v", openResult, err)
	}

	pread, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope:                   root,
		OwnerGeneration:         filesystemTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		OperationKind:           runtimeabi.BlockingOperationPreadV1,
		DomainHandle:            domain,
		ActorSlotPtr:            0x7000,
		ActorGeneration:         5,
		FileCapability:          output,
		FileOffset:              7,
		BufferPtr:               0x8000,
		BufferBytes:             64,
		RequestedBytes:          64,
		ResultPtr:               0x4080,
		OperationCookie:         20,
	})
	if err != nil {
		t.Fatal(err)
	}
	claimFilesystemOperationForTestV1(t, filesystem, 2)
	readBytes := []byte("partial")
	if err := filesystem.CompleteClaimedV1(pread, 2, runtimeabi.KernelBlockingSyscallResultV1{
		Status:         runtimeabi.ExecStatusOKV1,
		CompletedBytes: uint64(len(readBytes)),
		ResultBytes:    readBytes,
	}); err != nil {
		t.Fatal(err)
	}
	preadResult, err := filesystem.ConsumeV1(pread, filesystemTestOwnerGenerationV1)
	if err != nil || preadResult.Completion.CompletedBytes != uint64(len(readBytes)) ||
		preadResult.Completion.ResultDigest != sha256.Sum256(readBytes) ||
		preadResult.Completion.Flags&uint32(runtimeabi.BlockingCompletionPartialResultV1) == 0 {
		t.Fatalf("PREAD result = %+v, %v", preadResult, err)
	}
	capability := filesystem.capabilities[9]
	if state, refs, _, ok := runtimeabi.UnpackFdCapabilityControlV1(
		capability.Record.Control.Load(),
	); !ok || state != runtimeabi.FdCapabilityOpenV1 || refs != 0 {
		t.Fatalf("PREAD retained capability ref: state=%d refs=%d valid=%v", state, refs, ok)
	}

	closed, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope:                   root,
		OwnerGeneration:         filesystemTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		OperationKind:           runtimeabi.BlockingOperationCloseV1,
		DomainHandle:            domain,
		ActorSlotPtr:            0x7000,
		ActorGeneration:         5,
		FileCapability:          output,
		ResultPtr:               0x4100,
		OperationCookie:         21,
	})
	if err != nil {
		t.Fatal(err)
	}
	claimFilesystemOperationForTestV1(t, filesystem, 3)
	if err := filesystem.CompleteClaimedV1(closed, 3, runtimeabi.KernelBlockingSyscallResultV1{
		Status:        runtimeabi.ExecStatusOSErrorV1,
		PositiveErrno: 4,
	}); err != nil {
		t.Fatal(err)
	}
	closeResult, err := filesystem.ConsumeV1(closed, filesystemTestOwnerGenerationV1)
	if err != nil || closeResult.Completion.PositiveErrno != 4 {
		t.Fatalf("CLOSE result = %+v, %v", closeResult, err)
	}
	if _, err := filesystem.CapabilityV1(output); !errors.Is(err, ErrFilesystemStaleV1) {
		t.Fatalf("revoked capability remained addressable: %v", err)
	}
	recycled, err := filesystem.AcquireRecycledOutputCapabilityV1(9)
	if err != nil || recycled == output {
		t.Fatalf("recycled output capability = %#x, %v", recycled, err)
	}
	oldGeneration, oldSlot, _ := runtimeabi.DecodeKernelHandleV1(output)
	newGeneration, newSlot, _ := runtimeabi.DecodeKernelHandleV1(recycled)
	if newSlot != oldSlot || newGeneration != oldGeneration+1 {
		t.Fatalf(
			"recycled output identity = generation %d slot %d, want %d slot %d",
			newGeneration,
			newSlot,
			oldGeneration+1,
			oldSlot,
		)
	}
}

func TestFilesystemV1RejectsPathAndCapabilitySubstitutionBeforeScopeMutation(t *testing.T) {
	scopes, filesystem, root := newFilesystemRuntimeForTestV1(t)
	domain := runtimeabi.EncodeKernelHandleV1(4, 2)
	directory := bindFilesystemCapabilityForTestV1(
		t,
		filesystem,
		1,
		31,
		runtimeabi.FdCapabilityClassDirectoryV1,
		runtimeabi.FdCapabilityAccessReadV1,
		7,
		domain,
		"root",
	)
	output, err := filesystem.ReserveOutputCapabilityV1(2, 9)
	if err != nil {
		t.Fatal(err)
	}
	before, err := scopes.ScopeSnapshotV1(root, filesystemTestOwnerGenerationV1)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range [][]byte{{}, []byte("/absolute"), {'a', 0, 'b'}, []byte("a/../b")} {
		_, err := filesystem.SubmitV1(FilesystemRequestV1{
			Scope:                   root,
			OwnerGeneration:         filesystemTestOwnerGenerationV1,
			ExpectedCompletionEpoch: 0,
			OperationKind:           runtimeabi.BlockingOperationOpenat2V1,
			DomainHandle:            domain,
			ActorSlotPtr:            0x7000,
			ActorGeneration:         5,
			DirectoryCapability:     directory,
			FileCapability:          output,
			Path:                    path,
			Access:                  runtimeabi.FdCapabilityAccessReadV1,
			ResultPtr:               0x4000,
			OperationCookie:         30,
		})
		if err == nil {
			t.Fatalf("invalid path %q accepted", path)
		}
	}
	wrongGeneration := runtimeabi.EncodeKernelHandleV1(6, 2)
	_, err = filesystem.SubmitV1(FilesystemRequestV1{
		Scope:                   root,
		OwnerGeneration:         filesystemTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		OperationKind:           runtimeabi.BlockingOperationOpenat2V1,
		DomainHandle:            domain,
		ActorSlotPtr:            0x7000,
		ActorGeneration:         5,
		DirectoryCapability:     wrongGeneration,
		FileCapability:          output,
		Path:                    []byte("ok"),
		Access:                  runtimeabi.FdCapabilityAccessReadV1,
		ResultPtr:               0x4000,
		OperationCookie:         31,
	})
	if !errors.Is(err, ErrFilesystemStaleV1) {
		t.Fatalf("stale capability generation = %v", err)
	}
	after, err := scopes.ScopeSnapshotV1(root, filesystemTestOwnerGenerationV1)
	if err != nil || before.AdmissionCount != after.AdmissionCount ||
		scopes.scopeRows[0][0].InflightScopeIOCount != 0 ||
		filesystem.SnapshotV1().ActiveDescriptors != 0 {
		t.Fatalf("rejected authority mutated scope: before=%+v after=%+v err=%v", before, after, err)
	}
}

func TestFilesystemV1PwriteAndFstatBindExactBytes(t *testing.T) {
	_, filesystem, root := newFilesystemRuntimeForTestV1(t)
	domain := runtimeabi.EncodeKernelHandleV1(9, 2)
	file := bindFilesystemCapabilityForTestV1(
		t,
		filesystem,
		4,
		71,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessWriteV1,
		5,
		domain,
		"write-file",
	)
	input := []byte("authenticated-write")
	pwrite, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
		OperationKind: runtimeabi.BlockingOperationPwriteV1,
		DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
		FileCapability: file, FileOffset: 11, BufferPtr: 0x8000,
		BufferBytes: uint64(len(input)), RequestedBytes: uint64(len(input)),
		ResultPtr: 0x4000, OperationCookie: 35, Input: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	claimFilesystemOperationForTestV1(t, filesystem, 1)
	if err := filesystem.CompleteClaimedV1(pwrite, 1, runtimeabi.KernelBlockingSyscallResultV1{
		Status: runtimeabi.ExecStatusOKV1, CompletedBytes: 3,
	}); err != nil {
		t.Fatal(err)
	}
	pwriteResult, err := filesystem.ConsumeV1(pwrite, filesystemTestOwnerGenerationV1)
	if err != nil || pwriteResult.Completion.ResultDigest != sha256.Sum256(input[:3]) ||
		pwriteResult.Completion.Flags&uint32(runtimeabi.BlockingCompletionPartialResultV1) == 0 {
		t.Fatalf("PWRITE result = %+v, %v", pwriteResult, err)
	}

	fstat, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
		OperationKind: runtimeabi.BlockingOperationFstatV1,
		DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
		FileCapability: file, BufferPtr: 0x9000, BufferBytes: 64, RequestedBytes: 64,
		ResultPtr: 0x4080, OperationCookie: 36,
	})
	if err != nil {
		t.Fatal(err)
	}
	claimFilesystemOperationForTestV1(t, filesystem, 2)
	stat := make([]byte, 64)
	binary.LittleEndian.PutUint64(stat[0:8], 1234)
	binary.LittleEndian.PutUint32(stat[32:36], 999_999_999)
	if err := filesystem.CompleteClaimedV1(fstat, 2, runtimeabi.KernelBlockingSyscallResultV1{
		Status: runtimeabi.ExecStatusOKV1, CompletedBytes: 64,
		ResultValue: 1234, ResultBytes: stat,
	}); err != nil {
		t.Fatal(err)
	}
	fstatResult, err := filesystem.ConsumeV1(fstat, filesystemTestOwnerGenerationV1)
	if err != nil || fstatResult.Completion.ResultValue != 1234 ||
		fstatResult.Completion.ResultDigest != sha256.Sum256(stat) {
		t.Fatalf("FSTAT result = %+v, %v", fstatResult, err)
	}
}

func TestFilesystemV1CancellationCloseRaceAndSingleCompletion(t *testing.T) {
	_, filesystem, root := newFilesystemRuntimeForTestV1(t)
	domain := runtimeabi.EncodeKernelHandleV1(5, 2)
	file := bindFilesystemCapabilityForTestV1(
		t,
		filesystem,
		5,
		41,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessReadWriteV1,
		7,
		domain,
		"file",
	)
	pread, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
		OperationKind: runtimeabi.BlockingOperationPreadV1,
		DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
		FileCapability: file, BufferPtr: 0x8000, BufferBytes: 64, RequestedBytes: 64,
		ResultPtr: 0x4000, OperationCookie: 40,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = filesystem.SubmitV1(FilesystemRequestV1{
		Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
		OperationKind: runtimeabi.BlockingOperationCloseV1,
		DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
		FileCapability: file, ResultPtr: 0x4080, OperationCookie: 41,
	})
	if err == nil {
		t.Fatal("CLOSE raced a retained non-CLOSE reference")
	}
	if err := filesystem.CancelV1(pread, runtimeabi.CancelReasonUserV1); err != nil {
		t.Fatal(err)
	}
	if err := filesystem.CancelV1(pread, runtimeabi.CancelReasonUserV1); err == nil {
		t.Fatal("duplicate pre-run cancellation accepted")
	}
	if _, err := filesystem.ConsumeV1(pread, filesystemTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}

	fsync, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
		OperationKind: runtimeabi.BlockingOperationFsyncV1,
		DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
		FileCapability: file, ResultPtr: 0x4100, OperationCookie: 42,
	})
	if err != nil {
		t.Fatal(err)
	}
	claimFilesystemOperationForTestV1(t, filesystem, 4)
	if err := filesystem.CancelV1(fsync, runtimeabi.CancelReasonUserV1); err != nil {
		t.Fatal(err)
	}
	if err := filesystem.CompleteClaimedV1(fsync, 4, runtimeabi.KernelBlockingSyscallResultV1{
		Status: runtimeabi.ExecStatusOKV1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := filesystem.CompleteClaimedV1(fsync, 4, runtimeabi.KernelBlockingSyscallResultV1{
		Status: runtimeabi.ExecStatusOKV1,
	}); err == nil {
		t.Fatal("duplicate auxiliary completion accepted")
	}
	result, err := filesystem.ConsumeV1(fsync, filesystemTestOwnerGenerationV1)
	if err != nil || result.Completion.Flags&uint32(
		runtimeabi.BlockingCompletionCancellationObservedV1,
	) == 0 {
		t.Fatalf("cancel-after-claim result = %+v, %v", result, err)
	}
}

func TestFilesystemV1PinnedLeaseOwnerAndChildCreditRollback(t *testing.T) {
	_, filesystem, root := newFilesystemRuntimeForTestV1(t)
	domain := runtimeabi.EncodeKernelHandleV1(6, 2)
	file := bindFilesystemCapabilityForTestV1(
		t,
		filesystem,
		6,
		51,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessReadV1,
		3,
		domain,
		"large-file",
	)
	var operations []FilesystemOperationV1
	for index := uint64(0); index < 4; index++ {
		operation, err := filesystem.SubmitV1(FilesystemRequestV1{
			Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
			OperationKind: runtimeabi.BlockingOperationPreadV1,
			DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
			FileCapability: file, FileOffset: index * FilesystemWholeFileLimitBytesV1,
			BufferPtr:      0x8000 + index*0x1000,
			BufferBytes:    FilesystemWholeFileLimitBytesV1,
			RequestedBytes: FilesystemWholeFileLimitBytesV1,
			ResultPtr:      0x4000 + index*0x80, OperationCookie: 50 + index,
		})
		if err != nil {
			t.Fatalf("capacity fill %d = %v", index, err)
		}
		operations = append(operations, operation)
	}
	before := filesystem.SnapshotV1()
	_, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
		OperationKind: runtimeabi.BlockingOperationPreadV1,
		DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
		FileCapability: file, BufferPtr: 0xc000, BufferBytes: 1, RequestedBytes: 1,
		ResultPtr: 0x4200, OperationCookie: 60,
	})
	if !errors.Is(err, ErrFilesystemResourceExhaustedV1) {
		t.Fatalf("child credit overflow = %v", err)
	}
	after := filesystem.SnapshotV1()
	if before.ParentPinnedBytes != after.ParentPinnedBytes ||
		before.ChildPinnedBytes != after.ChildPinnedBytes ||
		after.ParentPinnedBytes != FilesystemPendingIOLimitBytesV1 {
		t.Fatalf("parent rollback after child failure = before %+v after %+v", before, after)
	}

	first := operations[0]
	stale := first
	stale.PinLeaseHandle = runtimeabi.EncodeKernelHandleV1(99, first.DescriptorSlot+1)
	if _, err := filesystem.ConsumeV1(stale, filesystemTestOwnerGenerationV1); !errors.Is(
		err,
		ErrFilesystemStaleV1,
	) {
		t.Fatalf("stale pin lease = %v", err)
	}
	if _, err := filesystem.ConsumeV1(first, filesystemTestOwnerGenerationV1+1); err == nil {
		t.Fatal("wrong initiator generation consumed completion")
	}
}

func TestFilesystemV1ShutdownTimeoutIsFailStopAndDoesNotReleasePins(t *testing.T) {
	_, filesystem, root := newFilesystemRuntimeForTestV1(t)
	domain := runtimeabi.EncodeKernelHandleV1(7, 2)
	file := bindFilesystemCapabilityForTestV1(
		t,
		filesystem,
		7,
		61,
		runtimeabi.FdCapabilityClassRegularV1,
		runtimeabi.FdCapabilityAccessWriteV1,
		4,
		domain,
		"shutdown-file",
	)
	operation, err := filesystem.SubmitV1(FilesystemRequestV1{
		Scope: root, OwnerGeneration: filesystemTestOwnerGenerationV1,
		OperationKind: runtimeabi.BlockingOperationFsyncV1,
		DomainHandle:  domain, ActorSlotPtr: 0x7000, ActorGeneration: 5,
		FileCapability: file, ResultPtr: 0x4000, OperationCookie: 70,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := filesystem.BeginShutdownV1(100); err != nil {
		t.Fatal(err)
	}
	if err := filesystem.QuiesceV1(100 + FilesystemQuiescenceTimeoutNSV1 - 1); !errors.Is(
		err,
		ErrFilesystemBusyV1,
	) {
		t.Fatalf("early quiescence = %v", err)
	}
	before := filesystem.SnapshotV1()
	if err := filesystem.QuiesceV1(100 + FilesystemQuiescenceTimeoutNSV1); !errors.Is(
		err,
		ErrFilesystemFailStopV1,
	) {
		t.Fatalf("timeout quiescence = %v", err)
	}
	after := filesystem.SnapshotV1()
	if !after.FailStop || before.ParentPinnedBytes != after.ParentPinnedBytes ||
		before.ActiveDescriptors != after.ActiveDescriptors {
		t.Fatalf("fail-stop released live authority: before %+v after %+v", before, after)
	}
	if err := filesystem.CancelV1(operation, runtimeabi.CancelReasonShutdownV1); !errors.Is(
		err,
		ErrFilesystemFailStopV1,
	) {
		t.Fatalf("post-timeout cancellation changed authority: %v", err)
	}
}

func newFilesystemRuntimeForTestV1(
	t *testing.T,
) (*StructuredConcurrencyRuntimeV1, *FilesystemRuntimeV1, ScopeRefV1) {
	t.Helper()
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	filesystem, err := NewFilesystemRuntimeV1(kernel)
	if err != nil {
		t.Fatal(err)
	}
	return scopes, filesystem, root
}

func bindFilesystemCapabilityForTestV1(
	t *testing.T,
	filesystem *FilesystemRuntimeV1,
	slot uint32,
	rawFD int32,
	class runtimeabi.FdCapabilityClassV1,
	access runtimeabi.FdCapabilityAccessV1,
	generation uint32,
	domain uint64,
	identity string,
) uint64 {
	t.Helper()
	handle, err := filesystem.BindBootstrapCapabilityV1(FilesystemBootstrapCapabilityV1{
		Slot: slot, RawFD: rawFD, Class: class, Access: access, Generation: generation,
		OwnerDomainHandle: domain, IdentityDigest: sha256.Sum256([]byte(identity)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return handle
}

func claimFilesystemOperationForTestV1(
	t *testing.T,
	filesystem *FilesystemRuntimeV1,
	worker uint32,
) FilesystemOperationV1 {
	t.Helper()
	operation, err := filesystem.ClaimNextV1(worker)
	if err != nil {
		t.Fatal(err)
	}
	return operation
}
