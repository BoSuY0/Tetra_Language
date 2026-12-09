package x64core

import (
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/codegen/backend/x64obj"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
)

type scalarCallABIKind int

const (
	scalarCallABISysV scalarCallABIKind = iota + 1
	scalarCallABIWin64
)

func scalarCallABIFromBackendABI(
	abi x64abi.ABI,
) (scalarCallABIKind, machine.CallABIInfo, bool) {
	switch abi.(type) {
	case *x64abi.SysVUnix:
		return scalarCallABISysV, machine.SysVCallABIInfo(), true
	case *x64abi.Win64:
		return scalarCallABIWin64, machine.Win64CallABIInfo(), true
	default:
		return 0, machine.CallABIInfo{}, false
	}
}

func scalarRegisterCallMaxArgs(kind scalarCallABIKind) int {
	switch kind {
	case scalarCallABIWin64:
		return 4
	default:
		return 6
	}
}

func emitMoveRaxToScalarCallArg(e *x64.Emitter, kind scalarCallABIKind, arg int) {
	if kind == scalarCallABIWin64 {
		switch arg {
		case 0:
			e.MovRcxRax()
		case 1:
			e.MovRdxRax()
		case 2:
			e.MovR8Rax()
		case 3:
			e.MovR9Rax()
		}
		return
	}
	switch arg {
	case 0:
		e.MovRdiRax()
	case 1:
		e.MovRsiRax()
	case 2:
		e.MovRdxRax()
	case 3:
		e.MovRcxRax()
	case 4:
		e.MovR8Rax()
	case 5:
		e.MovR9Rax()
	}
}

func emitScalarCallFramePrologue(e *x64.Emitter, kind scalarCallABIKind) {
	if kind == scalarCallABIWin64 {
		e.SubRspImm32(32)
	}
}

func emitScalarCallFrameEpilogue(e *x64.Emitter, kind scalarCallABIKind) {
	if kind == scalarCallABIWin64 {
		e.AddRspImm32(32)
	}
}

func emitScalarTrapCallV1(
	e *x64.Emitter,
	abi x64abi.ABI,
	dataBlobs *[][]byte,
	leaPatches *[]x64obj.LeaPatch,
	callPatches *[]x64obj.CallPatch,
	importPatches *[]x64obj.ImportPatch,
	returnedDiagnosticDataIndex int,
) error {
	if e.Freestanding {
		e.Emit(0x0f, 0x0b) // ud2
		return nil
	}
	kind, _, ok := scalarCallABIFromBackendABI(abi)
	if !ok {
		return fmt.Errorf("x64 scalar trap: unsupported call ABI %T", abi)
	}
	if kind == scalarCallABIWin64 {
		e.MovEcxImm32(runtimeabi.ScalarTrapIntegerDivideByZeroV1)
	} else {
		e.MovEdiImm32(runtimeabi.ScalarTrapIntegerDivideByZeroV1)
	}
	emitScalarCallFramePrologue(e, kind)
	at := e.CallRel32()
	*callPatches = append(*callPatches, x64obj.CallPatch{
		At:   at,
		Name: runtimeabi.ScalarTrapSymbolV1,
	})
	emitScalarCallFrameEpilogue(e, kind)
	if dataBlobs == nil || leaPatches == nil || returnedDiagnosticDataIndex < 0 ||
		returnedDiagnosticDataIndex >= len(*dataBlobs) {
		return fmt.Errorf("x64 scalar trap: missing returned-diagnostic data")
	}
	// The ABI is noreturn. If a hostile or incompatible provider returns, use
	// the frozen raw stderr/exit guard and never continue into user code.
	returned := (*dataBlobs)[returnedDiagnosticDataIndex]
	leaAt := e.LeaRaxRipDisp()
	e.PushRax()
	e.MovEaxImm32(uint32(len(returned)))
	e.PushRax()
	guardDepth := 2
	*leaPatches = append(*leaPatches, x64obj.LeaPatch{
		At: leaAt, DataIndex: returnedDiagnosticDataIndex,
	})
	if err := abi.EmitWriteStderr(e, &guardDepth, importPatches); err != nil {
		return err
	}
	if guardDepth != 0 {
		return fmt.Errorf("x64 scalar trap: returned-diagnostic guard depth = %d", guardDepth)
	}
	if err := abi.EmitExit(
		e,
		runtimeabi.ScalarTrapExitEquivalentV1,
		0,
		importPatches,
	); err != nil {
		return err
	}
	e.Emit(0x0f, 0x0b) // ud2
	return nil
}

type emitScalarTrapV1Func func() error

func patchScalarRel32(e *x64.Emitter, at int, target int) error {
	if err := x64.PatchRel32(e.Buf, at, target); err != nil {
		return fmt.Errorf("x64 scalar control-flow patch: %w", err)
	}
	return nil
}

func emitScalarDivRemI32V1(
	e *x64.Emitter,
	emitTrap emitScalarTrapV1Func,
	remainder bool,
) error {
	e.TestEcxEcx()
	nonzero := e.JnzRel32()
	if err := emitTrap(); err != nil {
		return err
	}
	if err := patchScalarRel32(e, nonzero, len(e.Buf)); err != nil {
		return err
	}
	e.CmpEaxImm32(-1 << 31)
	normalDividend := e.JnzRel32()
	e.CmpEcxImm32(-1)
	normalDivisor := e.JnzRel32()
	if remainder {
		e.XorEdxEdx()
	} else {
		e.MovEaxImm32(uint32(1 << 31))
	}
	done := e.JmpRel32()
	normalAt := len(e.Buf)
	if err := patchScalarRel32(e, normalDividend, normalAt); err != nil {
		return err
	}
	if err := patchScalarRel32(e, normalDivisor, normalAt); err != nil {
		return err
	}
	e.Cdq()
	e.IdivEcx()
	if err := patchScalarRel32(e, done, len(e.Buf)); err != nil {
		return err
	}
	return nil
}

func emitScalarDivRemU32V1(
	e *x64.Emitter,
	emitTrap emitScalarTrapV1Func,
) error {
	e.TestEcxEcx()
	nonzero := e.JnzRel32()
	if err := emitTrap(); err != nil {
		return err
	}
	if err := patchScalarRel32(e, nonzero, len(e.Buf)); err != nil {
		return err
	}
	e.XorEdxEdx()
	e.DivEcx()
	return nil
}

func emitScalarDivRemI64V1(
	e *x64.Emitter,
	emitTrap emitScalarTrapV1Func,
	remainder bool,
) error {
	e.TestRcxRcx()
	nonzero := e.JnzRel32()
	if err := emitTrap(); err != nil {
		return err
	}
	if err := patchScalarRel32(e, nonzero, len(e.Buf)); err != nil {
		return err
	}
	e.MovRdxImm64(uint64(1) << 63)
	e.CmpRaxRdx()
	normalDividend := e.JnzRel32()
	e.CmpRcxImm32(-1)
	normalDivisor := e.JnzRel32()
	if remainder {
		e.XorEdxEdx()
	} else {
		e.MovRaxImm64(uint64(1) << 63)
	}
	done := e.JmpRel32()
	normalAt := len(e.Buf)
	if err := patchScalarRel32(e, normalDividend, normalAt); err != nil {
		return err
	}
	if err := patchScalarRel32(e, normalDivisor, normalAt); err != nil {
		return err
	}
	e.Cqo()
	e.IdivRcx()
	if err := patchScalarRel32(e, done, len(e.Buf)); err != nil {
		return err
	}
	return nil
}

func emitOptionalScalarConversionV1(e *x64.Emitter, kind ir.IRInstrKind) error {
	e.PopRax()
	invalidBranches := make([]int, 0, 2)
	switch kind {
	case ir.IRI32FromI64Optional:
		e.MovsxdRdxEax()
		e.CmpRaxRdx()
		invalidBranches = append(invalidBranches, e.JnzRel32())
		e.MovEdxEdx()
	case ir.IRI32FromU32Optional:
		e.CmpEaxImm32(1<<31 - 1)
		invalidBranches = append(invalidBranches, e.JaRel32())
		e.MovRdxRax()
	case ir.IRU32FromI32Optional:
		e.CmpEaxImm32(0)
		invalidBranches = append(invalidBranches, e.JlRel32())
		e.MovRdxRax()
	case ir.IRU32FromI64Optional:
		e.CmpRaxImm32(0)
		invalidBranches = append(invalidBranches, e.JlRel32())
		e.MovRdxImm64(uint64(^uint32(0)))
		e.CmpRaxRdx()
		invalidBranches = append(invalidBranches, e.JaRel32())
		e.MovRdxRax()
	default:
		return fmt.Errorf("x64 scalar conversion: unsupported IR kind %d", kind)
	}
	e.PushRdx()
	e.MovEaxImm32(1)
	e.PushRax()
	done := e.JmpRel32()
	invalidAt := len(e.Buf)
	for _, branch := range invalidBranches {
		if err := patchScalarRel32(e, branch, invalidAt); err != nil {
			return err
		}
	}
	e.XorEdxEdx()
	e.PushRdx()
	e.XorEaxEax()
	e.PushRax()
	return patchScalarRel32(e, done, len(e.Buf))
}
