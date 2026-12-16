package lower

import (
	"errors"

	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/model"
)

var ErrLeafStackUnavailable = errors.New("lower: leaf stack shape unavailable")

// Fold a verified make/drop pair into one frame lifetime. Do this only after
// canonical release validation, before recording physical storage and cache
// digests. In particular a token that crosses a call or a join is not local.
func lowerLeafStack(fn ir.IRFunc, alloc allocplan.Allocation) (ir.IRFunc, bool) {
	code := fn.Instrs
	if len(code) < 12 || fn.ReturnSlots != 1 ||
		len(fn.OwnedParams) != 0 || fn.RequiresPrivacyContext || fn.ExportName != "" {
		return fn, false
	}
	// Entry: literal, spilled length, make, slice words, owner token.
	makeSlice := code[3]
	if alloc.ID != makeSlice.Name || alloc.PlannedStorage != allocplan.StorageStack ||
		alloc.Escape != allocplan.EscapeNoEscape || alloc.ByteSize <= 0 ||
		alloc.ByteSize > 4096 || !makeSlice.HasOwnerToken ||
		makeSlice.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
		makeSlice.ReleasePlan.BindingID == "" {
		return fn, false
	}
	kind, ok := stackSliceKindByBuiltin(alloc.Builtin)
	if !ok || !leafSliceKindMatches(makeSlice.Kind, kind, alloc.ElementSize) {
		return fn, false
	}
	length := code[0].Imm
	ptr, token := code[5].Local, makeSlice.OwnerTokenLocal
	local := func(i int, op ir.IRInstrKind, slot int) bool {
		return code[i].Kind == op && code[i].Local == slot && slot >= fn.ParamSlots
	}
	if code[0].Kind != ir.IRConstI32 || length <= 0 ||
		int64(length)*int64(alloc.ElementSize) != int64(alloc.ByteSize) ||
		!local(1, ir.IRStoreLocal, code[2].Local) || code[2].Kind != ir.IRLoadLocal ||
		!local(4, ir.IRStoreLocal, ptr+1) || !local(5, ir.IRStoreLocal, ptr) ||
		!local(6, ir.IRLoadLocal, token) || !local(7, ir.IRStoreLocal, token) ||
		token == ptr || token == ptr+1 {
		return fn, false
	}
	// Exit: reload the same base, begin and finish its release, return.
	end := len(code) - 4
	drop, release := code[end+1], code[end+2]
	if !local(end, ir.IRLoadLocal, ptr) || drop.Kind != ir.IRDropOwned ||
		release.Kind != ir.IRReleaseAllocation || code[end+3].Kind != ir.IRReturn ||
		!drop.HasOwnerToken || !release.HasOwnerToken ||
		drop.OwnerTokenLocal != token || release.OwnerTokenLocal != token ||
		drop.ReleasePlan.BindingID != makeSlice.ReleasePlan.BindingID ||
		release.ReleasePlan.BindingID != makeSlice.ReleasePlan.BindingID ||
		!leafSliceUses(code[8:end], ptr, token, kind) {
		return fn, false
	}

	slots := (alloc.ByteSize + 7) / 8
	out := make([]ir.IRInstr, 0, len(code)-7)
	out = append(out, code[0], ir.IRInstr{
		Kind: kind, Local: fn.LocalSlots, ArgSlots: slots,
		Imm: length, Name: alloc.ID, Pos: makeSlice.Pos,
	}, code[4], code[5])
	out = append(out, code[8:end]...)
	out = append(out, code[end+3])
	fn.Instrs = out
	fn.LocalSlots += slots
	for len(fn.LocalScalarKinds) < fn.LocalSlots {
		fn.LocalScalarKinds = append(fn.LocalScalarKinds, ir.IRScalarI64V1)
	}
	return fn, true
}

func leafSliceKindMatches(makeKind, stackKind ir.IRInstrKind, size int) bool {
	switch makeKind {
	case ir.IRMakeSliceU8:
		return stackKind == ir.IRStackSliceU8 && size == 1
	case ir.IRMakeSliceU16:
		return stackKind == ir.IRStackSliceU16 && size == 2
	case ir.IRMakeSliceI32:
		return stackKind == ir.IRStackSliceI32 && size == 4
	}
	return false
}

// Track the pointer word on the operand stack. A load must feed the base of
// an index instruction of the same width, never a store, branch or return.
// Scalar operands may themselves contain indexed reads.
func leafSliceUses(code []ir.IRInstr, ptr, token int, kind ir.IRInstrKind) bool {
	var bases []int
	depth := 0
	for i := range code {
		op := &code[i]
		if op.HasOwnerToken || op.HasConsumeOwnerToken || op.Volatile {
			return false
		}
		switch op.Kind {
		case ir.IRLoadLocal:
			if op.Local == token {
				return false
			}
			if op.Local == ptr {
				if i+1 == len(code) || code[i+1].Kind != ir.IRLoadLocal ||
					code[i+1].Local != ptr+1 {
					return false
				}
				bases = append(bases, depth)
			}
		case ir.IRStoreLocal:
			if op.Local == token || op.Local == ptr || op.Local == ptr+1 {
				return false
			}
		case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero:
			if len(bases) != 0 {
				return false
			}
		case ir.IRConstI32, ir.IRConstI64, ir.IRConstU32, ir.IRScalar,
			ir.IRAddI32, ir.IRSubI32, ir.IRMulI32, ir.IRDivI32, ir.IRModI32,
			ir.IRNegI32, ir.IRCmpEqI32, ir.IRCmpLtI32, ir.IRCmpGtI32,
			ir.IRCmpGeI32, ir.IRCmpLeI32, ir.IRCmpNeI32,
			ir.IRAddI64, ir.IRSubI64, ir.IRMulI64, ir.IRDivI64, ir.IRModI64,
			ir.IRNegI64, ir.IRCmpEqI64, ir.IRCmpLtI64, ir.IRCmpGtI64,
			ir.IRCmpGeI64, ir.IRCmpLeI64, ir.IRCmpNeI64,
			ir.IRAddU32, ir.IRSubU32, ir.IRMulU32, ir.IRDivU32, ir.IRModU32,
			ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32, ir.IRCmpGeU32,
			ir.IRCmpLeU32, ir.IRCmpNeU32, ir.IRI64FromI32, ir.IRI64FromU32:
		default:
			if !leafIndexMatches(kind, op.Kind) {
				return false
			}
		}
		pop, push, ok := ir.StackEffect(op)
		if !ok || depth < pop {
			return false
		}
		depth -= pop
		if n := len(bases); n != 0 && pop != 0 && depth < bases[n-1]+2 {
			if depth != bases[n-1] || !leafIndexMatches(kind, op.Kind) {
				return false
			}
			bases = bases[:n-1]
		}
		depth += push
	}
	return len(bases) == 0 && depth == 1
}

func leafIndexMatches(kind, use ir.IRInstrKind) bool {
	switch use {
	case ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked, ir.IRIndexStoreU8:
		return kind == ir.IRStackSliceU8
	case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked, ir.IRIndexStoreU16:
		return kind == ir.IRStackSliceU16
	case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked, ir.IRIndexStoreI32:
		return kind == ir.IRStackSliceI32
	}
	return false
}
