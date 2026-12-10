package x64core

import (
	"fmt"
	"strings"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/codegen/backend/x64obj"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/ssair"
	"tetra_language/compiler/opt/optlevel"
	ssapass "tetra_language/compiler/opt/passes/ssa"
	"tetra_language/compiler/runtime/runtimeabi"
)

// PrepareNative is shared by the emitter and the optional backend report.
func PrepareNative(
	fn ir.IRFunc, trace *machine.NativeAllocationTrace,
) (machine.NativeFunction, machine.NativeAllocation, error) {
	body, allocation, _, err := prepareNative(fn, trace, ssapass.Options{}, false)
	return body, allocation, err
}

func prepareNative(
	fn ir.IRFunc, trace *machine.NativeAllocationTrace, opt ssapass.Options, vectorize bool,
) (machine.NativeFunction, machine.NativeAllocation, map[int]nativeReduction, error) {
	program, err := plir.NativeFromLegalized(fn)
	if err != nil {
		return machine.NativeFunction{}, machine.NativeAllocation{}, nil, err
	}
	ssa := ssair.NativeFromPLIR(program)
	if err := ssapass.Prepare(&ssa, opt); err != nil {
		return machine.NativeFunction{}, machine.NativeAllocation{}, nil, err
	}
	body := machine.NativeFromSSA(ssa)
	var reductions map[int]nativeReduction
	if vectorize {
		reductions = nativeReductions(&body)
	}
	regs := nativeRegisters
	regs.RematerializeConstants = opt.Level.Effective(false).ReleasePasses()
	regs.WeightLoopSpills = opt.Level == optlevel.O3 && !opt.Debug
	if regs.RematerializeConstants && !opt.Debug && len(reductions) == 0 && len(body.HotLocals) > 0 {
		// R8 and R9 can carry short-lived values across ordinary scalar
		// operations. The allocator keeps spanning values away from clobbers.
		regs.GPR = []machine.PhysReg{"r10", "r11", "r9", "r8", "rbx", "r12", "r13"}
		regs.Volatile = []machine.PhysReg{"r10", "r11", "r9", "r8", "xmm2", "xmm3", "xmm4", "xmm5"}
		if registerOnlyLeaf(&body) {
			// Only leaf functions can also keep locals in these registers.
			regs.GPR = append(regs.GPR, "rsi", "rdi")
		}
	}
	allocation, err := machine.AllocateNative(&body, regs, nativeClobbers, trace)
	return body, allocation, reductions, err
}

func registerOnlyLeaf(body *machine.NativeFunction) bool {
	for i := range body.Ops {
		op := &body.Ops[i]
		if op.Encoding.Kind != ir.IRReturn && nativeClobbers(op) {
			return false
		}
	}
	return true
}

func (f *nativeFrame) tailCall(op *machine.NativeInstruction, restart int) error {
	f.pushArgs(op)
	for i := len(op.Uses) - 1; i >= 0; i-- {
		f.e.PopRax()
		f.storeFrame(nativeRAX, i)
	}
	at := f.e.JmpRel32()
	return x64.PatchRel32(f.e.Buf, at, restart)
}

var nativeRegisters = machine.NativeRegisterSet{
	// R14 carries the actor task group. R15 carries the scheduler or worker
	// context. A runtime call can read these registers without an SSA operand.
	GPR:      []machine.PhysReg{"r10", "r11", "rbx", "r12", "r13"},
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
	base              int
	actorScratchSlots int
	fast              bool
	useCount          []uint8
}

func (f *nativeFrame) slots() int {
	return f.base + f.a.SpillSlots + f.a.PhiSlots + f.actorScratchSlots + len(f.a.Saved)
}

var actorScratchRegisters = [...]byte{3, 12, 13} // RBX, R12, R13

// The legacy assembly actor runtime uses additional scratch registers. Its
// private entry points can leave them changed when they return to Tetra code.
func actorRuntimeCall(in *ir.IRInstr) bool {
	if !strings.HasPrefix(in.Name, "__tetra_") || in.CABI != nil {
		return false
	}
	name := in.Name[len("__tetra_"):]
	families := [...]string{
		"actor_", "task_", "net_", "deadline_", "time_", "sleep_", "timer_",
	}
	for _, family := range families {
		if strings.HasPrefix(name, family) {
			return true
		}
	}
	return false
}

func (f *nativeFrame) actorScratch(save bool) {
	base := f.base + f.a.SpillSlots + f.a.PhiSlots
	for i, reg := range actorScratchRegisters {
		if save {
			f.storeFrame(reg, base+i)
		} else {
			f.loadFrame(reg, base+i)
		}
	}
}

func (f *nativeFrame) save() {
	for i, reg := range f.a.Saved {
		slot := f.slots() - i - 1
		code := nativeRegCode(reg)
		f.storeFrame(code, slot)
		f.e.NoteDebugSave(code, -(slot+1)*8)
	}
}

func (f *nativeFrame) restore() {
	for i, reg := range f.a.Saved {
		f.loadFrame(nativeRegCode(reg), f.slots()-i-1)
	}
}

func (f *nativeFrame) bindLocals(fn ir.IRFunc, initialZeros []uint64) {
	if len(f.a.LocalHomes) == 0 {
		return
	}
	// Traverse frame offsets, not the map, so code is reproducible.
	for slot := 0; slot < fn.LocalSlots; slot++ {
		if reg := f.a.LocalHomes[slot]; reg != "" &&
			(slot < fn.ParamSlots || needsInitialZero(initialZeros, slot)) {
			f.loadFrame(nativeRegCode(reg), slot)
		}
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
	case "rsi":
		return 6
	case "rdi":
		return 7
	case "r8":
		return 8
	case "r9":
		return 9
	case "r10":
		return 10
	case "r11":
		return 11
	case "r12":
		return 12
	case "r13":
		return 13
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
	emitNativeRBPWidth(e, opcode, reg, disp, true)
}

func emitNativeRBPWidth(e *x64.Emitter, opcode, reg byte, disp int32, wide bool) {
	emitRegPrefix(e, reg, 5, wide)
	modrm := reg&7<<3 | 5
	if disp >= -128 && disp <= 127 {
		e.Emit(opcode, 0x40|modrm, byte(disp))
	} else {
		e.Emit(opcode, 0x80|modrm, byte(disp), byte(disp>>8), byte(disp>>16), byte(disp>>24))
	}
}

func emitNativeMove(e *x64.Emitter, dst, src byte) {
	if dst != src {
		e.Emit(0x48|((src>>3)<<2)|(dst>>3), 0x89, 0xc0|((src&7)<<3)|(dst&7))
	}
}

func (f *nativeFrame) read(v ssair.NativeValue, dst byte) {
	if reg := f.a.LocalAliases[v]; reg != "" {
		emitNativeMove(f.e, dst, nativeRegCode(reg))
		return
	}
	if slot, ok := f.a.FrameHomes[v]; ok {
		f.loadFrame(dst, slot)
		return
	}
	if immediate, ok := f.a.Immediates[v]; ok {
		emitRegisterConstant(f.e, dst, immediate)
		return
	}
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
	if reg := f.a.LocalAliases[v]; reg != "" {
		emitNativeMove(f.e, nativeRegCode(reg), src)
		return
	}
	if slot, ok := f.a.FrameHomes[v]; ok {
		f.storeFrame(src, slot)
		return
	}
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
		if reg := f.gprHome(v); reg != nativeRAX {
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
		return fmt.Errorf("x64 macro for opcode %d returned %d slots, want %d",
			op.Encoding.Kind, depth, len(op.Defs))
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
		ir.IRConstU32, ir.IRLoadLocal, ir.IRStoreLocal, ir.IRLocalAddr, ir.IRScalar,
		ir.IRI64FromI32, ir.IRI64FromU32, ir.IRRawLoad, ir.IRRawStore:
		return false
	default:
		if _, _, _, ok := nativeIndexOp(op.Encoding.Kind); ok {
			return false
		}
		_, direct := ir.LegacyIntegerOperation(op.Encoding.Kind)
		return !direct
	}
}

func (f *nativeFrame) emitPrivateCall(
	op *machine.NativeInstruction, abi x64abi.ABI, patches *[]x64obj.CallPatch,
) bool {
	instr := op.Encoding
	if instr.Kind != ir.IRCall || instr.Name == "" || instr.CABI != nil ||
		instr.SurfaceTextIntrinsicV1 != nil || instr.Name == runtimeabi.ScalarTrapSymbolV1 ||
		instr.Name == runtimeabi.SurfaceTextPrivateCallSymbolV1 {
		return false
	}
	kind, _, known := scalarCallABIFromBackendABI(abi)
	if !known || instr.ArgSlots != len(op.Uses) || instr.RetSlots != len(op.Defs) {
		return false
	}
	if x64abi.UsesCallerReturnBuffer(len(op.Defs)) ||
		len(op.Uses) > scalarRegisterCallMaxArgs(kind) && len(op.Defs) <= 2 {
		f.emitFramedHomeCall(op, kind, patches)
		return true
	}
	if len(op.Uses) > scalarRegisterCallMaxArgs(kind) || len(op.Defs) > 2 {
		return false
	}
	f.moveCallArguments(op.Uses, kind, 0)
	saveActorScratch := actorRuntimeCall(instr)
	if saveActorScratch {
		f.actorScratch(true)
	}
	emitScalarCallFramePrologue(f.e, kind)
	*patches = append(*patches, x64obj.CallPatch{At: f.e.CallSymbol(), Name: instr.Name})
	emitScalarCallFrameEpilogue(f.e, kind)
	if saveActorScratch {
		f.actorScratch(false)
	}
	if len(op.Defs) > 0 {
		f.write(op.Defs[0], nativeRAX)
	}
	if len(op.Defs) > 1 {
		f.write(op.Defs[1], nativeRDX)
	}
	return true
}

// Assemble the ABI frame directly from allocated homes. Staging the complete
// operand list on the stack first would keep a second copy of large values
// live throughout the call.
func (f *nativeFrame) emitFramedHomeCall(
	op *machine.NativeInstruction, kind scalarCallABIKind, patches *[]x64obj.CallPatch,
) {
	e := f.e
	registers, shadow := scalarRegisterCallMaxArgs(kind), 0
	if kind == scalarCallABIWin64 {
		shadow = 32
	}
	first, resultBytes := 0, 0
	if x64abi.UsesCallerReturnBuffer(len(op.Defs)) {
		first, resultBytes = 1, len(op.Defs)*8
	}
	arguments := max(0, len(op.Uses)+first-registers) * 8
	frame := x64.AlignStackSize(shadow + arguments + resultBytes)
	e.SubRspImm32(int32(frame))
	registerArgs := min(registers-first, len(op.Uses))
	// Save the stack arguments before the register shuffle changes their sources.
	for i := registerArgs; i < len(op.Uses); i++ {
		v := op.Uses[i]
		f.read(v, nativeRAX)
		e.MovMem64RspDispRax(int32(shadow + (i-registerArgs)*8))
	}
	f.moveCallArguments(op.Uses[:registerArgs], kind, first)
	if first != 0 {
		if kind == scalarCallABIWin64 {
			e.LeaRcxRspDisp(int32(frame - resultBytes))
		} else {
			e.LeaRdiRspDisp(int32(frame - resultBytes))
		}
	}
	saveActorScratch := actorRuntimeCall(op.Encoding)
	if saveActorScratch {
		f.actorScratch(true)
	}
	*patches = append(*patches, x64obj.CallPatch{At: e.CallSymbol(), Name: op.Encoding.Name})
	if saveActorScratch {
		f.actorScratch(false)
	}
	if first != 0 {
		for i, v := range op.Defs {
			e.MovRaxFromRspDisp(int32(frame - (i+1)*8))
			f.write(v, nativeRAX)
		}
	} else {
		for i, v := range op.Defs {
			f.write(v, [...]byte{nativeRAX, nativeRDX}[i])
		}
	}
	e.AddRspImm32(int32(frame))
}

func (f *nativeFrame) emitDirect(
	op *machine.NativeInstruction, localOffset func(int) (int32, error), trap emitScalarTrapV1Func,
	boundsTrap func(int),
) (bool, error) {
	e, instr := f.e, op.Encoding
	if scale, store, checked, ok := nativeIndexOp(instr.Kind); ok {
		return true, f.emitIndex(op, scale, store, checked && !instr.BoundsProven, boundsTrap)
	}
	if f.fast && ir.PlainRawAccess(instr) {
		return true, f.emitRawRegisterAccess(op)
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
			if f.a.LocalAliases[op.Defs[0]] != "" {
				return true, nil
			}
			if _, ok := f.a.FrameHomes[op.Defs[0]]; ok {
				return true, nil
			}
			if reg := f.a.LocalHomes[instr.Local]; reg != "" {
				f.write(op.Defs[0], nativeRegCode(reg))
				return true, nil
			}
			if reg := f.gprHome(op.Defs[0]); reg != nativeRAX {
				emitNativeRBP(e, 0x8b, reg, off)
				return true, nil
			}
			emitNativeRBP(e, 0x8b, nativeRAX, off)
		case ir.IRStoreLocal:
			if slot, ok := f.a.FrameHomes[op.Uses[0]]; ok && instr.Local == slot {
				return true, nil
			}
			if reg := f.a.LocalHomes[instr.Local]; reg != "" {
				f.read(op.Uses[0], nativeRegCode(reg))
				return true, nil
			}
			src := f.gprHome(op.Uses[0])
			if src == nativeRAX {
				f.read(op.Uses[0], src)
			}
			emitNativeRBP(e, 0x89, src, off)
			return true, nil
		}
	case ir.IRConstI32, ir.IRConstU32, ir.IRConstI64:
		if _, ok := f.a.Immediates[op.Defs[0]]; ok {
			return true, nil
		}
		reg := f.gprHome(op.Defs[0])
		value := instr.Imm64
		if instr.Kind == ir.IRConstI32 {
			value = uint64(uint32(instr.Imm))
		}
		emitRegisterConstant(e, reg, value)
		if reg != nativeRAX {
			return true, nil
		}
	case ir.IRScalar:
		sc, err := ir.DecodeScalar(instr)
		if err != nil {
			return true, err
		}
		if f.fast && sc.Op == ir.ScalarCast &&
			f.emitRegisterCast(op.Uses[0], op.Defs[0], sc.Kind, sc.Other) {
			return true, nil
		}
		if f.fast && f.emitRegisterArithmetic(op, sc) {
			return true, nil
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
		if f.fast && (instr.Kind == ir.IRI64FromI32 || instr.Kind == ir.IRI64FromU32) {
			kind := scalar.I32
			if instr.Kind == ir.IRI64FromU32 {
				kind = scalar.U32
			}
			return f.emitRegisterCast(op.Uses[0], op.Defs[0], kind, scalar.I64), nil
		}
		sc, direct := ir.LegacyIntegerOperation(instr.Kind)
		if !direct {
			return false, nil
		}
		if f.fast && f.emitRegisterArithmetic(op, sc) {
			return true, nil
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

func (f *nativeFrame) emitRegisterArithmetic(
	op *machine.NativeInstruction, sc ir.ScalarInstructionInfo,
) bool {
	if !sc.Kind.Integer() || len(op.Uses) != 2 {
		return false
	}
	left, right := op.Uses[0], op.Uses[1]
	dst := f.gprHome(op.Defs[0])
	wide := sc.Kind.Bits() == 64
	if sc.Op.Comparison() {
		f.emitCompare(left, right, wide)
		emitSetRegister(f.e, dst, scalarCondition(sc.Op, sc.Kind.Signed()))
		f.write(op.Defs[0], dst)
		return true
	}
	if sc.Kind.Bits() < 32 {
		return false
	}
	if sc.Op.Shift() {
		var ext byte
		switch sc.Op {
		case ir.ScalarShl:
			ext = 4
		case ir.ScalarShr:
			ext = 5
			if sc.Kind.Signed() {
				ext = 7
			}
		case ir.ScalarRotl:
			ext = 0
		case ir.ScalarRotr:
			ext = 1
		}
		count, hasConstant := f.a.Immediates[right]
		if !hasConstant {
			f.read(right, nativeRCX)
		}
		f.read(left, dst)
		emitRegPrefix(f.e, 0, dst, wide)
		if hasConstant {
			f.e.Emit(0xc1, 0xc0|ext<<3|dst&7, byte(count))
		} else {
			f.e.Emit(0xd3, 0xc0|ext<<3|dst&7)
		}
		f.write(op.Defs[0], dst)
		return true
	}
	var opcode, ext byte
	switch sc.Op {
	case ir.ScalarAdd:
		opcode, ext = 0x01, 0
	case ir.ScalarSub:
		opcode, ext = 0x29, 5
	case ir.ScalarMul:
		opcode = 0xaf
	case ir.ScalarAnd:
		opcode, ext = 0x21, 4
	case ir.ScalarOr:
		opcode, ext = 0x09, 1
	case ir.ScalarXor:
		opcode, ext = 0x31, 6
	default:
		return false
	}
	imm, hasConstant := f.a.Immediates[right]
	if !hasConstant && sc.Op != ir.ScalarSub {
		if lm, ok := f.a.Immediates[left]; ok {
			left, right = right, left
			imm, hasConstant = lm, true
		}
	}
	if hasConstant && (!wide || uint64(int64(int32(imm))) == imm) {
		if sc.Op == ir.ScalarMul {
			src := f.getGPR(left, nativeRAX)
			if scale, ok := multipliedIndexScale(imm); ok {
				emitRegisterLEA(f.e, dst, src, src, scale, wide)
			} else {
				emitRegPrefix(f.e, dst, src, wide)
				emitImmInstruction(f.e, 0x6b, 0x69, dst&7, src, int32(imm))
			}
		} else if !f.emitDisplacedArithmetic(dst, left, sc.Op, wide, imm) {
			f.read(left, dst)
			emitALUImmediate(f.e, ext, dst, wide, int32(imm))
		}
		f.write(op.Defs[0], dst)
		return true
	}
	src := f.gprHome(right)
	if sc.Op == ir.ScalarAdd && src != nativeRAX && dst != src {
		if first := f.gprHome(left); first != nativeRAX && dst != first {
			emitRegisterLEA(f.e, dst, first, src, 0, wide)
			f.write(op.Defs[0], dst)
			return true
		}
	}
	if dst != nativeRAX && dst == src && left != right {
		if sc.Op == ir.ScalarSub {
			dst = nativeRAX
		} else {
			left, right = right, left
			src = f.gprHome(right)
		}
	}
	f.read(left, dst)
	if src == nativeRAX {
		src = nativeRCX
		f.read(right, src)
	}
	reg, rm := src, dst
	if sc.Op == ir.ScalarMul {
		reg, rm = dst, src
	}
	emitRegPrefix(f.e, reg, rm, wide)
	if sc.Op == ir.ScalarMul {
		f.e.Emit(0x0f)
	}
	f.e.Emit(opcode, 0xc0|((reg&7)<<3)|(rm&7))
	f.write(op.Defs[0], dst)
	return true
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
	op *machine.NativeInstruction, scale byte, store, checked bool, trap func(int),
) error {
	if f.fast && !store && (!checked || op.IndexCheckReused) {
		if emitted, err := f.emitProvedImmediateIndex(op, scale, checked); emitted || err != nil {
			return err
		}
	}
	e := f.e
	address, err := f.checkedIndexedAddress(op, scale, checked, trap)
	if err != nil {
		return err
	}

	var reg byte
	if store {
		reg = f.gprHome(op.Uses[3])
		if reg == nativeRAX {
			// The check above has finished using its scratch register.
			reg = nativeRCX
			f.read(op.Uses[3], reg)
		}
	} else {
		reg = f.gprHome(op.Defs[0])
	}
	if store && scale == 1 {
		e.Emit(0x66)
	}
	address.prefix(e, reg, store && scale == 0 && reg&7 >= 4)
	if store {
		opcode := byte(0x89)
		if scale == 0 {
			opcode = 0x88
		}
		e.Emit(opcode)
	} else {
		switch scale {
		case 0:
			e.Emit(0x0f, 0xb6)
		case 1:
			e.Emit(0x0f, 0xb7)
		case 2:
			e.Emit(0x8b)
		}
	}
	address.operand(e, reg)
	if !store && reg == nativeRAX {
		f.write(op.Defs[0], reg)
	}
	return nil
}

func emitRegisterCompare(e *x64.Emitter, left, right byte, wide bool) {
	rex := byte(0x40) | (right>>3)<<2 | left>>3
	if wide {
		rex |= 8
	}
	if rex != 0x40 {
		e.Emit(rex)
	}
	e.Emit(0x39, 0xc0|(right&7)<<3|left&7)
}

func (f *nativeFrame) gprHome(v ssair.NativeValue) byte {
	if r := f.a.LocalAliases[v]; r != "" {
		return nativeRegCode(r)
	}
	reg := f.a.Homes[v].Register
	if _, float := nativeXMM(reg); float || reg == "" {
		return nativeRAX
	}
	return nativeRegCode(reg)
}
