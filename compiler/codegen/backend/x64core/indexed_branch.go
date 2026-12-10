package x64core

import (
	"fmt"
	"math"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

func (f *nativeFrame) emitProvedImmediateIndex(
	op *machine.NativeInstruction, scale byte, checked bool,
) (bool, error) {
	index, ok := f.a.Immediates[op.Uses[2]]
	if !ok || index > math.MaxInt32>>scale {
		return false, nil
	}
	if !checked && op.Encoding.ProofID == "" {
		return false, fmt.Errorf("x64 backend: unchecked index load missing proof id")
	}
	base := f.getGPR(op.Uses[0], nativeRAX)
	dst := f.gprHome(op.Defs[0])
	load := ir.IRInstr{Kind: ir.IRRawLoad, Imm: 1 << scale, Imm64: index << scale}
	if err := emitRawAccess(f.e, load, base, dst, true); err != nil {
		return true, err
	}
	f.write(op.Defs[0], dst)
	return true, nil
}

type nativeIndexedAddress struct{ base, index, scale byte }

func (a nativeIndexedAddress) prefix(e *x64.Emitter, reg byte, force bool) {
	rex := byte(0x40) | (reg>>3)<<2 | (a.index>>3)<<1 | a.base>>3
	if rex != 0x40 || force {
		e.Emit(rex)
	}
}

func (a nativeIndexedAddress) operand(e *x64.Emitter, reg byte) {
	modrm := (reg&7)<<3 | 4
	sib := a.scale<<6 | (a.index&7)<<3 | a.base&7
	// A SIB base of 5 encodes a disp32-only address in mod 0, including R13.
	if a.base&7 == 5 {
		e.Emit(modrm|0x40, sib, 0)
		return
	}
	e.Emit(modrm, sib)
}

func (f *nativeFrame) checkedIndexedAddress(
	op *machine.NativeInstruction, scale byte, checked bool, trap func(int),
) (nativeIndexedAddress, error) {
	base := f.getGPR(op.Uses[0], nativeRAX)
	index := f.getGPR(op.Uses[2], nativeRDX)
	if checked && !op.IndexCheckReused {
		f.compareRegisterToValue(index, op.Uses[1], false)
		trap(f.e.JaeRel32())
	} else if !checked && op.Encoding.ProofID == "" {
		return nativeIndexedAddress{}, fmt.Errorf("x64 backend: unchecked index load missing proof id")
	}
	return nativeIndexedAddress{base, index, scale}, nil
}

func (f *nativeFrame) emitBranchAt(
	body *machine.NativeFunction, block *machine.NativeBlock, index int,
	profile profileEmitter, trap func(int),
) (labelPatch, int, error) {
	lookahead := block.End - index - 1
	if lookahead != 1 && (!f.fast || lookahead != 2) {
		return labelPatch{}, 0, nil
	}
	cmp, branch := &body.Ops[block.End-2], &body.Ops[block.End-1]
	sc, ok := f.branchComparison(cmp, branch)
	if !ok {
		return labelPatch{}, 0, nil
	}
	if lookahead == 1 {
		f.phiOutputs(block)
		f.emitCompare(cmp.Uses[0], cmp.Uses[1], sc.Kind.Bits() == 64)
	} else {
		load := &body.Ops[index]
		other, memoryLeft, fuse := f.indexedCompareOperand(load, cmp)
		if sc.Kind.Bits() != 32 || !fuse {
			return labelPatch{}, 0, nil
		}
		f.phiOutputs(block)
		checked := load.Encoding.Kind == ir.IRIndexLoadI32
		address, err := f.checkedIndexedAddress(load, 2, checked, trap)
		if err != nil {
			return labelPatch{}, 0, err
		}
		reg := f.getGPR(other, nativeRCX)
		address.prefix(f.e, reg, false)
		if memoryLeft {
			f.e.Emit(0x39) // cmp [base + index*4], reg
		} else {
			f.e.Emit(0x3b) // cmp reg, [base + index*4]
		}
		address.operand(f.e, reg)
	}
	cc := (scalarCondition(sc.Op, sc.Kind.Signed()) - 0x10) ^ 1
	at, err := profile.branch(cc, branch.Source)
	return labelPatch{at: at, label: branch.Encoding.Label}, lookahead, err
}

func (f *nativeFrame) indexedCompareOperand(
	load, compare *machine.NativeInstruction,
) (other ssair.NativeValue, memoryLeft, ok bool) {
	switch load.Encoding.Kind {
	case ir.IRIndexLoadI32:
		// Keep a separate load when the compare must wait for a bounds check.
		if !load.IndexCheckReused {
			return 0, false, false
		}
	case ir.IRIndexLoadI32Unchecked:
	default:
		return 0, false, false
	}
	value := load.Defs[0]
	if f.useCount[value] != 1 {
		return 0, false, false
	}
	if compare.Uses[0] == value {
		return compare.Uses[1], true, true
	}
	if compare.Uses[1] == value {
		return compare.Uses[0], false, true
	}
	return 0, false, false
}
