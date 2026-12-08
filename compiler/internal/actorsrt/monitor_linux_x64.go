package actorsrt

import "tetra_language/compiler/internal/backend/x64"

// The scheduler validates the owner and the complete remote subject before
// using this private bridge. The monitor already owns one event credit.
func emitQueueMonitorDown(e *x64.Emitter) error {
	e.PushRbx()
	e.PushRdi() // owner slot
	e.PushRsi() // subject low word
	e.PushRdx() // subject high word
	e.PushRcx() // monitor ID
	e.PushR8()  // reason kind
	e.PushR9()  // reason code
	overflow := emitCheckedSystemEventPoolAlloc(e)
	e.MovRdiRdx()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(systemEventNextOff)
	e.MovMem32RdiDispEax(systemEventFlagsOff)
	e.MovMem64RdiDispRax(systemEventDedupKeyOff)
	e.MovMem32RdiDispImm32(systemEventKindOff, actorSystemKindDown)
	e.MovEaxFromRspDisp(32)
	e.MovMem64RdiDispRax(systemEventSubjectOff)
	e.MovEaxFromRspDisp(24)
	e.MovMem32RdiDispEax(systemEventSubjectOff + 4)
	emitShrEaxImm8(e, 16)
	emitAndEaxImm32(e, 0x07ff)
	e.MovMem64RdiDispRax(systemEventNodeIDOff)
	e.MovEaxFromRspDisp(24)
	emitAndEaxImm32(e, 0xffff)
	e.MovMem64RdiDispRax(systemEventNodeEpochOff)
	e.MovEaxFromRspDisp(16)
	e.MovMem64RdiDispRax(systemEventMonitorRefOff)
	e.MovEaxFromRspDisp(8)
	e.MovMem32RdiDispEax(systemEventReasonKindOff)
	e.CmpEaxImm32(actorExitReasonKindNodeDown)
	actorExit := e.JnzRel32()
	e.MovMem32RdiDispImm32(systemEventKindOff, actorSystemKindNodeDown)
	if err := x64.PatchRel32(e.Buf, actorExit, len(e.Buf)); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(0)
	e.MovMem32RdiDispEax(systemEventReasonCodeOff)
	e.MovEaxFromRspDisp(40)
	actorPtrFromEaxToRdi(e)
	emitEnqueueSystemEventForActorPtrInRdiNodeInRdx(e)
	e.AddRspImm32(48)
	e.PopRbx()
	e.XorEaxEax()
	e.Ret()
	if err := x64.PatchRel32(e.Buf, overflow, len(e.Buf)); err != nil {
		return err
	}
	e.AddRspImm32(48)
	e.PopRbx()
	e.MovEaxImm32(1)
	e.Ret()
	return nil
}
