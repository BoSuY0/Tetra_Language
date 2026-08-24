package execkernel

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const workerBindingOffsetV1 = runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1

const (
	executionKernelCapabilitiesOffsetV1      = ExecutionKernelNoteBytesV1
	executionKernelCloneManifestOffsetV1     = executionKernelCapabilitiesOffsetV1 + runtimeabi.ExecCapabilitiesBytesV1
	executionKernelRuntimeHeaderBytesV1      = runtimeabi.KernelRuntimeGlobalHeaderBytesV1
	executionKernelReactorArenaBytesV1       = runtimeabi.KernelRuntimeGlobalReactorArenaBytesV1
	executionKernelBlockingArenaBytesV1      = runtimeabi.KernelRuntimeGlobalBlockingArenaBytesV1
	executionKernelReactorArenaOffsetV1      = executionKernelRuntimeHeaderBytesV1
	executionKernelReactorCompletionOffsetV1 = executionKernelReactorArenaOffsetV1 +
		runtimeabi.ReactorCapacityV1*runtimeabi.KernelReactorDescriptorBytesV1
	executionKernelBlockingArenaOffsetV1      = executionKernelReactorArenaOffsetV1 + executionKernelReactorArenaBytesV1
	executionKernelBlockingCompletionOffsetV1 = executionKernelBlockingArenaOffsetV1 +
		runtimeabi.BlockingQueueCapacityV1*runtimeabi.KernelBlockingDescriptorBytesV1
	executionKernelWorkerBindingArenaOffsetV1 = workerBindingOffsetV1
	executionKernelWorkerLocalArenaOffsetV1   = runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1
	executionKernelMutableBytesV1             = runtimeabi.KernelRuntimeGlobalBytesV1
	executionKernelStateOffsetV1              = 0
	executionKernelEnabledFlagsOffsetV1       = 4
	executionKernelCPUCapOffsetV1             = 8
	executionKernelDomainControlOffsetV1      = 16
	executionKernelDomainOwnerOffsetV1        = 24
	executionKernelDomainLiveOffsetV1         = 32
	executionKernelReactorCursorOffsetV1      = 40
	executionKernelBlockingCursorOffsetV1     = 44
	executionKernelRuntimeGlobalSymbolV1      = "__tetra_kernel_runtime_global_v1"
)

type rawKernelSyscallV1 struct {
	Name       string
	Number     uint32
	ParamSlots int
}

type nativeDescriptorLayoutV1 struct {
	cursorOffset     uint32
	descriptorOffset uint32
	completionOffset uint32
	capacity         uint32
	descriptorBytes  uint32
	completionBytes  uint32
	cancelOffset     uint32
	publishedState   uint8
	canceledState    uint8
	completionFlagAt uint32
}

var (
	reactorDescriptorLayoutV1 = nativeDescriptorLayoutV1{
		cursorOffset:     executionKernelReactorCursorOffsetV1,
		descriptorOffset: executionKernelReactorArenaOffsetV1,
		completionOffset: executionKernelReactorCompletionOffsetV1,
		capacity:         runtimeabi.ReactorCapacityV1,
		descriptorBytes:  runtimeabi.KernelReactorDescriptorBytesV1,
		completionBytes:  runtimeabi.KernelReactorCompletionBytesV1,
		cancelOffset:     184,
		publishedState:   uint8(runtimeabi.ReactorDescriptorArmedV1),
		canceledState:    uint8(runtimeabi.ReactorDescriptorCanceledV1),
		completionFlagAt: 24,
	}
	blockingDescriptorLayoutV1 = nativeDescriptorLayoutV1{
		cursorOffset:     executionKernelBlockingCursorOffsetV1,
		descriptorOffset: executionKernelBlockingArenaOffsetV1,
		completionOffset: executionKernelBlockingCompletionOffsetV1,
		capacity:         runtimeabi.BlockingQueueCapacityV1,
		descriptorBytes:  runtimeabi.KernelBlockingDescriptorBytesV1,
		completionBytes:  runtimeabi.KernelBlockingCompletionBytesV1,
		cancelOffset:     216,
		publishedState:   uint8(runtimeabi.BlockingDescriptorQueuedV1),
		canceledState:    uint8(runtimeabi.BlockingDescriptorCanceledV1),
		completionFlagAt: 20,
	}
)

var rawKernelSyscallsV1 = []rawKernelSyscallV1{
	{"__tetra_kernel_internal_v1_read", 0, 3},
	{"__tetra_kernel_internal_v1_write", 1, 3},
	{"__tetra_kernel_internal_v1_close", 3, 1},
	{"__tetra_kernel_internal_v1_fstat", 5, 2},
	{"__tetra_kernel_internal_v1_mmap", 9, 6},
	{"__tetra_kernel_internal_v1_munmap", 11, 2},
	{"__tetra_kernel_internal_v1_pread64", 17, 4},
	{"__tetra_kernel_internal_v1_pwrite64", 18, 4},
	{"__tetra_kernel_internal_v1_sendmsg", 46, 3},
	{"__tetra_kernel_internal_v1_recvmsg", 47, 3},
	{"__tetra_kernel_internal_v1_socketpair", 53, 4},
	{"__tetra_kernel_internal_v1_setsockopt", 54, 5},
	{"__tetra_kernel_internal_v1_getsockopt", 55, 5},
	{"__tetra_kernel_internal_v1_fcntl", 72, 3},
	{"__tetra_kernel_internal_v1_fsync", 74, 1},
	{"__tetra_kernel_internal_v1_prctl", 157, 5},
	{"__tetra_kernel_internal_v1_arch_prctl", 158, 2},
	{"__tetra_kernel_internal_v1_futex", 202, 6},
	{"__tetra_kernel_internal_v1_clock_gettime", 228, 2},
	{"__tetra_kernel_internal_v1_exit_group", 231, 1},
	{"__tetra_kernel_internal_v1_epoll_wait", 232, 4},
	{"__tetra_kernel_internal_v1_epoll_ctl", 233, 4},
	{"__tetra_kernel_internal_v1_waitid", 247, 5},
	{"__tetra_kernel_internal_v1_timerfd_create", 283, 2},
	{"__tetra_kernel_internal_v1_timerfd_settime", 286, 4},
	{"__tetra_kernel_internal_v1_signalfd4", 289, 4},
	{"__tetra_kernel_internal_v1_eventfd2", 290, 2},
	{"__tetra_kernel_internal_v1_epoll_create1", 291, 1},
	{"__tetra_kernel_internal_v1_inotify_init1", 294, 1},
	{"__tetra_kernel_internal_v1_seccomp", 317, 3},
	{"__tetra_kernel_internal_v1_getrandom", 318, 3},
	{"__tetra_kernel_internal_v1_memfd_create", 319, 2},
	{"__tetra_kernel_internal_v1_execveat", 322, 5},
	{"__tetra_kernel_internal_v1_pidfd_send_signal", 424, 4},
	{"__tetra_kernel_internal_v1_pidfd_open", 434, 2},
	{"__tetra_kernel_internal_v1_clone3", 435, 2},
	{"__tetra_kernel_internal_v1_openat2", 437, 4},
	{"__tetra_kernel_internal_v1_map_shadow_stack", 453, 3},
}

type nativeCodeV1 struct {
	buf    []byte
	relocs []tobj.Reloc
}

type LinuxX64ChildTIDStateV1 uint8

const (
	LinuxX64ChildTIDPreparedV1 LinuxX64ChildTIDStateV1 = iota + 1
	LinuxX64ChildTIDRunningV1
	LinuxX64ChildTIDClearObservedV1
	LinuxX64ChildTIDStackReclaimedV1
	LinuxX64ChildTIDRetiredV1
)

// LinuxX64ChildTIDLifecycleV1 binds CHILD_SETTID/CHILD_CLEARTID observation to
// the exact clone generation and stack mapping. Reclamation is impossible
// until a generation-bound futex wait has observed the kernel-cleared word.
type LinuxX64ChildTIDLifecycleV1 struct {
	Control          atomic.Uint64
	ChildTIDAddress  uint64
	ParentTIDAddress uint64
	NormalStackBase  uint64
	NormalStackSize  uint64
	slot             uint32
	kernelTID        uint32
	mu               sync.Mutex
}

func packLinuxX64ChildTIDControlV1(
	state LinuxX64ChildTIDStateV1,
	generation uint32,
) (uint64, bool) {
	if state < LinuxX64ChildTIDPreparedV1 || state > LinuxX64ChildTIDRetiredV1 || generation == 0 {
		return 0, false
	}
	return uint64(generation)<<32 | uint64(state), true
}

func unpackLinuxX64ChildTIDControlV1(word uint64) (
	state LinuxX64ChildTIDStateV1,
	generation uint32,
	ok bool,
) {
	if word&0xffffff00 != 0 {
		return 0, 0, false
	}
	state = LinuxX64ChildTIDStateV1(word)
	generation = uint32(word >> 32)
	return state, generation,
		state >= LinuxX64ChildTIDPreparedV1 && state <= LinuxX64ChildTIDRetiredV1 && generation != 0
}

func NewLinuxX64ChildTIDLifecycleV1(
	slot uint32,
	generation uint32,
	clone LinuxX64CloneArgsV1,
	start runtimeabi.KernelThreadStartV1,
) (*LinuxX64ChildTIDLifecycleV1, error) {
	if slot >= runtimeabi.MaximumNewKernelClonesV1 || generation == 0 {
		return nil, fmt.Errorf("CLEARTID1001 clone slot or generation exceeds the fixed topology")
	}
	if err := ValidateLinuxX64CloneArgsV1(clone, start); err != nil {
		return nil, err
	}
	lifecycle := &LinuxX64ChildTIDLifecycleV1{
		ChildTIDAddress:  clone.ChildTID,
		ParentTIDAddress: clone.ParentTID,
		NormalStackBase:  clone.Stack,
		NormalStackSize:  clone.StackSize,
		slot:             slot,
	}
	control, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDPreparedV1, generation)
	lifecycle.Control.Store(control)
	return lifecycle, nil
}

func (lifecycle *LinuxX64ChildTIDLifecycleV1) HandleV1() uint64 {
	if lifecycle == nil {
		return 0
	}
	_, generation, ok := unpackLinuxX64ChildTIDControlV1(lifecycle.Control.Load())
	if !ok {
		return 0
	}
	return runtimeabi.EncodeKernelHandleV1(generation, lifecycle.slot+1)
}

func (lifecycle *LinuxX64ChildTIDLifecycleV1) ObserveCloneTIDV1(
	handle uint64,
	parentTIDWord uint32,
	childTIDWord uint32,
) error {
	if lifecycle == nil || parentTIDWord == 0 || parentTIDWord != childTIDWord {
		return fmt.Errorf("CLEARTID1002 clone TID publication mismatch")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	generation, err := lifecycle.validateHandleStateV1(handle, LinuxX64ChildTIDPreparedV1)
	if err != nil {
		return err
	}
	old, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDPreparedV1, generation)
	next, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDRunningV1, generation)
	lifecycle.kernelTID = childTIDWord
	if !lifecycle.Control.CompareAndSwap(old, next) {
		lifecycle.kernelTID = 0
		return fmt.Errorf("CLEARTID1003 PREPARED to RUNNING full-control CAS lost")
	}
	return nil
}

func (lifecycle *LinuxX64ChildTIDLifecycleV1) ObserveChildClearTIDFutexV1(
	handle uint64,
	childTIDAddress uint64,
	observedWord uint32,
	futexWaitCompleted bool,
) error {
	if lifecycle == nil || childTIDAddress != lifecycle.ChildTIDAddress || observedWord != 0 ||
		!futexWaitCompleted {
		return fmt.Errorf("CLEARTID1004 exact CHILD_CLEARTID futex observation is required")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	generation, err := lifecycle.validateHandleStateV1(handle, LinuxX64ChildTIDRunningV1)
	if err != nil {
		return err
	}
	if lifecycle.kernelTID == 0 {
		return fmt.Errorf("CLEARTID1005 cleared word has no bound child TID")
	}
	old, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDRunningV1, generation)
	next, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDClearObservedV1, generation)
	if !lifecycle.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("CLEARTID1006 RUNNING to CLEAR_OBSERVED full-control CAS lost")
	}
	return nil
}

func (lifecycle *LinuxX64ChildTIDLifecycleV1) ReclaimStackV1(
	handle uint64,
	stackBase uint64,
	stackSize uint64,
) error {
	if lifecycle == nil || stackBase != lifecycle.NormalStackBase ||
		stackSize != lifecycle.NormalStackSize {
		return fmt.Errorf("CLEARTID1007 stack mapping substitution")
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	generation, err := lifecycle.validateHandleStateV1(handle, LinuxX64ChildTIDClearObservedV1)
	if err != nil {
		return err
	}
	old, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDClearObservedV1, generation)
	next, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDStackReclaimedV1, generation)
	if !lifecycle.Control.CompareAndSwap(old, next) {
		return fmt.Errorf("CLEARTID1008 stack reclamation full-control CAS lost")
	}
	return nil
}

func (lifecycle *LinuxX64ChildTIDLifecycleV1) PrepareNextGenerationV1(
	handle uint64,
	clone LinuxX64CloneArgsV1,
	start runtimeabi.KernelThreadStartV1,
) (uint64, error) {
	if lifecycle == nil {
		return 0, fmt.Errorf("CLEARTID1011 missing clone lifecycle")
	}
	if err := ValidateLinuxX64CloneArgsV1(clone, start); err != nil {
		return 0, err
	}
	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	generation, err := lifecycle.validateHandleStateV1(handle, LinuxX64ChildTIDStackReclaimedV1)
	if err != nil {
		return 0, err
	}
	old, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDStackReclaimedV1, generation)
	if generation == ^uint32(0) {
		retired, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDRetiredV1, generation)
		if !lifecycle.Control.CompareAndSwap(old, retired) {
			return 0, fmt.Errorf("CLEARTID1012 clone retirement full-control CAS lost")
		}
		return 0, fmt.Errorf("CLEARTID1013 clone generation exhausted")
	}
	nextGeneration := generation + 1
	prepared, _ := packLinuxX64ChildTIDControlV1(LinuxX64ChildTIDPreparedV1, nextGeneration)
	oldChildTIDAddress := lifecycle.ChildTIDAddress
	oldParentTIDAddress := lifecycle.ParentTIDAddress
	oldStackBase := lifecycle.NormalStackBase
	oldStackSize := lifecycle.NormalStackSize
	oldKernelTID := lifecycle.kernelTID
	lifecycle.ChildTIDAddress = clone.ChildTID
	lifecycle.ParentTIDAddress = clone.ParentTID
	lifecycle.NormalStackBase = clone.Stack
	lifecycle.NormalStackSize = clone.StackSize
	lifecycle.kernelTID = 0
	if !lifecycle.Control.CompareAndSwap(old, prepared) {
		lifecycle.ChildTIDAddress = oldChildTIDAddress
		lifecycle.ParentTIDAddress = oldParentTIDAddress
		lifecycle.NormalStackBase = oldStackBase
		lifecycle.NormalStackSize = oldStackSize
		lifecycle.kernelTID = oldKernelTID
		return 0, fmt.Errorf("CLEARTID1014 next-generation full-control CAS lost")
	}
	return runtimeabi.EncodeKernelHandleV1(nextGeneration, lifecycle.slot+1), nil
}

func (lifecycle *LinuxX64ChildTIDLifecycleV1) validateHandleStateV1(
	handle uint64,
	want LinuxX64ChildTIDStateV1,
) (uint32, error) {
	generation, slotPlusOne, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slotPlusOne != lifecycle.slot+1 {
		return 0, fmt.Errorf("CLEARTID1009 stale or foreign clone handle")
	}
	state, currentGeneration, valid := unpackLinuxX64ChildTIDControlV1(lifecycle.Control.Load())
	if !valid || currentGeneration != generation || state != want {
		return 0, fmt.Errorf("CLEARTID1010 clone state or generation mismatch")
	}
	return generation, nil
}

func buildLinuxX64CoreObjectV1(
	programRegistry []byte,
	registryProfile ProgramDispatchRegistryProfileV1,
) (*tobj.Object, error) {
	note, err := buildExecutionKernelNoteV1(programRegistry)
	if err != nil {
		return nil, err
	}
	capabilityFlags := runtimeabi.ExecCapabilityReactorV1 |
		runtimeabi.ExecCapabilityBlockingIOV1 |
		runtimeabi.ExecCapabilityMemrtCompanionV1
	if registryProfile.HasSurfaceV1() {
		capabilityFlags |= runtimeabi.ExecCapabilitySurfaceV1
	}
	capabilities, err := runtimeabi.DefaultExecCapabilitiesV1(capabilityFlags)
	if err != nil {
		return nil, err
	}
	manifest, err := buildAuthenticatedCloneManifestV1()
	if err != nil {
		return nil, err
	}
	rdata := append([]byte(nil), note...)
	rdata = append(rdata, encodeExecCapabilitiesV1(capabilities)...)
	rdata = append(rdata, manifest...)
	registryOffset := uint32(len(rdata))
	if registryProfile.HasSurfaceV1() {
		rdata = append(rdata, programRegistry...)
	}
	code := &nativeCodeV1{}
	symbols := make([]tobj.Symbol, 0, 13)
	for _, contract := range CoreProviderContractsV1() {
		symbols = append(symbols, providerSymbolV1(contract, len(code.buf)))
		switch contract.Name {
		case "__tetra_exec_v1_abi_version":
			code.emit(0xb8, 0x01, 0x00, 0x00, 0x00, 0xc3)
		case "__tetra_exec_v1_capabilities":
			emitCapabilitiesV1(code)
		case "__tetra_exec_v1_init":
			emitKernelInitV1(
				code,
				registryProfile.HasSurfaceV1(),
				registryOffset,
				uint32(len(programRegistry)),
			)
		case "__tetra_exec_v1_domain_open":
			emitKernelDomainOpenV1(code, registryProfile.HasSurfaceV1())
		case "__tetra_exec_v1_prepare_batch":
			emitKernelPrepareBatchV1(code, registryProfile.HasSurfaceV1())
		case "__tetra_exec_v1_submit":
			emitKernelSubmitV1(code, registryProfile.HasSurfaceV1())
		case "__tetra_exec_v1_domain_close":
			emitKernelDomainCloseV1(code, registryProfile.HasSurfaceV1())
		case "__tetra_exec_v1_join":
			emitKernelSurfaceJoinRouteV1(code, registryProfile.HasSurfaceV1())
		case "__tetra_exec_v1_cancel":
			emitKernelSurfaceCancelRouteV1(code, registryProfile.HasSurfaceV1())
		case "__tetra_exec_v1_shutdown":
			emitKernelShutdownV1(code, registryProfile.HasSurfaceV1())
		default:
			return nil, fmt.Errorf("EXECPROV1010 unsupported core symbol %q", contract.Name)
		}
	}
	if registryProfile.HasSurfaceV1() {
		firstChild, err := BuildLinuxX64FirstChildV1(runtimeabi.KernelThreadClassCPUV1)
		if err != nil {
			return nil, fmt.Errorf("EXECPROV1013 Surface first-child template: %w", err)
		}
		firstChildOffset := len(code.buf)
		symbols = append(symbols, tobj.Symbol{
			Name:    ExecutionKernelSurfaceFirstChildV1,
			Section: tobj.SymbolSectionCodeV1,
			Offset:  uint32(firstChildOffset),
		})
		code.buf = append(code.buf, firstChild.Code...)
		code.relocs = append(code.relocs, tobj.Reloc{
			Kind: tobj.RelocCallRel32,
			At:   uint32(firstChildOffset + firstChild.FirstCallOffset + 1),
			Name: executionKernelThreadEntrySymbolV1,
		})
	}
	emitRequirementRelocationsV1(code)
	symbols = append(
		symbols,
		tobj.Symbol{
			Name:    ExecutionKernelNoteSymbolV1,
			Section: tobj.SymbolSectionRDataV1,
			Offset:  0,
		},
		tobj.Symbol{
			Name:    ExecutionKernelCapabilitiesSymbolV1,
			Section: tobj.SymbolSectionRDataV1,
			Offset:  executionKernelCapabilitiesOffsetV1,
		},
		tobj.Symbol{
			Name:    ExecutionKernelCloneManifestSymbolV1,
			Section: tobj.SymbolSectionRDataV1,
			Offset:  executionKernelCloneManifestOffsetV1,
		},
		tobj.Symbol{
			Name:    executionKernelRuntimeGlobalSymbolV1,
			Section: tobj.SymbolSectionDataV1,
			Offset:  0,
		},
	)
	if registryProfile.HasSurfaceV1() {
		symbols = append(symbols, tobj.Symbol{
			Name:    ExecutionKernelSurfaceRegistrySymbolV1,
			Section: tobj.SymbolSectionRDataV1,
			Offset:  registryOffset,
		})
	}
	return &tobj.Object{
		Target: "linux-x64", Module: ExecutionKernelCoreModuleV1,
		Code: code.buf, RData: rdata, Data: buildExecutionKernelMutableDataV1(),
		Symbols: symbols, Relocs: code.relocs,
	}, nil
}

func buildExecutionKernelMutableDataV1() []byte {
	data := make([]byte, executionKernelMutableBytesV1)
	freeControl, _ := runtimeabi.PackNativeDescriptorControlV1(
		uint8(runtimeabi.ReactorDescriptorFreeV1),
		1,
	)
	freeCompletion, _ := runtimeabi.PackNativeCompletionControlV1(
		runtimeabi.NativeCompletionFreeV1,
		1,
	)
	cancelWord, _ := runtimeabi.PackCancelWordV1(1, 0)
	for slot := uint32(0); slot < runtimeabi.ReactorCapacityV1; slot++ {
		descriptor := executionKernelReactorArenaOffsetV1 + slot*runtimeabi.KernelReactorDescriptorBytesV1
		completion := executionKernelReactorCompletionOffsetV1 + slot*runtimeabi.KernelReactorCompletionBytesV1
		binary.LittleEndian.PutUint64(data[descriptor:descriptor+8], freeControl)
		binary.LittleEndian.PutUint64(data[descriptor+184:descriptor+192], cancelWord)
		binary.LittleEndian.PutUint64(data[completion:completion+8], freeCompletion)
	}
	for slot := uint32(0); slot < runtimeabi.BlockingQueueCapacityV1; slot++ {
		descriptor := executionKernelBlockingArenaOffsetV1 + slot*runtimeabi.KernelBlockingDescriptorBytesV1
		completion := executionKernelBlockingCompletionOffsetV1 + slot*runtimeabi.KernelBlockingCompletionBytesV1
		binary.LittleEndian.PutUint64(data[descriptor:descriptor+8], freeControl)
		binary.LittleEndian.PutUint64(data[descriptor+216:descriptor+224], cancelWord)
		binary.LittleEndian.PutUint64(data[completion:completion+8], freeCompletion)
	}
	return data
}

func buildLinuxX64NativeIOObjectV1(programRegistry []byte) (*tobj.Object, error) {
	note, err := buildExecutionKernelNoteV1(programRegistry)
	if err != nil {
		return nil, err
	}
	code := &nativeCodeV1{}
	symbols := make([]tobj.Symbol, 0, 7+len(rawKernelSyscallsV1))
	for _, contract := range NativeIOProviderContractsV1() {
		symbols = append(symbols, providerSymbolV1(contract, len(code.buf)))
		switch contract.Name {
		case "__tetra_exec_native_io_v1_prepare_reactor":
			emitNativePrepareV1(
				code, reactorDescriptorLayoutV1, 120,
				uint32(runtimeabi.ReactorOperationShadowUnmapV1),
				runtimeabi.KernelReactorContractDigestBytesV1(),
			)
		case "__tetra_exec_native_io_v1_prepare_blocking":
			emitNativePrepareV1(
				code, blockingDescriptorLayoutV1, 152,
				uint32(runtimeabi.BlockingOperationCloseV1),
				runtimeabi.KernelBlockingContractDigestBytesV1(),
			)
		case "__tetra_exec_native_io_v1_submit_reactor":
			emitNativeSubmitV1(code, reactorDescriptorLayoutV1)
		case "__tetra_exec_native_io_v1_submit_blocking":
			emitNativeSubmitV1(code, blockingDescriptorLayoutV1)
		case "__tetra_exec_native_io_v1_cancel_reactor":
			emitNativeCancelV1(code, reactorDescriptorLayoutV1)
		case "__tetra_exec_native_io_v1_cancel_blocking":
			emitNativeCancelV1(code, blockingDescriptorLayoutV1)
		default:
			return nil, fmt.Errorf("EXECPROV1011 unsupported native-I/O symbol %q", contract.Name)
		}
	}
	for _, rawSyscall := range rawKernelSyscallsV1 {
		symbols = append(symbols, rawKernelSyscallSymbolV1(rawSyscall, len(code.buf)))
		emitRawKernelSyscallV1(code, rawSyscall)
	}
	emitRequirementRelocationsV1(code)
	symbols = append(symbols, tobj.Symbol{
		Name: ExecutionKernelNativeIONoteSymbolV1, Section: tobj.SymbolSectionRDataV1, Offset: 0,
	})
	return &tobj.Object{
		Target: "linux-x64", Module: ExecutionKernelNativeIOModuleV1,
		Code: code.buf, RData: note,
		Symbols: symbols, Relocs: code.relocs,
	}, nil
}

func rawKernelSyscallSymbolV1(value rawKernelSyscallV1, offset int) tobj.Symbol {
	return tobj.Symbol{
		Name: value.Name, Section: tobj.SymbolSectionCodeV1, Offset: uint32(offset),
		HasSignature: true, ParamSlots: value.ParamSlots, ReturnSlots: 1,
		HasContractDigest: true,
		ContractDigest:    mustDigestV1(runtimeabi.ExecutionKernelNativeIOProviderSHA256V1),
		HasCallABIDigest:  true,
		CallABIDigest:     mustDigestV1(runtimeabi.ExecutionKernelPhysicalABISHA256V1),
	}
}

func emitRawKernelSyscallV1(code *nativeCodeV1, value rawKernelSyscallV1) {
	if value.ParamSlots >= 4 {
		// Linux syscall arg4 is r10; SysV function arg4 arrives in rcx.
		code.emit(0x49, 0x89, 0xca)
	}
	code.emit(0xb8)
	var number [4]byte
	binary.LittleEndian.PutUint32(number[:], value.Number)
	code.emit(number[:]...)
	code.emit(0x0f, 0x05, 0xc3)
}

func providerSymbolV1(contract ProviderSymbolContractV1, offset int) tobj.Symbol {
	return tobj.Symbol{
		Name: contract.Name, Section: tobj.SymbolSectionCodeV1, Offset: uint32(offset),
		HasSignature: true, ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
		HasContractDigest: true, ContractDigest: contract.Digest,
		HasCallABIDigest: true, CallABIDigest: contract.CallABI,
	}
}

func buildExecutionKernelNoteV1(programRegistry []byte) ([]byte, error) {
	registryDigest, err := ProgramDispatchRegistryDigestV1(programRegistry)
	if err != nil {
		return nil, err
	}
	note := make([]byte, ExecutionKernelNoteBytesV1)
	binary.LittleEndian.PutUint32(note[0:4], runtimeabi.ExecutionKernelABIVersionV1)
	binary.LittleEndian.PutUint32(note[4:8], ExecutionKernelNoteBytesV1)
	binary.LittleEndian.PutUint32(note[8:12], ExecutionKernelTargetLinuxX64V1)
	binary.LittleEndian.PutUint32(note[12:16], ExecutionKernelEndianMarkerV1)
	for offset, digest := range map[int][32]byte{
		16:  mustDigestV1(runtimeabi.ExecutionKernelProviderSHA256V1),
		48:  mustDigestV1(runtimeabi.ExecutionKernelLayoutSHA256V1),
		80:  mustDigestV1(runtimeabi.ExecutionKernelDispatchConsumerSHA256V1),
		112: mustDigestV1(runtimeabi.ExecutionKernelPhysicalABISHA256V1),
		144: mustDigestV1(runtimeabi.ExecutionKernelCombinedSHA256V1),
		176: registryDigest,
	} {
		copy(note[offset:offset+32], digest[:])
	}
	return note, nil
}

func encodeExecCapabilitiesV1(value runtimeabi.ExecCapabilitiesV1) []byte {
	out := make([]byte, runtimeabi.ExecCapabilitiesBytesV1)
	binary.LittleEndian.PutUint32(out[0:4], value.ABIVersion)
	binary.LittleEndian.PutUint32(out[4:8], value.StructBytes)
	copy(out[8:40], value.KernelProviderDigest[:])
	copy(out[40:72], value.DispatchConsumerDigest[:])
	fields := []uint32{
		value.MaxCPUWorkers, value.MaxDomains, value.MaxTickets, value.MaxSurfaceLanes,
		value.MaxBlockingWorkers, value.MaxReactors, value.WorkerBindingBytes,
		value.WorkerLocalBytes,
	}
	for index, field := range fields {
		binary.LittleEndian.PutUint32(out[72+index*4:76+index*4], field)
	}
	binary.LittleEndian.PutUint64(out[104:112], value.CapabilityFlags)
	copy(out[112:144], value.LayoutDigest[:])
	binary.LittleEndian.PutUint32(out[144:148], value.TicketSlotBytes)
	binary.LittleEndian.PutUint32(out[148:152], value.ActivationTicketCapacity)
	binary.LittleEndian.PutUint32(out[152:156], value.BatchTicketCapacity)
	binary.LittleEndian.PutUint32(out[156:160], value.ReservedZero)
	return out
}

func buildAuthenticatedCloneManifestV1() ([]byte, error) {
	type expectedRow struct {
		name   string
		code   []byte
		digest string
	}
	rows := make([]expectedRow, 0, 6)
	for _, plan := range StartupPlansV1() {
		expected := map[StartupClassV1]string{
			StartupClassNativeTetraV1: "1ea07472410d78d794428195d734c7ad8c662c374739f3f791440f7a7c0a5274",
			StartupClassSurfaceHostV1: "43df26a8ae84e74a27865691fbc13c2992ba5db4b96306a888ecd79a0771adb8",
			StartupClassActorBrokerV1: "cc631ab73c2f585703f46bf553e7a7faf97ddd080e3f68784d6ce8c0f8421327",
		}[plan.Class]
		rows = append(rows, expectedRow{string(plan.Class), plan.EntryCode, expected})
	}
	for _, row := range []struct {
		name   string
		class  runtimeabi.KernelThreadClassV1
		digest string
	}{
		{"CPU", runtimeabi.KernelThreadClassCPUV1, "e1ffbbbb3341d0f103f35cc491a2ed7b11ec6f3d02" +
			"fde22fcf2ba99434be47c3"},
		{"REACTOR", runtimeabi.KernelThreadClassReactorV1, "507860c5b7cdd4ab3e122a3156ba5df529" +
			"31d22682bdd32f8551b13f18d997d4"},
		{"BLOCKING", runtimeabi.KernelThreadClassBlockingV1, "507860c5b7cdd4ab3e122a3156ba5df5" +
			"2931d22682bdd32f8551b13f18d997d4"},
	} {
		plan, err := BuildLinuxX64FirstChildV1(row.class)
		if err != nil {
			return nil, err
		}
		rows = append(rows, expectedRow{row.name, plan.Code, row.digest})
	}
	manifest := []byte("tetra.exec.clone-site-manifest.v1\n")
	for _, row := range rows {
		digest := sha256.Sum256(row.code)
		if fmt.Sprintf("%x", digest[:]) != row.digest {
			return nil, fmt.Errorf("EXECPROV1012 V1-041S byte identity drift for %s", row.name)
		}
		manifest = append(manifest, []byte(fmt.Sprintf(
			"row|%s|%d|%s\n", row.name, len(row.code), row.digest,
		))...)
	}
	manifest = append(manifest, []byte(fmt.Sprintf(
		"clone3|435|88|0x%08x|aux_tls=0|post_ready=false\n", LinuxX64CloneFlagsV1,
	))...)
	return manifest, nil
}

func (code *nativeCodeV1) emit(values ...byte) { code.buf = append(code.buf, values...) }

func (code *nativeCodeV1) jump(condition byte) int {
	code.emit(0x0f, condition, 0, 0, 0, 0)
	return len(code.buf) - 4
}

func (code *nativeCodeV1) jumpAlways() int {
	code.emit(0xe9, 0, 0, 0, 0)
	return len(code.buf) - 4
}

func (code *nativeCodeV1) patch(jumps []int, target int) {
	for _, at := range jumps {
		delta := int64(target) - int64(at+4)
		binary.LittleEndian.PutUint32(code.buf[at:at+4], uint32(int32(delta)))
	}
}

func (code *nativeCodeV1) rdataLEA(prefix []byte, addend uint32) {
	code.emit(prefix...)
	at := len(code.buf)
	code.emit(0, 0, 0, 0)
	code.relocs = append(
		code.relocs,
		tobj.Reloc{Kind: tobj.RelocRDataDisp32, At: uint32(at), Addend: addend},
	)
}

func (code *nativeCodeV1) dataLEA(prefix []byte, addend uint32) {
	code.emit(prefix...)
	at := len(code.buf)
	code.emit(0, 0, 0, 0)
	code.relocs = append(
		code.relocs,
		tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Addend: addend},
	)
}

func (code *nativeCodeV1) namedDataLEA(prefix []byte, name string, addend uint32) {
	code.emit(prefix...)
	at := len(code.buf)
	code.emit(0, 0, 0, 0)
	code.relocs = append(code.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(at), Name: name, Addend: addend,
	})
}

func (code *nativeCodeV1) namedCall(name string) {
	code.emit(0xe8, 0, 0, 0, 0)
	code.relocs = append(code.relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(len(code.buf) - 4), Name: name,
	})
}

func (code *nativeCodeV1) namedAlignedCall(name string) {
	code.emit(0x48, 0x83, 0xec, 0x08) // sub rsp,8
	code.namedCall(name)
	code.emit(0x48, 0x83, 0xc4, 0x08) // add rsp,8
}

func emitCmpRDIField32V1(
	code *nativeCodeV1,
	offset uint32,
	value uint32,
	invalid *[]int,
) {
	code.emit(0x81, 0xbf)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], offset)
	code.emit(encoded[:]...)
	binary.LittleEndian.PutUint32(encoded[:], value)
	code.emit(encoded[:]...)
	*invalid = append(*invalid, code.jump(0x85))
}

func emitCmpRSIField32V1(
	code *nativeCodeV1,
	offset uint32,
	value uint32,
	invalid *[]int,
) {
	code.emit(0x81, 0xbe)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], offset)
	code.emit(encoded[:]...)
	binary.LittleEndian.PutUint32(encoded[:], value)
	code.emit(encoded[:]...)
	*invalid = append(*invalid, code.jump(0x85))
}

func emitCmpRDIField64ZeroV1(code *nativeCodeV1, offset uint32, invalid *[]int) {
	code.emit(0x48, 0x83, 0xbf)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], offset)
	code.emit(encoded[:]...)
	code.emit(0x00)
	*invalid = append(*invalid, code.jump(0x85))
}

func emitCmpRSIField64ZeroV1(code *nativeCodeV1, offset uint32, invalid *[]int) {
	code.emit(0x48, 0x83, 0xbe)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], offset)
	code.emit(encoded[:]...)
	code.emit(0x00)
	*invalid = append(*invalid, code.jump(0x85))
}

func emitCmpRSIField64Imm32V1(
	code *nativeCodeV1,
	offset uint32,
	value uint32,
	invalid *[]int,
) {
	code.emit(0x48, 0x81, 0xbe)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], offset)
	code.emit(encoded[:]...)
	binary.LittleEndian.PutUint32(encoded[:], value)
	code.emit(encoded[:]...)
	*invalid = append(*invalid, code.jump(0x85))
}

func emitCmpRSIDigestV1(
	code *nativeCodeV1,
	offset uint32,
	digest [32]byte,
	invalid *[]int,
) {
	for index := uint32(0); index < 4; index++ {
		code.emit(0x48, 0xb8)
		code.emit(digest[index*8 : index*8+8]...)
		code.emit(0x48, 0x39, 0x86)
		var encoded [4]byte
		binary.LittleEndian.PutUint32(encoded[:], offset+index*8)
		code.emit(encoded[:]...)
		*invalid = append(*invalid, code.jump(0x85))
	}
}

func emitCapabilitiesV1(code *nativeCodeV1) {
	invalid := make([]int, 0, 3)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x40, 0xf6, 0xc7, 0x0f) // test dil, 15
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x48, 0x81, 0xfe, 0xa0, 0x00, 0x00, 0x00)
	invalid = append(invalid, code.jump(0x82))
	code.rdataLEA([]byte{0x48, 0x8d, 0x35}, executionKernelCapabilitiesOffsetV1)
	code.emit(0x48, 0xc7, 0xc1, 0x14, 0x00, 0x00, 0x00, 0xfc, 0xf3, 0x48, 0xa5, 0x31, 0xc0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitKernelInitV1(
	code *nativeCodeV1,
	surface bool,
	registryOffset uint32,
	registryBytes uint32,
) {
	invalid := make([]int, 0, 24)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x40, 0xf6, 0xc7, 0x0f) // test dil, 15
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x48, 0x81, 0xfe, 0x40, 0x00, 0x00, 0x00)
	invalid = append(invalid, code.jump(0x85))
	emitCmpRDIField32V1(code, 0, runtimeabi.ExecutionKernelABIVersionV1, &invalid)
	emitCmpRDIField32V1(code, 4, runtimeabi.ExecConfigBytesV1, &invalid)
	code.emit(0x8b, 0x47, 0x08) // mov eax, [rdi+8]
	code.emit(0x85, 0xc0)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x83, 0xf8, byte(runtimeabi.MaximumCPUWorkersV1))
	invalid = append(invalid, code.jump(0x87))
	code.emit(0x8b, 0x4f, 0x0c) // mov ecx, [rdi+12]
	allowedFlags := uint32(runtimeabi.ExecDomainBlockingIOV1)
	if surface {
		allowedFlags |= uint32(runtimeabi.ExecDomainSurfaceV1)
	}
	code.emit(0xf7, 0xc1)
	var encodedFlags [4]byte
	binary.LittleEndian.PutUint32(encodedFlags[:], ^allowedFlags)
	code.emit(encodedFlags[:]...)
	invalid = append(invalid, code.jump(0x85))
	if surface {
		code.emit(0xf7, 0x47, 0x0c, byte(runtimeabi.ExecDomainSurfaceV1), 0, 0, 0)
		invalid = append(invalid, code.jump(0x84))
	}
	for _, row := range []struct {
		offset uint32
		value  uint32
	}{
		{16, runtimeabi.MaximumTicketsV1},
		{20, runtimeabi.BlockingQueueCapacityV1},
		{24, runtimeabi.ReactorCapacityV1},
		{28, runtimeabi.ActorDequeCapacityV1},
		{32, runtimeabi.ActorInjectionCapacityV1},
		{36, runtimeabi.MaximumSurfaceLanesV1},
	} {
		emitCmpRDIField32V1(code, row.offset, row.value, &invalid)
	}
	for _, offset := range []uint32{40, 48, 56} {
		emitCmpRDIField64ZeroV1(code, offset, &invalid)
	}
	code.dataLEA([]byte{0x48, 0x8d, 0x15}, executionKernelStateOffsetV1)
	code.emit(0x31, 0xc0, 0xb9, 0x01, 0x00, 0x00, 0x00, 0xf0, 0x0f, 0xb1, 0x0a)
	stateFail := code.jump(0x85)
	code.emit(0x8b, 0x47, 0x0c, 0x89, 0x42, executionKernelEnabledFlagsOffsetV1)
	code.emit(0x8b, 0x47, 0x08, 0x89, 0x42, executionKernelCPUCapOffsetV1)
	var surfaceFail int
	if surface {
		code.dataLEA([]byte{0x48, 0x8d, 0x15}, executionKernelStateOffsetV1)
		code.rdataLEA([]byte{0x48, 0x8d, 0x0d}, registryOffset)
		code.emit(0x41, 0xb8)
		var registrySize [4]byte
		binary.LittleEndian.PutUint32(registrySize[:], registryBytes)
		code.emit(registrySize[:]...)
		code.namedAlignedCall(executionKernelSurfaceInitSymbolV1)
		code.emit(0x85, 0xc0)
		surfaceFail = code.jump(0x85)
	}
	code.dataLEA([]byte{0x48, 0x8d, 0x15}, executionKernelStateOffsetV1)
	code.emit(0xc7, 0x02, 0x02, 0x00, 0x00, 0x00)
	code.emit(0x31, 0xc0, 0xc3)
	if surface {
		surfaceFailAt := len(code.buf)
		code.emit(0x41, 0x89, 0xc3)
		code.dataLEA([]byte{0x48, 0x8d, 0x15}, executionKernelStateOffsetV1)
		code.emit(0xc7, 0x02, 0x04, 0x00, 0x00, 0x00)
		code.emit(0x44, 0x89, 0xd8, 0xc3)
		code.patch([]int{surfaceFail}, surfaceFailAt)
	}
	stateAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidStateV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
	code.patch([]int{stateFail}, stateAt)
}

func emitKernelDomainOpenV1(code *nativeCodeV1, surface bool) {
	invalid := make([]int, 0, 20)
	unsupported := make([]int, 0, 3)
	stateFailure := make([]int, 0, 3)
	code.emit(0x48, 0x85, 0xf6)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xc9)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x40, 0xf6, 0xc6, 0x0f) // test sil, 15
	invalid = append(invalid, code.jump(0x85))
	code.emit(0xf6, 0xc1, 0x07) // test cl, 7
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x48, 0x81, 0xfa, 0x50, 0x00, 0x00, 0x00)
	invalid = append(invalid, code.jump(0x85))
	if surface {
		code.emit(0x83, 0xff, byte(runtimeabi.ExecDomainKindSurfaceV1))
		notSurface := code.jump(0x85)
		code.namedAlignedCall(executionKernelSurfaceDomainOpenSymbolV1)
		code.emit(0xc3)
		code.patch([]int{notSurface}, len(code.buf))
	}
	code.emit(0x83, 0xff, 0x03)
	blockingKind := code.jump(0x84)
	code.emit(0x83, 0xff, 0x01)
	invalid = append(invalid, code.jump(0x82))
	code.emit(0x83, 0xff, 0x02)
	unsupported = append(unsupported, code.jump(0x86))
	invalid = append(invalid, code.jump(0x87))
	blockingAt := len(code.buf)
	code.patch([]int{blockingKind}, blockingAt)
	code.emit(0x49, 0x89, 0xca) // mov r10, rcx
	code.namedDataLEA([]byte{0x4c, 0x8d, 0x05}, executionKernelRuntimeGlobalSymbolV1, 0)
	code.emit(0x41, 0x83, 0x38, 0x02) // cmp dword [r8], READY
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0x41, 0xf7, 0x40, executionKernelEnabledFlagsOffsetV1,
		byte(runtimeabi.ExecDomainBlockingIOV1), 0x00, 0x00, 0x00)
	unsupported = append(unsupported, code.jump(0x84))
	for _, row := range []struct {
		offset uint32
		value  uint32
	}{
		{0, runtimeabi.ExecutionKernelABIVersionV1},
		{4, runtimeabi.ExecDomainConfigBytesV1},
		{8, uint32(runtimeabi.ExecDomainKindBlockingIOV1)},
		{12, 7},
		{16, runtimeabi.BlockingQueueCapacityV1},
		{20, runtimeabi.MaximumBlockingWorkersV1},
	} {
		emitCmpRSIField32V1(code, row.offset, row.value, &invalid)
	}
	emitCmpRSIField64Imm32V1(code, 24, 268435456, &invalid)
	code.emit(0x48, 0x83, 0xbe, 0x20, 0x00, 0x00, 0x00, 0x00)
	invalid = append(invalid, code.jump(0x84))
	emitCmpRSIDigestV1(code, 40, runtimeabi.KernelBlockingContractDigestBytesV1(), &invalid)
	emitCmpRSIField64ZeroV1(code, 72, &invalid)
	code.emit(0x31, 0xc0)
	code.emit(0x48, 0xb9, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00)
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x48, executionKernelDomainControlOffsetV1)
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0x48, 0x8b, 0x46, 0x20) // mov rax, [rsi+32]
	code.emit(0x49, 0x89, 0x40, executionKernelDomainOwnerOffsetV1)
	code.emit(0x48, 0xb8, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00)
	code.emit(0x49, 0x89, 0x02, 0x31, 0xc0, 0xc3)
	unsupportedAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusUnsupportedV1), 0, 0, 0, 0xc3)
	stateAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidStateV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(unsupported, unsupportedAt)
	code.patch(stateFailure, stateAt)
	code.patch(invalid, invalidAt)
}

func emitKernelPrepareBatchV1(code *nativeCodeV1, surface bool) {
	invalid := make([]int, 0, 5)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xf6)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xc9)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x81, 0xfa, 0x60, 0x00, 0x00, 0x00)
	invalid = append(invalid, code.jump(0x85))
	if surface {
		code.namedAlignedCall(executionKernelSurfacePrepareBatchSymbolV1)
		code.emit(0xc3)
	} else {
		code.emit(0xb8, byte(runtimeabi.ExecStatusUnsupportedV1), 0, 0, 0, 0xc3)
	}
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitNativePrepareV1(
	code *nativeCodeV1,
	layout nativeDescriptorLayoutV1,
	contractOffset uint32,
	maximumOperationKind uint32,
	contractDigest [32]byte,
) {
	invalid := make([]int, 0, 14)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xf6)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xc9)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x40, 0xf6, 0xc6, 0x3f) // test sil, 63
	invalid = append(invalid, code.jump(0x85))
	code.emit(0xf6, 0xc1, 0x07) // test cl, 7
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x48, 0x81, 0xfa, 0x00, 0x01, 0x00, 0x00)
	invalid = append(invalid, code.jump(0x85))
	code.namedDataLEA([]byte{0x4c, 0x8d, 0x05}, executionKernelRuntimeGlobalSymbolV1, 0)
	code.emit(0x41, 0x83, 0x38, 0x02)
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x49, 0x3b, 0x78, executionKernelDomainControlOffsetV1) // cmp rdi, [r8+16]
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x48, 0x83, 0x3e, 0x00) // cmp qword [rsi], 0
	invalid = append(invalid, code.jump(0x85))
	code.emit(0x8b, 0x46, 0x08, 0x85, 0xc0) // mov eax,[rsi+8]; test eax,eax
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x3d)
	var maximum [4]byte
	binary.LittleEndian.PutUint32(maximum[:], maximumOperationKind)
	code.emit(maximum[:]...)
	invalid = append(invalid, code.jump(0x87))
	code.emit(0x48, 0x3b, 0x7e, 0x10) // cmp rdi, [rsi+16]
	invalid = append(invalid, code.jump(0x85))
	emitCmpRSIDigestV1(code, contractOffset, contractDigest, &invalid)
	code.emit(0x48, 0x83, 0xbe)
	var cancel [4]byte
	binary.LittleEndian.PutUint32(cancel[:], layout.cancelOffset)
	code.emit(cancel[:]...)
	code.emit(0x00)
	invalid = append(invalid, code.jump(0x85))
	if layout.cancelOffset == reactorDescriptorLayoutV1.cancelOffset {
		emitNativeReactorTemplateValidationV1(code, &invalid)
	} else {
		emitNativeBlockingTemplateValidationV1(code, &invalid)
	}
	emitReserveNativeDescriptorV1(code, layout, invalid)
}

func emitNativeReactorTemplateValidationV1(code *nativeCodeV1, invalid *[]int) {
	emitCmpRSIField32V1(code, 12, 0, invalid)
	code.emit(0x8b, 0x46, 0x08, 0x83, 0xf8, byte(runtimeabi.ReactorOperationShadowMapV1))
	nonShadow := code.jump(0x82)
	emitCmpRSIField64NonzeroV1(code, 24, invalid)
	emitCmpRSIField64NonzeroV1(code, 32, invalid)
	emitCmpRSIField64NonzeroV1(code, 40, invalid)
	emitCmpRSIField64NonzeroV1(code, 64, invalid)
	emitCmpRSIField64NonzeroV1(code, 88, invalid)
	emitCmpRSIField64Imm32V1(code, 96, 32, invalid)
	emitCmpRSIField64NonzeroV1(code, 104, invalid)
	code.emit(0x48, 0x8b, 0x46, 0x58, 0xa8, 0x07) // result pointer aligned 8
	*invalid = append(*invalid, code.jump(0x85))
	for _, offset := range []uint32{48, 56, 72, 80, 112, 192, 200, 208, 216, 224, 232, 240, 248} {
		emitCmpRSIField64ZeroV1(code, offset, invalid)
	}
	for _, offset := range []uint32{152, 160, 168, 176} {
		emitCmpRSIField64ZeroV1(code, offset, invalid)
	}
	shadowDone := code.jumpAlways()
	nonShadowAt := len(code.buf)
	code.patch([]int{nonShadow}, nonShadowAt)
	emitCmpRSIField64NonzeroV1(code, 88, invalid)
	emitCmpRSIField64Imm32V1(code, 96, runtimeabi.KernelReactorCompletionBytesV1, invalid)
	emitCmpRSIField64NonzeroV1(code, 104, invalid)
	code.emit(0x48, 0x8b, 0x46, 0x58, 0xa8, 0x3f) // result pointer aligned 64
	*invalid = append(*invalid, code.jump(0x85))
	validationDone := len(code.buf)
	code.patch([]int{shadowDone}, validationDone)
}

func emitNativeBlockingTemplateValidationV1(code *nativeCodeV1, invalid *[]int) {
	code.emit(0xf7, 0x86, 0x0c, 0x00, 0x00, 0x00, 0xf0, 0xff, 0xff, 0xff)
	*invalid = append(*invalid, code.jump(0x85))
	code.emit(0x48, 0x83, 0x7e, 0x30, 0xff) // DirFD=-1 and FD=-1
	*invalid = append(*invalid, code.jump(0x85))
	emitCmpRSIField64NonzeroV1(code, 40, invalid)
	emitCmpRSIField64NonzeroV1(code, 104, invalid)
	emitCmpRSIField64Imm32V1(code, 112, runtimeabi.KernelBlockingCompletionBytesV1, invalid)
	emitCmpRSIField64NonzeroV1(code, 136, invalid)
	emitCmpRSIField64NonzeroV1(code, 144, invalid)
	code.emit(0x48, 0x8b, 0x46, 0x68, 0xa8, 0x3f) // result pointer aligned 64
	*invalid = append(*invalid, code.jump(0x85))
	emitCmpRSIField64ZeroV1(code, 240, invalid)
	emitCmpRSIField64ZeroV1(code, 248, invalid)
	code.emit(0x48, 0x83, 0x7e, 0x18, 0x00) // ActorSlotPtr
	coordinator := code.jump(0x84)
	emitCmpRSIField64NonzeroV1(code, 32, invalid)
	emitCmpRSIField64ZeroV1(code, 128, invalid)
	ownerDone := code.jumpAlways()
	coordinatorAt := len(code.buf)
	code.patch([]int{coordinator}, coordinatorAt)
	emitCmpRSIField64ZeroV1(code, 32, invalid)
	emitCmpRSIField64NonzeroV1(code, 128, invalid)
	ownerDoneAt := len(code.buf)
	code.patch([]int{ownerDone}, ownerDoneAt)
}

func emitCmpRSIField64NonzeroV1(code *nativeCodeV1, offset uint32, invalid *[]int) {
	code.emit(0x48, 0x83, 0xbe)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], offset)
	code.emit(encoded[:]...)
	code.emit(0x00)
	*invalid = append(*invalid, code.jump(0x84))
}

func emitReserveNativeDescriptorV1(
	code *nativeCodeV1,
	layout nativeDescriptorLayoutV1,
	invalid []int,
) {
	code.emit(0x49, 0x89, 0xcb) // mov r11, rcx (out handle)
	code.emit(0xb8, 0x01, 0x00, 0x00, 0x00)
	code.emit(0xf0, 0x41, 0x0f, 0xc1, 0x40, byte(executionKernelDomainLiveOffsetV1))
	code.emit(0x3d, 0x00, 0x01, 0x00, 0x00)
	liveFull := code.jump(0x83)
	code.emit(0xb8, 0x01, 0x00, 0x00, 0x00)
	code.emit(0xf0, 0x41, 0x0f, 0xc1, 0x40, byte(layout.cursorOffset))
	code.emit(0x3d)
	var capBytes [4]byte
	binary.LittleEndian.PutUint32(capBytes[:], layout.capacity)
	code.emit(capBytes[:]...)
	cursorFull := code.jump(0x83)
	code.emit(0x41, 0x89, 0xc1) // mov r9d, eax (slot zero)
	emitNativeDescriptorAddressV1(code, layout.descriptorOffset, layout.descriptorBytes)
	emitMovRAXImmediateV1(code, uint64(1)<<32)
	emitMovRCXImmediateV1(code, uint64(1)<<32|uint64(runtimeabi.ReactorDescriptorReservedV1))
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a) // cmpxchg [r10], rcx
	reserveCorrupt := code.jump(0x85)
	code.emit(0x4c, 0x89, 0xd7) // mov rdi, r10
	code.emit(0x48, 0x83, 0xc7, 0x08)
	code.emit(0x48, 0x83, 0xc6, 0x08)
	code.emit(0xb9, 0x1f, 0x00, 0x00, 0x00, 0xf3, 0x48, 0xa5) // copy bytes 8..255
	emitMovRAXImmediateV1(code, uint64(1)<<32)
	code.emit(0x49, 0x89, 0x82)
	var cancelOffset [4]byte
	binary.LittleEndian.PutUint32(cancelOffset[:], layout.cancelOffset)
	code.emit(cancelOffset[:]...)
	code.emit(0x41, 0x83, 0xc1, 0x01)
	emitMovRAXImmediateV1(code, uint64(1)<<32)
	code.emit(0x4c, 0x09, 0xc8, 0x49, 0x89, 0x03, 0x31, 0xc0, 0xc3)

	rollbackAt := len(code.buf)
	code.emit(0xf0, 0x41, 0x83, 0x68, byte(executionKernelDomainLiveOffsetV1), 0x01)
	code.emit(0xb8, byte(runtimeabi.ExecStatusResourceExhaustedV1), 0, 0, 0, 0xc3)
	corruptAt := len(code.buf)
	code.emit(0xf0, 0x41, 0x83, 0x68, byte(executionKernelDomainLiveOffsetV1), 0x01)
	code.emit(0xb8, byte(runtimeabi.ExecStatusCorruptV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch([]int{liveFull, cursorFull}, rollbackAt)
	code.patch([]int{reserveCorrupt}, corruptAt)
	code.patch(invalid, invalidAt)
}

func emitNativeSubmitV1(code *nativeCodeV1, layout nativeDescriptorLayoutV1) {
	code.emit(0x48, 0x85, 0xff)
	invalid := []int{code.jump(0x84)}
	code.namedDataLEA([]byte{0x4c, 0x8d, 0x05}, executionKernelRuntimeGlobalSymbolV1, 0)
	code.emit(0x41, 0x83, 0x38, 0x02)
	stateFailure := []int{code.jump(0x85)}
	code.emit(0x48, 0x89, 0xf8, 0x48, 0xc1, 0xe8, 0x20, 0x83, 0xf8, 0x01)
	stale := []int{code.jump(0x85)}
	code.emit(0x89, 0xf8, 0x85, 0xc0)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x3d)
	var capacity [4]byte
	binary.LittleEndian.PutUint32(capacity[:], layout.capacity)
	code.emit(capacity[:]...)
	stale = append(stale, code.jump(0x87))
	code.emit(0xff, 0xc8, 0x41, 0x89, 0xc1) // slot zero in r9d
	emitNativeDescriptorAddressV1(code, layout.descriptorOffset, layout.descriptorBytes)
	emitMovRAXImmediateV1(code, uint64(1)<<32|uint64(runtimeabi.ReactorDescriptorReservedV1))
	emitMovRCXImmediateV1(code, uint64(1)<<32|uint64(layout.publishedState))
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a)
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0x31, 0xc0, 0xc3)
	staleAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusStaleHandleV1), 0, 0, 0, 0xc3)
	stateAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidStateV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(stale, staleAt)
	code.patch(stateFailure, stateAt)
	code.patch(invalid, invalidAt)
}

func emitNativeCancelV1(code *nativeCodeV1, layout nativeDescriptorLayoutV1) {
	invalid := make([]int, 0, 3)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x83, 0xfe, 0x01)
	invalid = append(invalid, code.jump(0x82))
	code.emit(0x48, 0x83, 0xfe, 0x04)
	invalid = append(invalid, code.jump(0x87))
	code.emit(0x41, 0x89, 0xf3) // mov r11d, esi
	code.namedDataLEA([]byte{0x4c, 0x8d, 0x05}, executionKernelRuntimeGlobalSymbolV1, 0)
	code.emit(0x41, 0x83, 0x38, 0x02)
	stateFailure := []int{code.jump(0x85)}
	code.emit(0x48, 0x89, 0xf8, 0x48, 0xc1, 0xe8, 0x20, 0x83, 0xf8, 0x01)
	stale := []int{code.jump(0x85)}
	code.emit(0x89, 0xf8, 0x85, 0xc0)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x3d)
	var capacity [4]byte
	binary.LittleEndian.PutUint32(capacity[:], layout.capacity)
	code.emit(capacity[:]...)
	stale = append(stale, code.jump(0x87))
	code.emit(0xff, 0xc8, 0x41, 0x89, 0xc1) // slot zero in r9d
	emitNativeDescriptorAddressV1(code, layout.descriptorOffset, layout.descriptorBytes)
	emitMovRAXImmediateV1(code, uint64(1)<<32)
	emitMovRCXImmediateV1(code, uint64(1)<<32)
	code.emit(0x4c, 0x09, 0xd9) // or rcx, r11
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x8a)
	var cancelOffset [4]byte
	binary.LittleEndian.PutUint32(cancelOffset[:], layout.cancelOffset)
	code.emit(cancelOffset[:]...)
	stateFailure = append(stateFailure, code.jump(0x85))
	emitMovRAXImmediateV1(code, uint64(1)<<32|uint64(runtimeabi.ReactorDescriptorReservedV1))
	emitMovRCXImmediateV1(code, uint64(1)<<32|uint64(layout.canceledState))
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a)
	terminalWon := code.jump(0x84)
	emitMovRAXImmediateV1(code, uint64(1)<<32|uint64(layout.publishedState))
	emitMovRCXImmediateV1(code, uint64(1)<<32|uint64(layout.canceledState))
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a)
	stateFailure = append(stateFailure, code.jump(0x85))
	terminalAt := len(code.buf)
	code.patch([]int{terminalWon}, terminalAt)

	code.emit(0x4c, 0x89, 0xca) // mov rdx, r9
	if layout.completionBytes != 128 {
		panic("execution-kernel completion stride drift")
	}
	code.emit(0x48, 0xc1, 0xe2, 0x07)
	code.emit(0x4d, 0x8d, 0x90)
	var completionOffset [4]byte
	binary.LittleEndian.PutUint32(completionOffset[:], layout.completionOffset)
	code.emit(completionOffset[:]...)
	code.emit(0x49, 0x01, 0xd2) // add r10, rdx
	emitMovRAXImmediateV1(code, uint64(1)<<32|uint64(runtimeabi.NativeCompletionFreeV1))
	emitMovRCXImmediateV1(code, uint64(1)<<32|uint64(runtimeabi.NativeCompletionBuildingV1))
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a)
	completionCorrupt := []int{code.jump(0x85)}
	code.emit(0x49, 0x89, 0x7a, 0x08) // descriptor handle
	code.emit(0xb8, byte(runtimeabi.ExecStatusCanceledV1), 0, 0, 0)
	code.emit(0x41, 0x83, 0xfb, byte(runtimeabi.CancelReasonDeadlineV1))
	notDeadline := code.jump(0x85)
	code.emit(0xb8, byte(runtimeabi.ExecStatusDeadlineExceededV1), 0, 0, 0)
	statusAt := len(code.buf)
	code.patch([]int{notDeadline}, statusAt)
	code.emit(0x41, 0x89, 0x42, 0x10)
	code.emit(0x41, 0xc7, 0x42, byte(layout.completionFlagAt), 0x01, 0x00, 0x00, 0x00)
	emitMovRAXImmediateV1(code, uint64(1)<<32|uint64(runtimeabi.NativeCompletionBuildingV1))
	emitMovRCXImmediateV1(code, uint64(1)<<32|uint64(runtimeabi.NativeCompletionReadyV1))
	code.emit(0xf0, 0x49, 0x0f, 0xb1, 0x0a)
	completionCorrupt = append(completionCorrupt, code.jump(0x85))
	code.emit(0xf0, 0x41, 0x83, 0x68, byte(executionKernelDomainLiveOffsetV1), 0x01)
	code.emit(0x31, 0xc0, 0xc3)
	staleAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusStaleHandleV1), 0, 0, 0, 0xc3)
	stateAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidStateV1), 0, 0, 0, 0xc3)
	corruptAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusCorruptV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(stale, staleAt)
	code.patch(stateFailure, stateAt)
	code.patch(completionCorrupt, corruptAt)
	code.patch(invalid, invalidAt)
}

func emitNativeDescriptorAddressV1(code *nativeCodeV1, base, stride uint32) {
	code.emit(0x4d, 0x89, 0xca) // mov r10, r9
	switch stride {
	case 256:
		code.emit(0x49, 0xc1, 0xe2, 0x08)
	case 128:
		code.emit(0x49, 0xc1, 0xe2, 0x07)
	default:
		panic("execution-kernel native descriptor stride drift")
	}
	code.emit(0x4d, 0x01, 0xc2) // add r10, r8
	code.emit(0x49, 0x81, 0xc2)
	var offset [4]byte
	binary.LittleEndian.PutUint32(offset[:], base)
	code.emit(offset[:]...)
}

func emitMovRAXImmediateV1(code *nativeCodeV1, value uint64) {
	code.emit(0x48, 0xb8)
	var encoded [8]byte
	binary.LittleEndian.PutUint64(encoded[:], value)
	code.emit(encoded[:]...)
}

func emitMovRCXImmediateV1(code *nativeCodeV1, value uint64) {
	code.emit(0x48, 0xb9)
	var encoded [8]byte
	binary.LittleEndian.PutUint64(encoded[:], value)
	code.emit(encoded[:]...)
}

func emitUnavailableBatchHandleV1(code *nativeCodeV1) {
	code.emit(0x48, 0x85, 0xff)
	invalid := code.jump(0x84)
	code.emit(0xb8, byte(runtimeabi.ExecStatusStaleHandleV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch([]int{invalid}, invalidAt)
}

func emitKernelSubmitV1(code *nativeCodeV1, surface bool) {
	if !surface {
		emitUnavailableBatchHandleV1(code)
		return
	}
	code.emit(0x48, 0x85, 0xff)
	invalid := code.jump(0x84)
	code.namedAlignedCall(executionKernelSurfaceSubmitSymbolV1)
	code.emit(0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch([]int{invalid}, invalidAt)
}

func emitKernelDomainCloseV1(code *nativeCodeV1, surface bool) {
	invalid := make([]int, 0, 1)
	stateFailure := make([]int, 0, 3)
	stale := make([]int, 0, 1)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	if surface {
		code.emit(0x83, 0xff, 0x01)
		blockingHandle := code.jump(0x84)
		code.namedAlignedCall(executionKernelSurfaceDomainCloseSymbolV1)
		code.emit(0xc3)
		code.patch([]int{blockingHandle}, len(code.buf))
	}
	code.namedDataLEA([]byte{0x48, 0x8d, 0x15}, executionKernelRuntimeGlobalSymbolV1, 0)
	code.emit(0x83, 0x3a, 0x02)
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0x48, 0xb8, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00)
	code.emit(0x48, 0x39, 0xc7)
	stale = append(stale, code.jump(0x85))
	code.emit(0x83, 0x7a, executionKernelDomainLiveOffsetV1, 0x00)
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0x48, 0xb9, 0x02, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00)
	code.emit(0xf0, 0x48, 0x0f, 0xb1, 0x4a, executionKernelDomainControlOffsetV1)
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0x31, 0xc0, 0xc3)
	staleAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusStaleHandleV1), 0, 0, 0, 0xc3)
	stateAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidStateV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(stale, staleAt)
	code.patch(stateFailure, stateAt)
	code.patch(invalid, invalidAt)
}

func emitKernelCancelV1(code *nativeCodeV1) {
	invalid := make([]int, 0, 3)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x83, 0xfe, 0x01)
	invalid = append(invalid, code.jump(0x82))
	code.emit(0x48, 0x83, 0xfe, 0x04)
	invalid = append(invalid, code.jump(0x87))
	code.emit(0xb8, byte(runtimeabi.ExecStatusStaleHandleV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitUnavailableBatchCancelV1(code *nativeCodeV1) {
	invalid := make([]int, 0, 3)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x83, 0xfe, 0x01)
	invalid = append(invalid, code.jump(0x82))
	code.emit(0x48, 0x83, 0xfe, 0x04)
	invalid = append(invalid, code.jump(0x87))
	code.emit(0xb8, byte(runtimeabi.ExecStatusStaleHandleV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitKernelSurfaceCancelRouteV1(code *nativeCodeV1, surface bool) {
	if !surface {
		emitUnavailableBatchCancelV1(code)
		return
	}
	invalid := make([]int, 0, 3)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x83, 0xfe, 0x01)
	invalid = append(invalid, code.jump(0x82))
	code.emit(0x48, 0x83, 0xfe, 0x04)
	invalid = append(invalid, code.jump(0x87))
	code.namedAlignedCall(executionKernelSurfaceCancelSymbolV1)
	code.emit(0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitKernelJoinV1(code *nativeCodeV1) {
	invalid := make([]int, 0, 2)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xd2)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x49, 0x89, 0xf8, 0x49, 0x89, 0xd1, 0x48, 0x89, 0xd7)
	code.emit(0x31, 0xc0, 0x48, 0xc7, 0xc1, 0x08, 0x00, 0x00, 0x00, 0xfc, 0xf3, 0x48, 0xab)
	code.emit(0x41, 0xc7, 0x01, 0x01, 0x00, 0x00, 0x00)
	code.emit(0x41, 0xc7, 0x41, 0x04, 0x40, 0x00, 0x00, 0x00)
	code.emit(0x4d, 0x89, 0x41, 0x20, 0x31, 0xc0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitUnavailableBatchJoinV1(code *nativeCodeV1) {
	invalid := make([]int, 0, 2)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xd2)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0xf6, 0xc2, 0x0f) // test dl, 15
	invalid = append(invalid, code.jump(0x85))
	code.emit(0xb8, byte(runtimeabi.ExecStatusStaleHandleV1), 0, 0, 0, 0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitKernelSurfaceJoinRouteV1(code *nativeCodeV1, surface bool) {
	if !surface {
		emitUnavailableBatchJoinV1(code)
		return
	}
	invalid := make([]int, 0, 3)
	code.emit(0x48, 0x85, 0xff)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0x48, 0x85, 0xd2)
	invalid = append(invalid, code.jump(0x84))
	code.emit(0xf6, 0xc2, 0x0f)
	invalid = append(invalid, code.jump(0x85))
	code.namedAlignedCall(executionKernelSurfaceJoinSymbolV1)
	code.emit(0xc3)
	invalidAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidArgumentV1), 0, 0, 0, 0xc3)
	code.patch(invalid, invalidAt)
}

func emitKernelShutdownV1(code *nativeCodeV1, surface bool) {
	busy := make([]int, 0, 1)
	stateFailure := make([]int, 0, 4)
	code.namedDataLEA([]byte{0x48, 0x8d, 0x15}, executionKernelRuntimeGlobalSymbolV1, 0)
	code.emit(0x83, 0x7a, executionKernelDomainLiveOffsetV1, 0x00)
	busy = append(busy, code.jump(0x85))
	if surface {
		code.namedAlignedCall(executionKernelSurfaceShutdownSymbolV1)
		code.emit(0x85, 0xc0)
		surfaceOK := code.jump(0x84)
		code.emit(0xc3)
		code.patch([]int{surfaceOK}, len(code.buf))
		code.namedDataLEA([]byte{0x48, 0x8d, 0x15}, executionKernelRuntimeGlobalSymbolV1, 0)
	}
	code.emit(0x48, 0x8b, 0x42, executionKernelDomainControlOffsetV1)
	code.emit(0x48, 0x85, 0xc0)
	noDomain := code.jump(0x84)
	code.emit(0x48, 0xb9, 0x02, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00)
	code.emit(0x48, 0x39, 0xc8)
	closedDomain := code.jump(0x84)
	code.emit(0x48, 0xb9, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00)
	code.emit(0x48, 0x39, 0xc8)
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0x48, 0xb9, 0x02, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00)
	code.emit(0xf0, 0x48, 0x0f, 0xb1, 0x4a, executionKernelDomainControlOffsetV1)
	stateFailure = append(stateFailure, code.jump(0x85))
	domainClosedAt := len(code.buf)
	code.patch([]int{noDomain, closedDomain}, domainClosedAt)
	code.emit(0xb8, 0x02, 0x00, 0x00, 0x00, 0xb9, 0x03, 0x00, 0x00, 0x00, 0xf0, 0x0f, 0xb1, 0x0a)
	stateFailure = append(stateFailure, code.jump(0x85))
	code.emit(0xc7, 0x02, 0x04, 0x00, 0x00, 0x00, 0x31, 0xc0, 0xc3)
	busyAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusBusyV1), 0, 0, 0, 0xc3)
	stateAt := len(code.buf)
	code.emit(0xb8, byte(runtimeabi.ExecStatusInvalidStateV1), 0, 0, 0, 0xc3)
	code.patch(busy, busyAt)
	code.patch(stateFailure, stateAt)
}

func emitRequirementRelocationsV1(code *nativeCodeV1) {
	for _, kind := range []tobj.ObjectContractKindV1{
		tobj.ObjectContractRuntimeOwnerLayoutV1,
		tobj.ObjectContractMemrtKernelExtensionProviderV1,
		tobj.ObjectContractMemrtTypedOwnerBindPhysicalV1,
		tobj.ObjectContractRegistrySchemaV1,
		tobj.ObjectContractKernelCombinedV1,
	} {
		code.emit(0x48, 0x8d, 0x05)
		at := len(code.buf)
		code.emit(0, 0, 0, 0)
		code.relocs = append(code.relocs, tobj.Reloc{
			Kind: tobj.RelocRDataDisp32, At: uint32(at), Name: tobj.ObjectContractKindSymbolV1(kind),
		})
	}
	code.emit(0xc3)
}
