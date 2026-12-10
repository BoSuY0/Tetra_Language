package linker

import (
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

func buildLinuxProcessEntryStub(
	binding *callabi.MemoryDomainBindingV1,
) (code []byte, callAt, argumentsAt int) {
	return linuxProcessEntryWithExit(binding, 60)
}

func linuxProcessEntryWithExit(binding *callabi.MemoryDomainBindingV1, sysExit uint32) (
	code []byte, callAt, argumentsAt int,
) {
	e := &x64.Emitter{}
	e.MovRdiFromRspDisp(0)
	e.Emit(0x48, 0x8d, 0x74, 0x24, 0x08) // lea rsi, [rsp+8]: argv
	// argv[argc] is null. The word after it is envp[0].
	e.Emit(0x48, 0x8d, 0x54, 0xfe, 0x08) // lea rdx, [rsi+rdi*8+8]
	argumentsAt = saveLinuxProcessArguments(e)
	callAt = emitSysVExitAfterMain(e, sysExit, binding)
	return e.Buf, callAt, argumentsAt
}

func saveLinuxProcessArguments(e *x64.Emitter) int {
	addressAt := e.LeaRaxRipDisp()
	e.Emit(0x48, 0x89, 0x38) // mov [rax], rdi
	e.Emit(0x48, 0x89, 0x70, runtimeabi.LinuxProcessArgvOffset)
	e.Emit(0x48, 0x89, 0x50, runtimeabi.LinuxProcessEnvpOffset)
	return addressAt
}

func linuxProcessArgumentsStorage() (*tobj.Object, error) {
	const target = "linux-x64"
	profile, err := tobj.NewObjectRequirementProfileV1(target, 0)
	if err != nil {
		return nil, err
	}
	return &tobj.Object{
		Target: target, Module: "__tetra_process_entry",
		Data: make([]byte, runtimeabi.LinuxProcessArgumentsBytes),
		Symbols: []tobj.Symbol{{
			Name: runtimeabi.LinuxProcessArgumentsSymbol, Section: tobj.SymbolSectionDataV1,
		}},
		RequirementProfile: &profile,
	}, nil
}

// LinuxRawEntryObject supplies the kernel entry for a system link without a CRT.
func LinuxRawEntryObject(target, main string) (*tobj.Object, error) {
	if target != "linux-x64" || main == "" {
		return nil, fmt.Errorf("CRT-free Linux x64 entry requires a Tetra main")
	}
	code, callAt, argumentsAt := buildLinuxProcessEntryStub(nil)
	return linuxProcessEntryObject("_start", main, code, callAt, argumentsAt)
}

// LinuxCRTEntryObject receives argc, argv and envp from the host C runtime.
func LinuxCRTEntryObject(main string) (*tobj.Object, error) {
	if main == "" {
		return nil, fmt.Errorf("Linux x64 C startup requires a Tetra main")
	}
	e := &x64.Emitter{}
	// The CRT passes argc as a C int. The record uses a native word.
	e.Emit(0x89, 0xff) // mov edi, edi
	argumentsAt := saveLinuxProcessArguments(e)
	jump := e.JmpRel32()
	return linuxProcessEntryObject("main", main, e.Buf, jump, argumentsAt)
}

func linuxProcessEntryObject(public, next string, code []byte, callAt, argumentsAt int) (
	*tobj.Object, error,
) {
	obj, err := linuxProcessArgumentsStorage()
	if err != nil {
		return nil, err
	}
	obj.Code = code
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: public, Section: tobj.SymbolSectionCodeV1, NativeExport: true,
	})
	obj.Relocs = []tobj.Reloc{
		{Kind: tobj.RelocCallRel32, Name: next, At: uint32(callAt)},
		{Kind: tobj.RelocDataDisp32, At: uint32(argumentsAt)},
	}
	return obj, nil
}
