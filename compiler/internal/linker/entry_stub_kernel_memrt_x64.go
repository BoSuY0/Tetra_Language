package linker

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	kernelMemrtEntryFrameBytesV1 = int32(1152)

	kernelMemrtEntryOutputBindingV1  = int32(0)
	kernelMemrtEntryMainResultV1     = int32(16)
	kernelMemrtEntryPriorFSV1        = int32(24)
	kernelMemrtEntryTLSBaseV1        = int32(40)
	kernelMemrtEntryMainPIDV1        = int32(48)
	kernelMemrtEntryScratchV1        = int32(56)
	kernelMemrtEntryExecConfigV1     = int32(64)
	kernelMemrtEntryBootstrapInputV1 = int32(128)
	kernelMemrtEntryRLimitV1         = int32(512)
	kernelMemrtEntryObservedLimitV1  = int32(528)
	kernelMemrtEntrySHSTKStatusV1    = int32(544)
	kernelMemrtEntryShadowMappingV1  = int32(552)
	kernelMemrtEntryInitialSSPV1     = int32(560)
	kernelMemrtEntryRuntimeGlobalV1  = int32(568)
	kernelMemrtEntryConfigurationV1  = int32(576)

	kernelMemrtEntryRequestOwnerMappingV1 = int32(584)
	kernelMemrtEntryIslandOwnerMappingV1  = int32(592)
	kernelMemrtEntryRuntimeOwnerMappingV1 = int32(600)
	kernelMemrtEntryRuntimeOwnerPairV1    = int32(608)

	kernelMemrtEntryRequestOwnerDescriptorV1 = int32(640)
	kernelMemrtEntryIslandOwnerDescriptorV1  = int32(736)
	kernelMemrtEntryRuntimeOwnerDescriptorV1 = int32(832)
	kernelMemrtEntryShutdownHandoffV1        = int32(928)

	kernelMemrtConfigurationDomainOwnerDigestV1 = int32(144)
	kernelMemrtConfigurationCombinedDigestV1    = int32(336)
)

type normalStackOriginEntrySitesV2 struct {
	callAt int
	denyAt int
}

// This result keeps the new private patch fields outside the frozen V1 patch
// schema. It is never selected by the production linker.
type runtimeTrustNormalStackOriginEntryStubV2 struct {
	V1                runtimeTrustEntryStubV1
	NormalStackCallAt int
	AdmissionDenyAt   int
}

func emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64NormalStackOriginV2(
	sysExit uint32,
	mainParamSlots int,
	kernelConfig kernelMemrtEntryConfigV1,
) (runtimeTrustNormalStackOriginEntryStubV2, error) {
	sites := normalStackOriginEntrySitesV2{callAt: -1, denyAt: -1}
	v1, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithCandidateHooksV2(
		sysExit, mainParamSlots, kernelConfig, nil, &sites,
	)
	if err != nil {
		return runtimeTrustNormalStackOriginEntryStubV2{}, err
	}
	if sites.callAt <= v1.kernelInitAt+4 || sites.callAt+4 >= sites.denyAt ||
		sites.denyAt+4 >= v1.mainCallAt || sites.callAt <= v1.workerAttachAt ||
		v1.code[sites.callAt-1] != 0xe8 || v1.code[sites.denyAt-1] != 0xe9 {
		return runtimeTrustNormalStackOriginEntryStubV2{},
			fmt.Errorf("normal-stack origin entry site is not after worker and Kernel init")
	}
	return runtimeTrustNormalStackOriginEntryStubV2{
		V1: v1, NormalStackCallAt: sites.callAt, AdmissionDenyAt: sites.denyAt,
	}, nil
}

// emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64 emits the sole combined
// Kernel/memrt bootstrap wrapper. The two 192-byte main-worker records remain
// in the fixed RuntimeGlobal arenas until lifecycle shutdown reaches SEALED.
func emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64(
	sysExit uint32,
	mainParamSlots int,
) (runtimeTrustEntryStubV1, error) {
	return emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
		sysExit,
		mainParamSlots,
		defaultKernelMemrtEntryConfigV1(),
	)
}

func emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
	sysExit uint32,
	mainParamSlots int,
	kernelConfig kernelMemrtEntryConfigV1,
) (runtimeTrustEntryStubV1, error) {
	return emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfigActorBridgeV2(
		sysExit, mainParamSlots, kernelConfig, nil,
	)
}

// A non-nil bridge patch sink selects only the explicit successor emitter.
// The ordinary V1 wrappers pass nil and retain the exact old instruction path.
func emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfigActorBridgeV2(
	sysExit uint32,
	mainParamSlots int,
	kernelConfig kernelMemrtEntryConfigV1,
	actorBridgeSites *actorBridgeEntrySitesV2,
) (runtimeTrustEntryStubV1, error) {
	return emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithCandidateHooksV2(
		sysExit, mainParamSlots, kernelConfig, actorBridgeSites, nil,
	)
}

// The two candidate hooks are separate, mutually exclusive unselected
// experiments. Nil/nil is the byte-for-byte V1 emitter path.
func emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithCandidateHooksV2(
	sysExit uint32,
	mainParamSlots int,
	kernelConfig kernelMemrtEntryConfigV1,
	actorBridgeSites *actorBridgeEntrySitesV2,
	normalStackSites *normalStackOriginEntrySitesV2,
) (runtimeTrustEntryStubV1, error) {
	if actorBridgeSites != nil && normalStackSites != nil {
		return runtimeTrustEntryStubV1{}, fmt.Errorf("combined private entry candidates are unsupported")
	}
	if mainParamSlots != 0 && mainParamSlots != 2 &&
		mainParamSlots != 8 && mainParamSlots != 10 {
		return runtimeTrustEntryStubV1{}, fmt.Errorf(
			"kernel/memrt main ABI arity is %d, want 0, 2, 8, or 10",
			mainParamSlots,
		)
	}
	if err := validateKernelMemrtEntryConfigV1(kernelConfig); err != nil {
		return runtimeTrustEntryStubV1{}, err
	}
	requestOwner, requestOwnerOK := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRequestV2,
		1,
	)
	islandOwner, islandOwnerOK := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
		1,
	)
	runtimeOwner, runtimeOwnerOK := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		1,
	)
	if !requestOwnerOK || !islandOwnerOK || !runtimeOwnerOK {
		return runtimeTrustEntryStubV1{}, fmt.Errorf(
			"kernel/memrt typed-owner shape is unavailable",
		)
	}
	e := &x64.Emitter{}
	fatal := make([]int, 0, 64)

	// The native entry contract starts without a current WorkerLocal. Align the
	// persistent no-return frame to the 64-byte worker-record alignment.
	e.Emit(0x4d, 0x85, 0xff) // test r15,r15
	fatal = append(fatal, e.JnzRel32())
	e.SubRspImm32(kernelMemrtEntryFrameBytesV1)
	e.Emit(0x48, 0x83, 0xe4, 0xc0) // and rsp,-64
	e.XorEaxEax()
	e.Emit(0x48, 0x89, 0xe7) // mov rdi,rsp
	e.MovEcxImm32(uint32(kernelMemrtEntryFrameBytesV1 / 8))
	e.Emit(0xf3, 0x48, 0xab) // rep stosq

	// Close the native CPU/stack capability before the first CALL. The main
	// shadow stack is created only after RLIMIT_STACK is exactly 2 MiB, then
	// SHSTK and WRSS mutation are locked for the process lifetime.
	e.XorEaxEax()
	e.Emit(0x0f, 0xa2) // CPUID(0)
	e.CmpRaxImm32(7)
	fatal = append(fatal, e.JbRel32())
	e.MovEaxImm32(7)
	e.Emit(0x31, 0xc9, 0x0f, 0xa2)    // xor ecx,ecx; CPUID(7,0)
	e.Emit(0xf7, 0xc1, 0x80, 0, 0, 0) // test ecx,CET_SS
	fatal = append(fatal, e.JzRel32())
	emitKernelMemrtStore64Imm32V1(e, kernelMemrtEntryRLimitV1, 2*1024*1024)
	emitKernelMemrtStore64Imm32V1(e, kernelMemrtEntryRLimitV1+8, 2*1024*1024)
	e.Emit(0x31, 0xff)                                              // xor edi,edi
	e.MovEsiImm32(3)                                                // RLIMIT_STACK
	emitKernelMemrtLeaRspV1(e, 2, kernelMemrtEntryRLimitV1)         // rdx
	emitKernelMemrtLeaRspV1(e, 10, kernelMemrtEntryObservedLimitV1) // r10
	e.MovEaxImm32(302)                                              // SYS_prlimit64
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.Emit(0x31, 0xff) // xor edi,edi
	e.MovEsiImm32(3)
	e.XorEdxEdx()
	emitKernelMemrtLeaRspV1(e, 10, kernelMemrtEntryObservedLimitV1)
	e.MovEaxImm32(302)
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	for _, offset := range []int32{
		kernelMemrtEntryObservedLimitV1,
		kernelMemrtEntryObservedLimitV1 + 8,
	} {
		e.MovRaxFromRspDisp(offset)
		e.CmpRaxImm32(2 * 1024 * 1024)
		fatal = append(fatal, e.JnzRel32())
	}

	emitKernelMemrtARCHSHSTKStatusV1(e, kernelMemrtEntrySHSTKStatusV1)
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntrySHSTKStatusV1)
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	emitKernelMemrtARCHSHSTKOperationV1(e, 0x5001, 1) // ENABLE SHSTK
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	emitKernelMemrtARCHSHSTKStatusV1(e, kernelMemrtEntrySHSTKStatusV1)
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntrySHSTKStatusV1)
	e.CmpRaxImm32(1)
	fatal = append(fatal, e.JnzRel32())
	e.Emit(0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	e.TestRaxRax()
	fatal = append(fatal, e.JzRel32())
	e.MovRdxImm64(uint64(1) << 32)
	e.CmpRaxRdx()
	fatal = append(fatal, e.JbRel32())
	e.Emit(0xa8, 0x07) // test al,7
	fatal = append(fatal, e.JnzRel32())
	e.MovMem64RspDispRax(kernelMemrtEntryInitialSSPV1)
	emitKernelMemrtARCHSHSTKOperationV1(e, 0x5003, 3) // LOCK SHSTK|WRSS
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	emitKernelMemrtARCHSHSTKStatusV1(e, kernelMemrtEntrySHSTKStatusV1)
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntrySHSTKStatusV1)
	e.CmpRaxImm32(1)
	fatal = append(fatal, e.JnzRel32())
	for _, operation := range []struct {
		code uint32
		mask uint32
	}{{0x5002, 1}, {0x5001, 2}} {
		emitKernelMemrtARCHSHSTKOperationV1(e, operation.code, operation.mask)
		e.Emit(0x48, 0x83, 0xf8, 0xff) // cmp rax,-EPERM
		fatal = append(fatal, e.JnzRel32())
	}
	emitKernelMemrtARCHSHSTKStatusV1(e, kernelMemrtEntrySHSTKStatusV1)
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntrySHSTKStatusV1)
	e.CmpRaxImm32(1)
	fatal = append(fatal, e.JnzRel32())
	e.Emit(0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	e.MovRdxFromRspDisp(kernelMemrtEntryInitialSSPV1)
	e.CmpRaxRdx()
	fatal = append(fatal, e.JnzRel32())

	// Reserve the fixed 8,192-byte RuntimeGlobal-owned WorkerShadow mapping.
	// Anonymous mmap supplies the required-zero inactive rows and page tail.
	e.Emit(0x31, 0xff) // xor edi,edi
	e.MovEsiImm32(8192)
	e.MovEdxImm32(3)                                 // PROT_READ|PROT_WRITE
	e.Emit(0x41, 0xba, 0x22, 0, 0, 0)                // mov r10d,MAP_PRIVATE|MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8,-1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d,r9d
	e.MovEaxImm32(9)                                 // SYS_mmap
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	e.TestRaxRax()
	fatal = append(fatal, e.JleRel32())
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
	fatal = append(fatal, e.JnzRel32())
	e.MovMem64RspDispRax(kernelMemrtEntryShadowMappingV1)
	e.MovRdiRax()
	e.Emit(0x48, 0xc7, 0x07, 1, 0, 0, 0)    // worker generation 1
	e.Emit(0x48, 0xc7, 0x47, 8, 1, 0, 0, 0) // physical ID 1
	e.MovRaxFromRspDisp(kernelMemrtEntryInitialSSPV1)
	e.Emit(0x48, 0x89, 0x47, 32)                  // saved SSP
	e.Emit(0x48, 0x89, 0xc1)                      // mov rcx,rax
	e.Emit(0x48, 0x83, 0xe9, 1)                   // sub rcx,1
	e.Emit(0x48, 0x81, 0xe1, 0, 0xf0, 0xff, 0xff) // and rcx,-4096
	e.Emit(0x48, 0x81, 0xe9, 0, 0xf0, 0x1f, 0)    // sub rcx,2 MiB-4096
	e.Emit(0x48, 0x89, 0x4f, 16)                  // shadow base
	e.Emit(0x48, 0xc7, 0x47, 24, 0, 0, 0x20, 0)   // shadow extent 2 MiB
	e.Emit(0x48, 0xc7, 0x47, 48, 1, 0, 0, 0)      // context generation 1
	e.Emit(0x48, 0xc7, 0x47, 56, 3, 0, 0, 0)      // ACTIVE_NO_TOKEN
	runtimeGlobalAt := e.LeaRaxRipDisp()
	e.MovMem64RspDispRax(kernelMemrtEntryRuntimeGlobalV1)
	e.MovRcxFromRspDisp(kernelMemrtEntryShadowMappingV1)
	e.Emit(0x48, 0x89, 0x48, 48)                // RuntimeGlobal.shadow mapping
	e.Emit(0x48, 0xc7, 0x40, 56, 0, 0x20, 0, 0) // mapping bytes 8192
	e.Emit(0x48, 0xc7, 0x40, 64, 1, 0, 0, 0)    // mapping generation 1
	configurationAddressAt := e.LeaRaxRipDisp()
	e.MovMem64RspDispRax(kernelMemrtEntryConfigurationV1)

	// Capture the actual inherited FS base. Passing a literal zero to the main
	// worker attach entry is forbidden even when the captured base is zero.
	e.MovEdiImm32(0x1003)                                    // ARCH_GET_FS
	emitKernelMemrtLeaRspV1(e, 6, kernelMemrtEntryPriorFSV1) // rsi
	e.MovEaxImm32(158)                                       // SYS_arch_prctl
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())

	// The combined coordinator identity belongs only to the process main thread.
	e.MovEaxImm32(39) // SYS_getpid
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JleRel32())
	e.MovMem64RspDispRax(kernelMemrtEntryMainPIDV1)
	e.MovEaxImm32(186) // SYS_gettid
	e.Syscall()
	e.MovRcxFromRspDisp(kernelMemrtEntryMainPIDV1)
	e.CmpRaxRcx()
	fatal = append(fatal, e.JnzRel32())

	// Reserve the exact RuntimeGlobal main-worker rows before the lifecycle
	// claim. r13 is WorkerBinding row zero; r14 is WorkerLocal row zero.
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeGlobalV1)
	e.Emit(0x4c, 0x8d, 0xa8) // lea r13,[rax+binding arena]
	emitKernelMemrtUint32V1(
		e,
		uint32(runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1),
	)
	e.Emit(0x4c, 0x8d, 0xb0) // lea r14,[rax+WorkerLocal arena]
	emitKernelMemrtUint32V1(
		e,
		uint32(runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1),
	)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	for _, field := range []struct {
		offset int32
		value  int32
	}{
		{0, 1}, {4, 192}, {8, 1}, {12, 1},
	} {
		e.MovMem32RdiDispImm32(field.offset, field.value)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{24, 1}, {32, 1},
	} {
		e.MovRaxImm64(field.value)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.Emit(0x4c, 0x89, 0xf0) // mov rax,r14
	e.MovMem64RdiDispRax(56)

	e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	e.Emit(0x4c, 0x89, 0xf0) // mov rax,r14
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeGlobalV1)
	e.MovMem64RdiDispRax(8)
	e.Emit(0x4c, 0x89, 0xe8) // mov rax,r13
	e.MovMem64RdiDispRax(16)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{24, 1}, {64, 1}, {184, 1},
	} {
		e.MovRaxImm64(field.value)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovMem32RdiDispImm32(76, 1)
	e.MovMem32RdiDispImm32(80, 192)
	e.MovRaxFromRspDisp(kernelMemrtEntryShadowMappingV1)
	e.MovMem64RdiDispRax(176)

	// Bind the selected profile digests before the coordinator authenticates
	// the unpublished record. It receives only the three exact arena pointers.
	profileAddressAt := e.LeaRaxRipDisp()
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	for _, digest := range []struct {
		source      int32
		destination int32
	}{
		{48, 80}, {80, 112}, {112, 144},
	} {
		for offset := int32(0); offset < 32; offset += 8 {
			emitKernelMemrtLoadRdxFromRaxV1(e, digest.source+offset)
			e.MovMem64RdiDispRdx(digest.destination + offset)
		}
	}
	e.Emit(0x4c, 0x89, 0xe8) // mov rax,r13
	e.MovMem64RspDispRax(kernelMemrtEntryBootstrapInputV1)
	e.Emit(0x4c, 0x89, 0xf0) // mov rax,r14
	e.MovMem64RspDispRax(kernelMemrtEntryBootstrapInputV1 + 8)
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeGlobalV1)
	e.MovMem64RspDispRax(kernelMemrtEntryBootstrapInputV1 + 16)

	// Claim lifecycle generation one and initialize Memory without attaching the
	// main worker. The coordinator returns the exact process domain/authority pair.
	e.MovEdiImm32(1)
	emitKernelMemrtLeaRspV1(e, 6, kernelMemrtEntryOutputBindingV1) // rsi
	coordinatorEnterAt := e.CallRel32()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntryOutputBindingV1)
	e.MovRdxImm64(0x0000000100000001)
	e.CmpRaxRdx()
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntryOutputBindingV1 + 8)
	e.TestRaxRax()
	fatal = append(fatal, e.JzRel32())

	// Map every Execution-owned owner arena, initialize its exact zero-based
	// image, and bind REQUEST, ISLAND, then RUNTIME before opening handle 1.
	emitKernelMemrtOwnerMappingV1(
		e, &fatal,
		runtimeabi.MemoryTypedOwnerRequestMappingBytesV2,
		kernelMemrtEntryRequestOwnerMappingV1,
	)
	emitKernelMemrtOwnerMappingV1(
		e, &fatal,
		runtimeabi.MemoryTypedOwnerIslandMappingBytesV2,
		kernelMemrtEntryIslandOwnerMappingV1,
	)
	emitKernelMemrtOwnerMappingV1(
		e, &fatal,
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2,
		kernelMemrtEntryRuntimeOwnerMappingV1,
	)
	var typedOwnerDigestAt [5]int
	typedOwnerDigestAt[0] = emitKernelMemrtDynamicOwnerHeaderV1(
		e,
		kernelMemrtEntryRequestOwnerMappingV1,
		requestOwner,
		16,
	)
	typedOwnerDigestAt[1] = emitKernelMemrtDynamicOwnerHeaderV1(
		e,
		kernelMemrtEntryIslandOwnerMappingV1,
		islandOwner,
		96,
	)
	fatal = append(
		fatal,
		emitKernelMemrtRuntimeOwnerRowsV1(e, kernelMemrtEntryRuntimeOwnerMappingV1),
	)

	var typedOwnerBindAt [3]int
	typedOwnerBindAt[0], typedOwnerDigestAt[2] = emitKernelMemrtOwnerDescriptorCallV1(
		e,
		kernelMemrtEntryRequestOwnerDescriptorV1,
		kernelMemrtEntryRequestOwnerMappingV1,
		4096,
		requestOwner,
	)
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	typedOwnerBindAt[1], typedOwnerDigestAt[3] = emitKernelMemrtOwnerDescriptorCallV1(
		e,
		kernelMemrtEntryIslandOwnerDescriptorV1,
		kernelMemrtEntryIslandOwnerMappingV1,
		4096,
		islandOwner,
	)
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	typedOwnerBindAt[2], typedOwnerDigestAt[4] = emitKernelMemrtOwnerDescriptorCallV1(
		e,
		kernelMemrtEntryRuntimeOwnerDescriptorV1,
		kernelMemrtEntryRuntimeOwnerMappingV1,
		0,
		runtimeOwner,
	)
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())

	// domain_open8 receives its two stack parameters in the canonical SysV
	// positions. The out16 record is in the persistent entry frame.
	e.SubRspImm32(16)
	emitKernelMemrtStore64Imm32V1(
		e,
		0,
		uint32(runtimeabi.MemoryRuntimeKernelBudgetBytesV2),
	)
	emitKernelMemrtLeaRspV1(
		e,
		0,
		kernelMemrtEntryRuntimeOwnerPairV1+16,
	)
	e.MovMem64RspDispRax(8)
	e.MovRaxFromRspDisp(kernelMemrtEntryOutputBindingV1 + 16)
	e.MovRdiRax()
	e.MovRsiFromRspDisp(kernelMemrtEntryOutputBindingV1 + 24)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainExternalV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovR8dImm32(1)
	e.MovR9dImm32(1)
	domainOpenAt := e.CallRel32()
	e.AddRspImm32(16)
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	for _, offset := range []int32{
		kernelMemrtEntryRuntimeOwnerPairV1,
		kernelMemrtEntryRuntimeOwnerPairV1 + 8,
	} {
		e.MovRaxFromRspDisp(offset)
		e.TestRaxRax()
		fatal = append(fatal, e.JzRel32())
	}

	// Publish the complete pair into row zero before the release ACTIVE CAS.
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeOwnerMappingV1)
	e.MovRdiRax()
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeOwnerPairV1)
	e.MovMem64RdiDispRax(16)
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeOwnerPairV1 + 8)
	e.MovMem64RdiDispRax(24)
	e.MovEaxImm32(1)
	e.MovEcxImm32(2)
	e.Emit(0xf0, 0x0f, 0xb1, 0x0f) // lock cmpxchg dword [rdi],ecx
	fatal = append(fatal, e.JnzRel32())

	// RuntimeGlobal retains the exact mapping identities through terminal proof.
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeGlobalV1)
	e.MovRdiRax()
	for _, field := range []struct {
		stackOffset  int32
		globalOffset int32
	}{
		{kernelMemrtEntryRuntimeOwnerPairV1, 72},
		{kernelMemrtEntryRuntimeOwnerPairV1 + 8, 80},
		{kernelMemrtEntryRuntimeOwnerMappingV1, 96},
		{kernelMemrtEntryRequestOwnerMappingV1, 112},
		{kernelMemrtEntryIslandOwnerMappingV1, 128},
	} {
		e.MovRaxFromRspDisp(field.stackOffset)
		e.MovMem64RdiDispRax(field.globalOffset)
	}
	for _, field := range []struct {
		value        uint64
		globalOffset int32
	}{
		{1, 88},
		{runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2, 104},
		{runtimeabi.MemoryTypedOwnerRequestMappingBytesV2, 120},
		{runtimeabi.MemoryTypedOwnerIslandMappingBytesV2, 136},
		{0x0e, 144},
	} {
		e.MovRaxImm64(field.value)
		e.MovMem64RdiDispRax(field.globalOffset)
	}

	// Add only the exact Memory-owned fields after process-root publication.
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.MovRaxFromRspDisp(kernelMemrtEntryOutputBindingV1)
	e.MovMem64RdiDispRax(64)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(72)
	e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	e.MovRaxFromRspDisp(kernelMemrtEntryOutputBindingV1)
	e.MovMem64RdiDispRax(88)
	if actorBridgeSites != nil {
		// Row 0 is ACTIVE and RuntimeGlobal's three-owner mask is 0x0e.
		// WorkerLocal rows are reserved but neither R15 nor FS is installed.
		// The bridge alone publishes the fourth owner after the real Actor
		// typed-owner bind; this stub verifies the result and never rewrites it.
		e.Emit(0x4d, 0x85, 0xff) // test r15,r15
		fatal = append(fatal, e.JnzRel32())
		e.Emit(0x48, 0x89, 0xe7) // mov rdi,rsp: retained 64-aligned frame
		actorBridgeSites.callAt = e.CallRel32()
		e.TestEaxEax()
		fatal = append(fatal, e.JnzRel32())
		e.Emit(0x4d, 0x85, 0xff) // the bridge must preserve pre-attach R15=0
		fatal = append(fatal, e.JnzRel32())
		e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeGlobalV1)
		e.TestRaxRax()
		fatal = append(fatal, e.JzRel32())
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(144)
		e.CmpRaxImm32(0x0f)
		fatal = append(fatal, e.JnzRel32())
		// No Actor terminal proof or six-rank shutdown exists yet. Even an
		// accidentally selected V2 stub cannot attach a worker, call user
		// main, or enter the inherited three-owner shutdown path.
		actorBridgeSites.denyAt = e.JmpRel32()
		fatal = append(fatal, actorBridgeSites.denyAt)
	}

	// r15 becomes the stable WorkerLocal before the authenticated Memory attach.
	e.Emit(0x4d, 0x89, 0xf7) // mov r15,r14
	e.MovEdiImm32(1)
	e.MovRsiFromRspDisp(kernelMemrtEntryOutputBindingV1)
	e.Emit(0x4c, 0x89, 0xfa) // mov rdx,r15
	e.MovRcxFromRspDisp(kernelMemrtEntryPriorFSV1)
	e.MovR8dImm32(1) // CURRENT_MAIN
	workerAttachAt := e.CallRel32()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.TestRdxRdx()
	fatal = append(fatal, e.JzRel32())
	emitKernelMemrtStoreRdxRspV1(e, kernelMemrtEntryTLSBaseV1)

	// Require the installed FS identity without decoding Memory-owned control.
	e.MovEdiImm32(0x1003) // ARCH_GET_FS
	emitKernelMemrtLeaRspV1(e, 6, kernelMemrtEntryScratchV1)
	e.MovEaxImm32(158)
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntryScratchV1)
	e.MovRdxFromRspDisp(kernelMemrtEntryTLSBaseV1)
	e.CmpRaxRdx()
	fatal = append(fatal, e.JnzRel32())
	emitKernelMemrtLoadFSRaxV1(e, 0)
	e.CmpRaxRdx()
	fatal = append(fatal, e.JnzRel32())
	emitKernelMemrtLoadFSRaxV1(e, 16)
	e.CmpRaxImm32(1)
	fatal = append(fatal, e.JnzRel32())
	emitKernelMemrtLoadFSRaxV1(e, 24)
	e.MovRcxFromRspDisp(kernelMemrtEntryOutputBindingV1)
	e.CmpRaxRcx()
	fatal = append(fatal, e.JnzRel32())
	emitKernelMemrtLoadFSRaxV1(e, 32)
	e.MovRcxRax()
	e.MovRaxR15()
	e.CmpRaxRcx()
	fatal = append(fatal, e.JnzRel32())

	// Bind returned Memory fields, then publish the exact worker state sequence.
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.MovRaxFromRspDisp(kernelMemrtEntryTLSBaseV1)
	e.MovMem64RdiDispRax(40)
	emitKernelMemrtLoadFSRaxV1(e, 8)
	e.TestRaxRax()
	fatal = append(fatal, e.JzRel32())
	e.MovMem64RdiDispRax(48)
	e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	e.MovMem64RdiDispRax(56)
	emitKernelMemrtLoadFSRaxV1(e, 368)
	e.TestRaxRax()
	fatal = append(fatal, e.JzRel32())
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.MovMem64RdiDispRax(176)
	for _, transition := range [][2]uint32{{1, 2}, {2, 3}, {3, 4}} {
		emitKernelMemrtBindingCASR13V1(e, 8, transition[0], transition[1])
		fatal = append(fatal, e.JnzRel32())
	}

	// Kernel READY is published only after the combined main worker is READY.
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+0, 1)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+4, 64)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+8, kernelConfig.CPUCap)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+12, kernelConfig.DomainFlags)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+16, 8192)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+20, 256)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+24, 32768)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+28, 1024)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+32, 4096)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryExecConfigV1+36, 4)
	emitKernelMemrtLeaRspV1(e, 7, kernelMemrtEntryExecConfigV1) // rdi
	e.MovEsiImm32(64)
	kernelInitAt := e.CallRel32()
	e.TestEaxEax()
	fatal = append(fatal, e.JnzRel32())
	privacyContextAt := 0
	if mainParamSlots == 8 || mainParamSlots == 10 {
		e.MovEdiImm32(0)
		emitKernelMemrtLeaRspV1(e, 6, kernelMemrtEntryExecConfigV1) // rsi
		e.MovEdxImm32(64)
		privacyContextAt = e.CallRel32()
		e.TestEaxEax()
		fatal = append(fatal, e.JnzRel32())
	}
	if normalStackSites != nil {
		// At this site the main Memory worker is attached, FS was read back,
		// worker READY is published, and real Kernel init returned success.
		// The private stage receives only this retained frame. It consumes
		// the Kernel-owned generation, creates and aborts one normal stack.
		e.Emit(0x48, 0x89, 0xe7) // mov rdi,rsp
		normalStackSites.callAt = e.CallRel32()
		e.TestEaxEax()
		fatal = append(fatal, e.JnzRel32())
		// No shadow stack, clone, or reclaim proof exists. Even a successful
		// probe cannot call user main or enter inherited shutdown.
		normalStackSites.denyAt = e.JmpRel32()
		fatal = append(fatal, normalStackSites.denyAt)
	}

	mainStackBytes := int32(0)
	if mainParamSlots == 2 {
		e.Emit(0x48, 0x8b, 0x3c, 0x24)       // mov rdi,[rsp]
		e.Emit(0x48, 0x8b, 0x74, 0x24, 0x08) // mov rsi,[rsp+8]
	} else if mainParamSlots == 8 {
		mainStackBytes = 16
		e.SubRspImm32(mainStackBytes)
		for index := int32(6); index < 8; index++ {
			e.MovRaxFromRspDisp(
				mainStackBytes + kernelMemrtEntryExecConfigV1 + index*8,
			)
			e.MovMem64RspDispRax((index - 6) * 8)
		}
		e.MovRaxFromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1)
		e.MovRdiRax()
		e.MovRsiFromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 8)
		e.MovRdxFromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 16)
		e.MovRcxFromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 24)
		e.MovR8FromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 32)
		e.MovR9FromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 40)
	} else if mainParamSlots == 10 {
		mainStackBytes = 32
		e.SubRspImm32(mainStackBytes)
		for index := int32(4); index < 8; index++ {
			e.MovRaxFromRspDisp(
				mainStackBytes + kernelMemrtEntryExecConfigV1 + index*8,
			)
			e.MovMem64RspDispRax((index - 4) * 8)
		}
		e.MovRaxFromRspDisp(mainStackBytes + kernelMemrtEntryOutputBindingV1)
		e.MovRdiRax()
		e.MovRsiFromRspDisp(mainStackBytes + kernelMemrtEntryOutputBindingV1 + 8)
		e.MovRdxFromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1)
		e.MovRcxFromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 8)
		e.MovR8FromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 16)
		e.MovR9FromRspDisp(mainStackBytes + kernelMemrtEntryExecConfigV1 + 24)
	}
	mainCallAt := e.CallRel32()
	if mainStackBytes != 0 {
		e.AddRspImm32(mainStackBytes)
	}
	e.MovMem64RspDispRax(kernelMemrtEntryMainResultV1)

	// Tetra code owns the general callee-saved registers. Reload the retained
	// main-worker rows before native shutdown instead of trusting r13-r15 across
	// the product entry call.
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeGlobalV1)
	e.Emit(0x4c, 0x8d, 0xa8) // lea r13,[rax+binding arena]
	emitKernelMemrtUint32V1(
		e,
		uint32(runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1),
	)
	e.Emit(0x4c, 0x8d, 0xb0) // lea r14,[rax+WorkerLocal arena]
	emitKernelMemrtUint32V1(
		e,
		uint32(runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1),
	)
	e.Emit(0x4d, 0x89, 0xf7) // mov r15,r14

	// The retained main worker owns shutdown. Kernel closes first; Memory then
	// restores the captured FS before lifecycle freeze and terminal sealing.
	kernelShutdownAt := e.CallRel32()
	e.TestEaxEax()
	fatal = append(fatal, e.JnzRel32())

	// Close the sole Runtime-owned external domain while Memory is ACTIVE. The
	// terminal Runtime owner row remains QUIESCING with a cleared capability pair
	// so the coordinator can authenticate it without dereferencing Memory root.
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeOwnerMappingV1)
	e.MovRdiRax()
	e.MovEaxImm32(2)               // ACTIVE
	e.MovEcxImm32(3)               // QUIESCING
	e.Emit(0xf0, 0x0f, 0xb1, 0x0f) // lock cmpxchg dword [rdi],ecx
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeOwnerPairV1)
	e.MovRdiRax()
	e.MovRsiFromRspDisp(kernelMemrtEntryRuntimeOwnerPairV1 + 8)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovEcxImm32(1)
	e.MovR8dImm32(1)
	domainCloseAt := e.CallRel32()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntryRuntimeOwnerMappingV1)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(16)
	e.MovMem64RdiDispRax(24)

	// Preserve the exact terminal REQUEST, ISLAND and RUNTIME mapping facts and
	// their final-union class digests in one fixed Execution-owned handoff. The
	// coordinator validates every field before use.
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryShutdownHandoffV1+0, 1)
	emitKernelMemrtStore32ImmV1(e, kernelMemrtEntryShutdownHandoffV1+4, 192)
	emitKernelMemrtStore64Imm32V1(e, kernelMemrtEntryShutdownHandoffV1+8, 0x0e)
	emitKernelMemrtStore64Imm32V1(e, kernelMemrtEntryShutdownHandoffV1+16, 0x1c)
	var shutdownOwnerBaseAt [3]int
	for index, mapping := range []struct {
		source int32
		base   int32
		bytes  uint32
	}{
		{kernelMemrtEntryRequestOwnerMappingV1, 24, runtimeabi.MemoryTypedOwnerRequestMappingBytesV2},
		{kernelMemrtEntryIslandOwnerMappingV1, 48, runtimeabi.MemoryTypedOwnerIslandMappingBytesV2},
		{kernelMemrtEntryRuntimeOwnerMappingV1, 72, runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2},
	} {
		shutdownOwnerBaseAt[index] = len(e.Buf) + 4
		e.MovRaxFromRspDisp(mapping.source)
		e.MovMem64RspDispRax(kernelMemrtEntryShutdownHandoffV1 + mapping.base)
		emitKernelMemrtStore64Imm32V1(
			e,
			kernelMemrtEntryShutdownHandoffV1+mapping.base+8,
			mapping.bytes,
		)
		emitKernelMemrtStore64Imm32V1(
			e,
			kernelMemrtEntryShutdownHandoffV1+mapping.base+16,
			1,
		)
	}
	for _, digest := range []struct {
		source      int32
		destination int32
	}{
		{kernelMemrtEntryRequestOwnerDescriptorV1 + 64, 96},
		{kernelMemrtEntryIslandOwnerDescriptorV1 + 64, 128},
		{kernelMemrtEntryRuntimeOwnerDescriptorV1 + 64, 160},
	} {
		for word := int32(0); word < 32; word += 8 {
			e.MovRaxFromRspDisp(digest.source + word)
			e.MovMem64RspDispRax(
				kernelMemrtEntryShutdownHandoffV1 + digest.destination + word,
			)
		}
	}

	emitKernelMemrtBindingCASR13V1(e, 8, 4, 5)
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntryTLSBaseV1)
	e.MovRdiRax()
	e.MovEsiImm32(1) // CURRENT
	workerDetachAt := e.CallRel32()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.MovEdiImm32(0x1003) // ARCH_GET_FS
	emitKernelMemrtLeaRspV1(e, 6, kernelMemrtEntryScratchV1)
	e.MovEaxImm32(158)
	e.Syscall()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.MovRaxFromRspDisp(kernelMemrtEntryScratchV1)
	e.MovRcxFromRspDisp(kernelMemrtEntryPriorFSV1)
	e.CmpRaxRcx()
	fatal = append(fatal, e.JnzRel32())
	e.XorEaxEax()
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	for _, offset := range []int32{40, 48, 64, 72, 176} {
		e.MovMem64RdiDispRax(offset)
	}
	e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	for _, offset := range []int32{56, 88, 168} {
		e.MovMem64RdiDispRax(offset)
	}
	e.MovEdiImm32(2)
	emitKernelMemrtLeaRspV1(e, 6, kernelMemrtEntryShutdownHandoffV1) // rsi
	coordinatorShutdownAt := e.CallRel32()
	e.TestRaxRax()
	fatal = append(fatal, e.JnzRel32())
	e.Emit(0x45, 0x31, 0xff) // xor r15d,r15d after SEALED
	e.MovRaxFromRspDisp(kernelMemrtEntryMainResultV1)
	e.MovRdiRax()
	e.MovEaxImm32(sysExit)
	e.Syscall()

	fatalAt := len(e.Buf)
	e.MovEdiImm32(70)
	e.MovEaxImm32(sysExit)
	e.Syscall()
	for _, at := range fatal {
		if err := x64.PatchRel32(e.Buf, at, fatalAt); err != nil {
			return runtimeTrustEntryStubV1{}, err
		}
	}
	return runtimeTrustEntryStubV1{
		code: e.Buf, mainCallAt: mainCallAt,
		coordinatorEnterAt: coordinatorEnterAt, coordinatorShutdownAt: coordinatorShutdownAt,
		kernelInitAt: kernelInitAt, kernelShutdownAt: kernelShutdownAt,
		workerAttachAt: workerAttachAt, workerDetachAt: workerDetachAt,
		profileAddressAt: profileAddressAt, configurationAddressAt: configurationAddressAt,
		runtimeGlobalAt: runtimeGlobalAt, typedOwnerBindAt: typedOwnerBindAt,
		typedOwnerDigestAt: typedOwnerDigestAt, shutdownOwnerBaseAt: shutdownOwnerBaseAt,
		domainOpenAt: domainOpenAt, domainCloseAt: domainCloseAt,
		privacyContextAt: privacyContextAt,
	}, nil
}

func emitKernelMemrtOwnerMappingV1(
	e *x64.Emitter,
	fatal *[]int,
	mappingBytes uint32,
	outputOffset int32,
) {
	e.Emit(0x31, 0xff) // xor edi,edi
	e.MovEsiImm32(mappingBytes)
	e.MovEdxImm32(3)                                 // PROT_READ|PROT_WRITE
	e.Emit(0x41, 0xba, 0x22, 0, 0, 0)                // MAP_PRIVATE|MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8,-1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d,r9d
	e.MovEaxImm32(9)                                 // SYS_mmap
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	e.TestRaxRax()
	*fatal = append(*fatal, e.JleRel32())
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
	*fatal = append(*fatal, e.JnzRel32())
	e.MovMem64RspDispRax(outputOffset)
}

func emitKernelMemrtDynamicOwnerHeaderV1(
	e *x64.Emitter,
	mappingOffset int32,
	descriptor runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
	freeNextOffset uint32,
) int {
	e.MovRaxFromRspDisp(mappingOffset)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		value  int32
	}{
		{0, 1},
		{4, 4096},
		{8, int32(descriptor.ResolverClass)},
		{12, int32(descriptor.RowBytes)},
		{16, int32(descriptor.RowCount)},
		{64, int32(freeNextOffset)},
	} {
		e.MovMem32RdiDispImm32(field.offset, field.value)
	}
	e.MovRaxImm64(descriptor.ArenaGeneration)
	e.MovMem64RdiDispRax(56)
	digestAddressAt := e.LeaRaxRipDisp()
	for offset := int32(0); offset < 32; offset += 8 {
		emitKernelMemrtLoadRdxFromRaxV1(e, offset)
		e.MovMem64RdiDispRdx(72 + offset)
	}
	return digestAddressAt
}

func emitKernelMemrtRuntimeOwnerRowsV1(e *x64.Emitter, mappingOffset int32) int {
	e.MovRaxFromRspDisp(mappingOffset)
	e.MovRdiRax()
	for ordinal := int32(0); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		e.MovMem32RdiDispImm32(
			ordinal*runtimeabi.RuntimeDomainOwnerSlotBytesV1+4,
			ordinal,
		)
	}
	e.XorEaxEax() // canonical FREE
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x0f, 0xb1, 0x0f) // lock cmpxchg dword [rdi],ecx
	failed := e.JnzRel32()
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(8)
	emitKernelMemrtCopyConfigurationDigestToRdiV1(
		e,
		kernelMemrtConfigurationCombinedDigestV1,
		32,
	)
	return failed
}

func emitKernelMemrtOwnerDescriptorCallV1(
	e *x64.Emitter,
	descriptorOffset int32,
	mappingOffset int32,
	rowBaseAddend int32,
	descriptor runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
) (int, int) {
	for _, field := range []struct {
		offset int32
		value  uint32
	}{
		{0, runtimeabi.MemoryTypedOwnerDirectoryABIVersionV2},
		{4, runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2},
		{8, uint32(descriptor.ResolverClass)},
		{12, descriptor.OwnerKindMask},
		{32, descriptor.ArenaBytes},
		{36, descriptor.RowBytes},
		{40, descriptor.RowCount},
		{44, descriptor.StateOffset},
		{48, descriptor.GenerationOffset},
		{52, descriptor.DomainOffset},
		{56, descriptor.AuthorityOffset},
		{60, descriptor.ResolverProfile},
	} {
		emitKernelMemrtStore32ImmV1(e, descriptorOffset+field.offset, field.value)
	}
	e.MovRaxFromRspDisp(mappingOffset)
	if rowBaseAddend != 0 {
		e.AddRaxImm32(rowBaseAddend)
	}
	e.MovMem64RspDispRax(descriptorOffset + 16)
	e.MovRaxImm64(descriptor.ArenaGeneration)
	e.MovMem64RspDispRax(descriptorOffset + 24)
	digestAddressAt := e.LeaRaxRipDisp()
	for offset := int32(0); offset < 32; offset += 8 {
		emitKernelMemrtLoadRdxFromRaxV1(e, offset)
		emitKernelMemrtStoreRdxRspV1(e, descriptorOffset+64+offset)
	}
	emitKernelMemrtLeaRspV1(e, 7, descriptorOffset)
	e.MovEsiImm32(runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2)
	return e.CallRel32(), digestAddressAt
}

func emitKernelMemrtCopyConfigurationDigestToRdiV1(
	e *x64.Emitter,
	sourceOffset int32,
	destinationOffset int32,
) {
	e.MovRaxFromRspDisp(kernelMemrtEntryConfigurationV1)
	for offset := int32(0); offset < 32; offset += 8 {
		emitKernelMemrtLoadRdxFromRaxV1(e, sourceOffset+offset)
		e.MovMem64RdiDispRdx(destinationOffset + offset)
	}
}

func emitKernelMemrtLeaRspV1(e *x64.Emitter, register byte, offset int32) {
	// lea r64,[rsp+disp32], where register is the low three-bit destination.
	rex := byte(0x48)
	if register >= 8 {
		rex |= 0x04
	}
	e.Emit(rex, 0x8d, 0x84|((register&7)<<3), 0x24)
	emitKernelMemrtUint32V1(e, uint32(offset))
}

func emitKernelMemrtStore32ImmV1(e *x64.Emitter, offset int32, value uint32) {
	e.Emit(0xc7, 0x84, 0x24)
	emitKernelMemrtUint32V1(e, uint32(offset))
	emitKernelMemrtUint32V1(e, value)
}

func emitKernelMemrtStore64Imm32V1(e *x64.Emitter, offset int32, value uint32) {
	e.Emit(0x48, 0xc7, 0x84, 0x24)
	emitKernelMemrtUint32V1(e, uint32(offset))
	emitKernelMemrtUint32V1(e, value)
}

func emitKernelMemrtLoadRdxFromRaxV1(e *x64.Emitter, offset int32) {
	e.Emit(0x48, 0x8b, 0x90)
	emitKernelMemrtUint32V1(e, uint32(offset))
}

func emitKernelMemrtStoreRdxRspV1(e *x64.Emitter, offset int32) {
	e.Emit(0x48, 0x89, 0x94, 0x24)
	emitKernelMemrtUint32V1(e, uint32(offset))
}

func emitKernelMemrtLoadFSRaxV1(e *x64.Emitter, offset uint32) {
	e.Emit(0x64, 0x48, 0x8b, 0x04, 0x25)
	emitKernelMemrtUint32V1(e, offset)
}

func emitKernelMemrtBindingCASV1(
	e *x64.Emitter,
	offset int32,
	expected uint32,
	desired uint32,
) {
	e.MovEaxImm32(expected)
	e.MovEcxImm32(desired)
	e.Emit(0xf0, 0x0f, 0xb1, 0x8c, 0x24)
	emitKernelMemrtUint32V1(e, uint32(offset))
}

func emitKernelMemrtBindingCASR13V1(
	e *x64.Emitter,
	offset int32,
	expected uint32,
	desired uint32,
) {
	e.MovEaxImm32(expected)
	e.MovEcxImm32(desired)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x8d)
	emitKernelMemrtUint32V1(e, uint32(offset))
}

func emitKernelMemrtUint32V1(e *x64.Emitter, value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	e.Emit(raw[:]...)
}

func emitKernelMemrtARCHSHSTKStatusV1(e *x64.Emitter, outputOffset int32) {
	e.MovEdiImm32(0x5005) // ARCH_SHSTK_STATUS
	emitKernelMemrtLeaRspV1(e, 6, outputOffset)
	e.MovEaxImm32(158) // SYS_arch_prctl
	e.Syscall()
	e.TestRaxRax()
}

func emitKernelMemrtARCHSHSTKOperationV1(e *x64.Emitter, operation, mask uint32) {
	e.MovEdiImm32(operation)
	e.MovEsiImm32(mask)
	e.MovEaxImm32(158) // SYS_arch_prctl
	e.Syscall()
}
