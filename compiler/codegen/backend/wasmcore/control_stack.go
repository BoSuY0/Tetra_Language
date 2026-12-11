package wasmcore

import (
	"bytes"
	"fmt"
	"strings"

	"tetra_language/compiler/codegen/backend/wasmscalar"
	"tetra_language/compiler/ir/model"
)

const (
	wasmStackI32 = "\x7f"
	wasmStackI64 = "\x7e"
)

type wasmFlowBlock struct {
	start, end int
	live       bool
	input      string
	output     string
}

type wasmControlFlow struct {
	blocks           []wasmFlowBlock
	targets          map[int]int
	spill32, spill64 int
	base32, base64   uint32
}

func verifyControlFlowStackModel(
	fn Function, callResults map[string]string,
) (*wasmControlFlow, error) {
	flow := &wasmControlFlow{targets: make(map[int]int)}
	for i, instr := range fn.Instrs {
		if i == 0 || instr.Kind == ir.IRLabel || wasmEndsBlock(fn.Instrs[i-1].Kind) {
			if i > 0 {
				flow.blocks[len(flow.blocks)-1].end = i
			}
			flow.blocks = append(flow.blocks, wasmFlowBlock{start: i, end: len(fn.Instrs)})
		}
		if instr.Kind == ir.IRLabel {
			flow.targets[instr.Label] = len(flow.blocks) - 1
		}
	}

	type edge struct {
		block int
		stack string
	}
	work := []edge{{}}
	for len(work) > 0 {
		in := work[len(work)-1]
		work = work[:len(work)-1]
		block := &flow.blocks[in.block]
		if block.live {
			if block.input != in.stack {
				return nil, fmt.Errorf("wasm backend: inconsistent stack at instr %d in '%s'",
					block.start, fn.Name)
			}
			continue
		}
		if callResults == nil && len(in.stack) != 0 {
			if instr := fn.Instrs[block.start]; instr.Kind == ir.IRLabel {
				return nil, fmt.Errorf(
					"wasm backend: unsupported non-zero stack at label %d in function '%s'",
					instr.Label, fn.Name,
				)
			}
			return nil, fmt.Errorf("wasm backend: unsupported non-zero stack at instr %d in '%s'",
				block.start, fn.Name)
		}
		block.live, block.input = true, in.stack
		wide := strings.Count(in.stack, wasmStackI64)
		flow.spill32 = max(flow.spill32, len(in.stack)-wide)
		flow.spill64 = max(flow.spill64, wide)
		stack := in.stack
		for i := block.start; i < block.end; i++ {
			instr := fn.Instrs[i]
			pop, push, ok := wasmStackEffect(instr)
			if !ok {
				return nil, wasmUnsupportedInstrError(fn.Name, instr.Kind)
			}
			if len(stack) < pop {
				return nil, fmt.Errorf("wasm backend: stack underflow at instr %d in '%s'",
					i, fn.Name)
			}
			if instr.Kind == ir.IRReturn && len(stack) != fn.ReturnSlots {
				return nil, fmt.Errorf("wasm backend: return stack mismatch at instr %d in '%s'",
					i, fn.Name)
			}
			stack = stack[:len(stack)-pop] + wasmResults(fn, instr, callResults, push)
		}
		block.output = stack
		last := fn.Instrs[block.end-1]
		if last.Kind == ir.IRJmp || last.Kind == ir.IRJmpIfZero {
			target, ok := flow.targets[last.Label]
			if !ok {
				return nil, fmt.Errorf("wasm backend: unknown jump label %d in '%s'",
					last.Label, fn.Name)
			}
			work = append(work, edge{target, stack})
		}
		if last.Kind != ir.IRJmp && last.Kind != ir.IRReturn && last.Kind != ir.IRTrap &&
			in.block+1 < len(flow.blocks) {
			work = append(work, edge{in.block + 1, stack})
		}
	}
	return flow, nil
}

func wasmEndsBlock(kind ir.IRInstrKind) bool {
	return kind == ir.IRJmp || kind == ir.IRJmpIfZero || kind == ir.IRReturn || kind == ir.IRTrap
}

// Wasm uses integer carriers for both integer and floating-point IR slots.
func wasmResults(fn Function, instr ir.IRInstr, calls map[string]string, count int) string {
	if count == 0 {
		return ""
	}
	wide := false
	switch instr.Kind {
	case ir.IRConstI64, ir.IRI64FromI32, ir.IRI64FromU32:
		wide = true
	case ir.IRLoadLocal:
		kinds := fn.LocalScalarKinds
		if instr.Local < fn.ParamSlots {
			kinds = fn.ParamScalarKinds
		}
		wide = instr.Local >= 0 && instr.Local < len(kinds) && kinds[instr.Local] == ir.IRScalarI64V1
	case ir.IRCall:
		if results, ok := calls[instr.Name]; ok {
			return results
		}
	case ir.IRRawLoad:
		width, _, _, _ := ir.DecodeRawAccess(instr)
		wide = width == 8
	case ir.IRVectorBinary:
		info, _ := ir.DecodeVectorBinary(&instr)
		wide = info.Kind.Bits() == 64
	case ir.IRScalar:
		info, _ := ir.DecodeScalar(&instr)
		kind := info.Kind
		if info.Op == ir.ScalarCast {
			kind = info.Other
		}
		wide = !info.Op.Comparison() && kind.Bits() == 64
	default:
		info, ok := ir.LegacyIntegerOperation(instr.Kind)
		wide = ok && !info.Op.Comparison() && info.Kind.Bits() == 64
	}
	if wide {
		return strings.Repeat(wasmStackI64, count)
	}
	return strings.Repeat(wasmStackI32, count)
}

func (flow *wasmControlFlow) transfer(body *bytes.Buffer, stack string, load bool) {
	// Each block uses the same order within each type. Spills pop values in reverse.
	next32, next64 := flow.base32, flow.base64
	first, end, step, op := 0, len(stack), 1, byte(0x20) // local.get
	if !load {
		wide := strings.Count(stack, wasmStackI64)
		next32 += uint32(len(stack) - wide)
		next64 += uint32(wide)
		first, end, step, op = len(stack)-1, -1, -1, 0x21 // local.set
	}
	for i := first; i != end; i += step {
		next := &next32
		if stack[i] == wasmscalar.I64ValueType {
			next = &next64
		}
		if !load {
			*next -= 1
		}
		body.WriteByte(op)
		WriteULEB(body, *next)
		if load {
			*next += 1
		}
	}
}
