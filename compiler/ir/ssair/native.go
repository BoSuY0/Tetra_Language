package ssair

import (
	"fmt"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
)

type NativeValue uint32

type NativeEffect uint8

const (
	EffectNone NativeEffect = iota
	EffectMemory
	EffectMayTrap
	EffectCall
	EffectVolatile
	EffectAtomic
	EffectBarrier
	EffectInlineAssembly
)

type NativeFunction struct {
	Source plir.NativeFunction
	// Zero is reserved for an absent operand.
	Types     []Type
	Blocks    []NativeBlock
	Changed   bool
	HotLocals []int
}

type NativeBlock struct {
	// Inputs are phi nodes. Each incoming edge supplies one operand per phi.
	Inputs       []NativeValue
	Memory       NativeValue
	Instructions []NativeInstruction
	Edges        []NativeEdge
}

type NativeEdge struct {
	To     int
	Args   []NativeValue
	Memory NativeValue
}

type NativeInstruction struct {
	Source              int
	Replacement         *ir.IRInstr
	Uses, Defs          []NativeValue
	Effect              NativeEffect
	MemoryIn, MemoryOut NativeValue
	TailSelf            bool
	Fallthrough         bool
	// IndexCheckedBy is the one-based position of an earlier checked access in the block.
	IndexCheckedBy int
}

func (fn *NativeFunction) Encoding(instr *NativeInstruction) *ir.IRInstr {
	if instr.Replacement != nil {
		return instr.Replacement
	}
	return &fn.Source.Body.Instrs[instr.Source]
}

func (fn *NativeFunction) NewValue(typ Type) NativeValue {
	v := NativeValue(len(fn.Types))
	fn.Types = append(fn.Types, typ)
	return v
}

// NativeFromPLIR converts each pushed slot to a single definition. Locals
// remain explicit memory operations until promotion. Aggregates that have
// already been legalized use multiple operands and results, in ABI order.
func NativeFromPLIR(p plir.NativeFunction) NativeFunction {
	out := NativeFunction{
		Source: p, Types: []Type{TypeVoid}, Blocks: make([]NativeBlock, len(p.Blocks)),
	}
	newValue := out.NewValue
	for i, b := range p.Blocks {
		block := &out.Blocks[i]
		block.Memory = newValue(TypeEffect)
		block.Inputs = make([]NativeValue, b.StackIn)
		for k := range block.Inputs {
			block.Inputs[k] = newValue(TypeSlot)
		}
		stack := append([]NativeValue(nil), block.Inputs...)
		mem := block.Memory
		block.Instructions = make([]NativeInstruction, 0, b.End-b.Start)
		for j := b.Start; j < b.End; j++ {
			raw := &p.Body.Instrs[j]
			pop, push, _ := ir.StackEffect(raw)
			if raw.Kind == ir.IRReturn {
				pop = p.Body.ReturnSlots
			}
			from := len(stack) - pop
			instr := NativeInstruction{Source: j, Uses: append([]NativeValue(nil), stack[from:]...)}
			stack = stack[:from]
			instr.Effect = nativeEffect(raw)
			if instr.Effect != EffectNone {
				instr.MemoryIn, instr.MemoryOut = mem, newValue(TypeEffect)
				mem = instr.MemoryOut
			}
			if push > 0 {
				instr.Defs = make([]NativeValue, push)
				for k := range instr.Defs {
					v := newValue(nativeResultType(raw, k, &p.Body))
					instr.Defs[k] = v
					stack = append(stack, v)
				}
			}
			block.Instructions = append(block.Instructions, instr)
		}
		if b.Reachable {
			for _, to := range b.Successors {
				block.Edges = append(block.Edges, NativeEdge{To: to, Args: stack, Memory: mem})
			}
		}
	}
	return out
}

func nativeEffect(instr *ir.IRInstr) NativeEffect {
	if instr.Kind == ir.IRDeviceOperation {
		switch ir.DeviceOp(instr.Imm64) {
		case ir.DeviceFenceRead, ir.DeviceFenceWrite, ir.DeviceFenceFull, ir.DeviceFenceCompiler:
			return EffectBarrier
		}
	}
	if instr.OrderedDeviceEffect() {
		return EffectVolatile
	}
	switch kind := instr.Kind; {
	case kind >= ir.IRAtomicFenceSeqCst && kind <= ir.IRAtomicFenceAcqRel:
		return EffectBarrier
	case kind >= ir.IRAtomicLoadPtr && kind <= ir.IRAtomicFetchXorI16:
		return EffectAtomic
	}
	switch instr.Kind {
	case ir.IRInlineAssembly:
		return EffectInlineAssembly
	case ir.IRCall, ir.IRCtxSwitch:
		return EffectCall
	case ir.IRDivI32, ir.IRModI32, ir.IRDivI64, ir.IRModI64, ir.IRDivU32, ir.IRModU32, ir.IRTrap:
		return EffectMayTrap
	case ir.IRScalar:
		info, _ := ir.DecodeScalar(instr)
		if info.CanTrap() {
			return EffectMayTrap
		}
		return EffectNone
	case ir.IRVectorBinary:
		return EffectNone
	case ir.IRConstI32, ir.IRConstI64, ir.IRConstU32, ir.IRStrLit, ir.IRSymAddr, ir.IRLocalAddr,
		ir.IRAddI32, ir.IRSubI32, ir.IRMulI32, ir.IRNegI32,
		ir.IRAddI64, ir.IRSubI64, ir.IRMulI64, ir.IRNegI64,
		ir.IRAddU32, ir.IRSubU32, ir.IRMulU32,
		ir.IRCmpEqI32, ir.IRCmpLtI32, ir.IRCmpGtI32, ir.IRCmpLeI32, ir.IRCmpGeI32, ir.IRCmpNeI32,
		ir.IRCmpEqI64, ir.IRCmpLtI64, ir.IRCmpGtI64, ir.IRCmpLeI64, ir.IRCmpGeI64, ir.IRCmpNeI64,
		ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32, ir.IRCmpLeU32, ir.IRCmpGeU32, ir.IRCmpNeU32,
		ir.IRTestBitI64, ir.IRI64FromI32, ir.IRI64FromU32,
		ir.IRI32FromI64Optional, ir.IRI32FromU32Optional,
		ir.IRU32FromI32Optional, ir.IRU32FromI64Optional,
		ir.IRCapIO, ir.IRCapMem, ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero, ir.IRReturn:
		return EffectNone
	default:
		// Unknown memory and runtime operations are conservatively ordered.
		return EffectMemory
	}
}

func nativeResultType(instr *ir.IRInstr, result int, fn *ir.IRFunc) Type {
	switch instr.Kind {
	case ir.IRVectorBinary:
		info, _ := ir.DecodeVectorBinary(instr)
		return Type(info.Kind.String())
	case ir.IRScalar:
		info, _ := ir.DecodeScalar(instr)
		switch {
		case info.Op.Comparison():
			return TypeBool
		case info.Op == ir.ScalarCast:
			return Type(info.Other.String())
		default:
			return Type(info.Kind.String())
		}
	case ir.IRLoadLocal:
		if instr.Local >= 0 && instr.Local < len(fn.LocalScalarKinds) {
			switch fn.LocalScalarKinds[instr.Local] {
			case ir.IRScalarI64V1:
				return TypeI64
			case ir.IRScalarU32V1:
				return TypeU32
			}
		}
	case ir.IRConstI32, ir.IRAddI32, ir.IRSubI32, ir.IRMulI32,
		ir.IRDivI32, ir.IRModI32, ir.IRNegI32, ir.IRMemReadI32, ir.IRMmioReadI32,
		ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked:
		return TypeI32
	case ir.IRConstI64, ir.IRAddI64, ir.IRSubI64, ir.IRMulI64,
		ir.IRDivI64, ir.IRModI64, ir.IRNegI64, ir.IRI64FromI32, ir.IRI64FromU32:
		return TypeI64
	case ir.IRConstU32, ir.IRAddU32, ir.IRSubU32, ir.IRMulU32, ir.IRDivU32, ir.IRModU32:
		return TypeU32
	case ir.IRMemReadU8, ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked:
		return TypeU8
	case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked:
		return TypeU16
	case ir.IRCmpEqI32, ir.IRCmpLtI32, ir.IRCmpGtI32, ir.IRCmpLeI32, ir.IRCmpGeI32, ir.IRCmpNeI32,
		ir.IRCmpEqI64, ir.IRCmpLtI64, ir.IRCmpGtI64, ir.IRCmpLeI64, ir.IRCmpGeI64, ir.IRCmpNeI64,
		ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32, ir.IRCmpLeU32, ir.IRCmpGeU32, ir.IRCmpNeU32,
		ir.IRTestBitI64:
		return TypeBool
	case ir.IRSymAddr, ir.IRLocalAddr, ir.IRPtrAdd, ir.IRMemReadPtr, ir.IRAllocBytes:
		return TypePtr
	case ir.IRStrLit, ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix, ir.IRRawSliceFromParts,
		ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32,
		ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32,
		ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16, ir.IRRegionMakeSliceI32:
		if result == 0 {
			return TypePtr
		}
		return TypeI32
	}
	return TypeSlot
}

// VerifyNative checks definitions, dominance, the per-block memory chain
// and phi arity before instruction selection.
func VerifyNative(fn *NativeFunction) error {
	defs := make([]int, len(fn.Types))
	order := make([]int, len(fn.Types))
	for i, b := range fn.Blocks {
		define := func(v NativeValue, memory bool, at int) bool {
			if v == 0 || int(v) >= len(defs) || defs[v] != 0 || (fn.Types[v] == TypeEffect) != memory {
				return false
			}
			defs[v], order[v] = i+1, at
			return true
		}
		memory := b.Memory
		if !define(memory, true, 0) {
			return fmt.Errorf("%s: invalid SSA memory phi in block %d", fn.Source.Body.Name, i)
		}
		for _, v := range b.Inputs {
			if !define(v, false, 0) {
				return fmt.Errorf("%s: invalid SSA phi %d", fn.Source.Body.Name, v)
			}
		}
		for j, instr := range b.Instructions {
			if instr.IndexCheckedBy != 0 && !fn.verifyIndexCheckReuse(b.Instructions, j) {
				return fmt.Errorf("%s: invalid SSA bounds witness at %d", fn.Source.Body.Name,
					instr.Source)
			}
			for _, v := range instr.Defs {
				if !define(v, false, j+1) {
					return fmt.Errorf("%s: invalid SSA definition of %d", fn.Source.Body.Name, v)
				}
			}
			if instr.Effect != EffectNone {
				if instr.MemoryIn != memory || !define(instr.MemoryOut, true, j+1) {
					return fmt.Errorf("%s: invalid SSA memory chain at %d", fn.Source.Body.Name, instr.Source)
				}
				memory = instr.MemoryOut
			}
		}
		for _, edge := range b.Edges {
			if edge.To < 0 || edge.To >= len(fn.Blocks) ||
				len(edge.Args) != len(fn.Blocks[edge.To].Inputs) ||
				edge.Memory != memory {
				return fmt.Errorf("%s: invalid SSA edge from block %d", fn.Source.Body.Name, i)
			}
		}
	}
	var cfg NativeFlow
	for i, b := range fn.Blocks {
		defined := func(v NativeValue, at int) bool {
			if v == 0 || int(v) >= len(defs) || defs[v] == 0 || fn.Types[v] == TypeEffect {
				return false
			}
			if defs[v] == i+1 {
				return order[v] < at
			}
			if cfg.Immediate == nil {
				cfg = AnalyzeNativeFlow(fn)
			}
			return cfg.Dominates(defs[v]-1, i)
		}
		for j, op := range b.Instructions {
			for _, v := range op.Uses {
				if !defined(v, j+1) {
					return fmt.Errorf("%s: SSA use before definition of %d", fn.Source.Body.Name, v)
				}
			}
		}
		for _, edge := range b.Edges {
			for _, v := range edge.Args {
				if !defined(v, len(b.Instructions)+1) {
					return fmt.Errorf("%s: undefined SSA phi operand %d", fn.Source.Body.Name, v)
				}
			}
		}
	}
	return nil
}
