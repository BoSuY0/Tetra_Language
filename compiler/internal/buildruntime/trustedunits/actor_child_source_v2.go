package trustedunits

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// actorChildSourceCodeV2 emits only private, exact-origin Data and CALL sites.
// The final linker still must authenticate each same-image target and the
// retained-main incoming edge. Neither a relocation nor these checks grants a
// source record authority on its own.
type actorChildSourceCodeV2 struct {
	e      *x64.Emitter
	relocs []tobj.Reloc
}

func (c *actorChildSourceCodeV2) ownRecordV2() {
	c.e.Emit(0x48, 0x8d, 0x1d, 0, 0, 0, 0) // lea rbx,[rip+own Data]
	c.relocs = append(c.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(c.e.Buf) - 4),
	})
}

func (c *actorChildSourceCodeV2) bridgeSourceV2() {
	c.e.Emit(0x4c, 0x8d, 0x25, 0, 0, 0, 0) // lea r12,[rip+bridge Data]
	c.relocs = append(c.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(c.e.Buf) - 4),
		Name: ActorRuntimeEntrySourceSymbolV2,
	})
}

func (c *actorChildSourceCodeV2) callV2(name string) {
	at := c.e.CallRel32()
	c.relocs = append(c.relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: name,
	})
}

func (c *actorChildSourceCodeV2) ownWordV2(offset int32) {
	c.e.Emit(0x48, 0x89, 0xdf) // mov rdi,rbx
	c.e.MovRaxFromRdiDisp(offset)
}

func (c *actorChildSourceCodeV2) bridgeWordV2(offset int32) {
	c.e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	c.e.MovRaxFromRdiDisp(offset)
}

func (c *actorChildSourceCodeV2) storeOwnWordV2(offset int32) {
	c.e.Emit(0x48, 0x89, 0xdf) // mov rdi,rbx
	c.e.MovMem64RdiDispRax(offset)
}

func (c *actorChildSourceCodeV2) publishOwnStateV2(state runtimeabi.ActorChildSourceStateV2) {
	c.e.MovRaxImm64(uint64(state))
	c.e.Emit(0x48, 0x87, 0x83) // xchg qword [rbx+control],rax
	actorChildSourceDispV2(c.e, runtimeabi.ActorChildSourceControlOffsetV2)
}

func actorChildSourceDispV2(e *x64.Emitter, displacement int32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(displacement))
	e.Emit(raw[:]...)
}

func actorChildSourcePatchV2(e *x64.Emitter, at, target int) error {
	if err := x64.PatchRel32(e.Buf, at, target); err != nil {
		return fmt.Errorf("Actor child source branch: %w", err)
	}
	return nil
}

func actorChildSourcePatchManyV2(e *x64.Emitter, edges []int, target int) error {
	for _, edge := range edges {
		if err := actorChildSourcePatchV2(e, edge, target); err != nil {
			return err
		}
	}
	return nil
}

func actorChildSourceJbeV2(e *x64.Emitter) int {
	e.Emit(0x0f, 0x86, 0, 0, 0, 0)
	return len(e.Buf) - 4
}

// actorChildSourceSeparateOwnV2 checks that the exact own 128-byte Data record
// is numerically disjoint from [RAX,RAX+extent). General alias freedom is a
// final mapped-origin proof, not a property of this arithmetic check.
func actorChildSourceSeparateOwnV2(e *x64.Emitter, extent int32) ([]int, error) {
	var invalid []int
	e.Emit(0x48, 0x89, 0xc2) // mov rdx,rax: foreign base
	e.AddRaxImm32(extent)
	invalid = append(invalid, e.JbRel32()) // overflow
	e.Emit(0x48, 0x8d, 0x8b)               // lea rcx,[rbx+128]
	actorChildSourceDispV2(e, runtimeabi.ActorChildSourceRecordBytesV2)
	e.Emit(0x48, 0x39, 0xc3) // cmp rbx,rax: own_base >= foreign_end
	after := e.JaeRel32()
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx,rdx: own_end <= foreign_base
	before := actorChildSourceJbeV2(e)
	invalid = append(invalid, e.JmpRel32())
	for _, edge := range []int{after, before} {
		if err := actorChildSourcePatchV2(e, edge, len(e.Buf)); err != nil {
			return nil, err
		}
	}
	return invalid, nil
}
