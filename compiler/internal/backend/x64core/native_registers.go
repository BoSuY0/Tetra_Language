package x64core

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/machine"
	ssapass "tetra_language/compiler/internal/opt/ssa"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/ssair"
)

// PrepareNative is shared by the emitter and the optional backend report.
func PrepareNative(
	fn ir.IRFunc, trace *machine.NativeAllocationTrace,
) (machine.NativeFunction, machine.NativeAllocation, error) {
	program, err := plir.NativeFromLegalized(fn)
	if err != nil {
		return machine.NativeFunction{}, machine.NativeAllocation{}, err
	}
	ssa := ssair.NativeFromPLIR(program)
	if err := ssapass.Prepare(&ssa); err != nil {
		return machine.NativeFunction{}, machine.NativeAllocation{}, err
	}
	body := machine.NativeFromSSA(ssa)
	allocation, err := machine.AllocateNative(&body, nativeRegisters, nativeClobbers, trace)
	return body, allocation, err
}

var nativeRegisters = machine.NativeRegisterSet{
	GPR:      []machine.PhysReg{"r10", "r11", "rbx", "r12", "r13", "r14", "r15"},
	XMM:      []machine.PhysReg{"xmm2", "xmm3", "xmm4", "xmm5"},
	Volatile: []machine.PhysReg{"r10", "r11", "xmm2", "xmm3", "xmm4", "xmm5"},
}

const (
	nativeRAX byte = 0
	nativeRCX byte = 1
	nativeRDX byte = 2
)

// Native register allocation reserves RAX/RCX/RDX and XMM0/XMM1 for
// instruction selection. The legacy instruction macros can use all volatile
// registers, so only saved registers and spill slots can span a macro.
type nativeFrame struct {
	e *x64.Emitter
	a machine.NativeAllocation
	// base is the size of the ordinary frame, in slots.
	base int
}

func (f *nativeFrame) slots() int {
	return f.base + f.a.SpillSlots + f.a.PhiSlots + len(f.a.Saved)
}

func (f *nativeFrame) save() {
	for i, reg := range f.a.Saved {
		f.storeFrame(nativeRegCode(reg), f.slots()-i-1)
	}
}

func (f *nativeFrame) restore() {
	for i, reg := range f.a.Saved {
		f.loadFrame(nativeRegCode(reg), f.slots()-i-1)
	}
}

func (f *nativeFrame) phiInputs(block *machine.NativeBlock) {
	for i, v := range block.Params {
		f.loadFrame(nativeRAX, f.base+f.a.SpillSlots+i)
		f.write(v, nativeRAX)
	}
}

func (f *nativeFrame) phiOutputs(block *machine.NativeBlock) {
	if len(block.Edges) == 0 {
		return
	}
	// The two arms of a conditional branch have the same stack arguments.
	for i, v := range block.Edges[0].Args {
		f.read(v, nativeRAX)
		f.storeFrame(nativeRAX, f.base+f.a.SpillSlots+i)
	}
}

func nativeRegCode(reg machine.PhysReg) byte {
	switch reg {
	case "rbx":
		return 3
	case "r10":
		return 10
	case "r11":
		return 11
	case "r12":
		return 12
	case "r13":
		return 13
	case "r14":
		return 14
	case "r15":
		return 15
	default:
		panic("unrecognized allocated GPR: " + string(reg))
	}
}

func nativeXMM(reg machine.PhysReg) (byte, bool) {
	if len(reg) == 4 && reg[:3] == "xmm" {
		return reg[3] - '0', true
	}
	return 0, false
}

func (f *nativeFrame) loadFrame(dst byte, slot int) {
	emitNativeRBP(f.e, 0x8b, dst, -int32((slot+1)*8))
}

func (f *nativeFrame) storeFrame(src byte, slot int) {
	emitNativeRBP(f.e, 0x89, src, -int32((slot+1)*8))
}

func emitNativeRBP(e *x64.Emitter, opcode, reg byte, disp int32) {
	rex := byte(0x48) | (reg >> 3 << 2)
	modrm := reg&7<<3 | 5
	if disp >= -128 && disp <= 127 {
		e.Emit(rex, opcode, 0x40|modrm, byte(disp))
	} else {
		e.Emit(rex, opcode, 0x80|modrm, byte(disp), byte(disp>>8), byte(disp>>16), byte(disp>>24))
	}
}

func emitNativeMove(e *x64.Emitter, dst, src byte) {
	if dst != src {
		e.Emit(0x48|((src>>3)<<2)|(dst>>3), 0x89, 0xc0|((src&7)<<3)|(dst&7))
	}
}

func (f *nativeFrame) read(v ssair.NativeValue, dst byte) {
	home := f.a.Homes[v]
	switch xmm, float := nativeXMM(home.Register); {
	case home.Register == "":
		f.loadFrame(dst, f.base+home.Spill)
	case float:
		f.e.Emit(0x66, 0x48|(dst>>3), 0x0f, 0x7e, 0xc0|(xmm<<3)|(dst&7))
	default:
		emitNativeMove(f.e, dst, nativeRegCode(home.Register))
	}
}

func (f *nativeFrame) write(v ssair.NativeValue, src byte) {
	home := f.a.Homes[v]
	switch xmm, float := nativeXMM(home.Register); {
	case home.Register == "":
		f.storeFrame(src, f.base+home.Spill)
	case float:
		f.e.Emit(0x66, 0x48|(src>>3), 0x0f, 0x6e, 0xc0|(xmm<<3)|(src&7))
	default:
		emitNativeMove(f.e, nativeRegCode(home.Register), src)
	}
}

func (f *nativeFrame) pushArgs(op *machine.NativeInstruction) {
	for _, v := range op.Uses {
		home := f.a.Homes[v]
		if _, float := nativeXMM(home.Register); !float && home.Register != "" {
			reg := nativeRegCode(home.Register)
			if reg >= 8 {
				f.e.Emit(0x41)
			}
			f.e.Emit(0x50 | reg&7)
		} else {
			f.read(v, nativeRAX)
			f.e.PushRax()
		}
	}
}

func (f *nativeFrame) popResults(op *machine.NativeInstruction, depth int) error {
	if depth != len(op.Defs) {
		return fmt.Errorf("x64 macro for opcode %d returned %d slots, want %d", op.Encoding.Kind, depth, len(op.Defs))
	}
	for i := len(op.Defs) - 1; i >= 0; i-- {
		f.e.PopRax()
		f.write(op.Defs[i], nativeRAX)
	}
	return nil
}

func nativeClobbers(op *machine.NativeInstruction) bool {
	switch op.Encoding.Kind {
	case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero, ir.IRConstI32, ir.IRConstI64,
		ir.IRConstU32, ir.IRLoadLocal, ir.IRStoreLocal, ir.IRLocalAddr, ir.IRScalar:
		return false
	default:
		if _, _, _, ok := nativeIndexOp(op.Encoding.Kind); ok {
			return false
		}
		_, direct := nativeIntegerOp(op.Encoding.Kind)
		return !direct
	}
}

func (f *nativeFrame) emitPrivateCall(
	op *machine.NativeInstruction, abi x64abi.ABI, patches *[]x64obj.CallPatch,
) bool {
	instr := op.Encoding
	if instr.Kind != ir.IRCall || instr.Name == "" || instr.CABI != nil || instr.SurfaceTextIntrinsicV1 != nil ||
		instr.Name == runtimeabi.ScalarTrapSymbolV1 || instr.Name == runtimeabi.SurfaceTextPrivateCallSymbolV1 {
		return false
	}
	kind, _, known := scalarCallABIFromBackendABI(abi)
	if !known || len(op.Uses) > scalarRegisterCallMaxArgs(kind) || len(op.Defs) > 2 {
		return false
	}
	for i, v := range op.Uses {
		f.read(v, nativeRAX)
		emitMoveRaxToScalarCallArg(f.e, kind, i)
	}
	emitScalarCallFramePrologue(f.e, kind)
	*patches = append(*patches, x64obj.CallPatch{At: f.e.CallSymbol(), Name: instr.Name})
	emitScalarCallFrameEpilogue(f.e, kind)
	if len(op.Defs) > 0 {
		f.write(op.Defs[0], nativeRAX)
	}
	if len(op.Defs) > 1 {
		f.write(op.Defs[1], nativeRDX)
	}
	return true
}

func (f *nativeFrame) emitDirect(
	op *machine.NativeInstruction, localOffset func(int) (int32, error), trap emitScalarTrapV1Func,
	boundsTrap func() error,
) (bool, error) {
	e, instr := f.e, op.Encoding
	if scale, store, checked, ok := nativeIndexOp(instr.Kind); ok {
		return true, f.emitIndex(op, scale, store, checked, boundsTrap)
	}
	switch instr.Kind {
	case ir.IRLoadLocal, ir.IRLocalAddr, ir.IRStoreLocal:
		off, err := localOffset(instr.Local)
		if err != nil {
			return true, err
		}
		switch instr.Kind {
		case ir.IRLocalAddr:
			emitNativeRBP(e, 0x8d, nativeRAX, off)
		case ir.IRLoadLocal:
			if reg := f.gprHome(op.Defs[0]); reg != nativeRAX {
				emitNativeRBP(e, 0x8b, reg, off)
				return true, nil
			}
			emitNativeRBP(e, 0x8b, nativeRAX, off)
		case ir.IRStoreLocal:
			src := f.gprHome(op.Uses[0])
			if src == nativeRAX {
				f.read(op.Uses[0], src)
			}
			emitNativeRBP(e, 0x89, src, off)
			return true, nil
		}
	case ir.IRConstI32, ir.IRConstU32, ir.IRConstI64:
		reg := f.gprHome(op.Defs[0])
		if instr.Kind == ir.IRConstI64 && instr.Imm64 > uint64(^uint32(0)) {
			e.Emit(0x48|reg>>3, 0xb8|reg&7)
			e.Buf = binary.LittleEndian.AppendUint64(e.Buf, instr.Imm64)
		} else {
			value := uint32(instr.Imm64)
			if instr.Kind == ir.IRConstI32 {
				value = uint32(instr.Imm)
			}
			if reg >= 8 {
				e.Emit(0x41)
			}
			e.Emit(0xb8|reg&7, byte(value), byte(value>>8), byte(value>>16), byte(value>>24))
		}
		if reg != nativeRAX {
			return true, nil
		}
	case ir.IRScalar:
		sc, err := ir.DecodeScalar(instr)
		if err != nil {
			return true, err
		}
		f.read(op.Uses[0], nativeRAX)
		if sc.Operands == 2 {
			f.read(op.Uses[1], nativeRCX)
		}
		switch {
		case sc.Op == ir.ScalarCast:
			err = emitScalarCast(e, sc.Kind, sc.Other)
		case sc.Kind.Float():
			emitFloatOperation(e, sc)
		default:
			err = emitIntegerOperation(e, sc, trap)
		}
		if err != nil {
			return true, err
		}
	default:
		sc, direct := nativeIntegerOp(instr.Kind)
		if !direct {
			return false, nil
		}
		f.read(op.Uses[0], nativeRAX)
		if len(op.Uses) == 2 {
			f.read(op.Uses[1], nativeRCX)
		}
		if err := emitIntegerOperation(e, sc, trap); err != nil {
			return true, err
		}
	}
	f.write(op.Defs[0], nativeRAX)
	return true, nil
}

func nativeIndexOp(kind ir.IRInstrKind) (scale byte, store, checked, ok bool) {
	switch kind {
	case ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked, ir.IRIndexStoreU8:
		return 0, kind == ir.IRIndexStoreU8, kind != ir.IRIndexLoadU8Unchecked, true
	case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked, ir.IRIndexStoreU16:
		return 1, kind == ir.IRIndexStoreU16, kind != ir.IRIndexLoadU16Unchecked, true
	case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked, ir.IRIndexStoreI32:
		return 2, kind == ir.IRIndexStoreI32, kind != ir.IRIndexLoadI32Unchecked, true
	default:
		return 0, false, false, false
	}
}

func (f *nativeFrame) emitIndex(
	op *machine.NativeInstruction, scale byte, store, checked bool, trap func() error,
) error {
	e := f.e
	f.read(op.Uses[0], nativeRAX)
	f.read(op.Uses[2], nativeRDX)
	fail := -1
	if checked {
		f.read(op.Uses[1], nativeRCX)
		e.CmpEdxEcx()
		fail = e.JaeRel32()
	} else if op.Encoding.ProofID == "" {
		return fmt.Errorf("x64 backend: unchecked index load missing proof id")
	}
	// The address is RAX + RDX times the element size.
	sib := scale<<6 | 0x10
	if store {
		f.read(op.Uses[3], 8)
		switch scale {
		case 0:
			e.Emit(0x44, 0x88, 0x04, sib)
		case 1:
			e.Emit(0x66, 0x44, 0x89, 0x04, sib)
		case 2:
			e.Emit(0x44, 0x89, 0x04, sib)
		}
	} else {
		switch scale {
		case 0:
			e.Emit(0x0f, 0xb6, 0x04, sib)
		case 1:
			e.Emit(0x0f, 0xb7, 0x04, sib)
		case 2:
			e.Emit(0x8b, 0x04, sib)
		}
		f.write(op.Defs[0], nativeRAX)
	}
	if fail == -1 {
		return nil
	}
	done := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, fail, len(e.Buf)); err != nil {
		return err
	}
	if err := trap(); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, done, len(e.Buf))
}

func (f *nativeFrame) gprHome(v ssair.NativeValue) byte {
	reg := f.a.Homes[v].Register
	if _, float := nativeXMM(reg); float || reg == "" {
		return nativeRAX
	}
	return nativeRegCode(reg)
}

func nativeIntegerOp(kind ir.IRInstrKind) (ir.ScalarInstructionInfo, bool) {
	ops := [...]ir.ScalarOp{
		ir.IRAddI32: ir.ScalarAdd, ir.IRAddI64: ir.ScalarAdd, ir.IRAddU32: ir.ScalarAdd,
		ir.IRSubI32: ir.ScalarSub, ir.IRSubI64: ir.ScalarSub, ir.IRSubU32: ir.ScalarSub,
		ir.IRMulI32: ir.ScalarMul, ir.IRMulI64: ir.ScalarMul, ir.IRMulU32: ir.ScalarMul,
		ir.IRNegI32: ir.ScalarNeg, ir.IRNegI64: ir.ScalarNeg,
		ir.IRCmpEqI32: ir.ScalarEq, ir.IRCmpEqI64: ir.ScalarEq, ir.IRCmpEqU32: ir.ScalarEq,
		ir.IRCmpNeI32: ir.ScalarNe, ir.IRCmpNeI64: ir.ScalarNe, ir.IRCmpNeU32: ir.ScalarNe,
		ir.IRCmpLtI32: ir.ScalarLt, ir.IRCmpLtI64: ir.ScalarLt, ir.IRCmpLtU32: ir.ScalarLt,
		ir.IRCmpLeI32: ir.ScalarLe, ir.IRCmpLeI64: ir.ScalarLe, ir.IRCmpLeU32: ir.ScalarLe,
		ir.IRCmpGtI32: ir.ScalarGt, ir.IRCmpGtI64: ir.ScalarGt, ir.IRCmpGtU32: ir.ScalarGt,
		ir.IRCmpGeI32: ir.ScalarGe, ir.IRCmpGeI64: ir.ScalarGe, ir.IRCmpGeU32: ir.ScalarGe,
	}
	if kind < 0 || int(kind) >= len(ops) || ops[kind] == 0 {
		return ir.ScalarInstructionInfo{}, false
	}
	typ := scalar.I32
	switch {
	case kind == ir.IRCmpEqI64, kind >= ir.IRAddI64 && kind <= ir.IRCmpNeI64:
		typ = scalar.I64
	case kind >= ir.IRAddU32 && kind <= ir.IRCmpNeU32:
		typ = scalar.U32
	}
	return ir.ScalarInstructionInfo{Kind: typ, Op: ops[kind]}, true
}
