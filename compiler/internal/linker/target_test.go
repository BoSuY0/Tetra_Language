package linker

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinkLinuxRejectsNonLinuxTargetObject(t *testing.T) {
	_, err := LinkLinuxX64([]*tobj.Object{{
		Target:  "windows-x64",
		Module:  "wrong",
		Code:    []byte{0xC3},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
	}}, "main")
	if err == nil {
		t.Fatalf("expected mismatch error")
	}
	if !strings.Contains(err.Error(), "linker target mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkLinuxX32RejectsNonX32TargetObject(t *testing.T) {
	_, err := LinkLinuxX32([]*tobj.Object{{
		Target:  "linux-x64",
		Module:  "wrong",
		Code:    []byte{0xC3},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
	}}, "main")
	if err == nil {
		t.Fatalf("expected mismatch error")
	}
	if !strings.Contains(err.Error(), "linker target mismatch") ||
		!strings.Contains(err.Error(), "linux-x32") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkLinuxX32UsesX32ExitSyscall(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX32, []*tobj.Object{{
		Target:  "linux-x32",
		Module:  "main",
		Code:    []byte{0xC3},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
	}}, "main")
	if err != nil {
		t.Fatalf("link x32: %v", err)
	}
	if !containsMovEaxImm32LinkerTest(img.Code, 0x40000000+60) {
		t.Fatalf("missing x32 exit syscall number in entry stub: % x", img.Code)
	}
	if containsMovEaxImm32LinkerTest(img.Code, 60) {
		t.Fatalf("x32 entry stub emitted plain x64 exit syscall number: % x", img.Code)
	}
}

func TestLinkLinuxX86UsesI386ExitInt80(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX86, []*tobj.Object{{
		Target:  "linux-x86",
		Module:  "main",
		Code:    []byte{0xC3},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
	}}, "main")
	if err != nil {
		t.Fatalf("link x86: %v", err)
	}
	if !bytes.Contains(
		img.Code,
		[]byte{0x89, 0xC3, 0xB8, 0x01, 0x00, 0x00, 0x00, 0xCD, 0x80},
	) {
		t.Fatalf("missing i386 exit int 0x80 stub: % x", img.Code)
	}
	if containsMovEaxImm32LinkerTest(img.Code, 60) {
		t.Fatalf("x86 entry stub emitted x64 exit syscall number: % x", img.Code)
	}
}

func TestLinkLinuxX86PatchesAbsoluteDataRelocs(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX86, []*tobj.Object{{
		Target:  "linux-x86",
		Module:  "main",
		Code:    []byte{0xA1, 0, 0, 0, 0, 0xC3}, // mov eax, moffs32; ret
		Data:    []byte{0x2a, 0, 0, 0, 0, 0, 0, 0},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
		Relocs:  []tobj.Reloc{{Kind: tobj.RelocDataAbs32, At: 1}},
	}}, "main")
	if err != nil {
		t.Fatalf("link x86: %v", err)
	}
	loadAt := bytes.IndexByte(img.Code, 0xA1)
	if loadAt < 0 {
		t.Fatalf("missing x86 absolute load in linked code: % x", img.Code)
	}
	got := binary.LittleEndian.Uint32(img.Code[loadAt+1 : loadAt+5])
	layout := elf.LinuxX86LayoutV8(len(img.Code), len(img.RData), len(img.Data))
	want := uint32(elf.LinuxX86BaseVaddr + layout.DataOffset)
	if got != want {
		t.Fatalf("x86 absolute data reloc = %#x, want %#x", got, want)
	}
}

func TestLinkLinuxX86PatchesAbsoluteFunctionAddressRelocs(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX86, []*tobj.Object{
		{
			Target:  "linux-x86",
			Module:  "a",
			Code:    []byte{0xC3},
			Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
		},
		{
			Target:  "linux-x86",
			Module:  "b",
			Code:    []byte{0xB8, 0, 0, 0, 0, 0xC3}, // mov eax, imm32; ret
			Symbols: []tobj.Symbol{{Name: "addr_user", Offset: 0}},
			Relocs:  []tobj.Reloc{{Kind: tobj.RelocFuncAddrAbs32, At: 1, Name: "main"}},
		},
	}, "main")
	if err != nil {
		t.Fatalf("link x86: %v", err)
	}
	stubLen := len(emitEntryStubForTestX86())
	mainAt := alignLinkerObjectForTest(stubLen)
	movAt := alignLinkerObjectForTest(mainAt + 1)
	if movAt+5 > len(img.Code) || img.Code[movAt] != 0xB8 {
		t.Fatalf("missing x86 mov eax, imm32 in linked code: % x", img.Code)
	}
	got := binary.LittleEndian.Uint32(img.Code[movAt+1 : movAt+5])
	layout := elf.LinuxX86Layout(len(img.Code), len(img.Data))
	want := uint32(elf.LinuxX86BaseVaddr + layout.CodeOffset + mainAt)
	if got != want {
		t.Fatalf("x86 absolute function address reloc = %#x, want %#x", got, want)
	}
}

func TestLinkLinuxX32DataRelocsUseELF32X32Layout(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX32, []*tobj.Object{{
		Target: "linux-x32",
		Module: "main",
		Code: []byte{
			0x48, 0x8D, 0x05, 0, 0, 0, 0, // lea rax,[rip+data]
			0xC3,
		},
		Data:    []byte{0x2a},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocDataDisp32,
			At:   3,
		}},
	}}, "main")
	if err != nil {
		t.Fatalf("link x32: %v", err)
	}
	leaAt := bytes.Index(img.Code, []byte{0x48, 0x8D, 0x05})
	if leaAt < 0 {
		t.Fatalf("missing test lea instruction in linked code: % x", img.Code)
	}
	gotDisp := int32(binary.LittleEndian.Uint32(img.Code[leaAt+3 : leaAt+7]))
	layout := elf.LinuxX32LayoutV8(len(img.Code), len(img.RData), len(img.Data))
	wantDisp := int32((layout.DataOffset - layout.CodeOffset) - (leaAt + 7))
	if gotDisp != wantDisp {
		t.Fatalf("x32 data relocation disp = %#x, want %#x", gotDisp, wantDisp)
	}
}

func TestLinkLinuxX64PatchesAbsoluteDataRelocs(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX64, []*tobj.Object{{
		Target:  "linux-x64",
		Module:  "main",
		Code:    []byte{0xA1, 0, 0, 0, 0, 0xC3},
		Data:    []byte{0x2a},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
		Relocs:  []tobj.Reloc{{Kind: tobj.RelocDataAbs32, At: 1}},
	}}, "main")
	if err != nil {
		t.Fatalf("link x64 absolute data relocation: %v", err)
	}
	loadAt := bytes.IndexByte(img.Code, 0xA1)
	if loadAt < 0 || loadAt+5 > len(img.Code) {
		t.Fatalf("missing absolute test load in linked code: % x", img.Code)
	}
	got := binary.LittleEndian.Uint32(img.Code[loadAt+1 : loadAt+5])
	layout := elf.LinuxX64LayoutV8(len(img.Code), len(img.RData), len(img.Data), false)
	want := uint32(elf.LinuxX64BaseVaddr + layout.DataOffset)
	if got != want {
		t.Fatalf("absolute data address = %#x, want %#x", got, want)
	}
}

func TestLinkLinuxX64InjectsAuthenticatedProcessBindingForCallABIV3Entry(
	t *testing.T,
) {
	obj := linuxX64MemoryEntryObjectForTest(t)
	img, err := linkELFV8ForTest(t, LinkLinuxX64, []*tobj.Object{obj}, "main")
	if err != nil {
		t.Fatalf("link CallABI v3 entry: %v", err)
	}
	wantPrefix := make([]byte, 0, 20)
	wantPrefix = append(wantPrefix, 0x48, 0xbf) // movabs rdi, process domain
	wantPrefix = binary.LittleEndian.AppendUint64(
		wantPrefix,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	wantPrefix = append(wantPrefix, 0x48, 0xbe) // movabs rsi, allocator authority
	wantPrefix = binary.LittleEndian.AppendUint64(
		wantPrefix,
		runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
	)
	if !bytes.HasPrefix(img.Code, wantPrefix) {
		t.Fatalf("CallABI v3 entry prefix = % x, want % x", img.Code, wantPrefix)
	}
}

func TestLinkLinuxX64RejectsMissingOrTamperedCallABIV3EntryIdentity(
	t *testing.T,
) {
	for name, mutate := range map[string]func(*tobj.Symbol){
		"missing semantic identity": func(sym *tobj.Symbol) {
			sym.HasContractDigest = false
			sym.ContractDigest = [32]byte{}
		},
		"missing physical identity": func(sym *tobj.Symbol) {
			sym.HasCallABIDigest = false
			sym.CallABIDigest = [32]byte{}
		},
		"swapped or tampered physical identity": func(sym *tobj.Symbol) {
			sym.CallABIDigest[0] ^= 0x80
		},
	} {
		t.Run(name, func(t *testing.T) {
			obj := linuxX64MemoryEntryObjectForTest(t)
			mutate(&obj.Symbols[0])
			_, err := linkELFV8ForTest(t, LinkLinuxX64, []*tobj.Object{obj}, "main")
			if err == nil || !strings.Contains(err.Error(), "entry CallABI v3") {
				t.Fatalf("entry identity error = %v", err)
			}
		})
	}
}

func linuxX64MemoryEntryObjectForTest(t *testing.T) *tobj.Object {
	t.Helper()
	functionDigest, err := tobj.ParseContractDigest(
		"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	)
	if err != nil {
		t.Fatalf("parse function digest: %v", err)
	}
	owners, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatalf("empty owner-token contract: %v", err)
	}
	abi, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		ResultValueSlots:              1,
		OwnerTokens:                   owners,
		RequiresMemDomain:             true,
		LogicalFunctionContractDigest: tobj.FormatContractDigest(functionDigest),
	})
	if err != nil {
		t.Fatalf("derive entry CallABI v3: %v", err)
	}
	physicalDigest, err := tobj.ParseContractDigest(abi.PhysicalDigest)
	if err != nil {
		t.Fatalf("parse physical CallABI digest: %v", err)
	}
	return &tobj.Object{
		Target: "linux-x64",
		Module: "main",
		Code:   []byte{0xb8, 42, 0, 0, 0, 0xc3}, // mov eax, 42; ret
		Symbols: []tobj.Symbol{{
			Name:              "main",
			Offset:            0,
			HasSignature:      true,
			ParamSlots:        2,
			ReturnSlots:       1,
			HasContractDigest: true,
			ContractDigest:    functionDigest,
			HasCallABIDigest:  true,
			CallABIDigest:     physicalDigest,
		}},
	}
}

func TestLinkLinuxX64PatchesStaticRuntimeDataToCodeRelocs(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX64, []*tobj.Object{{
		Target:  "linux-x64",
		Module:  "main",
		Code:    []byte{0xC3},
		Data:    make([]byte, 28),
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocDataFuncDisp32, At: 0, Addend: 0},
			{Kind: tobj.RelocDataFuncAbs64, At: 4, Addend: 0},
			{Kind: tobj.RelocDataDataAbs64, At: 12, Addend: 20},
		},
	}}, "main")
	if err != nil {
		t.Fatalf("link x64 static runtime data-to-code relocations: %v", err)
	}
	layout := elf.LinuxX64LayoutV8(len(img.Code), len(img.RData), len(img.Data), false)
	stub, _ := emitEntryStubSysVUnixX64(60)
	target := uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset + alignLinkerObjectForTest(len(stub)))
	source := uint64(elf.LinuxX64BaseVaddr + layout.DataOffset)
	if got, want := int32(binary.LittleEndian.Uint32(img.Data[:4])), int32(target-(source+4)); got != want {
		t.Fatalf("data-to-code disp32 = %d, want %d", got, want)
	}
	if got := binary.LittleEndian.Uint64(img.Data[4:12]); got != target {
		t.Fatalf("data-to-code abs64 = %#x, want %#x", got, target)
	}
	if got, want := binary.LittleEndian.Uint64(img.Data[12:20]), source+20; got != want {
		t.Fatalf("data-to-data abs64 = %#x, want %#x", got, want)
	}
}

func TestLinkLinuxX64PatchesAbsoluteFunctionAddressRelocs(t *testing.T) {
	img, err := linkELFV8ForTest(t, LinkLinuxX64, []*tobj.Object{{
		Target:  "linux-x64",
		Module:  "main",
		Code:    []byte{0xB8, 0, 0, 0, 0, 0xC3},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
		Relocs:  []tobj.Reloc{{Kind: tobj.RelocFuncAddrAbs32, At: 1, Name: "main"}},
	}}, "main")
	if err != nil {
		t.Fatalf("link x64 absolute function address relocation: %v", err)
	}
	stub, _ := emitEntryStubSysVUnixX64(60)
	layout := elf.LinuxX64LayoutV8(len(img.Code), len(img.RData), len(img.Data), false)
	address := uint32(elf.LinuxX64BaseVaddr + layout.CodeOffset + alignLinkerObjectForTest(len(stub)))
	if !containsMovEaxImm32LinkerTest(img.Code, address) {
		t.Fatalf("missing patched absolute function address %#x", address)
	}
}

func containsMovEaxImm32LinkerTest(code []byte, imm uint32) bool {
	needle := []byte{0xB8, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(needle[1:], imm)
	return bytes.Contains(code, needle)
}

func alignLinkerObjectForTest(offset int) int {
	return (offset + 15) &^ 15
}

func emitEntryStubForTestX86() []byte {
	stub, _ := emitEntryStubSysVLinuxX86()
	return stub
}

func TestLinkWindowsRejectsNonWindowsTargetObject(t *testing.T) {
	_, err := LinkWindowsX64([]*tobj.Object{{
		Target:  "linux-x64",
		Module:  "wrong",
		Code:    []byte{0xC3},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
	}}, "main")
	if err == nil {
		t.Fatalf("expected mismatch error")
	}
	if !strings.Contains(err.Error(), "linker target mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkMachORejectsNonMacTargetObject(t *testing.T) {
	_, err := LinkMacOSX64([]*tobj.Object{{
		Target:  "linux-x64",
		Module:  "wrong",
		Code:    []byte{0xC3},
		Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
	}}, "main")
	if err == nil {
		t.Fatalf("expected mismatch error")
	}
	if !strings.Contains(err.Error(), "linker target mismatch") {
		t.Fatalf("unexpected error: %v", err)
	}
}
