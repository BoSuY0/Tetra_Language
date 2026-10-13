package execkernel

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelNormalStackGovernorCandidateV1ClosedObject(t *testing.T) {
	obj, err := BuildKernelNormalStackGovernorCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	if len(obj.Symbols) != 2 || len(obj.Relocs) != 2 ||
		len(obj.Data) != runtimeabi.KernelNormalStackCandidateGovernorBytesV1 || obj.BSSBytes != 0 {
		t.Fatalf(
			"governor shape: symbols=%d relocations=%d data=%d bss=%d",
			len(obj.Symbols),
			len(obj.Relocs),
			len(obj.Data),
			obj.BSSBytes,
		)
	}
	for _, reloc := range obj.Relocs {
		if reloc.Kind != tobj.RelocDataDisp32 || reloc.Name != "" || reloc.Addend != 0 ||
			int(
				reloc.At,
			) < 3 ||
			obj.Code[reloc.At-3] != 0x4c ||
			obj.Code[reloc.At-2] != 0x8d ||
			obj.Code[reloc.At-1] != 0x15 {
			t.Fatalf("non-own-Data governor relocation: %+v", reloc)
		}
	}
	if err := ValidateKernelNormalStackGovernorCandidateV1(obj); err != nil {
		t.Fatal(err)
	}
	mutated := *obj
	mutated.Code = append([]byte(nil), obj.Code...)
	mutated.Code[0] ^= 1
	if err := ValidateKernelNormalStackGovernorCandidateV1(&mutated); err == nil {
		t.Fatal("mutated governor accepted")
	}
}

func TestKernelNormalStackGovernorCandidateV1NativeOneShot(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native governor requires linux-x64")
	}
	governor, err := BuildKernelNormalStackGovernorCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.PushR12() // align each SysV call
	var relocs []tobj.Reloc
	var fail []int
	call := func(name string, expected int32) {
		at := e.CallRel32()
		relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: name})
		e.CmpEaxImm32(expected)
		fail = append(fail, e.JnzRel32())
	}
	const fullGeneration uint64 = 0x0000010000000001
	e.MovEdiImm32(63)
	e.MovRaxImm64(fullGeneration)
	e.MovRsiRax()
	call(runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1, 1)
	e.MovEdiImm32(uint32(runtimeabi.KernelNormalStackCandidateReactorRowV1))
	e.Emit(0x31, 0xf6) // xor esi,esi
	call(runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1, 1)
	e.MovEdiImm32(uint32(runtimeabi.KernelNormalStackCandidateReactorRowV1))
	e.MovRaxImm64(fullGeneration)
	e.MovRsiRax()
	call(runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1, 0)
	e.MovEdiImm32(uint32(runtimeabi.KernelNormalStackCandidateReactorRowV1))
	e.MovRaxImm64(fullGeneration)
	e.MovRsiRax()
	call(runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1, 1)
	e.MovEdiImm32(1)
	call(runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1, 1)
	e.MovRaxImm64(fullGeneration)
	e.MovRdiRax()
	call(runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1, 0)
	e.MovRaxImm64(fullGeneration)
	e.MovRdiRax()
	call(runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1, 1)
	e.XorEaxEax()
	e.PopR12()
	e.Ret()
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	e.PopR12()
	e.Ret()
	for _, at := range fail {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	main := &tobj.Object{
		Target:             "linux-x64",
		Module:             "kernel_normal_stack_governor_native_test",
		RequirementProfile: &profile,
		Code:               e.Buf,
		Symbols: []tobj.Symbol{
			{Name: "kernel_normal_stack_governor_native_main", Section: tobj.SymbolSectionCodeV1,
				HasSignature: true, ReturnSlots: 1},
		},
		Relocs: relocs,
	}
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{main, governor},
		"kernel_normal_stack_governor_native_main",
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "kernel-normal-stack-governor")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("native governor: %v, output %q", err, output)
	}
}

func TestKernelNormalStackGovernorCandidateV1NativeHighStateRefusal(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native governor requires linux-x64")
	}
	governor, err := BuildKernelNormalStackGovernorCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	// A high state dword with low EMPTY must not pass a low32 CAS. The
	// extra Data symbol is test-only; the closed constructor rejects it.
	governor.Data[4] = 1
	if err := ValidateKernelNormalStackGovernorCandidateV1(governor); err == nil {
		t.Fatal("dirty high state accepted as a closed governor")
	}
	const ledgerName = "kernel_normal_stack_governor_test_ledger"
	governor.Symbols = append(
		governor.Symbols,
		tobj.Symbol{Name: ledgerName, Section: tobj.SymbolSectionDataV1},
	)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.PushR12()
	e.MovEdiImm32(uint32(runtimeabi.KernelNormalStackCandidateReactorRowV1))
	e.MovRaxImm64(0x0000010000000001)
	e.MovRsiRax()
	call := e.CallRel32()
	e.CmpEaxImm32(1)
	var fail []int
	fail = append(fail, e.JnzRel32())
	ledgerAt := e.LeaRaxRipDisp()
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 0x0000000100000000}, {8, 0}, {16, 0}, {24, 0}, {32, 0},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		e.MovRdxImm64(field.value)
		e.CmpRaxRdx()
		fail = append(fail, e.JnzRel32())
	}
	e.XorEaxEax()
	e.PopR12()
	e.Ret()
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	e.PopR12()
	e.Ret()
	for _, at := range fail {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	main := &tobj.Object{Target: "linux-x64", Module: "kernel_normal_stack_governor_high_state_test",
		RequirementProfile: &profile, Code: e.Buf,
		Symbols: []tobj.Symbol{{Name: "kernel_normal_stack_governor_high_state_main",
			Section: tobj.SymbolSectionCodeV1, HasSignature: true, ReturnSlots: 1}},
		Relocs: []tobj.Reloc{
			{
				Kind: tobj.RelocCallRel32,
				At:   uint32(call),
				Name: runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1,
			},
			{Kind: tobj.RelocDataDisp32, At: uint32(ledgerAt), Name: ledgerName},
		},
	}
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{main, governor},
		"kernel_normal_stack_governor_high_state_main",
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "kernel-normal-stack-governor-high-state")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("native high-state refusal: %v, output %q", err, output)
	}
}
