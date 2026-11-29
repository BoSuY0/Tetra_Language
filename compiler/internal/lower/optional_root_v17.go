package lower

import (
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

// emitOptionalRootTokenPairsV17 moves every payload token into its slot
// token, in leaf order. Only the first pair names the transfer and the
// produce; optionalRootProduceAtV2 checks the later pairs as plain copies.
// The initial payload let and an arm replacement share this sequence, so a
// present-born enum root and its replacements carry the same proof.
func (l *lowerer) emitOptionalRootTokenPairsV17(
	pairs []optionalRootTokenPairV16, transfer, produce allocplan.ReleasePlanV1,
	pos frontend.Position,
) {
	for index, pair := range pairs {
		load := ir.IRInstr{Kind: ir.IRLoadLocal, Local: pair.fromToken, Pos: pos}
		store := ir.IRInstr{Kind: ir.IRStoreLocal, Local: pair.to.tokenLocal, Pos: pos}
		if index == 0 {
			load.ReleaseTransferPlan = releasePlanIRRef(transfer)
			load.ReleaseLeafPath, load.ReleaseLeafDescriptor = pair.fromPath, pair.fromDescriptor
			load.OwnerTokenLocal, load.HasOwnerToken = pair.fromToken, true
			store.ReleaseProducePlan = releasePlanIRRef(produce)
			store.ReleaseLeafPath, store.ReleaseLeafDescriptor = pair.to.path, pair.to.descriptorID
			store.OwnerTokenLocal, store.HasOwnerToken = pair.to.tokenLocal, true
		}
		l.emit(load)
		l.emit(store)
	}
}
