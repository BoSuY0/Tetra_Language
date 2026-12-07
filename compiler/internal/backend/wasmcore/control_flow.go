package wasmcore

import (
	"bytes"
	"fmt"
	"sort"

	"tetra_language/compiler/internal/ir"
)

func compileFunctionWithControlFlow(
	fn Function,
	data *DataLayout,
	funcIndexByName map[string]uint32,
	opt FunctionOptions,
	heapGlobalIndex uint32,
	tempPtr int,
	tempLen int,
	tempIdx int,
	tempVal int,
	tempByteLen int,
	pcLocal int,
	body *bytes.Buffer,
) ([]byte, error) {
	labels, heights, err := verifyControlFlowStackModel(fn)
	if err != nil {
		return nil, err
	}
	starts := map[int]struct{}{0: {}}
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			starts[i] = struct{}{}
		}
		switch instr.Kind {
		case ir.IRJmp, ir.IRJmpIfZero, ir.IRReturn, ir.IRTrap:
			if i+1 < len(fn.Instrs) {
				starts[i+1] = struct{}{}
			}
		}
	}
	var blockStarts []int
	for idx := range starts {
		blockStarts = append(blockStarts, idx)
	}
	sort.Ints(blockStarts)
	type blockRange struct {
		start int
		end   int
	}
	blocks := make([]blockRange, 0, len(blockStarts))
	blockByStart := make(map[int]int, len(blockStarts))
	for i, start := range blockStarts {
		end := len(fn.Instrs)
		if i+1 < len(blockStarts) {
			end = blockStarts[i+1]
		}
		blockByStart[start] = len(blocks)
		blocks = append(blocks, blockRange{start: start, end: end})
	}
	labelToBlock := make(map[int]int, len(labels))
	for label, idx := range labels {
		bid, ok := blockByStart[idx]
		if !ok {
			return nil, fmt.Errorf(
				"wasm backend: internal control-flow block mapping failure in '%s'",
				fn.Name,
			)
		}
		labelToBlock[label] = bid
		if heights[idx] > 0 {
			return nil, fmt.Errorf(
				"wasm backend: unsupported non-zero stack at label %d in function '%s'",
				label,
				fn.Name,
			)
		}
	}

	WriteI32Const(body, 0)
	body.WriteByte(0x21)
	WriteULEB(body, uint32(pcLocal))
	body.WriteByte(0x02)
	body.WriteByte(0x40)
	body.WriteByte(0x03)
	body.WriteByte(0x40)

	for bi, block := range blocks {
		if heights[block.start] < 0 {
			continue
		}
		body.WriteByte(0x20)
		WriteULEB(body, uint32(pcLocal))
		WriteI32Const(body, int32(bi))
		body.WriteByte(0x46)
		body.WriteByte(0x04)
		body.WriteByte(0x40)

		stackDepth := 0
		terminated := false
		for i := block.start; i < block.end; i++ {
			instr := fn.Instrs[i]
			switch instr.Kind {
			case ir.IRLabel:
				continue
			case ir.IRJmp:
				if stackDepth != 0 {
					return nil, fmt.Errorf(
						"wasm backend: unsupported non-zero stack at jump in function '%s'",
						fn.Name,
					)
				}
				target, ok := labelToBlock[instr.Label]
				if !ok {
					return nil, fmt.Errorf(
						"wasm backend: unknown jump label %d in function '%s'",
						instr.Label,
						fn.Name,
					)
				}
				WriteI32Const(body, int32(target))
				body.WriteByte(0x21)
				WriteULEB(body, uint32(pcLocal))
				body.WriteByte(0x0c)
				WriteULEB(body, 1)
				terminated = true
			case ir.IRJmpIfZero:
				if stackDepth < 1 {
					return nil, fmt.Errorf(
						"wasm backend: stack underflow in '%s' (jmp_if_zero)",
						fn.Name,
					)
				}
				stackDepth--
				if stackDepth != 0 {
					return nil, fmt.Errorf(
						"wasm backend: unsupported non-zero stack after conditional jump in function '%s'",
						fn.Name,
					)
				}
				target, ok := labelToBlock[instr.Label]
				if !ok {
					return nil, fmt.Errorf(
						"wasm backend: unknown jump label %d in function '%s'",
						instr.Label,
						fn.Name,
					)
				}
				body.WriteByte(0x45)
				body.WriteByte(0x04)
				body.WriteByte(0x40)
				WriteI32Const(body, int32(target))
				body.WriteByte(0x21)
				WriteULEB(body, uint32(pcLocal))
				body.WriteByte(0x0c)
				WriteULEB(body, 2)
				body.WriteByte(0x0b)
				nextBlock := bi + 1
				if nextBlock >= len(blocks) {
					return nil, fmt.Errorf(
						"wasm backend: conditional branch falls off end in function '%s'",
						fn.Name,
					)
				}
				WriteI32Const(body, int32(nextBlock))
				body.WriteByte(0x21)
				WriteULEB(body, uint32(pcLocal))
				body.WriteByte(0x0c)
				WriteULEB(body, 1)
				terminated = true
			case ir.IRTrap:
				body.WriteByte(0x00) // unreachable
				stackDepth = 0
				terminated = true
			case ir.IRReturn:
				if stackDepth != fn.ReturnSlots {
					return nil, fmt.Errorf(
						"wasm backend: return stack mismatch in '%s': got %d want %d",
						fn.Name,
						stackDepth,
						fn.ReturnSlots,
					)
				}
				body.WriteByte(0x0f)
				stackDepth = 0
				terminated = true
			default:
				nextDepth, err := emitNonControlInstr(
					body,
					fn,
					instr,
					data,
					funcIndexByName,
					opt,
					heapGlobalIndex,
					tempPtr,
					tempLen,
					tempIdx,
					tempVal,
					tempByteLen,
					stackDepth,
				)
				if err != nil {
					return nil, err
				}
				stackDepth = nextDepth
			}
			if terminated {
				break
			}
		}
		if !terminated {
			if stackDepth != 0 {
				return nil, fmt.Errorf(
					"wasm backend: unsupported non-zero stack at block fallthrough in function '%s'",
					fn.Name,
				)
			}
			if bi+1 >= len(blocks) {
				if fn.ReturnSlots == 0 {
					body.WriteByte(0x0f)
				} else {
					return nil, fmt.Errorf(
						"wasm backend: function '%s' falls off end in control-flow mode",
						fn.Name,
					)
				}
			} else {
				WriteI32Const(body, int32(bi+1))
				body.WriteByte(0x21)
				WriteULEB(body, uint32(pcLocal))
				body.WriteByte(0x0c)
				WriteULEB(body, 1)
			}
		}
		body.WriteByte(0x0b)
	}
	body.WriteByte(0x00)
	body.WriteByte(0x0b)
	body.WriteByte(0x0b)
	body.WriteByte(0x00) // unreachable function fallthrough for multi-result funcs
	body.WriteByte(0x0b)
	return body.Bytes(), nil
}
