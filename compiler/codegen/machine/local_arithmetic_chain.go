package machine

import (
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

type localUseRange struct{ first, last, definition int }

// Assign single-use arithmetic results to the destination local's register.
// A later use of the old value must keep its own register or spill slot.
func localArithmeticChain(
	body *NativeFunction, uses []localUseRange, aliases map[ssair.NativeValue]PhysReg,
	start, consumer, slot int, home PhysReg,
) int {
	// The original allocation already placed the last result here. Move the
	// start of the register's write to the first successful producer.
	earliest := consumer
	for consumer >= start {
		op := &body.Ops[consumer]
		if !localChainIntegerOp(op) {
			break
		}
		value := op.Uses[0]
		lifetime := uses[value]
		producer := lifetime.definition - 1
		if producer < start || producer >= consumer ||
			lifetime.first != consumer+1 || lifetime.last != consumer+1 ||
			!localChainIntegerOp(&body.Ops[producer]) {
			break
		}
		for i := producer + 1; i < consumer; i++ {
			// A load of the old local still needs the original register
			// value at this point, even when its own result has a new home.
			raw := body.Ops[i].Encoding
			switch raw.Kind {
			case ir.IRLoadLocal:
				if raw.Local == slot {
					return earliest
				}
			case ir.IRConstI32, ir.IRConstU32, ir.IRConstI64:
			default:
				return earliest
			}
		}
		aliases[value] = home
		earliest, consumer = producer, producer
	}
	return earliest
}

func localChainIntegerOp(op *NativeInstruction) bool {
	if op.Effect != ssair.EffectNone || len(op.Uses) != 2 || len(op.Defs) != 1 {
		return false
	}
	sc, ok := ir.LegacyIntegerOperation(op.Encoding.Kind)
	if op.Encoding.Kind == ir.IRScalar {
		var err error
		sc, err = ir.DecodeScalar(op.Encoding)
		ok = err == nil
	}
	if !ok || !sc.Kind.Integer() || sc.Kind.Bits() < 32 {
		return false
	}
	switch sc.Op {
	case ir.ScalarAdd, ir.ScalarSub, ir.ScalarMul,
		ir.ScalarAnd, ir.ScalarOr, ir.ScalarXor,
		ir.ScalarShl, ir.ScalarShr, ir.ScalarRotl, ir.ScalarRotr:
		return true
	default:
		return false
	}
}
