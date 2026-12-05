package scalarrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const linuxX32SyscallBit uint32 = 0x40000000

func BuildMacOSX64Object() (*tobj.Object, error) {
	return macOSX64Object()
}

var macOSX64Object = tobj.CacheObject(buildMacOSX64Object)

func buildMacOSX64Object() (*tobj.Object, error) {
	return buildSysVX64Object("macos-x64", 0x2000004, 0x2000001)
}

func BuildLinuxX32Object() (*tobj.Object, error) {
	return buildSysVX64Object(
		"linux-x32",
		linuxX32SyscallBit+1,
		linuxX32SyscallBit+231,
	)
}

func BuildWindowsX64Object() (*tobj.Object, error) {
	return windowsX64Object()
}

var windowsX64Object = tobj.CacheObject(buildWindowsX64Object)

func buildWindowsX64Object() (*tobj.Object, error) {
	contract := runtimeabi.ScalarTrapContractV1()
	returnedDataOffset := len(contract.UnknownCodeDiagnostic) +
		len(contract.IntegerDivideByZeroDiagnostic)
	e := &x64.Emitter{}
	e.CmpEcxImm32(int32(contract.IntegerDivideByZeroCode))
	knownAt := e.JzRel32()
	relocs := emitWindowsX64TrapTerminalV1(
		e,
		0,
		len(contract.UnknownCodeDiagnostic),
		returnedDataOffset,
		len(contract.ReturnedDiagnostic),
	)
	knownOffset := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, knownAt, knownOffset); err != nil {
		return nil, fmt.Errorf("scalar trap runtime: patch Windows known-code branch: %w", err)
	}
	knownDataOffset := len(contract.UnknownCodeDiagnostic)
	relocs = append(relocs, emitWindowsX64TrapTerminalV1(
		e,
		knownDataOffset,
		len(contract.IntegerDivideByZeroDiagnostic),
		returnedDataOffset,
		len(contract.ReturnedDiagnostic),
	)...)
	data := make([]byte, 0, len(contract.UnknownCodeDiagnostic)+
		len(contract.IntegerDivideByZeroDiagnostic)+len(contract.ReturnedDiagnostic))
	data = append(data, contract.UnknownCodeDiagnostic...)
	data = append(data, contract.IntegerDivideByZeroDiagnostic...)
	data = append(data, contract.ReturnedDiagnostic...)
	obj := scalarTrapObjectV1("windows-x64", e.Buf, data, relocs)
	if err := applyScalarObjectContractV1(obj); err != nil {
		return nil, err
	}
	if err := ValidateObject(obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func emitWindowsX64TrapTerminalV1(
	e *x64.Emitter,
	dataOffset int,
	diagnosticBytes int,
	returnedDataOffset int,
	returnedBytes int,
) []tobj.Reloc {
	// Win64 entry RSP is 8 mod 16. Reserve shadow space, the fifth argument,
	// one DWORD result, and alignment for both calls.
	e.SubRspImm32(56)
	writeDiagnostic := func(offset int, length int) []tobj.Reloc {
		e.MovEcxImm32(0xfffffff4) // STD_ERROR_HANDLE (-12)
		getStdHandleAt := e.CallRipDisp32()
		e.MovRcxRax()
		dataAt := e.LeaRaxRipDisp()
		e.MovRdxRax()
		e.MovR8dImm32(uint32(length))
		e.LeaR9RspDisp(40)
		e.XorEaxEax()
		e.MovMem32RspDispEax(32) // lpOverlapped = NULL
		e.MovMem32RspDispEax(40) // written = 0
		writeFileAt := e.CallRipDisp32()
		return []tobj.Reloc{
			{
				Kind: tobj.RelocImportCallRel32,
				At:   uint32(getStdHandleAt),
				Name: "kernel32.GetStdHandle",
			},
			{Kind: tobj.RelocDataDisp32, At: uint32(dataAt), Addend: uint32(offset)},
			{Kind: tobj.RelocImportCallRel32, At: uint32(writeFileAt), Name: "kernel32.WriteFile"},
		}
	}
	relocs := writeDiagnostic(dataOffset, diagnosticBytes)
	e.MovEcxImm32(runtimeabi.ScalarTrapExitEquivalentV1)
	exitProcessAt := e.CallRipDisp32()
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocImportCallRel32, At: uint32(exitProcessAt), Name: "kernel32.ExitProcess",
	})
	// A returned ExitProcess call is an ABI fault. Report it without calling
	// the scalar trap helper recursively, then make a second terminal attempt.
	relocs = append(relocs, writeDiagnostic(returnedDataOffset, returnedBytes)...)
	e.MovEcxImm32(runtimeabi.ScalarTrapExitEquivalentV1)
	returnedExitProcessAt := e.CallRipDisp32()
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocImportCallRel32, At: uint32(returnedExitProcessAt), Name: "kernel32.ExitProcess",
	})
	e.AddRspImm32(56)
	e.Emit(0x0f, 0x0b) // ud2 if ExitProcess returns
	return relocs
}

func BuildLinuxX86Object() (*tobj.Object, error) {
	contract := runtimeabi.ScalarTrapContractV1()
	returnedDataOffset := len(contract.UnknownCodeDiagnostic) +
		len(contract.IntegerDivideByZeroDiagnostic)
	code := make([]byte, 0, 128)
	code = append(code, 0x8b, 0x44, 0x24, 0x04) // mov eax,[esp+4]
	code = append(code, 0x83, 0xf8, byte(contract.IntegerDivideByZeroCode))
	code = append(code, 0x0f, 0x84, 0, 0, 0, 0) // je known
	knownPatch := len(code) - 4
	unknownDataAt, unknownReturnedDataAt := emitLinuxX86TrapTerminalV1(
		&code,
		len(contract.UnknownCodeDiagnostic),
	)
	knownOffset := len(code)
	patchRel32BytesV1(code, knownPatch, knownOffset)
	knownDataAt, knownReturnedDataAt := emitLinuxX86TrapTerminalV1(
		&code,
		len(contract.IntegerDivideByZeroDiagnostic),
	)
	data := make([]byte, 0, len(contract.UnknownCodeDiagnostic)+
		len(contract.IntegerDivideByZeroDiagnostic)+len(contract.ReturnedDiagnostic))
	data = append(data, contract.UnknownCodeDiagnostic...)
	knownDataOffset := len(data)
	data = append(data, contract.IntegerDivideByZeroDiagnostic...)
	data = append(data, contract.ReturnedDiagnostic...)
	obj := scalarTrapObjectV1("linux-x86", code, data, []tobj.Reloc{
		{Kind: tobj.RelocDataAbs32, At: uint32(unknownDataAt)},
		{
			Kind:   tobj.RelocDataAbs32,
			At:     uint32(unknownReturnedDataAt),
			Addend: uint32(returnedDataOffset),
		},
		{Kind: tobj.RelocDataAbs32, At: uint32(knownDataAt), Addend: uint32(knownDataOffset)},
		{
			Kind:   tobj.RelocDataAbs32,
			At:     uint32(knownReturnedDataAt),
			Addend: uint32(returnedDataOffset),
		},
	})
	if err := applyScalarObjectContractV1(obj); err != nil {
		return nil, err
	}
	if err := ValidateObject(obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func emitLinuxX86TrapTerminalV1(code *[]byte, diagnosticBytes int) (int, int) {
	emitMovImm32V1(code, 0xb8, 4)           // eax = sys_write
	emitMovImm32V1(code, 0xbb, 2)           // ebx = stderr
	*code = append(*code, 0xb9, 0, 0, 0, 0) // ecx = data
	dataAt := len(*code) - 4
	emitMovImm32V1(code, 0xba, uint32(diagnosticBytes))
	*code = append(*code, 0xcd, 0x80)
	emitMovImm32V1(code, 0xb8, 252) // eax = sys_exit_group
	emitMovImm32V1(code, 0xbb, runtimeabi.ScalarTrapExitEquivalentV1)
	*code = append(*code, 0xcd, 0x80)
	emitMovImm32V1(code, 0xb8, 4)           // eax = sys_write
	emitMovImm32V1(code, 0xbb, 2)           // ebx = stderr
	*code = append(*code, 0xb9, 0, 0, 0, 0) // ecx = returned diagnostic
	returnedDataAt := len(*code) - 4
	emitMovImm32V1(code, 0xba, uint32(len(runtimeabi.ScalarTrapContractV1().ReturnedDiagnostic)))
	*code = append(*code, 0xcd, 0x80)
	emitMovImm32V1(code, 0xb8, 252)
	emitMovImm32V1(code, 0xbb, runtimeabi.ScalarTrapExitEquivalentV1)
	*code = append(*code, 0xcd, 0x80, 0x0f, 0x0b)
	return dataAt, returnedDataAt
}

func emitMovImm32V1(code *[]byte, opcode byte, value uint32) {
	*code = append(*code, opcode, 0, 0, 0, 0)
	binary.LittleEndian.PutUint32((*code)[len(*code)-4:], value)
}

func patchRel32BytesV1(code []byte, at int, target int) {
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(target-(at+4))))
}

func scalarTrapObjectV1(
	target string,
	code []byte,
	data []byte,
	relocs []tobj.Reloc,
) *tobj.Object {
	contract := runtimeabi.ScalarTrapContractV1()
	return &tobj.Object{
		Target: target,
		Module: runtimeabi.ScalarTrapRuntimeModuleV1,
		Code:   code,
		Data:   data,
		Symbols: []tobj.Symbol{{
			Name:              contract.Symbol,
			Section:           tobj.SymbolSectionCodeV1,
			Offset:            0,
			HasSignature:      true,
			ParamSlots:        contract.ParamSlots,
			ReturnSlots:       contract.ReturnSlots,
			HasContractDigest: true,
			ContractDigest:    contract.DigestBytes,
		}},
		Relocs: relocs,
	}
}

func applyScalarObjectContractV1(obj *tobj.Object) error {
	if obj == nil {
		return fmt.Errorf("scalar trap runtime: missing object")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(obj.Target, 0)
	if err != nil {
		return fmt.Errorf("scalar trap runtime object contract: %w", err)
	}
	obj.RequirementProfile = &profile
	for index := range obj.Symbols {
		if obj.Symbols[index].Section == 0 {
			obj.Symbols[index].Section = tobj.SymbolSectionCodeV1
		}
	}
	return nil
}
