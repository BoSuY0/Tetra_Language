package x64core

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

func emitInitialLocals(
	e *x64.Emitter, fn ir.IRFunc, body *machine.NativeFunction, optimize bool,
) []uint64 {
	var needed []uint64
	if optimize && body.Body.LocalSlots == fn.LocalSlots && body.Body.ParamSlots == fn.ParamSlots {
		needed = machine.EntryZeroSlots(body)
	}
	for slot := fn.ParamSlots; slot < fn.LocalSlots; {
		if !needsInitialZero(needed, slot) {
			slot++
			continue
		}
		first := slot
		for slot < fn.LocalSlots && needsInitialZero(needed, slot) {
			slot++
		}
		// A bulk fill starts at the low address. It needs a probed
		// frame and cannot change the Windows unwind prologue.
		if slot-first >= 32 && e.ProbeStack && !e.Win64Frame {
			emitZeroLocalRun(e, first, slot)
			continue
		}
		for i := first; i < slot; i++ {
			e.MovMem64RbpDispImm(-int32((i+1)*8), 0)
		}
	}
	return needed
}

// Large frame arrays should not cost one machine instruction per word.
// Slots grow downwards: start at the last slot, stop before the first
// parameter or live gap. Preserve registers across ABI and restart paths.
func emitZeroLocalRun(e *x64.Emitter, first, end int) {
	e.PushRax()
	e.PushRcx()
	e.PushRdi()
	e.LeaRaxRbpDisp(-int32(end * 8))
	e.MovRdiRax()
	e.MovEcxImm32(uint32(end - first))
	e.XorEaxEax()
	e.RepStosq()
	e.PopRdi()
	e.PopRcx()
	e.PopRax()
}

func needsInitialZero(needed []uint64, slot int) bool {
	return needed == nil || needed[slot/64]&(uint64(1)<<(slot%64)) != 0
}
