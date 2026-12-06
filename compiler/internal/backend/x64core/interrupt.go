package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func emitInterrupt(
	e *x64.Emitter, abi x64abi.ABI, fn ir.IRFunc, patches *[]x64obj.CallPatch,
) error {
	if !e.Freestanding || fn.ReturnSlots != 0 || fn.ParamSlots < 1 || fn.ParamSlots > 2 {
		return fmt.Errorf("invalid x86-64 interrupt adapter for %q", fn.Name)
	}
	// The processor saves the stack pointer and flags in its frame.
	e.Emit(0x50, 0x51, 0x52, 0x53, 0x55, 0x56, 0x57)
	for r := byte(0); r < 8; r++ {
		e.Emit(0x41, 0x50+r)
	}
	e.Emit(0x49, 0x89, 0xe4)       // mov r12, rsp
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	e.Emit(0xfc)                   // cld
	frame := byte(15 * 8)
	if fn.ParamSlots == 2 {
		frame += 8
	}
	e.Emit(0x49, 0x8d, 0x44, 0x24, frame) // lea rax, [r12 + frame]
	e.PushRax()
	if fn.ParamSlots == 2 {
		e.Emit(0x41, 0xff, 0x74, 0x24, 0x78) // push qword [r12 + 120]
	}
	depth := fn.ParamSlots
	if err := abi.EmitCall(e, ir.IRInstr{
		Kind: ir.IRCall, Name: fn.CExportTarget, ArgSlots: depth,
	}, &depth, patches); err != nil {
		return err
	}
	e.Emit(0x4c, 0x89, 0xe4) // mov rsp, r12
	for r := 7; r >= 0; r-- {
		e.Emit(0x41, 0x58+byte(r))
	}
	e.Emit(0x5f, 0x5e, 0x5d, 0x5b, 0x5a, 0x59, 0x58)
	if fn.ParamSlots == 2 {
		e.Emit(0x48, 0x83, 0xc4, 0x08) // drop the exception error code
	}
	e.Emit(0x48, 0xcf) // iretq
	return nil
}
