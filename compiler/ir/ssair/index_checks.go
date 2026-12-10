package ssair

import "tetra_language/compiler/ir/model"

// CheckedIndexOperands returns the slice and index consumed by a checked access.
// Reusing a check does not reuse the memory value loaded or stored.
func (fn *NativeFunction) CheckedIndexOperands(op *NativeInstruction) ([3]NativeValue, bool) {
	raw := fn.Encoding(op)
	if raw.BoundsProven || op.Effect == EffectNone || len(op.Uses) < 3 {
		return [3]NativeValue{}, false
	}
	switch raw.Kind {
	case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
		ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		return [3]NativeValue(op.Uses[:3]), true
	default:
		return [3]NativeValue{}, false
	}
}

func (fn *NativeFunction) verifyIndexCheckReuse(block []NativeInstruction, slot int) bool {
	op := &block[slot]
	index := op.IndexCheckedBy - 1
	if index < 0 || index >= slot || block[index].IndexCheckedBy != 0 {
		return false
	}
	use, checked := fn.CheckedIndexOperands(op)
	prior, witnessed := fn.CheckedIndexOperands(&block[index])
	return checked && witnessed && prior == use
}
