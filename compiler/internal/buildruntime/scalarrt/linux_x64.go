package scalarrt

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxX64SysWrite     = 1
	linuxX64SysExitGroup = 231
)

func BuildLinuxX64Object() (*tobj.Object, error) {
	return linuxX64Object()
}

var linuxX64Object = tobj.CacheObject(buildLinuxX64Object)

func buildLinuxX64Object() (*tobj.Object, error) {
	return buildSysVX64Object("linux-x64", linuxX64SysWrite, linuxX64SysExitGroup)
}

func buildSysVX64Object(target string, sysWrite uint32, sysExit uint32) (*tobj.Object, error) {
	contract := runtimeabi.ScalarTrapContractV1()
	unknownDataOffset := 0
	knownDataOffset := len(contract.UnknownCodeDiagnostic)
	returnedDataOffset := knownDataOffset + len(contract.IntegerDivideByZeroDiagnostic)
	e := &x64.Emitter{}
	e.CmpEdiImm32(int32(contract.IntegerDivideByZeroCode))
	knownAt := e.JzRel32()
	relocs := emitSysVX64TrapTerminal(
		e,
		unknownDataOffset,
		len(contract.UnknownCodeDiagnostic),
		returnedDataOffset,
		len(contract.ReturnedDiagnostic),
		sysWrite,
		sysExit,
		target == "macos-x64",
	)
	knownOffset := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, knownAt, knownOffset); err != nil {
		return nil, fmt.Errorf("scalar trap runtime: patch known-code branch: %w", err)
	}
	relocs = append(relocs, emitSysVX64TrapTerminal(
		e,
		knownDataOffset,
		len(contract.IntegerDivideByZeroDiagnostic),
		returnedDataOffset,
		len(contract.ReturnedDiagnostic),
		sysWrite,
		sysExit,
		target == "macos-x64",
	)...)
	for _, patch := range e.ImportPatches {
		relocs = append(relocs, tobj.Reloc{
			Kind: tobj.RelocIATDisp32, At: uint32(patch.At), Name: patch.Name,
		})
	}
	data := make([]byte, 0, len(contract.UnknownCodeDiagnostic)+
		len(contract.IntegerDivideByZeroDiagnostic)+len(contract.ReturnedDiagnostic))
	data = append(data, contract.UnknownCodeDiagnostic...)
	data = append(data, contract.IntegerDivideByZeroDiagnostic...)
	data = append(data, contract.ReturnedDiagnostic...)
	obj := &tobj.Object{
		Target: target,
		Module: runtimeabi.ScalarTrapRuntimeModuleV1,
		Code:   e.Buf,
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
	if err := applyScalarObjectContractV1(obj); err != nil {
		return nil, err
	}
	if err := ValidateObject(obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func emitSysVX64TrapTerminal(
	e *x64.Emitter,
	diagnosticDataOffset int,
	diagnosticBytes int,
	returnedDataOffset int,
	returnedBytes int,
	sysWrite uint32,
	sysExit uint32,
	libSystem bool,
) []tobj.Reloc {
	write := func() {
		if libSystem {
			e.CallSysVImport("_write")
			return
		}
		e.MovEaxImm32(sysWrite)
		e.Syscall()
	}
	exit := func() {
		e.MovEdiImm32(runtimeabi.ScalarTrapExitEquivalentV1)
		if libSystem {
			e.CallSysVImport("_exit")
			return
		}
		e.MovEaxImm32(sysExit)
		e.Syscall()
	}
	e.MovEdiImm32(2)
	diagnosticRelocAt := e.LeaRsiRipDisp()
	e.MovEdxImm32(uint32(diagnosticBytes))
	write()
	exit()
	// A returned exit syscall is an ABI fault. Report it through the same raw
	// stderr/exit path without recursively invoking the trap helper.
	e.MovEdiImm32(2)
	returnedRelocAt := e.LeaRsiRipDisp()
	e.MovEdxImm32(uint32(returnedBytes))
	write()
	exit()
	e.Emit(0x0f, 0x0b) // ud2
	return []tobj.Reloc{
		{
			Kind:   tobj.RelocDataDisp32,
			At:     uint32(diagnosticRelocAt),
			Addend: uint32(diagnosticDataOffset),
		},
		{
			Kind:   tobj.RelocDataDisp32,
			At:     uint32(returnedRelocAt),
			Addend: uint32(returnedDataOffset),
		},
	}
}
