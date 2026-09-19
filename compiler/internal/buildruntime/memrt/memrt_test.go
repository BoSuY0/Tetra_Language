package memrt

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

func TestBuildLinuxX64ObjectExportsExactMemoryRuntimeV1ABI(t *testing.T) {
	obj, err := BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	if obj.Target != "linux-x64" || obj.Module != runtimeabi.MemoryRuntimeV1Module {
		t.Fatalf("object identity = %q/%q", obj.Target, obj.Module)
	}
	if len(obj.Code) == 0 {
		t.Fatalf("memory runtime object has no executable code")
	}
	if len(obj.Symbols) != len(runtimeabi.RequiredMemoryBackendSymbols()) {
		t.Fatalf("symbols = %d, want %d", len(obj.Symbols),
			len(runtimeabi.RequiredMemoryBackendSymbols()))
	}
	contracts := runtimeabi.MemoryRuntimeV1SymbolContracts()
	for i, contract := range contracts {
		sym := obj.Symbols[i]
		if sym.Name != contract.Name || !sym.HasSignature ||
			sym.ParamSlots != contract.ParamSlots || sym.ReturnSlots != contract.ReturnSlots {
			t.Fatalf("symbol %d = %+v, want contract %+v", i, sym, contract)
		}
		if !sym.HasContractDigest || sym.ContractDigest != contract.Digest {
			t.Fatalf("symbol %s digest = %x, want %x",
				sym.Name, sym.ContractDigest, contract.Digest)
		}
	}
	if err := ValidateObject(obj); err != nil {
		t.Fatalf("ValidateObject: %v", err)
	}
}

func TestLinuxX64ObjectRoundTripsExecutableContractMetadata(t *testing.T) {
	obj, err := BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	path := filepath.Join(t.TempDir(), "memrt.tobj")
	if err := tobj.WriteObject(path, obj); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	roundTripped, err := tobj.ReadObject(path)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	if err := ValidateObject(roundTripped); err != nil {
		t.Fatalf("ValidateObject after TOBJ round trip: %v", err)
	}
	if len(roundTripped.Relocs) != 1 ||
		roundTripped.Relocs[0].Kind != tobj.RelocDataDisp32 {
		t.Fatalf("round-tripped footprint path relocation = %#v", roundTripped.Relocs)
	}
}

func TestLinuxX64MemoryRuntimeExecutesSyscallsAndFootprint(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native executable evidence requires linux-x64 host")
	}
	t.Run("reserve commit decommit release trim", func(t *testing.T) {
		runMemoryRuntimeMainForTest(t, lifecycleMainObjectForTest())
	})
	t.Run("decommit protects even when madvise fails", func(t *testing.T) {
		runMemoryRuntimeMainForTest(t, decommitFirstFailureMainObjectForTest())
	})
	t.Run("footprint reports current and peak bytes", func(t *testing.T) {
		runMemoryRuntimeMainForTest(t, footprintMainObjectForTest())
	})
	t.Run("footprint markers are anchored to line starts", func(t *testing.T) {
		runMemoryRuntimeMainAtNameForTest(
			t,
			footprintMainObjectForTest(),
			"VmRSS: 9999",
		)
	})
}

func runMemoryRuntimeMainForTest(t *testing.T, mainObject *tobj.Object) {
	runMemoryRuntimeMainAtNameForTest(t, mainObject, "memrt-native")
}

func runMemoryRuntimeMainAtNameForTest(
	t *testing.T,
	mainObject *tobj.Object,
	name string,
) {
	t.Helper()
	objects, err := SelectProvider("linux-x64", []*tobj.Object{mainObject})
	if err != nil {
		t.Fatalf("SelectProvider: %v", err)
	}
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatalf("LinkLinuxX64: %v", err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("WriteELF64LinuxX64: %v", err)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("native memory runtime failed: %v; output=%q", err, output)
	}
}

func lifecycleMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 6)
	doneJumps := make([]int, 0, 6)
	e.PushR12()
	e.MovEdiImm32(4096)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendReserveSymbol)
	e.TestRaxRax()
	reserveOK := e.JgeRel32()
	e.MovEaxImm32(11)
	doneJumps = append(doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, reserveOK)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax

	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendCommitSymbol)
	emitZeroStatusCheckForTest(e, 12, &doneJumps)
	e.Emit(0x41, 0xc6, 0x04, 0x24, 0x5a) // mov byte [r12], 0x5a

	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendDecommitSymbol)
	emitZeroStatusCheckForTest(e, 13, &doneJumps)

	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendCommitSymbol)
	emitZeroStatusCheckForTest(e, 14, &doneJumps)
	e.Emit(0x41, 0x80, 0x3c, 0x24, 0x00) // cmp byte [r12], 0
	zeroFilled := e.JzRel32()
	e.MovEaxImm32(15)
	doneJumps = append(doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, zeroFilled)

	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendReleaseSymbol)
	emitZeroStatusCheckForTest(e, 16, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendTrimSymbol)
	emitZeroStatusCheckForTest(e, 17, &doneJumps)
	e.XorEaxEax()

	done := len(e.Buf)
	for _, jump := range doneJumps {
		if err := x64.PatchRel32(e.Buf, jump, done); err != nil {
			panic(err)
		}
	}
	e.PopR12()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func footprintMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 1)
	doneJumps := make([]int, 0, 2)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendFootprintSymbol)
	e.TestRaxRax()
	currentPositive := e.JgRel32()
	e.MovEaxImm32(21)
	doneJumps = append(doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, currentPositive)
	e.Emit(0x48, 0x39, 0xc2) // cmp rdx, rax
	peakValid := e.JgeRel32()
	e.MovEaxImm32(22)
	doneJumps = append(doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, peakValid)
	e.XorEaxEax()
	done := len(e.Buf)
	for _, jump := range doneJumps {
		if err := x64.PatchRel32(e.Buf, jump, done); err != nil {
			panic(err)
		}
	}
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func decommitFirstFailureMainObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 5)
	doneJumps := make([]int, 0, 8)
	e.PushR12()
	e.MovEdiImm32(4096)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendReserveSymbol)
	e.TestRaxRax()
	reserveOK := e.JgeRel32()
	e.MovEaxImm32(31)
	doneJumps = append(doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, reserveOK)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax

	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendCommitSymbol)
	emitZeroStatusCheckForTest(e, 32, &doneJumps)
	e.Emit(0x41, 0xc6, 0x04, 0x24, 0x5a) // mov byte [r12], 0x5a

	emitMappingArgsForTest(e)
	e.MovEaxImm32(149) // mlock
	e.Syscall()
	emitZeroStatusCheckForTest(e, 33, &doneJumps)

	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendDecommitSymbol)
	e.CmpEaxImm32(-22) // MADV_DONTNEED rejects locked mappings with EINVAL.
	firstFailureReturned := e.JzRel32()
	e.MovEaxImm32(34)
	doneJumps = append(doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, firstFailureReturned)

	e.MovEdiImm32(1)         // stdout
	e.Emit(0x4c, 0x89, 0xe6) // mov rsi, r12
	e.MovEdxImm32(1)
	e.MovEaxImm32(1) // write
	e.Syscall()
	e.CmpEaxImm32(-14) // EFAULT proves mprotect(PROT_NONE) still ran.
	protectedAt := e.JzRel32()
	e.MovEaxImm32(35)
	doneJumps = append(doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, protectedAt)

	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendCommitSymbol)
	emitZeroStatusCheckForTest(e, 36, &doneJumps)
	emitMappingArgsForTest(e)
	e.MovEaxImm32(150) // munlock
	e.Syscall()
	emitZeroStatusCheckForTest(e, 37, &doneJumps)
	emitMappingArgsForTest(e)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryBackendReleaseSymbol)
	emitZeroStatusCheckForTest(e, 38, &doneJumps)
	e.XorEaxEax()

	done := len(e.Buf)
	for _, jump := range doneJumps {
		if err := x64.PatchRel32(e.Buf, jump, done); err != nil {
			panic(err)
		}
	}
	e.PopR12()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// emitInitCallForTest calls init(out16) with a private 16-byte record and
// leaves rax=status plus rdx=the returned process domain handle (zero unless
// the status is OK) so lifecycle fixtures keep their register expectations.
func emitInitCallForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.SubRspImm32(16)
	e.LeaRdiRspDisp(0)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	e.MovRdxFromRspDisp(0)
	e.AddRspImm32(16)
}

func emitRuntimeCallForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	symbol string,
) {
	at := e.CallRel32()
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: symbol,
	})
}

func emitMappingArgsForTest(e *x64.Emitter) {
	e.Emit(0x4c, 0x89, 0xe7)             // mov rdi, r12
	e.Emit(0xbe, 0x00, 0x10, 0x00, 0x00) // mov esi, 4096
}

func emitZeroStatusCheckForTest(e *x64.Emitter, code uint32, doneJumps *[]int) {
	e.TestRaxRax()
	ok := e.JzRel32()
	e.MovEaxImm32(code)
	*doneJumps = append(*doneJumps, e.JmpRel32())
	patchRuntimeJumpForTest(e, ok)
}

func patchRuntimeJumpForTest(e *x64.Emitter, at int) {
	if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
		panic(err)
	}
}

func memoryRuntimeMainObjectForTest(code []byte, relocs []tobj.Reloc) *tobj.Object {
	object := &tobj.Object{
		Target: "linux-x64",
		Module: "memrt.native.test",
		Code:   code,
		Symbols: []tobj.Symbol{{
			Name: "main", Offset: 0, HasSignature: true, ReturnSlots: 1,
			Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: relocs,
	}
	// TOBJ v9 and later require every linked object to carry its contract
	// table; these synthetic test mains declare the memory requirement they
	// actually exercise.
	profile, err := tobj.NewObjectRequirementProfileV1(
		object.Target,
		tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		panic("memrt test object contract: " + err.Error())
	}
	object.RequirementProfile = &profile
	for index := range object.Symbols {
		if object.Symbols[index].Section == 0 {
			object.Symbols[index].Section = tobj.SymbolSectionCodeV1
		}
	}
	return object
}
