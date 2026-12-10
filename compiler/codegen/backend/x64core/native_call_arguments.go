package x64core

import "tetra_language/compiler/ir/ssair"

type callArgumentMove struct {
	value    ssair.NativeValue
	from, to byte
}

// A later operand can reside in an earlier argument register. Treat these
// moves as simultaneous. RAX has no allocated value and can break a cycle.
func (f *nativeFrame) moveCallArguments(
	args []ssair.NativeValue, kind scalarCallABIKind, first int,
) {
	const fromFrame = 16
	var moves [6]callArgumentMove
	pending := moves[:0]
	for i, arg := range args {
		from := f.gprHome(arg)
		to := scalarCallArgumentRegister(kind, first+i)
		if from == to {
			continue
		}
		if from == nativeRAX {
			from = fromFrame // Frame slot, constant, or XMM register.
		}
		pending = append(pending, callArgumentMove{value: arg, from: from, to: to})
	}
	for len(pending) != 0 {
		var needed uint16
		for _, m := range pending {
			needed |= uint16(1) << m.from
		}
		picked := -1
		for i, m := range pending {
			if needed&(1<<m.to) == 0 {
				picked = i
				break
			}
		}
		if picked < 0 {
			old := pending[0].to
			emitNativeMove(f.e, nativeRAX, old)
			for i := range pending {
				if pending[i].from == old {
					pending[i].from = nativeRAX
				}
			}
			continue
		}
		m := pending[picked]
		if m.from == fromFrame {
			f.read(m.value, m.to)
		} else {
			emitNativeMove(f.e, m.to, m.from)
		}
		pending[picked] = pending[len(pending)-1]
		pending = pending[:len(pending)-1]
	}
}
