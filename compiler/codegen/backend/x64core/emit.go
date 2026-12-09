package x64core

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/model"
)

type labelPatch struct {
	at    int
	label int
}

func emitLinuxShadowStackContextSwitch(
	e *x64.Emitter,
	resumeLabel int,
	patches *[]labelPatch,
) error {
	// Save a normal-stack frame that does not contain the scheduler-owned r15.
	e.SubRspImm32(48)
	e.Emit(0x4c, 0x89, 0x34, 0x24)       // mov [rsp+0],r14
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x08) // mov [rsp+8],r13
	e.Emit(0x4c, 0x89, 0x64, 0x24, 0x10) // mov [rsp+16],r12
	e.Emit(0x48, 0x89, 0x6c, 0x24, 0x18) // mov [rsp+24],rbp
	e.Emit(0x48, 0x89, 0x5c, 0x24, 0x20) // mov [rsp+32],rbx
	resumeAt := e.LeaRaxRipDisp()
	*patches = append(*patches, labelPatch{at: resumeAt, label: resumeLabel})
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x28) // mov [rsp+40],rax
	e.MovMem64RdiDispRsp(0)

	// A non-kernel executable can leave SHSTK disabled. RDSSP is then a no-op,
	// so use the same authenticated normal frame without executing RSTORSSP.
	e.XorEaxEax()
	e.Emit(0xf3, 0x48, 0x0f, 0x1e, 0xc8) // rdsspq rax
	e.TestRaxRax()
	shadowDisabledAt := e.JzRel32()

	// Save the outgoing restore-token address, then pivot to the target SSP.
	e.AddRaxImm32(-8)
	e.MovMem64RdiDispRax(8)
	e.MovRdiRsi()
	e.MovRdxFromRdiDisp(8)
	e.Emit(
		0xf3, 0x0f, 0x01, 0x2a, // rstorssp [rdx]
		0xf3, 0x0f, 0x01, 0xea, // saveprevssp
	)
	shadowReadyOff := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, shadowDisabledAt, shadowReadyOff); err != nil {
		return err
	}

	e.MovRdiRsi()
	e.MovRspFromRdiDisp(0)
	e.Emit(0x4c, 0x8b, 0x34, 0x24)       // mov r14,[rsp+0]
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x08) // mov r13,[rsp+8]
	e.Emit(0x4c, 0x8b, 0x64, 0x24, 0x10) // mov r12,[rsp+16]
	e.Emit(0x48, 0x8b, 0x6c, 0x24, 0x18) // mov rbp,[rsp+24]
	e.Emit(0x48, 0x8b, 0x5c, 0x24, 0x20) // mov rbx,[rsp+32]
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x28) // mov rax,[rsp+40]
	e.AddRspImm32(48)
	e.Emit(0xff, 0xe0) // jmp rax
	return nil
}

func emitLegacySysVContextSwitchV2(
	e *x64.Emitter,
	resumeLabel int,
	patches *[]labelPatch,
) {
	// Keep the portable SysV frame identical to the authenticated normal-stack
	// half of the Linux shadow-stack path. The legacy path does not touch r15 or
	// execute CET instructions, and the shared self-host source can initialize
	// one 48-byte context frame on every SysV target.
	e.SubRspImm32(48)
	e.Emit(0x4c, 0x89, 0x34, 0x24)       // mov [rsp+0],r14
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x08) // mov [rsp+8],r13
	e.Emit(0x4c, 0x89, 0x64, 0x24, 0x10) // mov [rsp+16],r12
	e.Emit(0x48, 0x89, 0x6c, 0x24, 0x18) // mov [rsp+24],rbp
	e.Emit(0x48, 0x89, 0x5c, 0x24, 0x20) // mov [rsp+32],rbx
	resumeAt := e.LeaRaxRipDisp()
	*patches = append(*patches, labelPatch{at: resumeAt, label: resumeLabel})
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x28) // mov [rsp+40],rax
	e.MovMem64RdiDispRsp(0)
	e.MovRdiRsi()
	e.MovRspFromRdiDisp(0)
	e.Emit(0x4c, 0x8b, 0x34, 0x24)       // mov r14,[rsp+0]
	e.Emit(0x4c, 0x8b, 0x6c, 0x24, 0x08) // mov r13,[rsp+8]
	e.Emit(0x4c, 0x8b, 0x64, 0x24, 0x10) // mov r12,[rsp+16]
	e.Emit(0x48, 0x8b, 0x6c, 0x24, 0x18) // mov rbp,[rsp+24]
	e.Emit(0x48, 0x8b, 0x5c, 0x24, 0x20) // mov rbx,[rsp+32]
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x28) // mov rax,[rsp+40]
	e.AddRspImm32(48)
	e.Emit(0xff, 0xe0) // jmp rax
}

func stackSliceMaxElements(kind ir.IRInstrKind) int32 {
	const maxI32AllocationBytes int32 = 1<<31 - 1
	switch kind {
	case ir.IRStackSliceU16:
		return maxI32AllocationBytes / 2
	case ir.IRStackSliceI32:
		return maxI32AllocationBytes / 4
	default:
		return maxI32AllocationBytes
	}
}

func functionTempRegionSliceMaxElements(kind ir.IRInstrKind) int32 {
	const maxI32AllocationBytes int32 = 1<<31 - 1
	switch kind {
	case ir.IRRegionMakeSliceU16:
		return maxI32AllocationBytes / 2
	case ir.IRRegionMakeSliceI32:
		return maxI32AllocationBytes / 4
	default:
		return maxI32AllocationBytes
	}
}

func functionHasTempRegionIR(fn ir.IRFunc) bool {
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRRegionEnter,
			ir.IRRegionMakeSliceU8,
			ir.IRRegionMakeSliceU16,
			ir.IRRegionMakeSliceI32,
			ir.IRRegionReset:
			return true
		}
	}
	return false
}
