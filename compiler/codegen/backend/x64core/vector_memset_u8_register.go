package x64core

import (
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

func emitVectorMemsetZeroU8RegisterFunction(
	e *x64.Emitter,
	fn ir.IRFunc,
	abi x64abi.ABI,
	opt x64.CodegenOptions,
	flush runtimeHeapTelemetryFlushFunc,
) (bool, error) {
	if opt.DisableMachinePaths {
		return false, nil
	}
	if opt.EffectiveRegisterWidthBits() != 64 {
		return false, nil
	}
	plan, ok, err := machine.VectorU8x16MemsetZeroPlanFromStackIR(fn)
	if err != nil || !ok {
		return ok, err
	}
	if plan.LaneCount != 16 || !plan.SafeUnaligned || plan.FillValue != 0 {
		return true, fmt.Errorf("x64 vector memset_zero_u8: unsupported plan shape")
	}
	useAVX512F, err := opt.AllowsIntelAVX512FCodegen()
	if err != nil {
		return true, fmt.Errorf("x64 vector memset_zero_u8 target features: %w", err)
	}
	useAVX2, err := opt.AllowsIntelAVX2Codegen()
	if err != nil {
		return true, fmt.Errorf("x64 vector memset_zero_u8 target features: %w", err)
	}
	laneCount := plan.LaneCount
	if useAVX512F {
		laneCount = 64
	} else if useAVX2 {
		laneCount = 32
	}
	scalar := plan.ScalarPlan

	e.PushRbp()
	e.MovRbpRsp()
	localSize := x64.AlignStackSize(fn.LocalSlots * 8)
	if localSize > 0 {
		e.SubRspImm32(int32(localSize))
	}
	abi.SpillParams(e, fn)

	e.MovRaxFromRbpDisp(scalarRegisterSlotOffset(scalar.BaseLocal))
	e.MovRdiRax()
	e.MovEaxFromRbpDisp(scalarRegisterSlotOffset(scalar.LenLocal))
	e.MovEdxEax()
	e.XorEcxEcx()
	if useAVX512F {
		e.VpxordZmm0Zmm0Zmm0()
	} else if useAVX2 {
		e.VpxorYmm0Ymm0Ymm0()
	} else {
		e.PxorXmm0Xmm0()
	}

	vectorLoopStart := len(e.Buf)
	e.MovR8dEdx()
	e.SubR8dEcx()
	e.CmpR8dImm8(byte(laneCount))
	bodyAt := e.JgeRel32()
	tailAt := e.JmpRel32()
	bodyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, bodyAt, bodyTo); err != nil {
		return true, err
	}
	if useAVX512F {
		e.Vmovdqu32RdiRcxFromZmm0()
	} else if useAVX2 {
		e.VmovdquRdiRcxFromYmm0()
	} else {
		e.MovdquRdiRcxFromXmm0()
	}
	e.AddEcxImm8(byte(laneCount))
	backAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, backAt, vectorLoopStart); err != nil {
		return true, err
	}

	tailTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, tailAt, tailTo); err != nil {
		return true, err
	}
	if useAVX512F || useAVX2 {
		e.Vzeroupper()
	}
	e.MovEaxImm32(0)
	tailLoopStart := len(e.Buf)
	e.CmpEdxEcx()
	tailBodyAt := e.JgRel32()
	exitAt := e.JmpRel32()
	tailBodyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, tailBodyAt, tailBodyTo); err != nil {
		return true, err
	}
	e.MovMem8RdiRcxPtrAl()
	e.AddEcxImm8(1)
	tailBackAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, tailBackAt, tailLoopStart); err != nil {
		return true, err
	}
	exitTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, exitAt, exitTo); err != nil {
		return true, err
	}
	e.MovEaxImm32(0)
	if err := flush.emit(); err != nil {
		return true, err
	}
	e.Leave()
	e.Ret()
	return true, nil
}
