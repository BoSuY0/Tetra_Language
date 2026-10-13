package actorprogramrt

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/runtimeabi"
)

// Composite ActorSlot geometry from the actor_runtime_v1 ACTOR_TASK layout.
// The owned-region union starts at row offset 640; its control word holds the
// state in bits 0..7 and the complete ownership epoch in bits 8..63.
const (
	childDomainRowBytesV2      = 896
	childDomainRowsV2          = 4096
	childDomainArenaAlignV2    = 4096
	childDomainLifecycleV2     = 8
	childDomainVariantV2       = 280
	childDomainPairDomainV2    = 464
	childDomainPairAuthorityV2 = 472
	childDomainUnionV2         = 640
	childDomainUnionBytesV2    = 256
	childDomainRequestedV2     = 13
	childDomainClaimedV2       = 14
)

// Private frame, RBP-relative. RBP equals RSP after the prologue, so offsets
// 0 and 8 are also the seventh and eighth outgoing SysV stack arguments.
const (
	childDomainFrameV2      = 128
	childDomainArg7V2       = 0
	childDomainArg8V2       = 8
	childDomainBaseV2       = 16
	childDomainHandleV2     = 24
	childDomainGenerationV2 = 32
	childDomainMappingV2    = 40
	childDomainRowV2        = 48
	childDomainOutV2        = 56 // out16: domain, then authority
	childDomainControlV2    = 72
	childDomainDomainV2     = 80
	childDomainAuthorityV2  = 88
	childDomainStatusV2     = 96
	childDomainLifecycleSV2 = 104
)

// ChildDomainBindingCodeV2 is raw private Actor/Task construction and cleanup
// Code for one variant. It has three SysV entries and exactly four unresolved
// external rel32 fields. Each field names a four-byte displacement relative to
// its following byte:
//
//   - DomainOpenRel32 is the only CALL to __tetra_memory_domain_open_v2.
//   - QueryRel32 is the only CALL to __tetra_memrt_actor_task_binding_query_v1.
//   - DomainCloseRel32 is the only JMP to __tetra_memory_domain_close_v2. Both
//     close entries reach it through one private CALL each.
//   - FatalRel32 is the only JMP to the exact P68 FATAL role.
//
// These are constructor outputs, not a linker permit, provenance proof or
// production selection.
type ChildDomainBindingCodeV2 struct {
	Code             []byte
	OpenOffset       uint32
	RollbackOffset   uint32
	CloseOffset      uint32
	DomainOpenRel32  uint32
	QueryRel32       uint32
	DomainCloseRel32 uint32
	FatalRel32       uint32
}

type childDomainVariantSpecV2 struct {
	variant    int32
	reserved   []uint64
	rollback   []uint64
	allocation int
	allocBytes int
	domainKind runtimeabi.MemoryDomainKindV2
	ownerKind  runtimeabi.MemoryDomainOwnerKindV2
	budget     uint64
}

func childDomainVariantForV2(kind actorprogram.EntryKindV1) (childDomainVariantSpecV2, error) {
	switch kind {
	case actorprogram.EntryKindActorV1:
		return childDomainVariantSpecV2{
			variant: 0, reserved: []uint64{1}, rollback: []uint64{1, 12},
			allocation: 56, allocBytes: 40,
			domainKind: runtimeabi.MemoryDomainActorV2,
			ownerKind:  runtimeabi.MemoryDomainOwnerActorV2,
			budget:     runtimeabi.MemoryActorBudgetBytesV2,
		}, nil
	case actorprogram.EntryKindTaskV1:
		return childDomainVariantSpecV2{
			variant: 1, reserved: []uint64{6}, rollback: []uint64{6},
			allocation: 48, allocBytes: 80,
			domainKind: runtimeabi.MemoryDomainTaskV2,
			ownerKind:  runtimeabi.MemoryDomainOwnerTaskV2,
			budget:     runtimeabi.MemoryTaskBudgetBytesV2,
		}, nil
	}
	return childDomainVariantSpecV2{}, fmt.Errorf("P68 child domain: unknown entry kind %d", kind)
}

// BuildChildDomainBindingV2 constructs the spawn-side child Memory-domain
// binding for one Actor/Task variant. Every entry takes RDI=composite
// ActorSlot arena base (page aligned), RSI=owner handle (ordinal plus one,
// 1..4096) and RDX=complete ActorSlot generation. The row is derived as
// base+(handle-1)*896. RBX, RBP and R12..R15 are preserved; every other
// general register is clobbered. A refusal returns RDX=RCX=0.
//
// OPEN (OpenOffset) also takes RCX=Actor directory mapping generation. It
// requires an INITIALIZING slot of this variant whose union is RESERVED at a
// nonzero epoch with the same generation, a zero Memory pair and zero
// allocation records. It opens the child below the process root through the
// composite arena directory binding, requires the provider to have published
// exactly the returned nonzero pair at ActorSlot 464/472, and then requires
// the real ownership query to authenticate that pair against the exact slot,
// generation and mapping generation. It returns RAX=OK with RDX=domain and
// RCX=authority. A raw provider refusal is returned unchanged only when no pair
// was published. A precondition mismatch returns INVALID_ARGUMENT or
// STALE_HANDLE without any write. A process-root half, a pair differing from
// the slot, a refused query or a changed slot is FATAL.
//
// ROLLBACK (RollbackOffset) closes an unpublished domain during construction:
// INITIALIZING, union RESERVED (or ACTOR ROLLING_BACK) and zero allocation
// records. Only raw OK is legal. The provider clears authority then domain;
// this entry scrubs union bytes 8..255 and publishes EMPTY at the same epoch.
// A zero pair returns STALE_HANDLE without a call (the caller scrubs directly).
//
// CLOSE (CloseOffset) is the unique terminal close owner. It requires the
// published local ref and generation, union DOMAIN_CLOSE_REQUESTED, a live
// pair and zero allocation records, then CASes REQUESTED to CLAIMED and calls
// the provider with the stored pair. Raw OK scrubs union bytes 8..255 and
// publishes EMPTY at the same epoch. Raw BUSY or DOMAIN_NOT_EMPTY restores
// REQUESTED without changing pair, digest or epoch and returns that status for
// a later retry. Every other raw status, including STALE_HANDLE, is FATAL.
//
// No entry ever substitutes the process-root pair for a child pair.
func BuildChildDomainBindingV2(kind actorprogram.EntryKindV1) (ChildDomainBindingCodeV2, error) {
	v, err := childDomainVariantForV2(kind)
	if err != nil {
		return ChildDomainBindingCodeV2{}, err
	}
	c := &childDomainEmitterV2{nativeEmitterV2: &nativeEmitterV2{}, v: v}
	var result ChildDomainBindingCodeV2
	result.OpenOffset = uint32(len(c.code))
	emitChildDomainOpenV2(c, &result)
	c.align()
	result.RollbackOffset = uint32(len(c.code))
	emitChildDomainRollbackV2(c)
	c.align()
	result.CloseOffset = uint32(len(c.code))
	emitChildDomainCloseV2(c)
	c.align()
	emitChildDomainTailsV2(c, &result)
	result.Code, err = c.finish()
	if err != nil {
		return ChildDomainBindingCodeV2{}, err
	}
	return result, nil
}

// ValidateChildDomainBindingCodeV2 accepts only the exact closed constructor
// output for kind. It does not authenticate placement or relocation targets.
func ValidateChildDomainBindingCodeV2(
	kind actorprogram.EntryKindV1, candidate ChildDomainBindingCodeV2,
) error {
	want, err := BuildChildDomainBindingV2(kind)
	if err != nil {
		return err
	}
	if !bytes.Equal(candidate.Code, want.Code) ||
		candidate.OpenOffset != want.OpenOffset ||
		candidate.RollbackOffset != want.RollbackOffset ||
		candidate.CloseOffset != want.CloseOffset ||
		candidate.DomainOpenRel32 != want.DomainOpenRel32 ||
		candidate.QueryRel32 != want.QueryRel32 ||
		candidate.DomainCloseRel32 != want.DomainCloseRel32 ||
		candidate.FatalRel32 != want.FatalRel32 {
		return fmt.Errorf("P68 child domain Code differs from the closed constructor")
	}
	return nil
}

type childDomainEmitterV2 struct {
	*nativeEmitterV2
	v    childDomainVariantSpecV2
	next int
}

func (c *childDomainEmitterV2) fresh(prefix string) string {
	c.next++
	return fmt.Sprintf("%s_%d", prefix, c.next)
}

func (c *childDomainEmitterV2) align() {
	for len(c.code)%16 != 0 {
		c.emit(0x90)
	}
}

func (c *childDomainEmitterV2) jne(label string) { c.branch(label, 0x0f, 0x85) }
func (c *childDomainEmitterV2) je(label string)  { c.branch(label, 0x0f, 0x84) }
func (c *childDomainEmitterV2) jc(label string)  { c.branch(label, 0x0f, 0x82) }

func (c *childDomainEmitterV2) test(reg int) { c.register(0x85, true, reg, reg) }

func (c *childDomainEmitterV2) zero32(reg int) { c.register(0x31, false, reg, reg) }

func (c *childDomainEmitterV2) shr(reg int, count byte) {
	c.rex(true, 0, reg)
	c.emit(0xc1, byte(0xe8|reg&7), count)
}

// cas emits lock cmpxchg qword [base+offset],src with RAX as the expected value.
func (c *childDomainEmitterV2) cas(base, offset, src int) {
	c.emit(0xf0)
	c.rex(true, src, base)
	c.emit(0x0f, 0xb1, byte(0x80|(src&7)<<3|(base&7)))
	if base&7 == regSP {
		c.emit(0x24)
	}
	c.u32(uint32(int32(offset)))
}

func (c *childDomainEmitterV2) epilogue() {
	c.arithmetic(0, regSP, childDomainFrameV2)
	c.emit(0x5d, 0xc3)
}

// notProcess makes either process-root value in reg FATAL. R11 is scratch.
func (c *childDomainEmitterV2) notProcess(reg int) {
	values := []uint64{runtimeabi.MemoryProcessRootDomainHandleV2}
	if runtimeabi.MemoryProcessRootAllocatorAuthorityV1 != values[0] {
		values = append(values, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	}
	for _, value := range values {
		c.imm64(11, value)
		c.cmp(reg, 11)
		c.je("fatal")
	}
}

func emitChildDomainPrologueV2(c *childDomainEmitterV2, open bool) {
	c.emit(0xfc, 0x55) // cld; push rbp
	c.arithmetic(5, regSP, childDomainFrameV2)
	c.mov(regBP, regSP)
	c.store(regBP, childDomainBaseV2, regDI)
	c.store(regBP, childDomainHandleV2, regSI)
	c.store(regBP, childDomainGenerationV2, regDX)
	if open {
		c.store(regBP, childDomainMappingV2, regCX)
	}
	c.test(regDI)
	c.je("invalid_argument")
	c.mov(regAX, regDI)
	c.arithmetic(4, regAX, childDomainArenaAlignV2-1)
	c.jne("invalid_argument")
	c.mov(regAX, regSI)
	c.arithmetic(5, regAX, 1)
	c.arithmetic(7, regAX, childDomainRowsV2-1)
	c.branch("invalid_argument", 0x0f, 0x87) // ja: handle 0 wraps above 4095
	c.test(regDX)
	c.je("invalid_argument")
	if open {
		c.test(regCX)
		c.je("invalid_argument")
		c.arithmetic(7, regCX, -1)
		c.je("invalid_argument")
	}
	c.load(regAX, regBP, childDomainHandleV2)
	c.arithmetic(5, regAX, 1)
	c.emit(0x48, 0x69, 0xc0) // imul rax,rax,896
	c.u32(childDomainRowBytesV2)
	c.load(regDX, regBP, childDomainBaseV2)
	c.register(0x01, true, regAX, regDX)
	c.jc("invalid_argument")
	c.mov(regDX, regAX)
	c.arithmetic(0, regDX, childDomainRowBytesV2)
	c.jc("invalid_argument")
	c.store(regBP, childDomainRowV2, regAX)
	c.mov(10, regAX)
}

// emitChildDomainIdentityV2 checks the slot generation, variant and union
// generation of the row in R10 against the frame generation.
func emitChildDomainIdentityV2(c *childDomainEmitterV2, failure string) {
	c.load(regDX, regBP, childDomainGenerationV2)
	c.load(regAX, 10, 0)
	c.cmp(regAX, regDX)
	c.jne(failure)
	c.load(regAX, 10, childDomainVariantV2)
	c.arithmetic(7, regAX, c.v.variant)
	c.jne(failure)
	c.load(regAX, 10, childDomainUnionV2+8)
	c.cmp(regAX, regDX)
	c.jne(failure)
}

// emitChildDomainInitializingV2 requires the exact INITIALIZING low word with a
// nonzero activation generation, then snapshots the lifecycle word.
func emitChildDomainInitializingV2(c *childDomainEmitterV2, failure string) {
	c.load(regAX, 10, childDomainLifecycleV2)
	c.store(regBP, childDomainLifecycleSV2, regAX)
	c.mov(regCX, regAX)
	c.arithmetic(4, regCX, 0xffff)
	c.arithmetic(7, regCX, 1)
	c.jne(failure)
	c.shr(regAX, 16)
	c.test(regAX)
	c.je(failure)
}

// emitChildDomainControlV2 snapshots the union control word and requires a
// nonzero epoch and one of states.
func emitChildDomainControlV2(c *childDomainEmitterV2, states []uint64, failure string) {
	c.load(regAX, 10, childDomainUnionV2)
	c.store(regBP, childDomainControlV2, regAX)
	c.mov(regCX, regAX)
	c.shr(regCX, 8)
	c.test(regCX)
	c.je(failure)
	c.arithmetic(4, regAX, 0xff)
	matched := c.fresh("state")
	for _, state := range states {
		c.arithmetic(7, regAX, int32(state))
		c.je(matched)
	}
	c.branch(failure, 0xe9)
	c.label(matched)
}

// emitChildDomainUnchangedV2 makes any change of the identity, lifecycle
// snapshot or union control snapshot FATAL.
func emitChildDomainUnchangedV2(c *childDomainEmitterV2, lifecycle bool) {
	c.load(10, regBP, childDomainRowV2)
	emitChildDomainIdentityV2(c, "fatal")
	fields := []struct{ offset, saved int }{{childDomainUnionV2, childDomainControlV2}}
	if lifecycle {
		fields = append(fields, struct{ offset, saved int }{
			childDomainLifecycleV2, childDomainLifecycleSV2,
		})
	}
	for _, field := range fields {
		c.load(regAX, 10, field.offset)
		c.load(regDX, regBP, field.saved)
		c.cmp(regAX, regDX)
		c.jne("fatal")
	}
}

func emitChildDomainAllocationZeroV2(c *childDomainEmitterV2) {
	for offset := 0; offset < c.v.allocBytes; offset += 8 {
		c.load(regAX, 10, childDomainUnionV2+c.v.allocation+offset)
		c.test(regAX)
		c.jne("fatal")
	}
}

func emitChildDomainPairV2(c *childDomainEmitterV2, wantZero bool) {
	for _, offset := range []int{childDomainPairDomainV2, childDomainPairAuthorityV2} {
		c.load(regAX, 10, offset)
		if wantZero {
			c.test(regAX)
		} else {
			saved := childDomainDomainV2
			if offset == childDomainPairAuthorityV2 {
				saved = childDomainAuthorityV2
			}
			c.load(regDX, regBP, saved)
			c.cmp(regAX, regDX)
		}
		c.jne("fatal")
	}
}

// emitChildDomainLivePairV2 snapshots a live pair. A completely zero pair
// branches to zeroPair; a mixed-zero pair or a process-root half is FATAL.
func emitChildDomainLivePairV2(c *childDomainEmitterV2, zeroPair string) {
	c.load(regAX, 10, childDomainPairDomainV2)
	c.load(regDX, 10, childDomainPairAuthorityV2)
	c.store(regBP, childDomainDomainV2, regAX)
	c.store(regBP, childDomainAuthorityV2, regDX)
	c.mov(regCX, regAX)
	c.register(0x09, true, regCX, regDX)
	c.je(zeroPair)
	c.test(regAX)
	c.je("fatal")
	c.test(regDX)
	c.je("fatal")
	c.notProcess(regAX)
	c.notProcess(regDX)
}

func emitChildDomainCloseCallV2(c *childDomainEmitterV2) {
	c.load(regDI, regBP, childDomainDomainV2)
	c.load(regSI, regBP, childDomainAuthorityV2)
	c.imm32(regDX, uint32(c.v.ownerKind))
	c.load(regCX, regBP, childDomainHandleV2)
	c.load(regR8, regBP, childDomainGenerationV2)
	c.branch("domain_close", 0xe8)
	c.store(regBP, childDomainStatusV2, regAX)
}

// emitChildDomainEmptyV2 scrubs union bytes 8..255 and CASes the saved
// control word to EMPTY at the same epoch.
func emitChildDomainEmptyV2(c *childDomainEmitterV2) {
	c.zero32(regAX)
	for offset := 8; offset < childDomainUnionBytesV2; offset += 8 {
		c.store(10, childDomainUnionV2+offset, regAX)
	}
	c.load(regAX, regBP, childDomainControlV2)
	c.mov(regCX, regAX)
	c.arithmetic(4, regCX, -256)
	c.cas(10, childDomainUnionV2, regCX)
	c.jne("fatal")
	c.zero32(regAX)
	c.zero32(regDX)
	c.zero32(regCX)
	c.epilogue()
}

func emitChildDomainOpenV2(c *childDomainEmitterV2, result *ChildDomainBindingCodeV2) {
	emitChildDomainPrologueV2(c, true)
	emitChildDomainIdentityV2(c, "stale")
	emitChildDomainInitializingV2(c, "stale")
	emitChildDomainControlV2(c, c.v.reserved, "stale")
	for _, offset := range []int{childDomainPairDomainV2, childDomainPairAuthorityV2} {
		c.load(regAX, 10, offset)
		c.test(regAX)
		c.jne("stale")
	}
	emitChildDomainAllocationZeroV2(c)
	c.zero32(regAX)
	c.store(regBP, childDomainOutV2, regAX)
	c.store(regBP, childDomainOutV2+8, regAX)
	c.imm64(regAX, c.v.budget)
	c.store(regBP, childDomainArg7V2, regAX)
	c.lea(regAX, regBP, childDomainOutV2)
	c.store(regBP, childDomainArg8V2, regAX)
	c.imm64(regDI, runtimeabi.MemoryProcessRootDomainHandleV2)
	c.imm64(regSI, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	c.imm32(regDX, uint32(c.v.domainKind))
	c.imm32(regCX, uint32(c.v.ownerKind))
	c.load(regR8, regBP, childDomainHandleV2)
	c.load(9, regBP, childDomainGenerationV2)
	c.emit(0xe8)
	result.DomainOpenRel32 = uint32(len(c.code))
	c.u32(0)
	c.store(regBP, childDomainStatusV2, regAX)
	c.load(10, regBP, childDomainRowV2)
	c.test(regAX)
	opened := c.fresh("opened")
	c.je(opened)
	// A refusal must not have published or returned any pair.
	emitChildDomainPairV2(c, true)
	for _, offset := range []int{childDomainOutV2, childDomainOutV2 + 8} {
		c.load(regAX, regBP, offset)
		c.test(regAX)
		c.jne("fatal")
	}
	emitChildDomainUnchangedV2(c, true)
	c.load(regAX, regBP, childDomainStatusV2)
	c.zero32(regDX)
	c.zero32(regCX)
	c.epilogue()

	c.label(opened)
	c.load(regAX, regBP, childDomainOutV2)
	c.load(regDX, regBP, childDomainOutV2+8)
	c.test(regAX)
	c.je("fatal")
	c.test(regDX)
	c.je("fatal")
	c.notProcess(regAX)
	c.notProcess(regDX)
	c.store(regBP, childDomainDomainV2, regAX)
	c.store(regBP, childDomainAuthorityV2, regDX)
	emitChildDomainPairV2(c, false)
	emitChildDomainUnchangedV2(c, true)
	c.load(regAX, regBP, childDomainMappingV2)
	c.store(regBP, childDomainArg7V2, regAX) // callee observes [entry RSP+8]
	c.load(regDI, regBP, childDomainDomainV2)
	c.load(regSI, regBP, childDomainAuthorityV2)
	c.imm32(regDX, uint32(c.v.ownerKind))
	c.load(regCX, regBP, childDomainHandleV2)
	c.load(regR8, regBP, childDomainGenerationV2)
	c.load(9, regBP, childDomainRowV2)
	c.emit(0xe8)
	result.QueryRel32 = uint32(len(c.code))
	c.u32(0)
	c.test(regAX)
	c.jne("fatal")
	emitChildDomainUnchangedV2(c, true)
	emitChildDomainPairV2(c, false)
	c.zero32(regAX)
	c.load(regDX, regBP, childDomainDomainV2)
	c.load(regCX, regBP, childDomainAuthorityV2)
	c.epilogue()
}

func emitChildDomainRollbackV2(c *childDomainEmitterV2) {
	emitChildDomainPrologueV2(c, false)
	emitChildDomainIdentityV2(c, "stale")
	emitChildDomainInitializingV2(c, "stale")
	emitChildDomainControlV2(c, c.v.rollback, "stale")
	emitChildDomainLivePairV2(c, "stale")
	emitChildDomainAllocationZeroV2(c)
	emitChildDomainCloseCallV2(c)
	c.test(regAX)
	c.jne("fatal") // an unpublished zero-allocation domain admits only raw OK
	emitChildDomainUnchangedV2(c, true)
	emitChildDomainPairV2(c, true)
	emitChildDomainEmptyV2(c)
}

func emitChildDomainCloseV2(c *childDomainEmitterV2) {
	emitChildDomainPrologueV2(c, false)
	emitChildDomainIdentityV2(c, "stale")
	c.load(regAX, 10, childDomainUnionV2+16)
	c.load(regDX, regBP, childDomainHandleV2)
	c.cmp(regAX, regDX)
	c.jne("stale") // local ActorRef/TaskHandle, route zero
	c.load(regAX, 10, childDomainUnionV2+24)
	c.load(regDX, regBP, childDomainGenerationV2)
	c.cmp(regAX, regDX)
	c.jne("stale")
	emitChildDomainControlV2(c, []uint64{childDomainRequestedV2}, "stale")
	emitChildDomainLivePairV2(c, "fatal")
	emitChildDomainAllocationZeroV2(c)
	// Take the unique close lease. A lost race wrote nothing.
	c.load(regAX, regBP, childDomainControlV2)
	c.mov(regCX, regAX)
	c.arithmetic(0, regCX, childDomainClaimedV2-childDomainRequestedV2)
	c.cas(10, childDomainUnionV2, regCX)
	c.jne("stale")
	c.store(regBP, childDomainControlV2, regCX)
	emitChildDomainCloseCallV2(c)
	closed, retry := c.fresh("closed"), c.fresh("retry")
	c.test(regAX)
	c.je(closed)
	for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
		runtimeabi.MemoryRuntimeV2StatusBusy, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
	} {
		c.arithmetic(7, regAX, int32(status))
		c.je(retry)
	}
	c.branch("fatal", 0xe9)

	c.label(retry)
	emitChildDomainUnchangedV2(c, false)
	emitChildDomainPairV2(c, false)
	c.load(regAX, regBP, childDomainControlV2)
	c.mov(regCX, regAX)
	c.arithmetic(5, regCX, childDomainClaimedV2-childDomainRequestedV2)
	c.cas(10, childDomainUnionV2, regCX)
	c.jne("fatal")
	c.load(regAX, regBP, childDomainStatusV2)
	c.zero32(regDX)
	c.zero32(regCX)
	c.epilogue()

	c.label(closed)
	emitChildDomainUnchangedV2(c, false)
	emitChildDomainPairV2(c, true)
	emitChildDomainEmptyV2(c)
}

func emitChildDomainTailsV2(c *childDomainEmitterV2, result *ChildDomainBindingCodeV2) {
	for _, tail := range []struct {
		label  string
		status runtimeabi.MemoryRuntimeV2StatusCode
	}{
		{"invalid_argument", runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{"stale", runtimeabi.MemoryRuntimeV2StatusStaleHandle},
	} {
		c.label(tail.label)
		c.imm32(regAX, uint32(tail.status))
		c.zero32(regDX)
		c.zero32(regCX)
		c.epilogue()
	}
	c.label("domain_close")
	c.emit(0xe9)
	result.DomainCloseRel32 = uint32(len(c.code))
	c.u32(0)
	c.label("fatal")
	c.emit(0xfc, 0xe9) // fatal exits unconditionally, even with a frame live
	result.FatalRel32 = uint32(len(c.code))
	c.u32(0)
}
