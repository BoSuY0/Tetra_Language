//go:build linux && amd64

package buildruntime_test

import (
	"bytes"
	"context"
	"encoding/binary"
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

const kernelNormalStackOriginFixtureRootSlotV2 = "normal_stack_origin_fixture_root_slot_v2"

// This ordinary-link executable runs real Memory init, main worker attach,
// Kernel init, full-width generation, mmap/mprotect, and create→abort. The
// composite provider is pinned but has no selected RTM manifest or final
// privileged-site permit. The test cannot prove future reactor launch.
func TestKernelNormalStackOriginCandidateV2ActualBootstrapTransaction(t *testing.T) {
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	service, err := memrt.BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	provider, err := trustedunits.BuildKernelNormalStackOrdinaryProviderCandidateV2(full, service)
	if err != nil {
		t.Fatal(err)
	}
	// Ordinary linking has no RTM-owned root slot. This test-only instrument
	// receives the root produced by the actual Memory init. It is not final
	// source-origin evidence for the selected provider.
	kernelNormalStackOriginInstrumentRootSlotV2(t, provider, service)
	kernel, err := execkernel.BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	governor, err := execkernel.BuildKernelNormalStackGovernorCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	generation, err := execkernel.BuildKernelNormalStackGenerationCandidateV2()
	if err != nil {
		t.Fatal(err)
	}
	stage, err := trustedunits.BuildKernelNormalStackStageCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	origin, err := trustedunits.BuildKernelNormalStackOriginStageCandidateV2()
	if err != nil {
		t.Fatal(err)
	}
	main := kernelNormalStackOriginBootstrapMainV2(t, stackIntegrationRootReloc(t, full))
	objects := []*tobj.Object{main, provider}
	objects = append(objects, kernel...)
	objects = append(objects, governor, generation, stage, origin)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "normal-stack-origin-bootstrap")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native normal-stack origin timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("native normal-stack origin: %v, output %q", err, output)
	}
}

func kernelNormalStackOriginInstrumentRootSlotV2(t *testing.T, provider, service *tobj.Object) {
	t.Helper()
	if provider == nil || service == nil || len(provider.Code) < len(service.Code) ||
		!bytes.Equal(provider.Code[len(provider.Code)-len(service.Code):], service.Code) {
		t.Fatal("normal-stack service is not the exact composite suffix")
	}
	codeBase := uint32(len(provider.Code) - len(service.Code))
	rootSites := 0
	for _, source := range service.Relocs {
		if source.Kind != tobj.RelocDataDisp32 ||
			source.Name != runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1 {
			continue
		}
		found := false
		for index := range provider.Relocs {
			reloc := &provider.Relocs[index]
			if reloc.At != codeBase+source.At || reloc.Kind != tobj.RelocDataDisp32 ||
				reloc.Name != "" || reloc.Addend != 0 {
				continue
			}
			reloc.Name = kernelNormalStackOriginFixtureRootSlotV2
			found = true
			rootSites++
			break
		}
		if !found {
			t.Fatalf("normal-stack root relocation %d was not mapped exactly", source.At)
		}
	}
	if rootSites != 2 {
		t.Fatalf("normal-stack root relocation count=%d, want 2", rootSites)
	}
	for len(provider.Data)%8 != 0 {
		provider.Data = append(provider.Data, 0)
	}
	provider.Symbols = append(provider.Symbols, tobj.Symbol{
		Name:    kernelNormalStackOriginFixtureRootSlotV2,
		Section: tobj.SymbolSectionDataV1, Offset: uint32(len(provider.Data)),
	})
	provider.Data = append(provider.Data, make([]byte, 8)...)
}

func kernelNormalStackOriginBootstrapMainV2(t *testing.T, rootReloc int32) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	config := make([]byte, runtimeabi.ExecConfigBytesV1)
	for _, field := range []struct{ offset, value uint32 }{
		{0, 1}, {4, 64}, {8, 1}, {12, 0}, {16, 8192}, {20, 256},
		{24, 32768}, {28, 1024}, {32, 4096}, {36, 4},
	} {
		binary.LittleEndian.PutUint32(config[field.offset:field.offset+4], field.value)
	}
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var failures []int
	e.SubRspImm32(704)
	e.Emit(0x48, 0x83, 0xe4, 0xc0) // and rsp,-64
	e.Emit(0xfc)                   // cld before clearing the retained frame
	e.XorEaxEax()
	e.Emit(0x48, 0x89, 0xe7) // mov rdi,rsp
	e.MovEcxImm32(80)
	e.Emit(0xf3, 0x48, 0xab) // rep stosq
	e.Emit(0x48, 0x89, 0xe7) // init out16 is the actual process pair
	stackIntegrationCall(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
	initOK := e.JzRel32()
	e.Emit(0x89, 0xc7) // diagnostic exit code: Memory init status + 40
	e.AddRdiImm32(40)
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, initOK, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	// Test-only observation of the full Memory constructor's root relocation;
	// the root is the aligned Data address, not a pointer slot. No caller
	// supplies the root or lifecycle state to the service.
	at := e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32,
		At: uint32(at), Name: runtimeabi.MemoryRuntimeInitV2Symbol})
	e.AddRaxImm32(rootReloc)
	e.Emit(0x48, 0x63, 0x10)             // movsxd rdx,dword [rax]
	e.Emit(0x48, 0x8d, 0x44, 0x10, 0x04) // lea rax,[rax+rdx+4]
	e.MovRdiRax()
	e.AddRdiImm32(runtimeabi.MemoryRuntimeProcessRootAlignmentV1 - 1)
	e.AndRdiImm32(-runtimeabi.MemoryRuntimeProcessRootAlignmentV1)
	e.Emit(0x48, 0x89, 0xf8) // mov rax,rdi
	e.TestRaxRax()
	rootPresent := e.JnzRel32()
	e.MovEdiImm32(2)
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, rootPresent, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.Emit(0x49, 0x89, 0xc4) // r12 = real Memory root
	at = e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: kernelNormalStackOriginFixtureRootSlotV2})
	e.Emit(0x4c, 0x89, 0x20) // [test-only root slot] = r12
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovRaxFromRdiDisp(stackIntegrationRootLiveBytesAt)
	e.MovMem64RspDispRax(600)
	e.MovRaxFromRdiDisp(stackIntegrationRootLiveCountAt)
	e.MovMem64RspDispRax(608)
	// Attach the real main Memory worker and retain the returned TLS base.
	e.MovEdiImm32(1)
	e.MovRsiFromRspDisp(0)
	e.MovEdxImm32(0x1234)
	e.XorEcxEcx()
	e.MovR8dImm32(1)
	stackIntegrationCall(e, &relocs, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol)
	kernelNormalStackOriginCheckStatusV2(t, e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &failures)
	e.TestRdxRdx()
	attached := e.JnzRel32()
	e.MovEdiImm32(4)
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, attached, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.Emit(0x49, 0x89, 0xd7) // mov r15,rdx: authenticated main WorkerLocal
	// The Kernel constructor owns RuntimeGlobal. The test does not fabricate
	// READY or an activation generation.
	at = e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: "__tetra_kernel_runtime_global_v1"})
	e.MovMem64RspDispRax(568)
	at = e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: "normal_stack_origin_kernel_config_v2"})
	e.MovRdiRax()
	e.MovEsiImm32(runtimeabi.ExecConfigBytesV1)
	stackIntegrationCall(e, &relocs, "__tetra_exec_v1_init")
	e.CmpEaxImm32(int32(runtimeabi.ExecStatusOKV1))
	initialized := e.JzRel32()
	e.MovEdiImm32(5)
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, initialized, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.Emit(0x48, 0x89, 0xe7) // retained frame, no caller pair/gen ABI
	stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackOriginStageSymbolV2)
	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOK))
	stageOK := e.JzRel32()
	at = e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: runtimeabi.KernelNormalStackOriginGenerationDataV2})
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.CmpRaxImm32(2)
	claimedBeforeFailure := e.JzRel32()
	e.MovEdiImm32(12) // failed before generation claim
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, claimedBeforeFailure, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.MovEdiImm32(13) // generation claimed; create/abort failed
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, stageOK, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	for _, field := range []struct {
		offset int32
		wantAt int32
		code   uint32
	}{
		{stackIntegrationRootLiveBytesAt, 600, 7},
		{stackIntegrationRootLiveCountAt, 608, 8},
	} {
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
		e.MovRaxFromRdiDisp(field.offset)
		e.MovRdxFromRspDisp(field.wantAt)
		e.CmpRaxRdx()
		good := e.JzRel32()
		e.MovEdiImm32(field.code)
		failures = append(failures, e.JmpRel32())
		if err := x64.PatchRel32(e.Buf, good, len(e.Buf)); err != nil {
			t.Fatal(err)
		}
	}
	at = e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: runtimeabi.KernelNormalStackOriginGenerationDataV2})
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.CmpRaxImm32(2)
	stateClaimed := e.JzRel32()
	e.MovEdiImm32(9)
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, stateClaimed, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.MovRaxFromRdiDisp(8)
	e.MovRdxImm64(runtimeabi.KernelNormalStackOriginGenerationSeedV2 + 1)
	e.CmpRaxRdx()
	fullGeneration := e.JzRel32()
	e.MovEdiImm32(10)
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, fullGeneration, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.Emit(0x48, 0x89, 0xe7)
	stackIntegrationCall(e, &relocs, runtimeabi.KernelNormalStackOriginStageSymbolV2)
	e.CmpEaxImm32(int32(runtimeabi.ExecStatusInvalidStateV1))
	replayDenied := e.JzRel32()
	e.MovEdiImm32(11)
	failures = append(failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, replayDenied, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.MovEdiImm32(0)
	exitAt := len(e.Buf)
	e.MovEaxImm32(60) // exit; no return through an altered FS or stack
	e.Syscall()
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, exitAt); err != nil {
			t.Fatal(err)
		}
	}
	return &tobj.Object{
		Target: "linux-x64", Module: "normal_stack_origin_native_main_v2",
		RequirementProfile: &profile, Code: e.Buf, Data: config,
		Symbols: []tobj.Symbol{
			{Name: "main", Section: tobj.SymbolSectionCodeV1, HasSignature: true, ReturnSlots: 1},
			{Name: "normal_stack_origin_kernel_config_v2", Section: tobj.SymbolSectionDataV1},
		},
		Relocs: relocs,
	}
}

func kernelNormalStackOriginCheckStatusV2(
	t *testing.T, e *x64.Emitter, expected runtimeabi.MemoryRuntimeV2StatusCode,
	code uint32, failures *[]int,
) {
	t.Helper()
	e.CmpEaxImm32(int32(expected))
	good := e.JzRel32()
	e.Emit(0x89, 0xc7) // status in eax becomes the native exit detail
	e.AddRdiImm32(int32(code * 20))
	*failures = append(*failures, e.JmpRel32())
	if err := x64.PatchRel32(e.Buf, good, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
}
