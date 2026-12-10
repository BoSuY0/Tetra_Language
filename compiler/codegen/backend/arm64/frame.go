package arm64

import (
	"fmt"

	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

type frame struct {
	p                 *program
	body              *machine.NativeFunction
	homes             machine.NativeAllocation
	sig               Signature
	local, spill, phi int
	save, bytes       int
	outgoingResults   int
	returnAddress     int
	blockOffsets      []int
	edges             []blockBranch
}

type blockBranch struct{ at, block int }

func (f *frame) emit() error {
	results := 0
	for i := range f.body.Ops {
		op := &f.body.Ops[i]
		// A multi-register vector operation stages results until it has read
		// every input. The allocator can reuse an input home for a result.
		if op.Encoding.Kind == ir.IRVectorBinary {
			v, err := ir.DecodeVectorBinary(op.Encoding)
			if err != nil {
				return err
			}
			if v.Lanes > neonLanes(v) {
				results = max(results, v.Lanes)
			}
		}
		if op.Encoding.Kind == ir.IRCall {
			target, ok := f.p.functions[op.Encoding.Name]
			if !ok {
				return fmt.Errorf("unresolved call to %q", op.Encoding.Name)
			}
			if len(op.Uses) != target.fn.ParamSlots || len(op.Defs) != target.fn.ReturnSlots {
				return fmt.Errorf("argument or result count mismatch for %q", op.Encoding.Name)
			}
			_, bytes := f.p.arguments(target.sig, len(op.Uses))
			f.local = max(f.local, bytes)
			if target.fn.ReturnSlots > 2 {
				results = max(results, target.fn.ReturnSlots)
			}
		}
	}
	f.outgoingResults = f.local
	f.local += results * 8
	f.spill = f.local + f.body.Body.LocalSlots*8
	f.phi = f.spill + f.homes.SpillSlots*8
	f.save = f.phi + f.homes.PhiSlots*8
	f.returnAddress = -1
	if f.body.Body.ReturnSlots > 2 {
		f.returnAddress = f.save
		f.save += 8
	}
	f.bytes = (f.save + len(f.homes.Saved)*8 + 15) &^ 15
	if f.bytes >= 32768 {
		return fmt.Errorf("frame exceeds ARM64 scaled offset range")
	}
	f.prologue()
	f.blockOffsets = make([]int, len(f.body.Blocks))
	for i, block := range f.body.Blocks {
		f.blockOffsets[i] = len(f.p.text)
		if !block.Reachable {
			continue
		}
		ended := false
		for j := block.Start; j < block.End; j++ {
			op := &f.body.Ops[j]
			switch op.Encoding.Kind {
			case ir.IRReturn:
				f.ret(op.Uses)
				ended = true
			case ir.IRTrap:
				f.p.emit(0xd4200000) // brk #0
				ended = true
			case ir.IRJmp:
				f.edge(block.Edges[0])
				ended = true
			case ir.IRJmpIfZero:
				if len(block.Edges) != 2 {
					return fmt.Errorf("incomplete conditional branch")
				}
				f.read(op.Uses[0], t0)
				nonzero := f.p.emit(0x35000000 | t0) // cbnz w9
				f.edge(block.Edges[0])
				if err := f.p.patchBranch(nonzero, len(f.p.text)); err != nil {
					return err
				}
				f.edge(block.Edges[1])
				ended = true
			default:
				if err := f.instruction(op); err != nil {
					return err
				}
			}
		}
		if ended {
			continue
		}
		if len(block.Edges) == 1 {
			f.edge(block.Edges[0])
		} else if f.body.Body.ReturnSlots == 0 {
			f.ret(nil)
		} else {
			return fmt.Errorf("block %d falls off the end without a result", i)
		}
	}
	for _, edge := range f.edges {
		if err := f.p.patchBranch(edge.at, f.blockOffsets[edge.block]); err != nil {
			return err
		}
	}
	return nil
}

func (f *frame) prologue() {
	f.p.emit(0xa9bf7bfd) // stp x29, x30, [sp, #-16]!
	f.p.addImmediate(29, sp, 0)
	f.p.addImmediate(sp, sp, -f.bytes)
	if f.returnAddress >= 0 {
		f.p.loadStore(false, 8, 8, sp, f.returnAddress)
	}
	for i, saved := range f.homes.Saved {
		reg := registerNumber(saved)
		if saved[0] == 'v' {
			f.p.fmovFromFP(t0, reg, true)
			reg = t0
		}
		f.p.loadStore(false, 8, reg, sp, f.save+i*8)
	}
	params, _ := f.p.arguments(f.sig, f.body.Body.ParamSlots)
	for i, arg := range params {
		reg := uint32(arg.reg)
		switch {
		case arg.reg < 0:
			f.p.loadStore(true, arg.bytes, t0, 29, arg.stack+16)
			if arg.bytes < 4 && arg.kind.Signed() {
				f.p.narrow(t0, arg.kind.Bits(), true)
			}
			reg = t0
		case arg.kind.Float():
			f.p.fmovFromFP(t0, reg, arg.kind.Bits() == 64)
			reg = t0
		}
		f.p.loadStore(false, 8, reg, sp, f.local+i*8)
	}
}

func (f *frame) ret(values []ssair.NativeValue) {
	if f.returnAddress >= 0 {
		f.p.loadStore(true, 8, 8, sp, f.returnAddress)
	}
	for i, value := range values {
		if f.returnAddress >= 0 {
			f.read(value, t0)
			f.p.loadStore(false, 8, t0, 8, i*8)
			continue
		}
		if i == 0 && f.sig.Result.Float() {
			f.read(value, t0)
			f.p.fmovToFP(0, t0, f.sig.Result.Bits() == 64)
			continue
		}
		f.read(value, uint32(i))
	}
	for i, saved := range f.homes.Saved {
		reg := registerNumber(saved)
		if saved[0] == 'v' {
			f.p.loadStore(true, 8, t0, sp, f.save+i*8)
			f.p.fmovToFP(reg, t0, true)
		} else {
			f.p.loadStore(true, 8, reg, sp, f.save+i*8)
		}
	}
	f.p.addImmediate(sp, sp, f.bytes)
	f.p.emit(0xa8c17bfd) // ldp x29, x30, [sp], #16
	f.p.emit(0xd65f03c0) // ret
}

func (f *frame) read(value ssair.NativeValue, out uint32) {
	if imm, ok := f.homes.Immediates[value]; ok {
		f.p.constant(out, imm)
		return
	}
	if slot, ok := f.homes.FrameHomes[value]; ok {
		f.p.loadStore(true, 8, out, sp, f.local+slot*8)
		return
	}
	home := f.homes.Homes[value]
	if home.Register == "" {
		f.p.loadStore(true, 8, out, sp, f.spill+home.Spill*8)
	} else if home.Register[0] == 'v' {
		f.p.fmovFromFP(out, registerNumber(home.Register), true)
	} else {
		f.p.move(out, registerNumber(home.Register))
	}
}

func (f *frame) put(value ssair.NativeValue, reg uint32) {
	if _, ok := f.homes.Immediates[value]; ok {
		return
	}
	if slot, ok := f.homes.FrameHomes[value]; ok {
		f.p.loadStore(false, 8, reg, sp, f.local+slot*8)
		return
	}
	home := f.homes.Homes[value]
	if home.Register == "" {
		f.p.loadStore(false, 8, reg, sp, f.spill+home.Spill*8)
	} else if home.Register[0] == 'v' {
		f.p.fmovToFP(registerNumber(home.Register), reg, true)
	} else {
		f.p.move(registerNumber(home.Register), reg)
	}
}

func (f *frame) edge(edge ssair.NativeEdge) {
	// Stage every operand before writing a phi home. A loop can swap homes.
	for i, value := range edge.Args {
		f.read(value, t0)
		f.p.loadStore(false, 8, t0, sp, f.phi+i*8)
	}
	for i, param := range f.body.Blocks[edge.To].Params {
		f.p.loadStore(true, 8, t0, sp, f.phi+i*8)
		f.put(param, t0)
	}
	f.edges = append(f.edges, blockBranch{f.p.jump(), edge.To})
}

func (f *frame) call(op *machine.NativeInstruction) {
	target := f.p.functions[op.Encoding.Name]
	params, _ := f.p.arguments(target.sig, len(op.Uses))
	for i, arg := range params {
		reg := uint32(arg.reg)
		switch {
		case arg.reg < 0:
			f.read(op.Uses[i], t0)
			f.p.loadStore(false, arg.bytes, t0, sp, arg.stack)
		case arg.kind.Float():
			f.read(op.Uses[i], t0)
			f.p.fmovToFP(reg, t0, arg.kind.Bits() == 64)
		default:
			f.read(op.Uses[i], reg)
			if f.p.config.Target == "macos-arm64" && arg.kind.Integer() {
				f.p.narrow(reg, arg.kind.Bits(), arg.kind.Signed())
			}
		}
	}
	if target.fn.ReturnSlots > 2 {
		// A physical result buffer is separate from outgoing stack arguments.
		f.p.addImmediate(8, sp, f.outgoingResults)
	}
	f.p.calls = append(f.p.calls, callSite{f.p.call(), op.Encoding.Name})
	for i, value := range op.Defs {
		reg := uint32(i)
		if target.fn.ReturnSlots > 2 {
			f.p.loadStore(true, 8, t0, sp, f.outgoingResults+i*8)
			reg = t0
		} else if i == 0 && target.sig.Result.Float() {
			f.p.fmovFromFP(t0, 0, target.sig.Result.Bits() == 64)
			reg = t0
		}
		f.put(value, reg)
	}
}
