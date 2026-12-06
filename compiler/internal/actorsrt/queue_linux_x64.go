package actorsrt

import (
	"sync"

	"tetra_language/compiler/internal/backend/x64"
)

const (
	actorPublishSlot    = "__tetra_actor_publish_slot"
	schedParkedDirtyOff = 416
	schedWorkChangedOff = 420
)

// Only emitter construction uses this map. The resulting binary publishes
// slot changes to its Tetra scheduler with the turn lock held.
var linuxActorQueueEmitters sync.Map // *x64.Emitter -> *[]callPatch

func emitLinuxActorPublishSlot(e *x64.Emitter) {
	value, found := linuxActorQueueEmitters.Load(e)
	if !found {
		return
	}
	patches := value.(*[]callPatch)
	e.Emit(0x9c) // pushfq
	e.PushRax()
	e.PushRcx()
	e.PushRdx()
	e.PushRsi()
	e.PushRdi()
	e.PushR8()
	e.PushR9()
	e.PushR10()
	e.PushR11()
	e.PushRbp()
	e.MovRbpRsp()
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // and rsp, -16
	e.MovRsiRdi()
	e.MovRdiR15()
	*patches = append(*patches, callPatch{at: e.CallRel32(), name: actorPublishSlot})
	e.Leave()
	e.PopR11()
	e.PopR10()
	e.PopR9()
	e.PopR8()
	e.PopRdi()
	e.PopRsi()
	e.PopRdx()
	e.PopRcx()
	e.PopRax()
	e.Emit(0x9d) // popfq
}

func emitLinuxActorNotifyCancellation(e *x64.Emitter) {
	if _, found := linuxActorQueueEmitters.Load(e); !found {
		return
	}
	e.PushRdi()
	e.MovRdiR15()
	e.MovMem32RdiDispImm32(schedParkedDirtyOff, 1)
	e.MovMem32RdiDispImm32(schedWorkChangedOff, 1)
	e.PopRdi()
}
