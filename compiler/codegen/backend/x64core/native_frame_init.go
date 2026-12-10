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
	for slot := fn.ParamSlots; slot < fn.LocalSlots; slot++ {
		if needsInitialZero(needed, slot) {
			e.MovMem64RbpDispImm(-int32((slot+1)*8), 0)
		}
	}
	return needed
}

func needsInitialZero(needed []uint64, slot int) bool {
	return needed == nil || needed[slot/64]&(uint64(1)<<(slot%64)) != 0
}
