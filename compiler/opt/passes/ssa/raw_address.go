package ssa

import (
	"math"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

// Fold constant address arithmetic into a raw memory operand. Keep the
// access in the original memory chain, including if its result is unused.
func foldRawDisplacements(fn *ssair.NativeFunction) {
	body := &fn.Source.Body
	if body.Policy.HasBudget || body.Policy.HasConsent || body.RequiresPrivacyContext {
		return
	}
	var definitions map[ssair.NativeValue]*ssair.NativeInstruction
	for i := range fn.Blocks {
		block := &fn.Blocks[i]
		for j := range block.Instructions {
			op := &block.Instructions[j]
			raw := fn.Encoding(op)
			if !ir.PlainRawAccess(raw) {
				continue
			}
			if definitions == nil {
				definitions = rawAddressDefinitions(fn)
			}
			_, offset, _, err := ir.DecodeRawAccess(*raw)
			if err != nil {
				continue
			}
			base := op.Uses[0]
			sum := int64(offset)
			for {
				next, displacement, ok := rawAddressAdd(fn, definitions, base)
				if !ok || displacement < -sum || displacement > math.MaxInt32-sum {
					break
				}
				base = next
				sum += displacement
			}
			if base != op.Uses[0] {
				replacement := *raw
				replacement.Imm64 = uint64(sum)
				op.Replacement = &replacement
				op.Uses[0] = base
				fn.Changed = true
			}
		}
	}
}

func rawAddressDefinitions(
	fn *ssair.NativeFunction,
) map[ssair.NativeValue]*ssair.NativeInstruction {
	definitions := make(map[ssair.NativeValue]*ssair.NativeInstruction)
	for i := range fn.Blocks {
		for j := range fn.Blocks[i].Instructions {
			op := &fn.Blocks[i].Instructions[j]
			if len(op.Defs) == 1 && op.Effect == ssair.EffectNone {
				definitions[op.Defs[0]] = op
			}
		}
	}
	return definitions
}

func rawAddressAdd(
	fn *ssair.NativeFunction, definitions map[ssair.NativeValue]*ssair.NativeInstruction,
	address ssair.NativeValue,
) (base ssair.NativeValue, offset int64, ok bool) {
	op := definitions[address]
	if op == nil || len(op.Uses) != 2 {
		return 0, 0, false
	}
	sc, valid := scalarOperation(fn.Encoding(op))
	if !valid || sc.Op != ir.ScalarAdd || !sc.Kind.Integer() || sc.Kind.Bits() != 64 {
		return 0, 0, false
	}
	for i, value := range op.Uses {
		if constant := definitions[value]; constant != nil {
			if bits, found := literal(fn.Encoding(constant)); found {
				return op.Uses[1-i], int64(bits), true
			}
		}
	}
	return 0, 0, false
}
