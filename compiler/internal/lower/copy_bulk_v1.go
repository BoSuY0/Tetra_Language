package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

// emitCopyBulkProofLoopV1 keeps the existing bounds and lifetime evidence until
// target code generation. Other targets, budgeted functions and elements with
// retain or release effects continue through the original element path.
func (l *lowerer) emitCopyBulkProofLoopV1(
	srcPtr, srcLen, dstPtr, dstLen int,
	loadKind, storeKind ir.IRInstrKind,
	proofID string,
	pos frontend.Position,
) bool {
	shift, ok := ir.CopyBulkElementShiftV1(loadKind, storeKind)
	if !ok || l.target != "linux-x64" || l.budgetEnabled || proofID == "" {
		return false
	}
	op := ir.IRBulkCopyV1{
		SourcePointerLocal: srcPtr, SourceLengthLocal: srcLen,
		DestinationPointerLocal: dstPtr, DestinationLengthLocal: dstLen,
		IndexLocal: l.allocScratchSlots(1), ValueLocal: l.allocScratchSlots(1),
		StartLabel: l.newLabel(), EndLabel: l.newLabel(),
		ElementShift: shift, ProofID: proofID, Pos: pos,
	}
	for _, instr := range op.ProofLoopV1() {
		l.emit(instr)
	}
	return true
}
