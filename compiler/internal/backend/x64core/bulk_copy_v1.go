package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func emitCopyBulkLoopV1(
	e *x64.Emitter, fn ir.IRFunc, at, stackDepth int, abi x64abi.ABI,
	imports *[]x64obj.ImportPatch, opt x64.CodegenOptions,
) (int, error) {
	sysv, ok := abi.(*x64abi.SysVUnix)
	if !ok || sysv.SysExit != 60 || opt.DisableMachinePaths ||
		opt.EffectivePointerWidthBits() != 64 {
		return 0, nil
	}
	op, ok := ir.MatchCopyBulkV1(fn, at)
	if !ok {
		return 0, nil
	}
	if err := emitBulkCopyV1(e, op, stackDepth, abi, imports); err != nil {
		return 0, err
	}
	return ir.CopyBulkProofLoopInstructionsV1, nil
}

// emitBulkCopyV1 proves the entire byte range before touching it. Forward
// overlapping copies keep the former element-at-a-time behavior; they are
// deliberately not memmove. RSI and RDI are restored, and DF is clear.
func emitBulkCopyV1(
	e *x64.Emitter, op ir.IRBulkCopyV1, stackDepth int,
	abi x64abi.ABI, imports *[]x64obj.ImportPatch,
) error {
	if op.ElementShift < 0 || op.ElementShift > 2 {
		return fmt.Errorf("x64 bulk copy: invalid primitive element shift %d", op.ElementShift)
	}
	offset := func(local int) int32 { return -int32((local + 1) * 8) }
	e.MovRaxFromRbpDisp(offset(op.SourceLengthLocal))
	e.MovEcxEax()
	e.TestEcxEcx()
	emptyAt := e.JleRel32()
	e.MovRaxFromRbpDisp(offset(op.DestinationLengthLocal))
	e.MovEdxEax()
	e.CmpEdxEcx()
	failures := []int{e.JbRel32()}
	if op.ElementShift > 0 {
		e.ImulRcxImm32(1 << op.ElementShift)
	}
	e.MovRaxFromRbpDisp(offset(op.SourcePointerLocal))
	e.MovR8Rax()
	e.AddRaxRcx()
	failures = append(failures, e.JbRel32())
	e.MovRaxFromRbpDisp(offset(op.DestinationPointerLocal))
	e.MovR9Rax()
	e.AddRaxRcx()
	failures = append(failures, e.JbRel32())
	e.PushRsi()
	e.PushRdi()
	e.MovRsiR8()
	e.MovRaxR9()
	e.MovRdiRax()
	e.Emit(0x4c, 0x39, 0xc0) // cmp rax,r8: destination versus source
	fast := []int{e.JbRel32(), e.JzRel32()}
	e.Emit(0x4c, 0x29, 0xc0) // sub rax,r8: destination-source
	e.CmpRaxRcx()
	fast = append(fast, e.JaeRel32())
	if op.ElementShift > 0 {
		e.Emit(0x48, 0xc1, 0xe9, byte(op.ElementShift)) // shr rcx,element shift
	}
	forwardStart := len(e.Buf)
	switch op.ElementShift {
	case 0:
		e.Emit(0x0f, 0xb6, 0x06, 0x88, 0x07) // movzx eax,byte [rsi]; mov [rdi],al
	case 1:
		e.Emit(0x0f, 0xb7, 0x06, 0x66, 0x89, 0x07) // movzx eax,word [rsi]; mov [rdi],ax
	case 2:
		e.Emit(0x8b, 0x06, 0x89, 0x07) // mov eax,[rsi]; mov [rdi],eax
	}
	e.AddRsiImm32(1 << op.ElementShift)
	e.AddRdiImm32(1 << op.ElementShift)
	e.Emit(0x48, 0xff, 0xc9) // dec rcx
	backAt := e.JnzRel32()
	forwardDone := e.JmpRel32()
	fastOff := len(e.Buf)
	e.Emit(0xfc, 0xf3, 0xa4) // cld; rep movsb
	restoreOff := len(e.Buf)
	e.PopRdi()
	e.PopRsi()
	doneAt := e.JmpRel32()
	failOff := len(e.Buf)
	if err := abi.EmitExit(e, 1, stackDepth, imports); err != nil {
		return err
	}
	doneOff := len(e.Buf)
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, failOff); err != nil {
			return err
		}
	}
	for _, at := range fast {
		if err := x64.PatchRel32(e.Buf, at, fastOff); err != nil {
			return err
		}
	}
	for _, patch := range [][2]int{
		{emptyAt, doneOff}, {backAt, forwardStart},
		{forwardDone, restoreOff}, {doneAt, doneOff},
	} {
		if err := x64.PatchRel32(e.Buf, patch[0], patch[1]); err != nil {
			return err
		}
	}
	return nil
}
