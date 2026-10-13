package actorsrt

import (
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Task-only owner emitter port. This is an unselected native component.
// The current Actor runtime builders do not select this component.
// No Task worker admission follows from its fixture tests.

// These fields are private to the unselected legacy scheduler adapter. They
// do not add fields to ActorSlotV1 or reinterpret its canonical 512 bytes.
const (
	ownerRecordRowOffV1                     = 424
	ownerRecordDomainOffV1                  = 432
	ownerRecordAuthorityOffV1               = 440
	ownerRecordGenerationOffV1              = 448
	ownerRecordKindOffV1                    = 456
	ownerRecordPhaseOffV1                   = 460
	ownerRecordScopeIdxOffV1                = 464
	ownerRecordScopeGenOffV1                = 468
	ownerRecordLeaseOffV1                   = 472
	ownerRecordChildrenOffV1                = 480
	ownerRecordResultCarrierGenerationOffV2 = 496
)

// Owner-memory symbols. They exist only in the memory-mode runtime object.
const (
	ActorTaskArenaBindSymbolV1   = "__tetra_actor_task_arena_bind_v1"
	ActorShadowArenaBindSymbolV1 = "__tetra_actor_shadow_arena_bind_v1"
	ownerShadowPublishSymbolV1   = "__tetra_actor_shadow_publish_v1"
	ownerShadowBeginSymbolV1     = "__tetra_actor_shadow_begin_v1"
	ownerShadowCloseSymbolV1     = "__tetra_actor_shadow_close_v1"
	ownerSpawnSlotSymbolV1       = "__tetra_actor_spawn_slot_v1"
	ownerTaskSpawnSymbolV1       = "__tetra_task_spawn_owner_v1"
	ownerActivateSymbolV1        = "__tetra_actor_owner_activate_v1"
	ownerRunSymbolV1             = "__tetra_actor_owner_run_v1"
	ownerTerminalSymbolV1        = "__tetra_actor_owner_terminal_v1"
	ownerConsumeSymbolV1         = "__tetra_task_owner_consume_v1"
	ownerSweepSymbolV1           = "__tetra_actor_owner_sweep_v1"
	ownerGroupDropSymbolV1       = "__tetra_task_group_drop_v1"
	ownerShutdownSymbolV1        = "__tetra_actor_owner_shutdown_v1"
	ownerFatalSymbolV1           = "__tetra_actor_owner_fatal_v1"
	// OwnerMemoryDomainReclaimSymbolV1 is the memrt reclaim provider.
	OwnerMemoryDomainReclaimSymbolV1 = "__tetra_memrt_domain_reclaim_v1"
	// OwnerMemoryFatalMarkerV1 prefixes the stderr line of an owner fatal.
	OwnerMemoryFatalMarkerV1 = "actor_task_owner_fatal:"
)

// Consumption modes are the claimed completion result states.
const (
	ownerConsumeJoinV1 = 3 // TASK_RESULT_JOIN_CLAIMED
	ownerConsumeDropV1 = 6 // TASK_RESULT_DROP_CLAIMED
)

// ACTOR_TASK composite row offsets (actor_task_composite_layout_v1.md).
const (
	rowGenerationV1     = 0
	rowLifecycleV1      = 8
	rowTypedStateV1     = 40
	rowSlotFlagsV1      = 280
	rowCompletionV1     = 360
	rowOwnedControlV1   = 640
	rowOwnedGenV1       = 648
	rowOwnedRefV1       = 656
	rowTaskPayloadLenV1 = 672
	rowTaskResultLenV1  = 680
	rowActorStateLenV1  = 688
	rowActorAllocV1     = 696
	rowTaskPayloadV1    = 688
	rowTaskResultV1     = 728
	rowBytesV1          = 896
	rowCountV1          = 4096
	ownerResultBytesV1  = 40 // exit code, typed slot count, eight typed slots
	// ownerResultLocalV2 keeps the activation's result envelope size above
	// the 40-byte allocate out40 at [rsp]; ownerResultEnvelopeMaxV2 bounds it.
	ownerResultLocalV2       = 40
	ownerResultEnvelopeMaxV2 = runtimeabi.TaskResultTransportV2HeaderBytes +
		runtimeabi.TaskResultTransportV2MaxEntries*runtimeabi.TaskResultTransportV2EntryBytes +
		runtimeabi.TaskResultTransportV2MaxBytes
	ownerStateBytesV1 = 32
)

// Lifecycle low words: state | queued 0x10 | cancel 0x40 | terminal 0x80 |
// cleanup 0x100 | worker<<9. The Linux scheduler is worker 1.
const (
	lcFreeV1              = 0x000
	lcInitV1              = 0x001
	lcReadyV1             = 0x002
	lcScheduledV1         = 0x013
	lcScheduledIntentsV1  = 0x0d3
	lcRunningV1           = 0x204
	lcRunningCancelV1     = 0x244
	lcRunningIntentsV1    = 0x2c4
	lcCleanupScheduledV1  = 0x0d6
	lcCleanupRunningV1    = 0x3c7
	lcClosedV1            = 0x008
	lcFinalizeReleaseV1   = 0x20c // | intents
	lcFinalizeReadyV1     = 0x00b // | intents
	lcFinalizingV1        = 0x20a // | intents
	ownerWorkerHandleV1   = 1
	ownerCloseRetriesV1   = 8
	ownerLegacyGenOffV1   = actorGenerationOff
	ownerLegacyExitOffV1  = actorExitCodeOff
	ownerLegacyCountOffV1 = actorTaskCountOff
	ownerLegacySlotsOffV1 = actorTaskSlot0Off
)

const (
	oRax = 0
	oRcx = 1
	oRdx = 2
	oRbx = 3
	oRsp = 4
	oRbp = 5
	oRsi = 6
	oRdi = 7
	oR8  = 8
	oR9  = 9
	oR12 = 12
	oR13 = 13
	oR14 = 14
	oR15 = 15
)

const (
	ccE  = 0x84
	ccNE = 0x85
	ccAE = 0x83
)

type ownerLabelPatchV1 struct {
	at    int
	label string
}

type ownerDataPatchV1 struct {
	at     int
	addend uint32
}

// ownerMemoryEmitterV1 emits the owner-memory functions into the shared
// actorsrt code buffer. Calls go through the runtime's callPatches, so local
// targets are patched and Memory provider symbols become relocations.
type ownerMemoryEmitterV1 struct {
	e       *x64.Emitter
	calls   *[]callPatch
	data    []ownerDataPatchV1
	labels  map[string]int
	patches []ownerLabelPatchV1
	prefix  string
	serial  int
}

func newOwnerMemoryEmitterV1(e *x64.Emitter, calls *[]callPatch) *ownerMemoryEmitterV1 {
	return &ownerMemoryEmitterV1{e: e, calls: calls, labels: map[string]int{}}
}

func (b *ownerMemoryEmitterV1) fn(name string) { b.prefix = name + "." }

func (b *ownerMemoryEmitterV1) label(name string) { b.labels[b.prefix+name] = len(b.e.Buf) }

func (b *ownerMemoryEmitterV1) fresh() string {
	b.serial++
	return fmt.Sprintf("~%d", b.serial)
}

func (b *ownerMemoryEmitterV1) jump(name string, cc byte) {
	if cc == 0 {
		b.e.Emit(0xe9, 0, 0, 0, 0)
	} else {
		b.e.Emit(0x0f, cc, 0, 0, 0, 0)
	}
	b.patches = append(b.patches, ownerLabelPatchV1{len(b.e.Buf) - 4, b.prefix + name})
}

func (b *ownerMemoryEmitterV1) resolve() error {
	for _, patch := range b.patches {
		target, ok := b.labels[patch.label]
		if !ok {
			return fmt.Errorf("owner memory label %q is undefined", patch.label)
		}
		if err := x64.PatchRel32(b.e.Buf, patch.at, target); err != nil {
			return err
		}
	}
	b.patches = nil
	return nil
}

func (b *ownerMemoryEmitterV1) u32(v uint32) {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	b.e.Emit(buf[:]...)
}

func (b *ownerMemoryEmitterV1) rex(wide bool, reg, base int, always bool) {
	v := byte(0x40)
	if wide {
		v |= 8
	}
	if reg&8 != 0 {
		v |= 4
	}
	if base&8 != 0 {
		v |= 1
	}
	if v != 0x40 || always {
		b.e.Emit(v)
	}
}

func (b *ownerMemoryEmitterV1) mem(wide bool, opcode []byte, reg, base int, disp int32) {
	b.rex(wide, reg, base, false)
	b.e.Emit(opcode...)
	b.e.Emit(byte(0x80 | (reg&7)<<3 | base&7))
	if base&7 == oRsp {
		b.e.Emit(0x24)
	}
	b.u32(uint32(disp))
}

func (b *ownerMemoryEmitterV1) load(dst, base int, disp int32) {
	b.mem(true, []byte{0x8b}, dst, base, disp)
}

func (b *ownerMemoryEmitterV1) load32(dst, base int, disp int32) {
	b.mem(false, []byte{0x8b}, dst, base, disp)
}

func (b *ownerMemoryEmitterV1) store(base int, disp int32, src int) {
	b.mem(true, []byte{0x89}, src, base, disp)
}

func (b *ownerMemoryEmitterV1) store32(base int, disp int32, src int) {
	b.mem(false, []byte{0x89}, src, base, disp)
}

func (b *ownerMemoryEmitterV1) storeImm(base int, disp int32, value int32) {
	b.mem(true, []byte{0xc7}, 0, base, disp)
	b.u32(uint32(value))
}

func (b *ownerMemoryEmitterV1) store32Imm(base int, disp int32, value uint32) {
	b.mem(false, []byte{0xc7}, 0, base, disp)
	b.u32(value)
}

func (b *ownerMemoryEmitterV1) cmp32Imm(base int, disp int32, value uint32) {
	b.mem(false, []byte{0x81}, 7, base, disp)
	b.u32(value)
}

func (b *ownerMemoryEmitterV1) cmpImm(base int, disp int32, value int32) {
	b.mem(true, []byte{0x81}, 7, base, disp)
	b.u32(uint32(value))
}

func (b *ownerMemoryEmitterV1) lea(dst, base int, disp int32) {
	b.mem(true, []byte{0x8d}, dst, base, disp)
}

func (b *ownerMemoryEmitterV1) rr(op byte, dst, src int) {
	b.rex(true, src, dst, false)
	b.e.Emit(op, byte(0xc0|(src&7)<<3|dst&7))
}

func (b *ownerMemoryEmitterV1) mov(dst, src int) { b.rr(0x89, dst, src) }

func (b *ownerMemoryEmitterV1) test(reg int) { b.rr(0x85, reg, reg) }

func (b *ownerMemoryEmitterV1) ri(ext, reg int, value int32) {
	b.rex(true, 0, reg, false)
	b.e.Emit(0x81, byte(0xc0|ext<<3|reg&7))
	b.u32(uint32(value))
}

func (b *ownerMemoryEmitterV1) shift(ext, reg int, count byte) {
	b.rex(true, 0, reg, false)
	b.e.Emit(0xc1, byte(0xc0|ext<<3|reg&7), count)
}

func (b *ownerMemoryEmitterV1) imm64(reg int, value uint64) {
	b.rex(true, 0, reg, false)
	b.e.Emit(byte(0xb8 + reg&7))
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], value)
	b.e.Emit(buf[:]...)
}

func (b *ownerMemoryEmitterV1) imm32(reg int, value uint32) {
	b.rex(false, 0, reg, false)
	b.e.Emit(byte(0xb8 + reg&7))
	b.u32(value)
}

func (b *ownerMemoryEmitterV1) cas(base int, disp int32, src int) {
	b.e.Emit(0xf0)
	b.mem(true, []byte{0x0f, 0xb1}, src, base, disp)
}

func (b *ownerMemoryEmitterV1) call(name string) {
	at := b.e.CallRel32()
	*b.calls = append(*b.calls, callPatch{at: at, name: name})
}

func (b *ownerMemoryEmitterV1) leaData(dst int, addend uint32) {
	b.rex(true, dst, 0, false)
	b.e.Emit(0x8d, byte(0x05|(dst&7)<<3))
	b.u32(0)
	b.data = append(b.data, ownerDataPatchV1{len(b.e.Buf) - 4, addend})
}

func (b *ownerMemoryEmitterV1) failIf(cc byte, site uint32) {
	skip := b.fresh()
	b.jump(skip, cc^1)
	b.imm32(oRdi, site)
	b.call(ownerFatalSymbolV1)
	b.label(skip)
}

func (b *ownerMemoryEmitterV1) prologue() {
	b.e.Emit(0x55)       // push rbp
	b.mov(oRbp, oRsp)    // mov rbp,rsp
	b.e.Emit(0x53)       // push rbx
	b.e.Emit(0x41, 0x54) // push r12
	b.e.Emit(0x41, 0x55) // push r13
	b.e.Emit(0x41, 0x56) // push r14
	b.ri(4, oRsp, -16)   // and rsp,-16: callers need not align
	b.ri(5, oRsp, 48)    // sub rsp,48
	b.e.Emit(0xfc)       // cld
}

func (b *ownerMemoryEmitterV1) epilogue() {
	b.lea(oRsp, oRbp, -32)
	b.e.Emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
}

func (b *ownerMemoryEmitterV1) recordFromIndex(dst, index int) {
	b.mov(dst, index)
	b.shift(4, dst, actorSizeShift)
	b.sched(oRax)
	b.load(oRax, oRax, schedActorsPtrOffV1)
	b.rr(0x01, dst, oRax)
}

func (b *ownerMemoryEmitterV1) lifecycle(from, to int32, next bool, site uint32) {
	b.load(oRax, oR12, rowLifecycleV1)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 0xffff)
	b.ri(7, oRdx, from)
	b.failIf(ccNE, site)
	b.mov(oRcx, oRax)
	b.shift(5, oRcx, 16)
	if next {
		b.ri(0, oRcx, 1)
	}
	b.shift(4, oRcx, 16)
	b.ri(1, oRcx, to)
	b.cas(oR12, rowLifecycleV1, oRcx)
	b.failIf(ccNE, site)
}

func (b *ownerMemoryEmitterV1) axis(disp int32, mask, from, to int32, site uint32) {
	b.load(oRax, oR12, disp)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, mask)
	b.ri(7, oRdx, from)
	b.failIf(ccNE, site)
	b.mov(oRcx, oRax)
	b.ri(4, oRcx, ^mask)
	b.ri(1, oRcx, to)
	b.cas(oR12, disp, oRcx)
	b.failIf(ccNE, site)
}

func (b *ownerMemoryEmitterV1) union(from, to int32, site uint32) {
	b.axis(rowOwnedControlV1, 0xff, from, to, site)
}

func (b *ownerMemoryEmitterV1) completion(from, to int32, site uint32) {
	b.axis(rowCompletionV1, 7, from, to, site)
}

func (b *ownerMemoryEmitterV1) zero(base int, from, to int32) {
	b.rr(0x31, oRax, oRax)
	for offset := from; offset < to; offset += 8 {
		b.store(base, offset, oRax)
	}
}

func (b *ownerMemoryEmitterV1) drop(record int32, site uint32) {
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		b.load(oRdi, oR12, record)
		b.load(oRsi, oR12, record+8)
		b.load(oRdx, oR12, record+24)
		b.load(oRcx, oR12, record+32)
		b.call(symbol)
		b.test(oRax)
		b.failIf(ccNE, site)
	}
}

func (b *ownerMemoryEmitterV1) allocate(bytes uint32, record int32, site uint32) {
	b.imm32(oRdi, bytes)
	b.allocateRdi(record, site)
}

func (b *ownerMemoryEmitterV1) allocateRdi(record int32, site uint32) {
	b.imm32(oRsi, 16)
	b.load(oRdx, oRbx, ownerRecordDomainOffV1)
	b.load(oRcx, oRbx, ownerRecordAuthorityOffV1)
	b.mov(oR8, oRsp)
	b.call(runtimeabi.MemoryRuntimeAllocateV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, site)
	for offset := int32(0); offset < 40; offset += 8 {
		b.load(oRax, oRsp, offset)
		b.store(oR12, record+offset, oRax)
	}
}

func (b *ownerMemoryEmitterV1) reclaim(keepPayloads bool, site uint32) {
	b.load(oRdi, oRbx, ownerRecordDomainOffV1)
	b.load(oRsi, oRbx, ownerRecordAuthorityOffV1)
	if keepPayloads {
		b.load(oRdx, oR12, rowTaskPayloadV1)
		b.load(oRcx, oR12, rowTaskResultV1)
	} else {
		b.rr(0x31, oRdx, oRdx)
		b.rr(0x31, oRcx, oRcx)
	}
	b.call(OwnerMemoryDomainReclaimSymbolV1)
	b.test(oRax)
	b.failIf(ccNE, site)
}

func (b *ownerMemoryEmitterV1) closeDomain(
	ownerKind runtimeabi.MemoryDomainOwnerKindV2,
	site uint32,
) {
	closed, retry := b.fresh(), b.fresh()
	b.load(oRdi, oRbx, ownerRecordDomainOffV1)
	b.load(oRsi, oRbx, ownerRecordAuthorityOffV1)
	b.imm32(oRdx, uint32(ownerKind))
	b.lea(oRcx, oR13, 1)
	b.load(oR8, oRbx, ownerRecordGenerationOffV1)
	b.call(runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
	b.test(oRax)
	b.jump(closed, ccE)
	if ownerKind == runtimeabi.MemoryDomainOwnerTaskV2 {
		b.e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusBusy))
		b.jump(retry, ccE)
		b.e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty))
		b.jump(retry, ccE)
	}
	// STALE_HANDLE and every unlisted status remain fatal with the owner
	// retained. This component does not implement Actor retry scheduling.
	b.imm32(oRdi, site)
	b.call(ownerFatalSymbolV1)
	if ownerKind == runtimeabi.MemoryDomainOwnerTaskV2 {
		b.label(retry)
		b.store(oRsp, 0, oRax)
		b.store(oRsp, 8, oRdx)
		b.union(14, 13, site+1)
		// Return to the retained scope owner without a reclaim, pair clear,
		// slot release or child-reference decrement. Its retry keeps the exact
		// same generation and owner digest (actor_runtime_v1.md:479-482).
		b.load(oRdx, oRsp, 32)
		b.lea(oRax, oR13, 1)
		b.rr(0x31, oRcx, oRcx)
		b.cas(oRdx, ownerRecordLeaseOffV1, oRcx)
		b.failIf(ccNE, 0x95)
		b.load(oRax, oRsp, 0)
		b.load(oRdx, oRsp, 8)
		b.epilogue()
	}
	b.label(closed)
	// Only raw OK permits clearing authority, then domain, then the union.
	b.storeImm(oR12, rowMemoryAuthorityV1, 0)
	b.storeImm(oR12, rowMemoryDomainV1, 0)
	b.zero(oR12, rowOwnedGenV1, rowBytesV1)
	b.union(14, 0, site+3)
}

func (b *ownerMemoryEmitterV1) clearRecord() {
	b.zero(oRbx, ownerRecordRowOffV1, ownerRecordLeaseOffV1)
	b.storeImm(oRbx, ownerRecordResultCarrierGenerationOffV2, 0)
}

func (b *ownerMemoryEmitterV1) emitArenaBind() {
	b.fn(ActorTaskArenaBindSymbolV1)
	b.leaData(oRax, 0)
	b.cmpImm(oRax, 0, 0)
	b.jump("bound", ccNE)
	b.test(oRdi)
	b.jump("bound", ccE)
	b.store(oRax, 0, oRdi)
	b.store(oRax, 8, oRsi)
	// Initialize each incarnation once at arena publication, before any slot
	// can be activated. Terminal scans never repair or substitute generations.
	b.imm32(oRcx, rowCountV1)
	b.label("initialize")
	for _, field := range []struct {
		off   int32
		value int32
	}{
		{0, 1}, {8, 1 << 16}, {96, 1 << 4}, {360, 1 << 8}, {512, 1},
	} {
		b.storeImm(oRdi, field.off, field.value)
	}
	b.ri(0, oRdi, rowBytesV1)
	b.ri(5, oRcx, 1)
	b.jump("initialize", ccNE)
	b.rr(0x31, oRax, oRax)
	b.e.Ret()
	b.label("bound")
	b.imm32(oRax, uint32(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
	b.e.Ret()
}

func (b *ownerMemoryEmitterV1) emitSpawnWrapper(name string, task, typed, sized bool) {
	b.fn(name)
	b.e.Emit(0x55) // push rbp
	b.mov(oRbp, oRsp)
	b.ri(4, oRsp, -16)
	if typed {
		b.e.Emit(0x56, 0x52) // push rsi; push rdx
	}
	if sized {
		b.e.Emit(0x56, 0x56) // push rsi; push rsi
	}
	b.call(ownerSpawnSlotSymbolV1)
	b.e.CmpEaxImm32(-1)
	b.jump("out", ccE)
	b.e.Emit(0x50, 0x52) // push rax; push rdx
	b.mov(oRsi, oRax)
	b.shift(5, oRsi, 16)
	b.recordFromIndex(oRdi, oRsi)
	b.imm32(oRdx, 0)
	if task {
		b.imm32(oRdx, 1)
	}
	b.sched(oRcx)
	b.load32(oRcx, oRcx, schedCurrentIdxOff)
	if sized {
		b.e.Emit(0x44, 0x8b, 0x44, 0x24, 0x10) // mov r8d,[rsp+16]
	} else {
		b.e.Emit(0x45, 0x31, 0xc0) // xor r8d,r8d
	}
	b.call(ownerActivateSymbolV1)
	if task && sized {
		// Bind the successor carrier before shadow/ticket publication makes
		// this Task eligible to run. Legacy spawn never writes this marker.
		b.load(oRsi, oRsp, 8)
		b.shift(5, oRsi, 16)
		b.recordFromIndex(oRdi, oRsi)
		b.load(oRax, oRdi, ownerRecordGenerationOffV1)
		b.store(oRdi, ownerRecordResultCarrierGenerationOffV2, oRax)
	}
	if typed {
		b.load(oRsi, oRsp, 8)
		b.shift(5, oRsi, 16)
		b.recordFromIndex(oRdi, oRsi)
		b.load(oRsi, oRsp, 24)
		b.load(oRdx, oRsp, 16)
		b.call(typedBindSymbolV1)
	}
	b.load(oRsi, oRsp, 8)
	b.shift(5, oRsi, 16)
	b.recordFromIndex(oRdi, oRsi)
	b.call(ownerShadowPublishSymbolV1)
	b.load(oRsi, oRsp, 8)
	b.shift(5, oRsi, 16)
	b.recordFromIndex(oRdi, oRsi)
	b.call(ticketPublishSymbolV1)
	b.e.Emit(0x5a, 0x58) // pop rdx; pop rax
	b.label("out")
	b.mov(oRsp, oRbp)
	b.e.Emit(0x5d) // pop rbp
	b.e.Ret()
}

func (b *ownerMemoryEmitterV1) emitActivate() {
	b.fn(ownerActivateSymbolV1)
	b.prologue()
	b.mov(oRax, oR8)
	b.test(oRax)
	b.jump("sized", ccNE)
	b.imm32(oRax, ownerResultBytesV1)
	b.jump("envelope", 0)
	b.label("sized")
	b.ri(7, oRax, runtimeabi.TaskResultTransportV2HeaderBytes)
	b.failIf(0x82, 0x07) // jb
	b.ri(7, oRax, int32(ownerResultEnvelopeMaxV2))
	b.failIf(0x87, 0x07) // ja
	b.label("envelope")
	b.store(oRsp, ownerResultLocalV2, oRax)
	b.mov(oRbx, oRdi)
	b.e.Emit(0x41, 0x89, 0xf5) // mov r13d,esi
	b.e.Emit(0x41, 0x89, 0xd6) // mov r14d,edx
	b.store32(oRbx, ownerRecordScopeIdxOffV1, oRcx)
	b.e.Emit(0x89, 0xc9) // mov ecx,ecx
	b.recordFromIndex(oRdx, oRcx)
	b.load32(oRax, oRdx, ownerLegacyGenOffV1)
	b.store32(oRbx, ownerRecordScopeGenOffV1, oRax)
	b.store(oRsp, 32, oRdx) // scope owner record
	b.leaData(oRax, 0)
	b.load(oRdx, oRax, 0)
	b.test(oRdx)
	b.failIf(ccE, 0x01)
	b.test(oR13)
	b.failIf(ccE, 0x02)
	b.ri(7, oR13, rowCountV1)
	b.failIf(ccAE, 0x03)
	// r12 = arena + slot*896; the checked slot bound keeps it in range.
	b.rex(true, oR12, oR13, false)
	b.e.Emit(0x69, byte(0xc0|(oR12&7)<<3|oR13&7))
	b.u32(rowBytesV1)
	b.rr(0x01, oR12, oRdx)
	b.cmpImm(oRbx, ownerRecordRowOffV1, 0)
	b.failIf(ccNE, 0x04)
	// An unpublished row starts FREE at lifecycle generation one.
	b.cmpImm(oR12, rowLifecycleV1, 0)
	b.jump("published", ccNE)
	b.storeImm(oR12, rowLifecycleV1, 1<<16)
	b.label("published")
	b.load(oRax, oR12, rowGenerationV1)
	b.ri(0, oRax, 1)
	b.store(oR12, rowGenerationV1, oRax)
	b.store(oRbx, ownerRecordGenerationOffV1, oRax)
	b.lifecycle(lcFreeV1, lcInitV1, false, 0x05)
	b.store(oR12, rowSlotFlagsV1, oR14)
	b.test(oR14)
	b.jump("task", ccNE)
	b.emitActivateKind(false)
	b.jump("ready", 0)
	b.label("task")
	b.emitActivateKind(true)
	b.label("ready")
	b.lifecycle(lcInitV1, lcReadyV1, false, 0x06)
	b.store(oRbx, ownerRecordRowOffV1, oR12)
	b.lea(oRax, oR14, 1)
	b.store32(oRbx, ownerRecordKindOffV1, oRax)
	b.store32Imm(oRbx, ownerRecordPhaseOffV1, 1)
	b.rr(0x31, oRax, oRax)
	b.epilogue()
}

func (b *ownerMemoryEmitterV1) emitActivateKind(task bool) {
	site := uint32(0x10)
	reserved := int32(1)
	domainKind := runtimeabi.MemoryDomainActorV2
	ownerKind := runtimeabi.MemoryDomainOwnerActorV2
	budget := runtimeabi.MemoryActorBudgetBytesV2
	if task {
		site, reserved = 0x20, 6
		domainKind, ownerKind = runtimeabi.MemoryDomainTaskV2, runtimeabi.MemoryDomainOwnerTaskV2
		budget = runtimeabi.MemoryTaskBudgetBytesV2
		// Scope children keep the scope owner record from being reused.
		b.load(oRax, oRsp, 32)
		b.mem(false, []byte{0xff}, 0, oRax, ownerRecordChildrenOffV1)
	}
	// Owned union EMPTY(e) -> RESERVED(e+1).
	b.load(oRax, oR12, rowOwnedControlV1)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 0xff)
	b.failIf(ccNE, site)
	b.mov(oRcx, oRax)
	b.shift(5, oRcx, 8)
	b.ri(0, oRcx, 1)
	b.shift(4, oRcx, 8)
	b.ri(1, oRcx, reserved)
	b.cas(oR12, rowOwnedControlV1, oRcx)
	b.failIf(ccNE, site+1)
	b.load(oRax, oRbx, ownerRecordGenerationOffV1)
	b.store(oR12, rowOwnedGenV1, oRax)
	b.mov(oRcx, oR13)
	b.shift(4, oRcx, 16)
	b.load32(oRax, oRbx, ownerLegacyGenOffV1)
	b.rr(0x09, oRcx, oRax)
	b.store(oR12, rowOwnedRefV1, oRcx)
	b.storeImm(oR12, rowOwnedRefV1+8, actorRefLocalHighSlot)
	if task {
		// A fresh completion epoch starts EMPTY/IDLE.
		b.load(oRax, oR12, rowCompletionV1)
		b.shift(5, oRax, 8)
		b.ri(0, oRax, 1)
		b.shift(4, oRax, 8)
		b.store(oR12, rowCompletionV1, oRax)
	}
	// domain_open(process root, kind, owner kind, handle, generation, budget, out16).
	b.imm64(oRax, budget)
	b.store(oRsp, 0, oRax)
	b.lea(oRax, oRsp, 16)
	b.store(oRsp, 8, oRax)
	b.zero(oRsp, 16, 32)
	b.imm64(oRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
	b.imm64(oRsi, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	b.imm32(oRdx, uint32(domainKind))
	b.imm32(oRcx, uint32(ownerKind))
	b.lea(oR8, oR13, 1)
	b.load(oR9, oRbx, ownerRecordGenerationOffV1)
	b.call(runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, site+2)
	b.load(oRax, oRsp, 16)
	b.store(oRbx, ownerRecordDomainOffV1, oRax)
	b.load(oRax, oRsp, 24)
	b.store(oRbx, ownerRecordAuthorityOffV1, oRax)
	if !task {
		b.allocate(ownerStateBytesV1, rowActorAllocV1, site+3)
		b.union(1, 2, site+4)
		b.storeImm(oR12, rowActorStateLenV1, ownerStateBytesV1)
		b.union(2, 3, site+5)
		b.load(oRdx, oR12, rowActorAllocV1)
		b.zero(oRdx, 0, ownerStateBytesV1)
		b.store(oR12, rowTypedStateV1, oRdx)
		b.union(3, 4, site+6)
		b.union(4, 5, site+7)
		return
	}
	b.allocate(8, rowTaskPayloadV1, site+3)
	b.load(oRdx, oR12, rowTaskPayloadV1)
	b.load32(oRax, oRbx, actorEntryIDOff)
	b.store(oRdx, 0, oRax)
	b.storeImm(oR12, rowTaskPayloadLenV1, 8)
	// The result envelope size came in r8 (actor_runtime_v1.md:431-433).
	b.load(oRdi, oRsp, ownerResultLocalV2)
	b.allocateRdi(rowTaskResultV1, site+4)
	b.load(oRax, oRsp, ownerResultLocalV2)
	b.store(oR12, rowTaskResultLenV1, oRax)
	b.union(6, 7, site+5)
	b.union(7, 8, site+6)
}

func (b *ownerMemoryEmitterV1) emitRun() {
	b.fn(ownerRunSymbolV1)
	b.prologue()
	b.load(oR12, oRdi, ownerRecordRowOffV1)
	b.test(oR12)
	b.jump("out", ccE)
	b.load(oRax, oR12, rowLifecycleV1)
	b.ri(4, oRax, 0xffff)
	b.ri(7, oRax, lcReadyV1)
	b.jump("out", ccNE)
	b.lifecycle(lcReadyV1, lcScheduledV1, false, 0x30)
	b.lifecycle(lcScheduledV1, lcRunningV1, true, 0x31)
	b.label("out")
	b.rr(0x31, oRax, oRax)
	b.epilogue()
}

func (b *ownerMemoryEmitterV1) emitTerminal() {
	b.fn(ownerTerminalSymbolV1)
	b.prologue()
	b.mov(oRbx, oRdi)
	b.e.Emit(0x41, 0x89, 0xf5) // mov r13d,esi
	b.e.Emit(0x41, 0x89, 0xd6) // mov r14d,edx
	b.load(oR12, oRbx, ownerRecordRowOffV1)
	b.test(oR12)
	b.jump("out", ccE)
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 1)
	b.jump("out", ccNE)
	b.load(oRax, oR12, rowLifecycleV1)
	b.ri(4, oRax, 0xffff)
	b.store(oRsp, 32, oRax)
	b.cmp32Imm(oRbx, ownerRecordKindOffV1, 2)
	b.jump("task", ccE)

	// Actor: reach CLEANUP_RUNNING(worker 1) with both intents.
	b.cmpImm(oRsp, 32, lcReadyV1)
	b.jump("actor_running", ccNE)
	b.lifecycle(lcReadyV1, lcScheduledV1, false, 0x40)
	b.lifecycle(lcScheduledV1, lcScheduledIntentsV1, false, 0x41)
	b.lifecycle(lcScheduledIntentsV1, lcCleanupRunningV1, true, 0x42)
	b.jump("actor_cleanup", 0)
	b.label("actor_running")
	b.lifecycle(lcRunningV1, lcRunningIntentsV1, false, 0x43)
	b.lifecycle(lcRunningIntentsV1, lcCleanupScheduledV1, false, 0x44)
	b.lifecycle(lcCleanupScheduledV1, lcCleanupRunningV1, true, 0x45)
	b.label("actor_cleanup")
	// Roots cleared, typed state dropped, leftovers reclaimed, then close.
	b.union(5, 11, 0x46)
	b.drop(rowActorAllocV1, 0x47)
	b.zero(oR12, rowActorStateLenV1, rowActorAllocV1+40)
	for _, root := range []int32{16, 24, 32, rowTypedStateV1, 80, 88} {
		b.storeImm(oR12, root, 0)
	}
	b.reclaim(false, 0x48)
	b.union(11, 13, 0x49)
	b.union(13, 14, 0x4a)
	b.closeDomain(runtimeabi.MemoryDomainOwnerActorV2, 0x4b)
	// The typed program identity ends with the domain.
	b.zero(oR12, rowProgramEntryV1, rowProgramEntryV1+16)
	b.zero(oR12, rowActorTypeDigestV1, rowActorTypeDigestV1+32)
	b.lifecycle(lcCleanupRunningV1, lcClosedV1, false, 0x4f)
	b.lifecycle(lcClosedV1, lcFreeV1, true, 0x50)
	b.clearRecord()
	b.jump("out", 0)

	// Task: reach TASK_FINALIZING(worker 1) with the terminal intent (plus the
	// cancel intent when the Task never ran or its group was canceled).
	b.label("task")
	b.cmpImm(oRsp, 32, lcReadyV1)
	b.jump("task_running", ccNE)
	b.lifecycle(lcReadyV1, lcScheduledV1, false, 0x60)
	b.lifecycle(lcScheduledV1, lcScheduledIntentsV1, false, 0x61)
	b.lifecycle(lcScheduledIntentsV1, lcFinalizeReleaseV1|0xc0, true, 0x62)
	b.lifecycle(lcFinalizeReleaseV1|0xc0, lcFinalizeReadyV1|0xc0, false, 0x63)
	b.lifecycle(lcFinalizeReadyV1|0xc0, lcFinalizingV1|0xc0, true, 0x64)
	b.jump("task_publish", 0)
	b.label("task_running")
	b.test(oR14)
	b.jump("task_plain", ccE)
	b.lifecycle(lcRunningV1, lcRunningCancelV1, false, 0x68)
	b.lifecycle(lcRunningCancelV1, lcFinalizeReleaseV1|0xc0, false, 0x69)
	b.lifecycle(lcFinalizeReleaseV1|0xc0, lcFinalizeReadyV1|0xc0, false, 0x6a)
	b.lifecycle(lcFinalizeReadyV1|0xc0, lcFinalizingV1|0xc0, true, 0x6b)
	b.jump("task_publish", 0)
	b.label("task_plain")
	b.lifecycle(lcRunningV1, lcFinalizeReleaseV1|0x80, false, 0x70)
	b.lifecycle(lcFinalizeReleaseV1|0x80, lcFinalizeReadyV1|0x80, false, 0x71)
	b.lifecycle(lcFinalizeReadyV1|0x80, lcFinalizingV1|0x80, true, 0x72)
	b.label("task_publish")
	// taskOwnedTerminalV2 handles only successor envelopes. Cancellation or
	// failed publication releases every constructed result before CLOSED.
	b.taskOwnedTerminalV2()
	// A Task that ran __tetra_task_result_publish_v2 is already
	// TASK_RESULT_OWNED/RESULT_READY with a PUBLISHED header: it skips the
	// legacy publication, the legacy copy and the worker-return reclaim, which
	// would release the nested allocations its transfer plan still owns.
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportResultV2)
	b.jump("task_legacy", ccNE)
	b.load(oRdx, oR12, rowTaskResultV1)
	b.test(oRdx)
	b.jump("task_legacy", ccE)
	// A legacy 40-byte envelope holds the exit code at offset 0, where the
	// v2 header keeps its state: only an envelope of at least a v2 header
	// (activation refuses smaller sizes, fatal 07) can be a v2 transport.
	b.cmpImm(oR12, rowTaskResultLenV1, runtimeabi.TaskResultTransportV2HeaderBytes)
	b.jump("task_legacy", 0x82) // jb
	b.cmp32Imm(oRdx, hdrStateV2, runtimeabi.TaskResultTransportV2StatePublished)
	b.jump("task_close", ccE)
	b.label("task_legacy")
	b.union(8, 9, 0x78)
	b.completion(0, 1, 0x79)
	b.load(oRdx, oR12, rowTaskResultV1)
	b.load32(oRax, oRbx, ownerLegacyExitOffV1)
	b.store32(oRdx, 0, oRax)
	b.load32(oRax, oRbx, ownerLegacyCountOffV1)
	b.store32(oRdx, 4, oRax)
	for slot := int32(0); slot < maxActorStateSlots; slot++ {
		b.load32(oRax, oRbx, ownerLegacySlotsOffV1+slot*4)
		b.store32(oRdx, 8+slot*4, oRax)
	}
	// Worker return releases only worker-private allocations.
	b.reclaim(true, 0x7a)
	b.completion(1, 2, 0x7b)
	b.union(9, 10, 0x7c)
	b.label("task_close")
	// TASK_FINALIZING -> CLOSED keeps the generation and drops every intent.
	b.load(oRax, oR12, rowLifecycleV1)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 0xffbf)
	b.ri(7, oRdx, lcFinalizingV1|0x80)
	b.failIf(ccNE, 0x7d)
	b.mov(oRcx, oRax)
	b.shift(5, oRcx, 16)
	b.shift(4, oRcx, 16)
	b.ri(1, oRcx, lcClosedV1)
	b.cas(oR12, rowLifecycleV1, oRcx)
	b.failIf(ccNE, 0x7e)
	b.store32Imm(oRbx, ownerRecordPhaseOffV1, 2)
	b.label("out")
	b.rr(0x31, oRax, oRax)
	b.epilogue()
}

func (b *ownerMemoryEmitterV1) emitConsume() {
	// Owner fatal sites for a v2-published Task: JOIN mode (the legacy slots
	// are not the v2 layout) and a non-zero delegated drop_v2 status.
	const siteConsumeJoinV2, siteConsumeDropV2 = 0xc7, 0xc8
	// siteConsumeModeV2: a mode that is neither JOIN_CLAIMED nor DROP_CLAIMED.
	const siteConsumeModeV2 = 0xc9
	// consumeClosedV2 in r14 marks a v2-consumed Task on the DROP consume.
	const consumeClosedV2 = 0x100 | ownerConsumeDropV1
	b.fn(ownerConsumeSymbolV1)
	b.prologue()
	b.mov(oRbx, oRdi)
	b.e.Emit(0x41, 0x89, 0xf6) // mov r14d,esi
	// Only JOIN and DROP are modes, so the 0x106 sentinel below cannot come
	// from a caller.
	modeOK := b.fresh()
	b.ri(7, oR14, ownerConsumeJoinV1)
	b.jump(modeOK, ccE)
	b.ri(7, oR14, ownerConsumeDropV1)
	b.failIf(ccNE, siteConsumeModeV2)
	b.label(modeOK)
	b.cmpImm(oRbx, ownerRecordRowOffV1, 0)
	b.jump("out", ccE)
	b.cmp32Imm(oRbx, ownerRecordKindOffV1, 2)
	b.jump("out", ccNE)
	// r13 = legacy slot of this record.
	b.mov(oR13, oRbx)
	b.sched(oRax)
	b.load(oRax, oRax, schedActorsPtrOff)
	b.rr(0x29, oR13, oRax)
	b.shift(5, oR13, actorSizeShift)
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 1)
	b.jump("retained", ccNE)
	b.mov(oRdi, oRbx)
	b.mov(oRsi, oR13)
	b.rr(0x31, oRdx, oRdx)
	b.call(ownerTerminalSymbolV1)
	b.label("retained")
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 2)
	b.failIf(ccNE, 0x80)
	b.load(oR12, oRbx, ownerRecordRowOffV1)
	// A Task that ran __tetra_task_result_publish_v2 holds the v2 envelope,
	// not the legacy slots: DROP delegates to __tetra_task_result_drop_v2
	// (actor_runtime_v1.md:463-470), JOIN is an owner fatal. Both branch
	// before the lease, so nothing is mutated here.
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportResultV2)
	b.jump("consume_closed", ccNE)
	b.load(oRdx, oR12, rowTaskResultV1)
	b.test(oRdx)
	b.jump("consume_legacy", ccE)
	// The envelope-size term of the terminal gate: a legacy exit code 2 at
	// result+0 is not a PUBLISHED header.
	b.cmpImm(oR12, rowTaskResultLenV1, runtimeabi.TaskResultTransportV2HeaderBytes)
	b.jump("consume_legacy", 0x82) // jb
	b.cmp32Imm(oRdx, hdrStateV2, runtimeabi.TaskResultTransportV2StatePublished)
	b.jump("consume_legacy", ccNE)
	b.ri(7, oR14, ownerConsumeDropV1)
	b.failIf(ccNE, siteConsumeJoinV2)
	b.mov(oRdi, oR13)
	b.load(oRsi, oRbx, ownerRecordGenerationOffV1)
	b.call(runtimeabi.TaskResultDropV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, siteConsumeDropV2)
	b.jump("out", 0)
	// A Task that join_v2/drop_v2 already consumed (DOMAIN_CLOSE_REQUESTED,
	// completion CONSUMED, result record cleared) still needs the physical
	// close by this cleanup owner (actor_runtime_v1.md:470-480): DROP marks
	// r14 and joins the legacy tail at union(13, 14) after the 0x81..0x83
	// checks; JOIN is owner fatal c7.
	b.label("consume_closed")
	b.ri(7, oRax, transportCloseReqV2)
	b.jump("consume_legacy", ccNE)
	b.load(oRax, oR12, rowCompletionV1)
	b.ri(4, oRax, 7)
	b.ri(7, oRax, completionConsumedV2)
	b.jump("consume_legacy", ccNE)
	b.cmpImm(oR12, rowTaskResultV1, 0)
	b.jump("consume_legacy", ccNE)
	b.ri(7, oR14, ownerConsumeDropV1)
	b.failIf(ccNE, siteConsumeJoinV2)
	b.imm32(oR14, consumeClosedV2)
	b.label("consume_legacy")
	// The recorded scope owner must still be the same incarnation.
	b.load32(oRcx, oRbx, ownerRecordScopeIdxOffV1)
	b.recordFromIndex(oRdx, oRcx)
	b.store(oRsp, 32, oRdx)
	b.load32(oRax, oRdx, ownerLegacyGenOffV1)
	b.mem(false, []byte{0x3b}, oRax, oRbx, ownerRecordScopeGenOffV1)
	b.failIf(ccNE, 0x81)
	// Close lease: CAS 0 -> handle on the scope owner record.
	b.rr(0x31, oRax, oRax)
	b.lea(oRcx, oR13, 1)
	b.cas(oRdx, ownerRecordLeaseOffV1, oRcx)
	b.failIf(ccNE, 0x82)
	b.load(oRax, oR12, rowLifecycleV1)
	b.ri(4, oRax, 0xffff)
	b.ri(7, oRax, lcClosedV1)
	b.failIf(ccNE, 0x83)
	b.ri(7, oR14, consumeClosedV2)
	b.jump("consume_close", ccE)
	b.ri(7, oR14, ownerConsumeJoinV1)
	b.jump("drop", ccNE)
	b.completion(2, 5, 0x84)
	b.completion(5, 3, 0x85)
	b.load(oRdx, oR12, rowTaskResultV1)
	b.load32(oRax, oRdx, 0)
	b.store32(oRbx, ownerLegacyExitOffV1, oRax)
	b.load32(oRax, oRdx, 4)
	b.store32(oRbx, ownerLegacyCountOffV1, oRax)
	for slot := int32(0); slot < maxActorStateSlots; slot++ {
		b.load32(oRax, oRdx, 8+slot*4)
		b.store32(oRbx, ownerLegacySlotsOffV1+slot*4, oRax)
	}
	b.jump("claimed", 0)
	b.label("drop")
	b.ri(7, oR14, ownerConsumeDropV1)
	b.failIf(ccNE, 0x86)
	b.completion(2, 6, 0x87)
	b.label("claimed")
	b.union(10, 11, 0x88)
	b.drop(rowTaskPayloadV1, 0x89)
	b.drop(rowTaskResultV1, 0x8a)
	b.zero(oR12, rowTaskPayloadLenV1, rowTaskResultV1+40)
	b.load(oRax, oR12, rowCompletionV1)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 7)
	b.rr(0x39, oRdx, oR14)
	b.failIf(ccNE, 0x8b)
	b.mov(oRcx, oRax)
	b.ri(4, oRcx, ^int32(7))
	b.ri(1, oRcx, 4) // CONSUMED
	b.cas(oR12, rowCompletionV1, oRcx)
	b.failIf(ccNE, 0x8c)
	b.reclaim(false, 0x8d)
	b.union(11, 13, 0x8e)
	b.label("consume_close")
	b.union(13, 14, 0x8f)
	b.closeDomain(runtimeabi.MemoryDomainOwnerTaskV2, 0x90)
	b.cmpImm(oR12, rowSlotFlagsV1, 1)
	b.failIf(ccNE, 0x91)
	b.storeImm(oR12, rowSlotFlagsV1, 0)
	// Clear only completion payload bits, retaining the completion epoch.
	b.load(oRax, oR12, rowCompletionV1)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 255)
	b.ri(7, oRdx, 4) // CONSUMED and IDLE, with no dirty wait payload
	b.failIf(ccNE, 0x92)
	b.mov(oRcx, oRax)
	b.ri(4, oRcx, ^int32(255))
	b.cas(oR12, rowCompletionV1, oRcx)
	b.failIf(ccNE, 0x93)
	b.lifecycle(lcClosedV1, lcFreeV1, true, 0x94)
	// Release the lease and the scope child reference.
	b.load(oRdx, oRsp, 32)
	b.lea(oRax, oR13, 1)
	b.rr(0x31, oRcx, oRcx)
	b.cas(oRdx, ownerRecordLeaseOffV1, oRcx)
	b.failIf(ccNE, 0x95)
	b.mem(false, []byte{0xff}, 1, oRdx, ownerRecordChildrenOffV1)
	b.clearRecord()
	b.label("out")
	b.rr(0x31, oRax, oRax)
	b.epilogue()
}

func (b *ownerMemoryEmitterV1) emitFatal() {
	b.fn(ownerFatalSymbolV1)
	b.ri(5, oRsp, 40)
	for index, chunk := range []string{"actor_ta", "sk_owner", "_fatal:\x00"} {
		var word [8]byte
		copy(word[:], chunk)
		b.imm64(oRax, binary.LittleEndian.Uint64(word[:]))
		b.store(oRsp, int32(index*8), oRax)
	}
	for index, shift := range []byte{4, 0} {
		b.e.Emit(0x89, 0xf8) // mov eax,edi
		if shift != 0 {
			b.e.Emit(0xc1, 0xe8, shift) // shr eax,shift
		}
		b.e.Emit(0x83, 0xe0, 0x0f) // and eax,15
		b.e.Emit(0x83, 0xc0, '0')  // add eax,'0'
		b.e.Emit(0x83, 0xf8, '9')  // cmp eax,'9'
		skip := b.fresh()
		b.jump(skip, 0x86) // jbe
		b.e.Emit(0x83, 0xc0, 7)
		b.label(skip)
		b.e.Emit(0x88, 0x44, 0x24, byte(23+index)) // mov [rsp+23+i],al
	}
	b.e.Emit(0xc6, 0x44, 0x24, 25, '\n') // mov byte [rsp+25],'\n'
	b.imm32(oRdi, 2)
	b.mov(oRsi, oRsp)
	b.imm32(oRdx, 26)
	b.imm32(oRax, 1)
	b.e.Syscall()
	b.imm32(oRdi, 70)
	b.imm32(oRax, 231)
	b.e.Syscall()
	b.e.Emit(0x0f, 0x0b) // ud2
}

func (b *ownerMemoryEmitterV1) relocations() []tobj.Reloc {
	relocs := make([]tobj.Reloc, 0, len(b.data))
	for _, patch := range b.data {
		relocs = append(relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32, At: uint32(patch.at), Addend: patch.addend,
		})
	}
	return relocs
}

const (
	schedActorsPtrOffV1   = schedActorsPtrOff
	ownerSchedCellV1      = 32
	ownerDataBytesV1      = 40
	currentRecordSymbolV1 = "__tetra_actor_current_record_v1"
	rowReadyTicketV1      = 176
	rowProgramEntryV1     = 216
	rowActorTypeDigestV1  = 400
	rowMemoryDomainV1     = 464
	rowMemoryAuthorityV1  = 472
	typedBindSymbolV1     = "__tetra_actor_typed_bind_v1"
	ticketPublishSymbolV1 = "__tetra_actor_ticket_publish_v1"
)

func (b *ownerMemoryEmitterV1) ripData(opcode byte, reg int, addend uint32) {
	b.rex(true, reg, 0, true)
	b.e.Emit(opcode, byte(0x05|(reg&7)<<3))
	b.u32(0)
	b.data = append(b.data, ownerDataPatchV1{len(b.e.Buf) - 4, addend})
}
func (b *ownerMemoryEmitterV1) sched(dst int)      { b.ripData(0x8b, dst, ownerSchedCellV1) }
func (b *ownerMemoryEmitterV1) storeSched(src int) { b.ripData(0x89, src, ownerSchedCellV1) }
