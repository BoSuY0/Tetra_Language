package x64abi

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

type privateCallRegisters struct {
	loadSlots    []func(*x64.Emitter, int32)
	returnBuffer func(*x64.Emitter, int32)
	shadowBytes  int
}

var privateSysV = privateCallRegisters{
	loadSlots: []func(*x64.Emitter, int32){
		(*x64.Emitter).MovRdiFromRspDisp, (*x64.Emitter).MovRsiFromRspDisp,
		(*x64.Emitter).MovRdxFromRspDisp, (*x64.Emitter).MovRcxFromRspDisp,
		(*x64.Emitter).MovR8FromRspDisp, (*x64.Emitter).MovR9FromRspDisp,
	},
	returnBuffer: (*x64.Emitter).LeaRdiRspDisp,
}

var privateWin64 = privateCallRegisters{
	loadSlots: []func(*x64.Emitter, int32){
		(*x64.Emitter).MovRcxFromRspDisp, (*x64.Emitter).MovRdxFromRspDisp,
		(*x64.Emitter).MovR8FromRspDisp, (*x64.Emitter).MovR9FromRspDisp,
	},
	returnBuffer: (*x64.Emitter).LeaRcxRspDisp,
	shadowBytes:  32,
}

func validatePrivateCall(
	instr ir.IRInstr, depth *int, patches *[]x64obj.CallPatch,
) error {
	if depth == nil || patches == nil {
		return fmt.Errorf("internal error: missing stackDepth/callPatches")
	}
	if instr.Name == "" {
		return fmt.Errorf("call is missing target name")
	}
	if instr.ArgSlots < 0 || instr.RetSlots < 0 {
		return fmt.Errorf("call %q has negative ABI slots args=%d rets=%d",
			instr.Name, instr.ArgSlots, instr.RetSlots)
	}
	if *depth < instr.ArgSlots {
		return fmt.Errorf("stack underflow in call to '%s'", instr.Name)
	}
	return nil
}

// Keep outgoing arguments and return storage above the live stack pointer
// until the call completes. Nothing relies on memory below RSP.
func emitFramedPrivateCall(
	e *x64.Emitter, instr ir.IRInstr, depth *int, patches *[]x64obj.CallPatch,
	regs privateCallRegisters,
) {
	first, resultBytes := 0, 0
	if UsesCallerReturnBuffer(instr.RetSlots) {
		first, resultBytes = 1, instr.RetSlots*8
	}
	stackArgs := max(0, instr.ArgSlots+first-len(regs.loadSlots))
	outgoing := regs.shadowBytes + stackArgs*8
	padding := ((*depth + (outgoing+resultBytes)/8) & 1) * 8
	frame := outgoing + padding + resultBytes
	if frame != 0 {
		e.SubRspImm32(int32(frame))
	}
	for i := 0; i < instr.ArgSlots; i++ {
		src := int32(frame + (instr.ArgSlots-1-i)*8)
		arg := i + first
		if arg < len(regs.loadSlots) {
			regs.loadSlots[arg](e, src)
		} else {
			dst := int32(regs.shadowBytes + (arg-len(regs.loadSlots))*8)
			e.MovRaxFromRspDisp(src)
			e.MovMem64RspDispRax(dst)
		}
	}
	discard := int32(frame + instr.ArgSlots*8 - resultBytes)
	if first != 0 {
		regs.returnBuffer(e, discard)
	}
	*patches = append(*patches, x64obj.CallPatch{At: e.CallSymbol(), Name: instr.Name})
	if discard != 0 {
		e.AddRspImm32(discard)
	}
	if first == 0 {
		pushPrivateReturn(e, instr.RetSlots)
	}
	*depth += instr.RetSlots - instr.ArgSlots
}

var privateReturnPush = [...]func(*x64.Emitter){
	(*x64.Emitter).PushRax, (*x64.Emitter).PushRdx, (*x64.Emitter).PushR8,
	(*x64.Emitter).PushR9, (*x64.Emitter).PushR10, (*x64.Emitter).PushR11,
}

var privateReturnPop = [...]func(*x64.Emitter){
	(*x64.Emitter).PopRax, (*x64.Emitter).PopRdx, (*x64.Emitter).PopR8,
	(*x64.Emitter).PopR9, (*x64.Emitter).PopR10, (*x64.Emitter).PopR11,
}

func pushPrivateReturn(e *x64.Emitter, slots int) {
	for i := 0; i < slots; i++ {
		if i < len(privateReturnPush) {
			privateReturnPush[i](e)
		} else {
			e.MovqRaxFromXMM(byte(i - len(privateReturnPush)))
			e.PushRax()
		}
	}
}

// PopPrivateReturn places raw Tetra slots in registers volatile on both
// platforms. XMM lanes carry bits, with no numeric conversion.
func PopPrivateReturn(e *x64.Emitter, slots int) {
	for i := slots - 1; i >= 0; i-- {
		if i < len(privateReturnPop) {
			privateReturnPop[i](e)
		} else {
			e.PopRax()
			e.MovqXMMFromRax(byte(i - len(privateReturnPop)))
		}
	}
}
