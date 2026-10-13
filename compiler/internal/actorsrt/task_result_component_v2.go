package actorsrt

import (
	"bytes"
	"fmt"
	"unsafe"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildTaskResultTransportComponentV2 builds an unselected native component.
// Its private arena and scheduler cells need a constructor-bound owner context.
// It is not an Actor runtime, an entry permit, or a source admission proof.
func BuildTaskResultTransportComponentV2() (*tobj.Object, error) {
	if unsafe.Sizeof(ActorSlotV1{}) != 512 ||
		unsafe.Sizeof(ActorTaskSlotRecordV1{}) != rowBytesV1 ||
		unsafe.Offsetof(ActorTaskSlotRecordV1{}.OwnedRegion) != rowOwnedControlV1 ||
		ActorSlotCompletionWordOffsetV1 != rowCompletionV1 ||
		ActorSlotMemoryDomainHandleOffsetV1 != rowMemoryDomainV2 ||
		ActorSlotAllocatorAuthorityOffsetV1 != rowMemoryAuthV2 {
		return nil, fmt.Errorf("task result v2: canonical main composite layout changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	e := &x64.Emitter{}
	var calls []callPatch
	b := newOwnerMemoryEmitterV1(e, &calls)
	object := &tobj.Object{
		Target: "linux-x64", Module: "__tetra_task_result_transport_component_v2",
		CompilerVersion:    "tetra-task-result-transport-component-v2",
		RequirementProfile: &profile, Data: make([]byte, ownerDataBytesV1),
	}
	offsets := map[string]int{}
	for _, fn := range []struct {
		name string
		emit func()
	}{
		{runtimeabi.TaskResultBeginV2Symbol, b.emitTaskResultBeginV2},
		{runtimeabi.TaskResultEntryV2Symbol, b.emitTaskResultEntryV2},
		{runtimeabi.TaskResultPublishV2Symbol, b.emitTaskResultPublishV2},
		{runtimeabi.TaskResultJoinV2Symbol, b.emitTaskResultJoinV2},
		{runtimeabi.TaskResultDropV2Symbol, b.emitTaskResultDropV2},
		{runtimeabi.TaskResultAbortV2Symbol, b.emitTaskResultAbortV2},
		{runtimeabi.TaskOwnedContextV2Symbol, b.emitTaskOwnedContextV2},
		{runtimeabi.TaskOwnedReleaseValueV2Symbol, b.emitTaskOwnedReleaseValueV2},
		{runtimeabi.TaskOwnedPublishSliceV2Symbol, b.emitTaskOwnedPublishSliceV2},
		{runtimeabi.TaskOwnedSpawnV2Symbol, b.emitTaskOwnedSpawnV2},
		{runtimeabi.TaskOwnedJoinV2Symbol, b.emitTaskOwnedJoinV2},
		{runtimeabi.TaskOwnedAcquireSliceV2Symbol, b.emitTaskOwnedAcquireSliceV2},
		{runtimeabi.TaskOwnedDropV2Symbol, b.emitTaskOwnedDropV2},
		{taskOwnedDigestSymbolV2, b.emitTaskOwnedDigestV2},
		{ownerActivateSymbolV1, b.emitActivate},
		{ownerTerminalSymbolV1, b.emitTerminal},
		{ownerConsumeSymbolV1, b.emitConsume},
		{ownerFatalSymbolV1, b.emitFatal},
		{ActorTaskArenaBindSymbolV1, b.emitArenaBind},
		{runtimeabi.TaskSpawnOwnerSizedV2Symbol, func() {
			b.emitSpawnWrapper(runtimeabi.TaskSpawnOwnerSizedV2Symbol, true, false, true)
		}},
	} {
		offsets[fn.name] = len(e.Buf)
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name: fn.name, Offset: uint32(len(e.Buf)), Section: tobj.SymbolSectionCodeV1,
		})
		fn.emit()
	}
	if err := b.resolve(); err != nil {
		return nil, err
	}
	for _, call := range calls {
		if at, ok := offsets[call.name]; ok {
			if err := x64.PatchRel32(e.Buf, call.at, at); err != nil {
				return nil, err
			}
		} else {
			object.Relocs = append(object.Relocs, tobj.Reloc{
				Kind: tobj.RelocCallRel32, At: uint32(call.at), Name: call.name,
			})
		}
	}
	object.Code = e.Buf
	object.Relocs = append(object.Relocs, b.relocations()...)
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

// ValidateTaskResultTransportComponentV2 checks all constructor bytes. It does
// not authenticate external context suppliers or select an executable lane.
func ValidateTaskResultTransportComponentV2(object *tobj.Object) error {
	if object == nil {
		return fmt.Errorf("task result v2: absent native component")
	}
	want, err := BuildTaskResultTransportComponentV2()
	if err != nil {
		return err
	}
	a, err := tobj.MarshalObject(object)
	if err != nil {
		return err
	}
	w, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(a, w) {
		return fmt.Errorf("task result v2: complete native constructor changed")
	}
	return nil
}
