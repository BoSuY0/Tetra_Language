package ssa

import (
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/ssair"
)

// Unsigned byte and halfword loads already clear the upper bits of a slot.
// Do not form a second value for an integer cast that preserves those bits.
func foldUnsignedLoadWidening(fn *ssair.NativeFunction) {
	var widths []uint8
	for _, b := range fn.Blocks {
		for i := range b.Instructions {
			op := &b.Instructions[i]
			var width uint8
			switch fn.Encoding(op).Kind {
			case ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked, ir.IRMemReadU8:
				width = 8
			case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked:
				width = 16
			default:
				continue
			}
			if widths == nil {
				widths = make([]uint8, len(fn.Types))
			}
			widths[op.Defs[0]] = width
		}
	}
	if widths == nil {
		return
	}
	var aliases []ssair.NativeValue
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		out := b.Instructions[:0]
		for _, op := range b.Instructions {
			in := fn.Encoding(&op)
			if in.Kind == ir.IRScalar && op.Effect == ssair.EffectNone &&
				!in.HasReleaseAuthorityV1() && !in.HasMemoryRawBounds {
				cast, ok := scalarOperation(in)
				if ok && cast.Op == ir.ScalarCast {
					v := op.Uses[0]
					width := int(widths[v])
					if width != 0 && positiveBitsFit(cast.Kind, width) &&
						positiveBitsFit(cast.Other, width) {
						if aliases == nil {
							aliases = make([]ssair.NativeValue, len(fn.Types))
						}
						aliases[op.Defs[0]] = v
						widths[op.Defs[0]] = uint8(width)
						continue
					}
				}
			}
			out = append(out, op)
		}
		b.Instructions = out
	}
	if aliases != nil {
		replaceNativeUses(fn, aliases)
	}
}

func positiveBitsFit(kind scalar.Kind, bits int) bool {
	return kind.Integer() && (bits < kind.Bits() || bits == kind.Bits() && !kind.Signed())
}
