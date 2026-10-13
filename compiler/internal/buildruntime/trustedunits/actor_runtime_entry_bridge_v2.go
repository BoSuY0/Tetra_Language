package trustedunits

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// ActorRuntimeEntryBridgeSymbolV2 is a private, pre-worker-attach entry call.
// RDI is the retained Kernel/Memory entry frame, not an arbitrary source view.
// The caller must authenticate the exact entry stub and same-image call edge.
const ActorRuntimeEntryBridgeSymbolV2 = "__rtm_actor_runtime_entry_bridge_v2"

// ActorRuntimeEntrySourceSymbolV2 is the bridge-owned, one-use per-run record.
// Only this Code writes it. A reader must still recheck the live Runtime row,
// typed-owner directory, and mapped Actor bytes before using it as evidence.
const ActorRuntimeEntrySourceSymbolV2 = "__rtm_actor_runtime_entry_source_v2"

const (
	actorRuntimeEntryBridgeModuleV2 = "__tetra_actor_runtime_entry_bridge_v2"
	actorRuntimeEntrySourceBytesV2  = 128

	actorRuntimeBridgeProcessDomainOffsetV2    = int32(0)
	actorRuntimeBridgeProcessAuthorityOffsetV2 = int32(8)
	actorRuntimeBridgeRuntimeGlobalOffsetV2    = int32(568)
	actorRuntimeBridgeRuntimeArenaOffsetV2     = int32(600)
	actorRuntimeBridgeRuntimeGlobalMaskV2      = int32(144)
)

// BuildActorRuntimeEntryBridgeObjectV2 derives an Actor root from the actual
// bound Runtime arena in the retained entry frame. It uses first-publication
// generation 1 only after checking that Runtime row 0 is active and row 2 is
// virgin; the root stage independently authenticates and claims row 2. A
// successful bridge publishes its own exact source record last. It does not
// publish admission, terminal evidence, or a selected entry route.
func BuildActorRuntimeEntryBridgeObjectV2() (*tobj.Object, error) {
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1,
	)
	if !ok || shape.ArenaBytes != 3_670_016 || shape.RowBytes != 896 ||
		shape.RowCount != 4096 || shape.LayoutDigest == ([32]byte{}) ||
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 != 4096 {
		return nil, fmt.Errorf("Actor entry bridge: closed source shape changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, fmt.Errorf("Actor entry bridge profile: %w", err)
	}
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var invalid []int
	// Entry RSP is 8 mod 16. Five pushes align each nested SysV call.
	e.PushRbp()
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.Emit(0xfc)             // cld for the physical Memory ABI
	e.Emit(0x4d, 0x85, 0xff) // test r15,r15: worker not yet attached
	invalid = append(invalid, e.JnzRel32())
	e.Emit(0x49, 0x89, 0xfc) // mov r12,rdi: retained frame
	e.Emit(0x4d, 0x85, 0xe4) // test r12,r12
	invalid = append(invalid, e.JzRel32())
	e.Emit(0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0) // test r12,63
	invalid = append(invalid, e.JnzRel32())
	e.Emit(0x4c, 0x89, 0xe0) // mov rax,r12
	e.AddRaxImm32(actorRuntimeBridgeRuntimeArenaOffsetV2 + 8)
	invalid = append(invalid, e.JbRel32())
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	for _, offset := range []int32{
		actorRuntimeBridgeProcessDomainOffsetV2,
		actorRuntimeBridgeProcessAuthorityOffsetV2,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		invalid = append(invalid, e.JzRel32())
	}
	e.MovRaxFromRdiDisp(actorRuntimeBridgeRuntimeArenaOffsetV2)
	e.Emit(0x49, 0x89, 0xc5) // mov r13,rax: actual bound Runtime arena
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
	invalid = append(invalid, e.JnzRel32())
	e.AddRaxImm32(runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2)
	invalid = append(invalid, e.JbRel32())
	e.MovRaxFromRdiDisp(actorRuntimeBridgeRuntimeGlobalOffsetV2)
	e.Emit(0x49, 0x89, 0xc6) // mov r14,rax
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())
	e.Emit(0x48, 0xa9, 0x3f, 0, 0, 0) // test rax,63
	invalid = append(invalid, e.JnzRel32())
	e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	e.MovRaxFromRdiDisp(actorRuntimeBridgeRuntimeGlobalMaskV2)
	e.CmpRaxImm32(0x0e) // V1 has bound the first three owner classes
	invalid = append(invalid, e.JnzRel32())
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(2) // Runtime handle 1 ACTIVE
	invalid = append(invalid, e.JnzRel32())
	e.MovRaxFromRdiDisp(8)
	e.CmpRaxImm32(1)
	invalid = append(invalid, e.JnzRel32())
	for _, offset := range []int32{16, 24} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		invalid = append(invalid, e.JzRel32())
	}
	// The new Runtime handle is row index 2, which must be virgin. The root
	// stage repeats the complete row check and owns the one-way claim.
	e.AddRdiImm32(128)
	e.MovRaxFromRdiDisp(0)
	e.MovRdxImm64(2 << 32)
	e.CmpRaxRdx()
	invalid = append(invalid, e.JnzRel32())
	for offset := int32(8); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		invalid = append(invalid, e.JnzRel32())
	}
	// Own-Data LEA, not a caller pointer, is the only source-record base.
	e.Emit(0x48, 0x8d, 0x1d, 0, 0, 0, 0) // lea rbx,[rip+source record]
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4),
	})
	e.XorEaxEax()
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0b) // lock cmpxchg qword [rbx],rcx
	invalid = append(invalid, e.JnzRel32())

	// The bridge sets the first-use generation in closed Code. No runtime
	// caller supplies or truncates RCX. The stage uses the real Memory open
	// and Actor typed-owner binder before it returns the mapping base.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovRaxFromRdiDisp(actorRuntimeBridgeProcessAuthorityOffsetV2)
	e.MovRsiRax()
	e.MovRaxFromRdiDisp(actorRuntimeBridgeProcessDomainOffsetV2)
	e.MovRdiRax()
	e.Emit(0x4c, 0x89, 0xea) // mov rdx,r13
	e.MovEcxImm32(1)
	stageAt := e.CallRel32()
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(stageAt),
		Name: ActorRuntimeRootBootstrapSymbolV2,
	})
	e.TestRaxRax()
	stageFailed := e.JzRel32()
	e.Emit(0x48, 0x89, 0xc5) // mov rbp,rax: Actor base
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	corrupt := []int{e.JnzRel32()}
	e.AddRaxImm32(int32(shape.ArenaBytes))
	corrupt = append(corrupt, e.JbRel32())
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.AddRdiImm32(128)
	e.MovEaxFromRdiDisp(0)
	e.CmpEaxImm32(2)
	corrupt = append(corrupt, e.JnzRel32())
	e.MovRaxFromRdiDisp(8)
	e.CmpRaxImm32(1)
	corrupt = append(corrupt, e.JnzRel32())
	for _, offset := range []int32{16, 24} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		corrupt = append(corrupt, e.JzRel32())
	}
	// Source record: control0, Actor tuple8..31, Runtime tuple32..79,
	// exact physical layout digest80..111, reserved112..127. Publish the
	// control word last. The page-aligned Actor base is never caller supplied.
	e.Emit(0x48, 0x89, 0xe8) // mov rax,rbp
	actorRuntimeBridgeStoreSourceWordV2(e, 8)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{16, uint64(shape.ArenaBytes)}, {24, 1}, {40, 1},
	} {
		e.MovRaxImm64(field.value)
		actorRuntimeBridgeStoreSourceWordV2(e, field.offset)
	}
	e.Emit(0x4c, 0x89, 0xe8) // mov rax,r13
	actorRuntimeBridgeStoreSourceWordV2(e, 32)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.AddRdiImm32(128)
	for _, field := range []struct{ from, to int32 }{{16, 48}, {24, 56}} {
		e.MovRaxFromRdiDisp(field.from)
		actorRuntimeBridgeStoreSourceWordV2(e, field.to)
	}
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	for _, field := range []struct{ from, to int32 }{{0, 64}, {8, 72}} {
		e.MovRaxFromRdiDisp(field.from)
		actorRuntimeBridgeStoreSourceWordV2(e, field.to)
	}
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(
			shape.LayoutDigest[word*8 : (word+1)*8],
		))
		actorRuntimeBridgeStoreSourceWordV2(e, int32(80+word*8))
	}
	// RuntimeGlobal gains the fourth owner only after the real typed-owner
	// binder returned. The selected V2 profile/root must already be 0x0f/0x1e.
	e.Emit(0x4c, 0x89, 0xf7) // mov rdi,r14
	e.MovRaxImm64(0x0f)
	e.MovMem64RdiDispRax(actorRuntimeBridgeRuntimeGlobalMaskV2)
	e.MovRaxImm64(2)
	e.Emit(0x48, 0x87, 0x03) // xchg qword [rbx],rax: release publication
	e.CmpRaxImm32(1)
	corrupt = append(corrupt, e.JnzRel32())
	e.XorEaxEax()
	success := e.JmpRel32()
	failed := len(e.Buf)
	e.MovEaxImm32(1) // preflight/replay/stage failure; guard is never reset
	returnAt := len(e.Buf)
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.PopRbp()
	e.Ret()
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b) // an acquired resource cannot be reported as absent
	for _, edge := range []struct{ at, target int }{
		{stageFailed, failed}, {success, returnAt},
	} {
		if err := x64.PatchRel32(e.Buf, edge.at, edge.target); err != nil {
			return nil, fmt.Errorf("Actor entry bridge branch: %w", err)
		}
	}
	for _, at := range invalid {
		if err := x64.PatchRel32(e.Buf, at, failed); err != nil {
			return nil, fmt.Errorf("Actor entry bridge preflight branch: %w", err)
		}
	}
	for _, at := range corrupt {
		if err := x64.PatchRel32(e.Buf, at, trap); err != nil {
			return nil, fmt.Errorf("Actor entry bridge acquired-state branch: %w", err)
		}
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: actorRuntimeEntryBridgeModuleV2,
		CompilerVersion:    "tetra-actor-runtime-entry-bridge-v2",
		RequirementProfile: &profile,
		Code:               e.Buf, Data: make([]byte, actorRuntimeEntrySourceBytesV2),
		Symbols: []tobj.Symbol{
			{
				Name:         ActorRuntimeEntryBridgeSymbolV2,
				Section:      tobj.SymbolSectionCodeV1,
				HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
			},
			{
				Name:    ActorRuntimeEntrySourceSymbolV2,
				Section: tobj.SymbolSectionDataV1,
			},
		},
		Relocs: relocs,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Actor entry bridge object: %w", err)
	}
	return object, nil
}

func actorRuntimeBridgeStoreSourceWordV2(e *x64.Emitter, offset int32) {
	e.Emit(0x48, 0x89, 0x83) // mov [rbx+disp32],rax
	var displacement [4]byte
	binary.LittleEndian.PutUint32(displacement[:], uint32(offset))
	e.Emit(displacement[:]...)
}

// ValidateActorRuntimeEntryBridgeObjectV2 rejects any Code, Data, symbol,
// relocation or requirement substitution. Source origin remains a linker and
// entry-edge obligation; this constructor does not grant it.
func ValidateActorRuntimeEntryBridgeObjectV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("Actor entry bridge object is missing")
	}
	want, err := BuildActorRuntimeEntryBridgeObjectV2()
	if err != nil {
		return err
	}
	actualWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(actualWire, wantWire) {
		return fmt.Errorf("Actor entry bridge differs from the closed constructor")
	}
	return nil
}
