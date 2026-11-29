package x64core

import "tetra_language/compiler/internal/ir"

// collectionLeaflessEnumV15 reports a guarded enum collection instruction whose
// element has the filled word and no owned leaf: put, take and read move only
// value words and the filled word, and the backing needs no element walk.
func collectionLeaflessEnumV15(instr ir.IRInstr) bool {
	enum := instr.CollectionEnumV7
	return enum != nil && len(enum.Leaves) == 0 && len(instr.CollectionLiveOffsets) == 0 &&
		len(instr.CollectionValueOffsets) == 0 && len(instr.CollectionTokenOffsets) == 0 &&
		len(instr.CollectionTokenLocals) == 0 && len(instr.CollectionIslandLeavesV12) == 0 &&
		instr.CollectionOptionalV4 == nil && instr.CollectionNestedV7 == nil &&
		enum.Stride == instr.CollectionStride && enum.FilledOffset == enum.ValueBytes &&
		enum.Stride == enum.ValueBytes+8
}
