//go:build linux && amd64

package buildruntime_test

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

// This executable fixture uses the actual three candidate constructors and
// full Memory provider. It injects the root slot and ACTIVE lifecycle page,
// so it does not prove their future selected linker/coordinator origin.
const (
	stackIntegrationRootSlot                     = "kernel_stack_integration_root_slot_v1"
	stackIntegrationPhase                        = "kernel_stack_integration_phase_v1"
	stackIntegrationRootAlign                    = runtimeabi.MemoryRuntimeProcessRootAlignmentV1
	stackIntegrationRootGenerationAt             = 120
	stackIntegrationRootLiveCountAt              = 136
	stackIntegrationRootLiveBytesAt              = 144
	stackIntegrationPhaseAt                      = 64
	stackIntegrationMainTIDAt                    = 28
	stackIntegrationPhaseRootGenerationAt        = 40
	stackIntegrationActiveControl                = (1 << 16) | 3
	stackIntegrationGeneration            uint64 = 0x0000010000000001
)

func TestKernelNormalStackCandidateV1ActualGovernorMemoryTransaction(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failMmap bool
	}{
		{"create-abort", false},
		{"mmap-rollback", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			full, err := memrt.BuildLinuxX64V2FullObject()
			if err != nil {
				t.Fatal(err)
			}
			rootReloc := stackIntegrationRootReloc(t, full)
			service, err := memrt.BuildLinuxX64KernelNormalStackCandidateV1()
			if err != nil {
				t.Fatal(err)
			}
			stackIntegrationInstrumentService(t, service, tc.failMmap)
			governor, err := execkernel.BuildKernelNormalStackGovernorCandidateV1()
			if err != nil {
				t.Fatal(err)
			}
			stage, err := trustedunits.BuildKernelNormalStackStageCandidateV1()
			if err != nil {
				t.Fatal(err)
			}
			main := stackIntegrationMain(t, rootReloc, tc.failMmap)
			image, err := linker.LinkLinuxX64([]*tobj.Object{main, full, service, governor, stage}, "main")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "kernel-normal-stack-combined")
			if err := elf.WriteELF64LinuxX64(path, image); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			output, err := exec.CommandContext(ctx, path).CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("native combined candidate timed out: %v", ctx.Err())
			}
			if err != nil {
				t.Fatalf("native combined candidate: %v, output %q", err, output)
			}
		})
	}
}

func stackIntegrationRootReloc(t *testing.T, full *tobj.Object) int32 {
	t.Helper()
	var start uint32
	end := uint32(len(full.Code))
	found := false
	for _, symbol := range full.Symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeInitV2Symbol {
			start = symbol.Offset
			found = true
			break
		}
	}
	if !found {
		t.Fatal("full Memory provider lacks init_v2")
	}
	for _, symbol := range full.Symbols {
		if symbol.Offset > start && symbol.Offset < end {
			end = symbol.Offset
		}
	}
	for _, reloc := range full.Relocs {
		if reloc.Kind == tobj.RelocDataDisp32 && reloc.At >= start && reloc.At < end {
			return int32(reloc.At - start)
		}
	}
	t.Fatal("full Memory init lacks private-root relocation")
	return 0
}

func stackIntegrationInstrumentService(t *testing.T, service *tobj.Object, failMmap bool) {
	t.Helper()
	if failMmap {
		pattern := []byte{0xb8, 9, 0, 0, 0, 0x0f, 0x05} // mmap syscall
		end := service.Symbols[1].Offset
		if bytes.Count(service.Code[:end], pattern) != 1 {
			t.Fatal("mmap site is not unique")
		}
		at := bytes.Index(service.Code[:end], pattern)
		service.Code = append([]byte(nil), service.Code...)
		copy(service.Code[at:at+7], []byte{0x48, 0xc7, 0xc0, 0xf7, 0xff, 0xff, 0xff}) // -EBADF
	}
	phaseBytes := service.BSSBytes
	prefix := stackIntegrationPhaseAt + phaseBytes
	original := append([]byte(nil), service.Data...)
	service.Data = append(make([]byte, prefix), original...)
	service.BSSBytes, service.BSSAlign = 0, 0
	for index := range service.Symbols {
		if service.Symbols[index].Section == tobj.SymbolSectionDataV1 {
			service.Symbols[index].Offset += prefix
		}
	}
	service.Symbols = append(
		service.Symbols,
		tobj.Symbol{Name: stackIntegrationRootSlot, Section: tobj.SymbolSectionDataV1},
		tobj.Symbol{
			Name:    stackIntegrationPhase,
			Section: tobj.SymbolSectionDataV1,
			Offset:  stackIntegrationPhaseAt,
		},
	)
	for index := range service.Relocs {
		reloc := &service.Relocs[index]
		switch {
		case reloc.Kind == tobj.RelocDataDisp32 &&
			reloc.Name == runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1:
			reloc.Name = ""
		case reloc.Kind == tobj.RelocDataDisp32 && reloc.Name == "":
			reloc.Addend += prefix
		case reloc.Kind == tobj.RelocBSSDisp32 && reloc.Name == "":
			reloc.Kind = tobj.RelocDataDisp32
			reloc.Addend += stackIntegrationPhaseAt
		default:
			t.Fatalf("unexpected candidate relocation %+v", reloc)
		}
	}
}

func stackIntegrationCall(e *x64.Emitter, relocs *[]tobj.Reloc, symbol string) {
	at := e.CallRel32()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: symbol})
}

func stackIntegrationCheckStatus(
	t *testing.T,
	e *x64.Emitter,
	expected runtimeabi.MemoryRuntimeV2StatusCode,
	code uint32,
	failures *[]int,
) {
	t.Helper()
	e.CmpEaxImm32(int32(expected))
	good := e.JzRel32()
	e.MovEaxImm32(code)
	*failures = append(*failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, good, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
}

func stackIntegrationCheckRoot(t *testing.T, e *x64.Emitter, bytesDelta, countDelta uint64,
	code uint32, failures *[]int) {
	t.Helper()
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(stackIntegrationRootLiveBytesAt)
	e.MovRdxFromRspDisp(64)
	if bytesDelta != 0 {
		e.AddRdxImm32(int32(bytesDelta))
	}
	e.CmpRaxRdx()
	goodBytes := e.JzRel32()
	e.MovEaxImm32(code)
	*failures = append(*failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, goodBytes, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.MovRaxFromRdiDisp(stackIntegrationRootLiveCountAt)
	e.MovRdxFromRspDisp(72)
	if countDelta != 0 {
		e.AddRdxImm32(int32(countDelta))
	}
	e.CmpRaxRdx()
	goodCount := e.JzRel32()
	e.MovEaxImm32(code + 1)
	*failures = append(*failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, goodCount, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
}

func stackIntegrationMain(t *testing.T, rootReloc int32, failMmap bool) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var failures []int
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(112)
	// Init out16 is the actual process domain/allocator-authority pair.
	e.LeaRdiRspDisp(0)
	stackIntegrationCall(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &failures)
	e.MovRaxFromRspDisp(0)
	e.Emit(0x49, 0x89, 0xc4) // r12 = domain
	e.MovRaxFromRspDisp(8)
	e.Emit(0x49, 0x89, 0xc5) // r13 = authority
	// Test-only observation of the init object's private root relocation.
	at := e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32,
		At: uint32(at), Name: runtimeabi.MemoryRuntimeInitV2Symbol})
	e.AddRaxImm32(rootReloc)
	e.Emit(0x48, 0x63, 0x10)             // movsxd rdx,dword [rax]
	e.Emit(0x48, 0x8d, 0x44, 0x10, 0x04) // lea rax,[rax+rdx+4]
	e.MovRdiRax()
	e.AddRdiImm32(stackIntegrationRootAlign - 1)
	e.AndRdiImm32(-stackIntegrationRootAlign)
	e.Emit(0x49, 0x89, 0xff) // r15 = root
	at = e.LeaRaxRipDisp()
	relocs = append(
		relocs,
		tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: stackIntegrationRootSlot},
	)
	e.Emit(0x4c, 0x89, 0x38) // [root slot] = r15
	at = e.LeaRaxRipDisp()
	relocs = append(
		relocs,
		tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: stackIntegrationPhase},
	)
	e.MovRdiRax()
	e.Emit(0x49, 0x89, 0xfe) // r14 = phase
	e.MovRaxImm64(stackIntegrationActiveControl)
	e.MovMem64RdiDispRax(0)
	e.MovEaxImm32(186) // gettid
	e.Syscall()
	e.MovMem32RdiDispEax(stackIntegrationMainTIDAt)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(stackIntegrationRootGenerationAt)
	e.Emit(0x4c, 0x89, 0xf7) // rdi = phase
	e.MovMem64RdiDispRax(stackIntegrationPhaseRootGenerationAt)
	// Attach only the main worker. No reactor/auxiliary worker is created.
	e.MovEdiImm32(1)
	e.Emit(0x4c, 0x89, 0xe6) // rsi = actual process domain
	e.MovEdxImm32(0x1234)
	e.XorEcxEcx()
	e.MovR8dImm32(1)
	stackIntegrationCall(e, &relocs, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol)
	stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &failures)
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(stackIntegrationRootLiveBytesAt)
	e.MovMem64RspDispRax(64)
	e.MovRaxFromRdiDisp(stackIntegrationRootLiveCountAt)
	e.MovMem64RspDispRax(72)
	e.Emit(0x4c, 0x89, 0xe7) // rdi = actual process domain
	e.Emit(0x4c, 0x89, 0xee) // rsi = actual allocator authority
	e.MovRdxImm64(stackIntegrationGeneration)
	stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackCandidateStageCreateSymbolV1)
	if failMmap {
		stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusOSError, 3, &failures)
		e.TestRdxRdx()
		zeroOutput := e.JzRel32()
		e.MovEaxImm32(4)
		failures = append(failures, e.JmpRel32())
		if err := x64.PatchRel32(e.Buf, zeroOutput, len(e.Buf)); err != nil {
			t.Fatal(err)
		}
		stackIntegrationCheckRoot(t, e, 0, 0, 5, &failures)
	} else {
		stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusOK, 6, &failures)
		e.TestRdxRdx()
		outputPresent := e.JnzRel32()
		e.MovEaxImm32(7)
		failures = append(failures, e.JmpRel32())
		if err := x64.PatchRel32(e.Buf, outputPresent, len(e.Buf)); err != nil {
			t.Fatal(err)
		}
		e.Emit(0x49, 0x89, 0xd6) // r14 = output pointer
		stackIntegrationCheckRoot(t, e, runtimeabi.KernelNormalStackCandidateExtentV1, 1, 8, &failures)
		e.MovEdiImm32(uint32(runtimeabi.KernelNormalStackCandidateReactorRowV1))
		e.MovRaxImm64(stackIntegrationGeneration)
		e.MovRsiRax()
		stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1)
		stackIntegrationCheckStatus(
			t,
			e,
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
			10,
			&failures,
		) // governor busy=1
		e.MovEdiImm32(1)
		stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1)
		stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 11, &failures)
		stackIntegrationCheckRoot(t, e, runtimeabi.KernelNormalStackCandidateExtentV1, 1, 12, &failures)
		e.MovRaxImm64(stackIntegrationGeneration)
		e.MovRdiRax()
		stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1)
		stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusOK, 14, &failures)
		stackIntegrationCheckRoot(t, e, 0, 0, 15, &failures)
		// A second governor release would succeed if stage abort skipped it.
		e.MovRaxImm64(stackIntegrationGeneration)
		e.MovRdiRax()
		stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1)
		stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 17, &failures)
		e.MovRaxImm64(stackIntegrationGeneration)
		e.MovRdiRax()
		stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1)
		stackIntegrationCheckStatus(t, e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 18, &failures)
	}
	e.XorEaxEax()
	exitAt := len(e.Buf)
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, exitAt); err != nil {
			t.Fatal(err)
		}
	}
	e.AddRspImm32(112)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "kernel_normal_stack_candidate_integration_main",
		RequirementProfile: &profile,
		Code:               e.Buf,
		Symbols: []tobj.Symbol{
			{Name: "main", Section: tobj.SymbolSectionCodeV1, HasSignature: true, ReturnSlots: 1},
		},
		Relocs: relocs,
	}
}
