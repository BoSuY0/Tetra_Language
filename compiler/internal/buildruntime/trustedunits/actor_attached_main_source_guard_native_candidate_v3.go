package trustedunits

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This is a pure source-emission primitive. It grants no Code origin, syscall
// role, permit, runtime state, sealed record, or native patch authority. Each
// authentic caller first verifies its incoming E8 and complete source closure.
// The closed candidate replays the whole caller, including these instructions.
// Callers patch RefusalBranches in their own source before authentication.
// R12 becomes the actual retained frame. R15, RBX, RBP, R13 and R14 are preserved.
// Other caller-saved registers are scratch. No Memory-owned control is decoded.
type ActorAttachedMainGuardEmissionV3 struct {
	Relocations     []tobj.Reloc
	RefusalBranches []int
	Facts           ActorAttachedMainGuardFactsV3
}

// Detached scalar instruction observations are descriptive and grant no
// origin. There is no source address, caller frame offset, target map or setter.
type ActorAttachedMainGuardFactsV3 struct {
	InstructionOffset, CodeEndOffset                                    uint32
	FrameInstructionOffset, FrameDisplacementOffset, RetainedFrameDelta uint32
	KernelGlobalInstructionOffset, KernelGlobalDisplacementOffset       uint32
	RawFSSyscallOffset, FirstFSReadOffset                               uint32
	FSReadInstructionOffsets                                            [7]uint32
	BindingStateLoadOffset, FinalBindingStateLoadOffset                 uint32
	R15CompareOffset                                                    uint32
}

// The actual source01..05 chain has coordinator CALL8+pushes40, followed by
// source CALL8+pushes40. These constructors add no scratch before this guard.
func EmitActorChildAttachedMainGuardV3(e *x64.Emitter) (ActorAttachedMainGuardEmissionV3, error) {
	return emitActorAttachedMainGuardV3(e, 96)
}

// The genuine entry CALL8 and coordinator pushes40 place its frame at+48.
func EmitActorCoordinatorAttachedMainGuardV3(
	e *x64.Emitter,
) (ActorAttachedMainGuardEmissionV3, error) {
	return emitActorAttachedMainGuardV3(e, 48)
}

// The actual source06 adds32 local bytes after its five pushes. Its fixed
// chain is coordinator48+source CALL8+pushes40+scratch32, giving frame+128.
func EmitActorDeadlineAttachedMainGuardV3(
	e *x64.Emitter,
) (ActorAttachedMainGuardEmissionV3, error) {
	return emitActorAttachedMainGuardV3(e, 128)
}

type actorAttachedMainGuardEmitterV3 struct {
	e   *x64.Emitter
	out ActorAttachedMainGuardEmissionV3
}

func emitActorAttachedMainGuardV3(
	e *x64.Emitter,
	frameDelta uint32,
) (ActorAttachedMainGuardEmissionV3, error) {
	if e == nil || len(e.Buf) > math.MaxInt32 || runtimeabi.WorkerBindingBytesV1 != 192 ||
		runtimeabi.WorkerLocalBytesV1 != 192 || runtimeabi.KernelRuntimeGlobalBytesV1 > math.MaxInt32 {
		return ActorAttachedMainGuardEmissionV3{}, fmt.Errorf(
			"attached main guard v3: actual emitter or fixed geometry absent",
		)
	}
	c := actorAttachedMainGuardEmitterV3{e: e}
	f := &c.out.Facts
	f.InstructionOffset = uint32(len(e.Buf))
	f.FrameInstructionOffset = uint32(len(e.Buf))
	c.mem(0x8d, 12, 4, int32(frameDelta))
	f.FrameDisplacementOffset = uint32(len(e.Buf) - 4)
	f.RetainedFrameDelta = frameDelta
	e.Emit(0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0)
	c.reject(e.JnzRel32())
	c.mem(0x8d, 0, 12, 1152)
	c.compare(0, 12)
	c.reject(c.belowOrEqual())
	// Exact raw installed FS is checked before any FS-relative load. Scratch56
	// belongs to this retained1152-byte entry frame; no stack delta is added.
	e.MovEdiImm32(0x1003)
	c.mem(0x8d, 6, 12, 56)
	e.MovEaxImm32(158)
	f.RawFSSyscallOffset = uint32(len(e.Buf))
	e.Syscall()
	e.TestRaxRax()
	c.reject(e.JnzRel32())
	c.load(0, 12, 40)
	c.nonzero(0)
	e.Emit(0x48, 0xa9, 0xff, 0x01, 0, 0)
	c.reject(e.JnzRel32())
	c.same(12, 56, 12, 40)
	// Derive main rows only from the exact constructor-owned ordinary Global.
	// A mutable frame/capture pointer is compared before any Global row read.
	f.KernelGlobalInstructionOffset = uint32(len(e.Buf))
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	f.KernelGlobalDisplacementOffset = uint32(len(e.Buf) - 4)
	c.out.Relocations = append(c.out.Relocations, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: f.KernelGlobalDisplacementOffset, Name: "__tetra_kernel_runtime_global_v1"})
	c.load(0, 12, 568)
	c.equal(0, 10)
	c.mem(0x8d, 0, 10, int32(runtimeabi.KernelRuntimeGlobalBytesV1))
	c.compare(0, 10)
	c.reject(c.belowOrEqual())
	c.mem(0x8d, 8, 10, int32(runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1))
	c.mem(0x8d, 9, 10, int32(runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1))
	for _, pointer := range []struct {
		frame int32
		reg   byte
	}{{128, 8}, {136, 9}, {144, 10}} {
		c.load(0, 12, pointer.frame)
		c.equal(0, pointer.reg)
	}
	f.R15CompareOffset = uint32(len(e.Buf))
	c.equal(15, 9)
	c.word(10, 0, 0)
	c.word(10, 144, 15)
	for _, field := range []struct {
		base   byte
		offset int32
		value  uint32
	}{{8, 0, 1}, {8, 4, 192}, {8, 12, 1}, {9, 76, 1}, {9, 80, 192}, {9, 84, 0}} {
		c.word32(field.base, field.offset, field.value)
	}
	f.BindingStateLoadOffset = uint32(len(e.Buf))
	c.word32(8, 8, 4)
	c.word(8, 16, 0)
	c.word(8, 24, 1)
	c.word(8, 32, 1)
	c.word(8, 72, 1)
	c.word(8, 184, 0)
	c.same(8, 40, 12, 40)
	c.load(0, 8, 56)
	c.equal(0, 9)
	c.same(8, 64, 12, 0)
	c.load(0, 9, 0)
	c.equal(0, 9)
	c.load(0, 9, 8)
	c.equal(0, 10)
	c.load(0, 9, 16)
	c.equal(0, 8)
	c.word(9, 24, 1)
	c.same(9, 88, 12, 0)
	f.FirstFSReadOffset = uint32(len(e.Buf))
	for index, field := range []struct {
		tls, baseOffset int32
		base            byte
	}{{0, 40, 12}, {24, 0, 12}, {32, 0, 9}, {8, 48, 8}, {8, 56, 9}, {368, 176, 8}} {
		f.FSReadInstructionOffsets[index] = uint32(len(e.Buf))
		e.Emit(0x64, 0x48, 0x8b, 0x04, 0x25)
		e.Buf = binary.LittleEndian.AppendUint32(e.Buf, uint32(field.tls))
		c.nonzero(0)
		c.load(2, field.base, field.baseOffset)
		e.CmpRaxRdx()
		c.reject(e.JnzRel32())
	}
	f.FSReadInstructionOffsets[6] = uint32(len(e.Buf))
	e.Emit(0x64, 0x48, 0x8b, 0x04, 0x25, 16, 0, 0, 0)
	e.CmpRaxImm32(1)
	c.reject(e.JnzRel32())
	f.FinalBindingStateLoadOffset = uint32(len(e.Buf))
	c.word32(8, 8, 4)
	c.word(10, 0, 0)
	f.CodeEndOffset = uint32(len(e.Buf))
	if uint64(f.CodeEndOffset) > math.MaxInt32 {
		return ActorAttachedMainGuardEmissionV3{}, fmt.Errorf(
			"attached main guard v3: Code extent exceeds signed rel32",
		)
	}
	return c.out, nil
}

func (c *actorAttachedMainGuardEmitterV3) reject(at int) {
	c.out.RefusalBranches = append(c.out.RefusalBranches, at)
}
func (c *actorAttachedMainGuardEmitterV3) belowOrEqual() int {
	c.e.Emit(0x0f, 0x86, 0, 0, 0, 0)
	return len(c.e.Buf) - 4
}
func (c *actorAttachedMainGuardEmitterV3) load(reg, base byte, offset int32) {
	c.mem(0x8b, reg, base, offset)
}
func (c *actorAttachedMainGuardEmitterV3) mem(op, reg, base byte, offset int32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	c.e.Emit(rex, op, 0x80|(reg&7)<<3|(base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.e.Buf = binary.LittleEndian.AppendUint32(c.e.Buf, uint32(offset))
}
func (c *actorAttachedMainGuardEmitterV3) compare(left, right byte) {
	rex := byte(0x48)
	if right >= 8 {
		rex |= 4
	}
	if left >= 8 {
		rex |= 1
	}
	c.e.Emit(rex, 0x39, 0xc0|(right&7)<<3|(left&7))
}
func (c *actorAttachedMainGuardEmitterV3) equal(left, right byte) {
	c.compare(left, right)
	c.reject(c.e.JnzRel32())
}
func (c *actorAttachedMainGuardEmitterV3) nonzero(reg byte) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 5
	}
	c.e.Emit(rex, 0x85, 0xc0|(reg&7)<<3|(reg&7))
	c.reject(c.e.JzRel32())
}
func (c *actorAttachedMainGuardEmitterV3) word(base byte, offset int32, value uint64) {
	c.load(0, base, offset)
	c.e.MovRdxImm64(value)
	c.e.CmpRaxRdx()
	c.reject(c.e.JnzRel32())
}
func (c *actorAttachedMainGuardEmitterV3) word32(base byte, offset int32, value uint32) {
	rex := byte(0x40)
	if base >= 8 {
		rex |= 1
	}
	if rex != 0x40 {
		c.e.Emit(rex)
	}
	c.e.Emit(0x8b, 0x80|(base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.e.Buf = binary.LittleEndian.AppendUint32(c.e.Buf, uint32(offset))
	c.e.MovEdxImm32(value)
	c.e.CmpRaxRdx()
	c.reject(c.e.JnzRel32())
}

func (c *actorAttachedMainGuardEmitterV3) same(
	base byte,
	offset int32,
	other byte,
	otherOffset int32,
) {
	c.load(0, base, offset)
	c.load(2, other, otherOffset)
	c.e.CmpRaxRdx()
	c.reject(c.e.JnzRel32())
}
