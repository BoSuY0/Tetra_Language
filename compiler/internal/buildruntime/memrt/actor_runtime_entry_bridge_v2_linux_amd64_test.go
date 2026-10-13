//go:build linux && amd64

package memrt

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This probe has no WorkerLocal or attached FS. It creates a real Memory
// process pair, binds the Runtime owner arena, opens handle 1, and then calls
// the closed bridge against a retained-frame-shaped test fixture. The frame
// and RuntimeGlobal are not an authenticated selected entry stub.
func TestLinuxX64ActorRuntimeEntryBridgeV2BeforeWorkerAttach(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	actor, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	bridge, err := trustedunits.BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	main := actorRuntimeEntryBridgeMainV2(t)
	path := linkMemoryRuntimeObjectsForTest(
		t, "actor-runtime-entry-bridge", main, full, maintenance, stage, actor, bridge,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func actorRuntimeEntryBridgeMainV2(t *testing.T) *tobj.Object {
	t.Helper()
	const frameBytes = int32(704)
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitMaintenanceTestPrologue(e)
	e.Emit(0x49, 0x89, 0xe6) // mov r14,rsp: restore the test frame later
	e.SubRspImm32(frameBytes + 64)
	e.Emit(0x48, 0x83, 0xe4, 0xc0) // and rsp,-64: exact entry-frame alignment
	e.XorEaxEax()
	e.LeaRdiRspDisp(0)
	e.MovEcxImm32(uint32(frameBytes / 8))
	e.Emit(0xfc, 0xf3, 0x48, 0xab) // cld; rep stosq
	e.Emit(0x45, 0x31, 0xff)       // xor r15d,r15d: no WorkerLocal
	e.LeaRdiRspDisp(0)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	for _, offset := range []int32{0, 8} {
		e.MovRaxFromRspDisp(offset)
		e.TestRaxRax()
		valid := e.JnzRel32()
		emitLifecycleFailureForTest(e, 2, &done)
		patchMemoryRuntimeJump(e, valid, len(e.Buf))
	}
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
	)
	if !ok {
		t.Fatal("Runtime owner shape absent")
	}
	actorShape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1,
	)
	if !ok {
		t.Fatal("Actor/Task owner shape absent")
	}
	emitLifecycleMmapForTest(e, shape.ArenaBytes)
	emitLifecycleMmapCheckForTest(e, 3, &done)
	emitTestMovRegReg(e, testRegR12, testRegRax)
	for ordinal := uint32(0); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		emitTestMovRegReg(e, testRegRdi, testRegR12)
		e.MovMem32RdiDispImm32(
			int32(ordinal*runtimeabi.RuntimeDomainOwnerSlotBytesV1+4),
			int32(ordinal),
		)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	var integrated [32]byte
	for _, row := range profile.Rows {
		if row.Kind == tobj.ObjectContractActorRuntimeIntegratedV1 {
			integrated = row.Digest
		}
	}
	if integrated == ([32]byte{}) {
		t.Fatal("missing kind-32 identity")
	}
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	e.MovMem32RdiDispImm32(0, 1) // row 0 INITIALIZING
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(8)
	emitMemoryRuntimeDigestAtRdi(e, integrated, 32)
	e.SubRspImm32(128) // descriptor must not overwrite the retained frame
	emitActorBindDescriptorForTest(e, shape, testRegR12, 1)
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	e.AddRspImm32(128)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &done)
	// Open the independent Kernel Runtime handle 1 through real Memory.
	e.SubRspImm32(16)
	e.MovRaxImm64(runtimeabi.MemoryRuntimeKernelBudgetBytesV2)
	e.MovMem64RspDispRax(0)
	e.LeaRdiRspDisp(624) // frame[608]: zeroed out16
	e.MovRaxRdi()
	e.MovMem64RspDispRax(8)
	e.MovRaxFromRspDisp(16)
	e.MovRdiRax()
	e.MovRsiFromRspDisp(24)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainExternalV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovR8dImm32(1)
	e.MovR9dImm32(1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	e.AddRspImm32(16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 5, &done)
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	for _, field := range []struct{ from, to int32 }{{608, 16}, {616, 24}} {
		e.MovRaxFromRspDisp(field.from)
		e.TestRaxRax()
		valid := e.JnzRel32()
		emitLifecycleFailureForTest(e, 6, &done)
		patchMemoryRuntimeJump(e, valid, len(e.Buf))
		e.MovMem64RdiDispRax(field.to)
	}
	e.MovEaxImm32(1)
	e.MovEcxImm32(2)
	e.Emit(0xf0, 0x0f, 0xb1, 0x0f) // row 0 INITIALIZING -> ACTIVE
	rowPublished := e.JzRel32()
	emitLifecycleFailureForTest(e, 7, &done)
	patchMemoryRuntimeJump(e, rowPublished, len(e.Buf))
	// Retain the exact pair, Runtime mapping and 64-aligned RuntimeGlobal in
	// the same offsets used by the closed combined entry frame.
	e.LeaRdiRspDisp(256)
	e.MovRaxRdi()
	e.MovMem64RspDispRax(568)
	e.MovRaxImm64(0x0e)
	e.MovMem64RdiDispRax(144)
	emitTestMovRegReg(e, testRegRax, testRegR12)
	e.MovMem64RspDispRax(600)
	// A nonzero WorkerLocal must reject before it claims the bridge record.
	e.MovR15Rax()
	e.LeaRdiRspDisp(0)
	emitRuntimeCallForTest(e, &relocs, trustedunits.ActorRuntimeEntryBridgeSymbolV2)
	e.CmpEaxImm32(1)
	attachedRejected := e.JzRel32()
	emitLifecycleFailureForTest(e, 8, &done)
	patchMemoryRuntimeJump(e, attachedRejected, len(e.Buf))
	e.Emit(0x45, 0x31, 0xff) // no WorkerLocal at the real bridge call
	e.LeaRdiRspDisp(0)
	emitRuntimeCallForTest(e, &relocs, trustedunits.ActorRuntimeEntryBridgeSymbolV2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 9, &done)
	e.LeaRaxRipDisp()
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4),
		Name: trustedunits.ActorRuntimeEntrySourceSymbolV2,
	})
	e.MovRdiRax()
	e.Emit(0x48, 0x89, 0xfb) // mov rbx,rdi: source record across comparisons
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 2}, {16, 3_670_016}, {24, 1}, {40, 1}, {64, runtimeabi.MemoryProcessRootDomainHandleV2},
	} {
		actorRuntimeEntryExpectWordV2(e, field.offset, field.value, 10, &done)
	}
	for word := 0; word < 4; word++ {
		actorRuntimeEntryExpectWordV2(e, int32(80+word*8),
			binary.LittleEndian.Uint64(actorShape.LayoutDigest[word*8:word*8+8]), 11, &done)
	}
	for _, offset := range []int32{8, 48, 56, 72} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		valid := e.JnzRel32()
		emitLifecycleFailureForTest(e, 12, &done)
		patchMemoryRuntimeJump(e, valid, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(8)
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // Actor base is page aligned
	actorAligned := e.JzRel32()
	emitLifecycleFailureForTest(e, 16, &done)
	patchMemoryRuntimeJump(e, actorAligned, len(e.Buf))
	for _, field := range []struct{ source, row int32 }{{48, 16}, {56, 24}} {
		e.MovRaxFromRdiDisp(field.source)
		emitTestMovRegReg(e, testRegRdi, testRegR12)
		e.AddRdiImm32(128)
		e.MovRdxFromRdiDisp(field.row)
		e.CmpRaxRdx()
		bound := e.JzRel32()
		emitLifecycleFailureForTest(e, 17, &done)
		patchMemoryRuntimeJump(e, bound, len(e.Buf))
		e.Emit(0x48, 0x89, 0xdf) // mov rdi,rbx
	}
	e.MovRaxFromRdiDisp(72)
	e.MovRdxFromRspDisp(8)
	e.CmpRaxRdx()
	processBound := e.JzRel32()
	emitLifecycleFailureForTest(e, 18, &done)
	patchMemoryRuntimeJump(e, processBound, len(e.Buf))
	e.MovRaxFromRdiDisp(32)
	emitTestMovRegReg(e, testRegRdx, testRegR12)
	e.CmpRaxRdx()
	runtimeBound := e.JzRel32()
	emitLifecycleFailureForTest(e, 13, &done)
	patchMemoryRuntimeJump(e, runtimeBound, len(e.Buf))
	e.LeaRdiRspDisp(256)
	e.MovRaxFromRdiDisp(144)
	e.CmpRaxImm32(0x0f)
	maskPublished := e.JzRel32()
	emitLifecycleFailureForTest(e, 14, &done)
	patchMemoryRuntimeJump(e, maskPublished, len(e.Buf))
	e.LeaRdiRspDisp(0)
	emitRuntimeCallForTest(e, &relocs, trustedunits.ActorRuntimeEntryBridgeSymbolV2)
	e.CmpEaxImm32(1)
	replayRejected := e.JzRel32()
	emitLifecycleFailureForTest(e, 15, &done)
	patchMemoryRuntimeJump(e, replayRejected, len(e.Buf))
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range done {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.Emit(0x4c, 0x89, 0xf4) // mov rsp,r14
	e.AddRspImm32(112)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()
	main := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	main.RequirementProfile = &profile
	return main
}

func actorRuntimeEntryExpectWordV2(
	e *x64.Emitter, offset int32, want uint64, code uint32, done *[]int,
) {
	e.MovRaxFromRdiDisp(offset)
	e.MovRdxImm64(want)
	e.CmpRaxRdx()
	valid := e.JzRel32()
	emitLifecycleFailureForTest(e, code, done)
	patchMemoryRuntimeJump(e, valid, len(e.Buf))
}
