package actorsrt

import "tetra_language/compiler/internal/runtimeabi"

// This hook is confined to the unselected owner component. A forty-byte
// predecessor result and every ordinary Actor builder retain their old path.
func (b *ownerMemoryEmitterV1) taskOwnedTerminalV2() {
	predecessor, abort := b.fresh(), b.fresh()
	// Size/header bytes cannot identify a successor. Only sized spawn binds
	// the private full-generation marker before publication. An ordinary
	// large legacy result must still follow its predecessor terminal path.
	b.load(oRax, oRbx, ownerRecordGenerationOffV1)
	b.mem(true, []byte{0x3b}, oRax, oRbx, ownerRecordResultCarrierGenerationOffV2)
	b.jump(predecessor, ccNE)
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportCloseReqV2)
	closed := b.fresh()
	b.jump(closed, ccE)
	b.cmpImm(oR12, rowTaskResultLenV1, hdrBytesV2)
	b.jump(predecessor, 0x82)
	b.test(oR14) // scheduler cancellation intent
	b.jump(abort, ccNE)
	b.cmp32Imm(oRbx, ownerLegacyExitOffV1, 0)
	b.jump(abort, ccNE)
	b.ri(7, oRax, transportResultV2)
	b.jump(abort, ccNE)
	b.load(oRdx, oR12, rowTaskResultV1)
	b.test(oRdx)
	b.failIf(ccE, 0xdd)
	b.cmp32Imm(oRdx, hdrStateV2, runtimeabi.TaskResultTransportV2StatePublished)
	b.jump(abort, ccNE)
	b.jump(predecessor, 0) // existing success publication checks
	b.label(abort)
	b.mov(oRdi, oR13)
	b.load(oRsi, oRbx, ownerRecordGenerationOffV1)
	b.call(runtimeabi.TaskResultAbortV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, 0xde)
	b.label(closed)
	b.load(oRax, oR12, rowCompletionV1)
	b.ri(4, oRax, 7)
	b.ri(7, oRax, completionConsumedV2)
	b.failIf(ccNE, 0xdf)
	b.jump("task_close", 0)
	b.label(predecessor)
}
