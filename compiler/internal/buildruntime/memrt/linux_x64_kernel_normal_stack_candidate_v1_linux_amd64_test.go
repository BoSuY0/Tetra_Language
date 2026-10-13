//go:build linux && amd64

package memrt

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This local governor is only an executable stage fixture. The actual
// execkernel constructor has a separate closed-wire test. Importing that
// package here would form a production execkernel -> memrt test cycle.
func kernelNormalStackGovernorFixtureForTest(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	obj := &tobj.Object{Target: "linux-x64", Module: "__kernel_normal_stack_governor_fixture_v1",
		CompilerVersion: "tetra-kernel-normal-stack-governor-fixture-v1", RequirementProfile: &profile,
		Data: make([]byte, runtimeabi.KernelNormalStackCandidateGovernorBytesV1)}
	obj.Symbols = append(
		obj.Symbols,
		tobj.Symbol{Name: runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1,
			Section: tobj.SymbolSectionCodeV1, HasSignature: true, ParamSlots: 2, ReturnSlots: 1},
	)
	e.Emit(0x48, 0x83, 0xff, byte(runtimeabi.KernelNormalStackCandidateReactorRowV1))
	badRow := e.JnzRel32()
	e.Emit(0x48, 0x85, 0xf6)
	badGeneration := e.JzRel32()
	leA := e.LeaRaxRipDisp()
	obj.Relocs = append(obj.Relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(leA)})
	e.Emit(0x49, 0x89, 0xc2) // mov r10,rax
	e.XorEaxEax()
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // EMPTY -> LIVE
	busy := e.JnzRel32()
	e.Emit(0x49, 0x89, 0x72, 0x08) // full generation
	e.XorEaxEax()
	e.Ret()
	reserveFailure := len(e.Buf)
	e.MovEaxImm32(1)
	e.Ret()
	for _, at := range []int{badRow, badGeneration, busy} {
		if err := x64.PatchRel32(e.Buf, at, reserveFailure); err != nil {
			t.Fatal(err)
		}
	}
	obj.Symbols = append(
		obj.Symbols,
		tobj.Symbol{
			Name:         runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1,
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(len(e.Buf)),
			HasSignature: true,
			ParamSlots:   1,
			ReturnSlots:  1,
		},
	)
	e.Emit(0x48, 0x85, 0xff)
	zeroToken := e.JzRel32()
	leA = e.LeaRaxRipDisp()
	obj.Relocs = append(obj.Relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(leA)})
	e.Emit(0x49, 0x89, 0xc2)
	e.Emit(0x49, 0x8b, 0x42, 0x08)
	e.Emit(0x48, 0x39, 0xf8)
	wrongToken := e.JnzRel32()
	e.MovEaxImm32(1)
	e.MovEcxImm32(2)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a)
	wrongState := e.JnzRel32()
	e.XorEaxEax()
	e.Ret()
	releaseFailure := len(e.Buf)
	e.MovEaxImm32(1)
	e.Ret()
	for _, at := range []int{zeroToken, wrongToken, wrongState} {
		if err := x64.PatchRel32(e.Buf, at, releaseFailure); err != nil {
			t.Fatal(err)
		}
	}
	obj.Code = e.Buf
	if _, err := tobj.MarshalObject(obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

const (
	kernelStackFixtureRootSlotV1 = "kernel_stack_fixture_root_slot_v1"
	kernelStackFixturePhaseV1    = "kernel_stack_fixture_phase_v1"
	kernelStackFixturePhaseAtV1  = 64
	kernelStackFixtureLedgerAtV1 = kernelStackFixturePhaseAtV1 +
		linuxX64MemoryLifecycleBSSBytes
	kernelStackNativeGenerationV1 uint64 = 0x0000010000000001
)

func kernelNormalStackInstrumentedForTest(t *testing.T, failSyscall int) *tobj.Object {
	t.Helper()
	obj, err := BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	if failSyscall != 0 {
		// This one-instruction replacement is test-only errno injection. It
		// retains the real charge/debit and rollback machine code around it.
		createEnd := obj.Symbols[1].Offset
		pattern := []byte{0xb8, byte(failSyscall), 0, 0, 0, 0x0f, 0x05}
		if bytes.Count(obj.Code[:createEnd], pattern) != 1 {
			t.Fatalf("syscall %d site not unique", failSyscall)
		}
		at := bytes.Index(obj.Code[:createEnd], pattern)
		obj.Code = append([]byte(nil), obj.Code...)
		copy(obj.Code[at:at+7], []byte{0x48, 0xc7, 0xc0, 0xf7, 0xff, 0xff, 0xff}) // mov rax,-9
	}
	original := append([]byte(nil), obj.Data...)
	obj.Data = append(make([]byte, kernelStackFixtureLedgerAtV1), original...)
	obj.BSSBytes, obj.BSSAlign = 0, 0
	for index := range obj.Symbols {
		if obj.Symbols[index].Section == tobj.SymbolSectionDataV1 {
			obj.Symbols[index].Offset += kernelStackFixtureLedgerAtV1
		}
	}
	obj.Symbols = append(obj.Symbols,
		tobj.Symbol{Name: kernelStackFixtureRootSlotV1, Section: tobj.SymbolSectionDataV1},
		tobj.Symbol{Name: kernelStackFixturePhaseV1, Section: tobj.SymbolSectionDataV1,
			Offset: kernelStackFixturePhaseAtV1},
	)
	for index := range obj.Relocs {
		reloc := &obj.Relocs[index]
		switch {
		case reloc.Kind == tobj.RelocDataDisp32 &&
			reloc.Name == runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1:
			reloc.Name = ""
		case reloc.Kind == tobj.RelocDataDisp32 && reloc.Name == "":
			reloc.Addend += kernelStackFixtureLedgerAtV1
		case reloc.Kind == tobj.RelocBSSDisp32 && reloc.Name == "":
			reloc.Kind = tobj.RelocDataDisp32
			reloc.Addend += kernelStackFixturePhaseAtV1
		default:
			t.Fatalf("unexpected candidate relocation: %+v", reloc)
		}
	}
	return obj
}

func TestKernelNormalStackCandidateV1NativeChargeGuardsAbort(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	before, err := tobj.MarshalObject(full)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	service := kernelNormalStackInstrumentedForTest(t, 0)
	governor := kernelNormalStackGovernorFixtureForTest(t)
	stage, err := trustedunits.BuildKernelNormalStackStageCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	main := kernelNormalStackNativeMainForTest(t, root, runtimeabi.MemoryRuntimeV2StatusOK, 0)
	after, err := tobj.MarshalObject(full)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("full Memory provider changed")
	}
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"kernel-normal-stack-charge",
		main,
		full,
		service,
		governor,
		stage,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestKernelNormalStackCandidateV1NativeMmapMprotectRollback(t *testing.T) {
	for _, failSyscall := range []int{linuxSysMmap, linuxSysMprotect} {
		t.Run(
			map[int]string{linuxSysMmap: "mmap", linuxSysMprotect: "mprotect"}[failSyscall],
			func(t *testing.T) {
				full, err := BuildLinuxX64V2FullObject()
				if err != nil {
					t.Fatal(err)
				}
				root := maintenanceExactRootProbeForTest(t, full)
				service := kernelNormalStackInstrumentedForTest(t, failSyscall)
				governor := kernelNormalStackGovernorFixtureForTest(t)
				stage, err := trustedunits.BuildKernelNormalStackStageCandidateV1()
				if err != nil {
					t.Fatal(err)
				}
				main := kernelNormalStackNativeMainForTest(t, root, runtimeabi.MemoryRuntimeV2StatusOSError, 0)
				path := linkMemoryRuntimeObjectsForTest(
					t,
					"kernel-normal-stack-rollback",
					main,
					full,
					service,
					governor,
					stage,
				)
				runLifecycleConcurrentRoundForTest(t, path, 0)
			},
		)
	}
}

func TestKernelNormalStackCandidateV1NativeProcessCaps(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   int
		status runtimeabi.MemoryRuntimeV2StatusCode
	}{
		{"live-count", 1, runtimeabi.MemoryRuntimeV2StatusResourceExhausted},
		{"logical-bytes", 2, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			full, err := BuildLinuxX64V2FullObject()
			if err != nil {
				t.Fatal(err)
			}
			root := maintenanceExactRootProbeForTest(t, full)
			service := kernelNormalStackInstrumentedForTest(t, 0)
			governor := kernelNormalStackGovernorFixtureForTest(t)
			stage, err := trustedunits.BuildKernelNormalStackStageCandidateV1()
			if err != nil {
				t.Fatal(err)
			}
			main := kernelNormalStackNativeMainForTest(t, root, tc.status, tc.mode)
			path := linkMemoryRuntimeObjectsForTest(
				t,
				"kernel-normal-stack-process-cap",
				main,
				full,
				service,
				governor,
				stage,
			)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

func kernelNormalStackNativeMainForTest(t *testing.T, root maintenanceRootProbeForTest,
	expected runtimeabi.MemoryRuntimeV2StatusCode, saturate int) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitMaintenanceLoadExactRootForTest(e, &relocs, root)
	emitTestMovRegReg(e, testRegR15, testRegRax)
	kernelNormalStackInjectRootPhaseForTest(e, &relocs)
	emitWorkerAttachForTest(e, &relocs, 1, 0x1234, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &done)
	emitTestMovRegReg(e, testRegR13, testRegRdx)
	// Deliberate test-only saturation validates the candidate's exact root
	// arithmetic. It is not an authenticated allocation source.
	if saturate == 1 {
		emitTestMovRegReg(e, testRegRdi, testRegR15)
		e.MovRaxImm64(linuxX64MemoryRootMaxLiveCount)
		e.MovMem64RdiDispRax(linuxX64MemoryRootLiveCountOffset)
	} else if saturate == 2 {
		emitTestMovRegReg(e, testRegRdi, testRegR15)
		e.MovRaxImm64(
			runtimeabi.MemoryDomainProcessLiveCapV2 - runtimeabi.KernelNormalStackCandidateExtentV1 + 1,
		)
		e.MovMem64RdiDispRax(linuxX64MemoryRootLiveLogicalBytesOffset)
	}
	// Store actual Memory accounting before the candidate, rather than
	// assuming the full provider's worker setup has no internal costs.
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.MovMem64RspDispRax(64)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.MovMem64RspDispRax(72)
	emitTestMovRegImm64(e, testRegRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitTestMovRegImm64(e, testRegRsi, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	emitTestMovRegImm64(e, testRegRdx, kernelStackNativeGenerationV1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.KernelNormalStackCandidateStageCreateSymbolV1)
	if expected != runtimeabi.MemoryRuntimeV2StatusOK {
		e.CmpRaxImm32(int32(expected))
		failed := e.JzRel32()
		emitLifecycleFailureForTest(e, 3, &done)
		patchMemoryRuntimeJump(e, failed, len(e.Buf))
		e.TestRdxRdx()
		zeroOutput := e.JzRel32()
		emitLifecycleFailureForTest(e, 4, &done)
		patchMemoryRuntimeJump(e, zeroOutput, len(e.Buf))
		kernelNormalStackCheckRootChargeForTest(e, 0, 0, 5, &done)
	} else {
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 6, &done)
		emitTestMovRegReg(e, testRegR12, testRegRdx)
		e.TestRdxRdx()
		present := e.JnzRel32()
		emitLifecycleFailureForTest(e, 7, &done)
		patchMemoryRuntimeJump(e, present, len(e.Buf))
		kernelNormalStackCheckLeaseForTest(e, &done)
		// Preserve the actual VMA base before abort clears the output record.
		emitTestMovRegReg(e, testRegRdi, testRegR12)
		e.MovRaxFromRdiDisp(runtimeabi.KernelNormalStackCandidateMapBaseOffsetV1)
		e.MovMem64RspDispRax(80)
		// Probe the Memory service directly because the governor correctly
		// refuses a second stage reservation before calling Memory. Neither
		// an identical nor a high-bit-substituted request may erase the lease.
		for _, generation := range []uint64{kernelStackNativeGenerationV1, 0x0000020000000001} {
			emitTestMovRegImm64(e, testRegRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
			emitTestMovRegImm64(e, testRegRsi, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
			emitTestMovRegImm64(e, testRegRdx, runtimeabi.KernelNormalStackCandidateReactorRowV1)
			emitTestMovRegImm64(e, testRegRcx, generation)
			emitTestMovRegReg(e, testRegR8, testRegR12)
			emitRuntimeCallForTest(e, &relocs, runtimeabi.KernelNormalStackCandidateCreateSymbolV1)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 84, &done)
			kernelNormalStackCheckLeaseForTest(e, &done)
			emitTestMovRegReg(e, testRegRdi, testRegR12)
			e.MovRaxFromRdiDisp(runtimeabi.KernelNormalStackCandidateMapBaseOffsetV1)
			e.MovRdxFromRspDisp(80)
			e.CmpRaxRdx()
			preserved := e.JzRel32()
			emitLifecycleFailureForTest(e, 85, &done)
			patchMemoryRuntimeJump(e, preserved, len(e.Buf))
		}
		kernelNormalStackCheckRootChargeForTest(e,
			runtimeabi.KernelNormalStackCandidateExtentV1, 1, 8, &done)
		kernelNormalStackCheckGuardsForTest(e, &done)
		// A low-half substitution must not release a high-generation lease.
		e.MovEdiImm32(1)
		emitRuntimeCallForTest(e, &relocs, runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 9, &done)
		kernelNormalStackCheckRootChargeForTest(e,
			runtimeabi.KernelNormalStackCandidateExtentV1, 1, 10, &done)
		emitTestMovRegImm64(e, testRegRdi, kernelStackNativeGenerationV1)
		emitRuntimeCallForTest(e, &relocs, runtimeabi.KernelNormalStackCandidateReclaimSymbolV1)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 11, &done)
		emitTestMovRegImm64(e, testRegRdi, kernelStackNativeGenerationV1)
		emitRuntimeCallForTest(e, &relocs, runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 12, &done)
		kernelNormalStackCheckRootChargeForTest(e, 0, 0, 13, &done)
		emitTestMovRegImm64(e, testRegRdi, kernelStackNativeGenerationV1)
		emitRuntimeCallForTest(e, &relocs, runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 14, &done)
		// The exact VMA is gone. mprotect of its original base must fail.
		e.MovRaxFromRspDisp(80)
		e.MovRdiRax()
		e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidateExtentV1))
		e.MovEdxImm32(1)
		e.MovEaxImm32(linuxSysMprotect)
		e.Syscall()
		e.TestRaxRax()
		unmapped := e.JlRel32()
		emitLifecycleFailureForTest(e, 15, &done)
		patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
	}
	// The candidate never claims terminal Memory shutdown. The isolated
	// executable exits after checking its real root counters and VMA.
	emitMaintenanceTestEpilogue(e, done)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func kernelNormalStackInjectRootPhaseForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	at := e.LeaRaxRipDisp()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: kernelStackFixtureRootSlotV1})
	e.MovRdiRax()
	emitTestMovRegReg(e, testRegRax, testRegR15)
	e.MovMem64RdiDispRax(0)
	at = e.LeaRaxRipDisp()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: kernelStackFixturePhaseV1})
	e.MovRdiRax()
	e.MovRaxImm64(linuxX64MemoryLifecycleControlActive)
	e.MovMem64RdiDispRax(0)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.MovMem32RdiDispEax(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	emitTestMovRegReg(e, testRegRcx, testRegRdi)
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	emitTestMovRegReg(e, testRegRdi, testRegRcx)
	e.MovMem64RdiDispRax(linuxX64MemoryLifecycleAuthorityRootGenerationOffset)
}

func kernelNormalStackCheckRootChargeForTest(
	e *x64.Emitter,
	bytesDelta, countDelta uint64,
	code uint32,
	done *[]int,
) {
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.MovRdxFromRspDisp(64)
	if bytesDelta != 0 {
		e.AddRdxImm32(int32(bytesDelta))
	}
	e.CmpRaxRdx()
	bytesOK := e.JzRel32()
	emitLifecycleFailureForTest(e, code, done)
	patchMemoryRuntimeJump(e, bytesOK, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.MovRdxFromRspDisp(72)
	if countDelta != 0 {
		e.AddRdxImm32(int32(countDelta))
	}
	e.CmpRaxRdx()
	countOK := e.JzRel32()
	emitLifecycleFailureForTest(e, code+1, done)
	patchMemoryRuntimeJump(e, countOK, len(e.Buf))
}

func kernelNormalStackCheckLeaseForTest(e *x64.Emitter, done *[]int) {
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{
			runtimeabi.KernelNormalStackCandidateMapExtentOffsetV1,
			runtimeabi.KernelNormalStackCandidateExtentV1,
		},
		{
			runtimeabi.KernelNormalStackCandidateUsableSizeOffsetV1,
			runtimeabi.KernelNormalStackCandidateUsableBytesV1,
		},
		{runtimeabi.KernelNormalStackCandidateGenerationOffsetV1, kernelStackNativeGenerationV1},
		{
			runtimeabi.KernelNormalStackCandidateRowOffsetV1,
			runtimeabi.KernelNormalStackCandidateReactorRowV1,
		},
		{runtimeabi.KernelNormalStackCandidateTokenOffsetV1, kernelStackNativeGenerationV1},
		{runtimeabi.KernelNormalStackCandidateReservedOffsetV1, 0},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitTestMovRegImm64(e, testRegRdx, field.value)
		e.CmpRaxRdx()
		good := e.JzRel32()
		emitLifecycleFailureForTest(e, 20+uint32(field.offset), done)
		patchMemoryRuntimeJump(e, good, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(runtimeabi.KernelNormalStackCandidateMapBaseOffsetV1)
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	aligned := e.JzRel32()
	emitLifecycleFailureForTest(e, 80, done)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovRdxFromRdiDisp(runtimeabi.KernelNormalStackCandidateUsableOffsetV1)
	e.AddRaxImm32(4096)
	e.CmpRaxRdx()
	center := e.JzRel32()
	emitLifecycleFailureForTest(e, 81, done)
	patchMemoryRuntimeJump(e, center, len(e.Buf))
}

func kernelNormalStackCheckGuardsForTest(e *x64.Emitter, done *[]int) {
	// write(1, guard, 1) uses the kernel's user-copy path and must return
	// -EFAULT for both still-mapped PROT_NONE guards. It does not crash Go.
	for _, offset := range []uint64{0, 4096 + runtimeabi.KernelNormalStackCandidateUsableBytesV1} {
		emitTestMovRegReg(e, testRegRdi, testRegR12)
		e.MovRaxFromRdiDisp(runtimeabi.KernelNormalStackCandidateMapBaseOffsetV1)
		e.MovRsiRax()
		if offset != 0 {
			e.AddRsiImm32(int32(offset))
		}
		e.MovEdiImm32(1)
		e.MovEdxImm32(1)
		e.MovEaxImm32(1) // write
		e.Syscall()
		e.MovRdxImm64(^uint64(13)) // -EFAULT
		e.CmpRaxRdx()
		guard := e.JzRel32()
		emitLifecycleFailureForTest(e, 82, done)
		patchMemoryRuntimeJump(e, guard, len(e.Buf))
		// EFAULT alone also describes an unmapped hole. mincore proves that
		// each inaccessible guard page remains in the mapped VMA.
		emitTestMovRegReg(e, testRegRdi, testRegR12)
		e.MovRaxFromRdiDisp(runtimeabi.KernelNormalStackCandidateMapBaseOffsetV1)
		if offset != 0 {
			e.AddRaxImm32(int32(offset))
		}
		e.MovRdiRax()
		e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidatePageBytesV1))
		e.LeaRcxRspDisp(88)
		e.MovRdxRcx()
		e.MovEaxImm32(27) // mincore
		e.Syscall()
		e.TestRaxRax()
		mapped := e.JzRel32()
		emitLifecycleFailureForTest(e, 86, done)
		patchMemoryRuntimeJump(e, mapped, len(e.Buf))
	}
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	e.MovRaxFromRdiDisp(runtimeabi.KernelNormalStackCandidateUsableOffsetV1)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(0, 0x125a)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(0x125a)
	writable := e.JzRel32()
	emitLifecycleFailureForTest(e, 83, done)
	patchMemoryRuntimeJump(e, writable, len(e.Buf))
}

func TestKernelNormalStackCandidateV1RelocationInventory(t *testing.T) {
	obj, err := BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	if len(obj.Symbols) != 4 || len(obj.Data) != runtimeabi.KernelNormalStackCandidateDataBytesV1 ||
		obj.BSSBytes != linuxX64MemoryLifecycleBSSBytes {
		t.Fatalf(
			"candidate shape symbols=%d data=%d bss=%d",
			len(obj.Symbols),
			len(obj.Data),
			obj.BSSBytes,
		)
	}
	var root, ledger, output, phase int
	for _, reloc := range obj.Relocs {
		switch {
		case reloc.Kind == tobj.RelocDataDisp32 &&
			reloc.Name == runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1:
			root++
		case reloc.Kind == tobj.RelocDataDisp32 && reloc.Name == "" && reloc.Addend == 0:
			ledger++
		case reloc.Kind == tobj.RelocDataDisp32 &&
			reloc.Name == "" &&
			reloc.Addend == runtimeabi.KernelNormalStackCandidateLedgerBytesV1:
			output++
		case reloc.Kind == tobj.RelocBSSDisp32 && reloc.Name == "":
			phase++
		default:
			t.Fatalf("unclosed service edge: %+v", reloc)
		}
	}
	if root != 2 || ledger != 2 || output != 2 || phase != 4 {
		t.Fatalf("service edges root=%d ledger=%d output=%d phase=%d", root, ledger, output, phase)
	}
	// The sole normal allocation uses PROT_NONE (zeroed edx) before a
	// later mprotect. A test-only mutation must never be mistaken for the
	// closed constructor.
	mmap := []byte{0xb8, byte(linuxSysMmap), 0, 0, 0, 0x0f, 0x05}
	mprotect := []byte{0xb8, byte(linuxSysMprotect), 0, 0, 0, 0x0f, 0x05}
	if bytes.Count(obj.Code[:obj.Symbols[1].Offset], mmap) != 1 ||
		bytes.Count(obj.Code[:obj.Symbols[1].Offset], mprotect) != 1 {
		t.Fatal("create does not have one mmap followed by one mprotect")
	}
}
