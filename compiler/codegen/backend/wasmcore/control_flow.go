package wasmcore

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/ir/model"
)

func compileFunctionWithControlFlow(
	fn Function,
	flow *wasmControlFlow,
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
	WriteI32Const(body, 0)
	body.WriteByte(0x21)
	WriteULEB(body, uint32(pcLocal))
	body.WriteByte(0x02)
	body.WriteByte(0x40)
	body.WriteByte(0x03)
	body.WriteByte(0x40)

	for bi, block := range flow.blocks {
		if !block.live {
			continue
		}
		body.WriteByte(0x20)
		WriteULEB(body, uint32(pcLocal))
		WriteI32Const(body, int32(bi))
		body.WriteByte(0x46)
		body.WriteByte(0x04)
		body.WriteByte(0x40)

		flow.transfer(body, block.input, true)
		stackDepth := len(block.input)
		terminated := false
		for i := block.start; i < block.end; i++ {
			instr := fn.Instrs[i]
			switch instr.Kind {
			case ir.IRLabel:
				continue
			case ir.IRJmp:
				flow.transfer(body, block.output, false)
				emitWasmBranch(body, flow.targets[instr.Label], pcLocal, 1)
				terminated = true
			case ir.IRJmpIfZero:
				if len(block.output) != 0 {
					body.WriteByte(0x21)
					WriteULEB(body, uint32(tempIdx))
					flow.transfer(body, block.output, false)
					body.WriteByte(0x20)
					WriteULEB(body, uint32(tempIdx))
				}
				body.WriteByte(0x45)
				body.WriteByte(0x04)
				body.WriteByte(0x40)
				emitWasmBranch(body, flow.targets[instr.Label], pcLocal, 2)
				body.WriteByte(0x0b)
				nextBlock := bi + 1
				if nextBlock >= len(flow.blocks) {
					return nil, fmt.Errorf(
						"wasm backend: conditional branch falls off end in function '%s'",
						fn.Name,
					)
				}
				emitWasmBranch(body, nextBlock, pcLocal, 1)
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
			if bi+1 >= len(flow.blocks) {
				if opt.CallResults == nil && stackDepth != 0 {
					return nil, fmt.Errorf(
						"wasm backend: unsupported non-zero stack at block fallthrough in function '%s'",
						fn.Name,
					)
				}
				if fn.ReturnSlots == 0 && stackDepth == 0 {
					body.WriteByte(0x0f)
				} else {
					return nil, fmt.Errorf(
						"wasm backend: function '%s' falls off end in control-flow mode",
						fn.Name,
					)
				}
			} else {
				flow.transfer(body, block.output, false)
				emitWasmBranch(body, bi+1, pcLocal, 1)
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

func emitWasmBranch(body *bytes.Buffer, target, pcLocal int, depth uint32) {
	WriteI32Const(body, int32(target))
	body.WriteByte(0x21)
	WriteULEB(body, uint32(pcLocal))
	body.WriteByte(0x0c)
	WriteULEB(body, depth)
}
