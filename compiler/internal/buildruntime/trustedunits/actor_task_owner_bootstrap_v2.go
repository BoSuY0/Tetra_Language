package trustedunits

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// ActorTaskOwnerBootstrapSymbolV2 is a private, versioned bootstrap entry.
// Its caller supplies the complete generation of active Runtime handle 3 in
// RDI. It returns the new composite mapping base in RAX, or zero on failure.
// A successful caller must retain the base and unmap the complete original
// extent once, at Actor/Task terminal rank 1. This constructor does not grant
// that caller authority or publish Actor admission.
const ActorTaskOwnerBootstrapSymbolV2 = "__rtm_actor_task_owner_bootstrap_v2"

const actorTaskOwnerBootstrapModuleV2 = "__tetra_actor_task_owner_bootstrap_v2"

// BuildActorTaskOwnerBootstrapObjectV2 emits the native owner producer. It
// creates exactly one anonymous, private 896-by-4096 mapping, initializes the
// five canonical words in every Actor/Task row, then binds that same base and the
// complete Runtime generation through the real Memory typed-owner ABI. The
// caller must prove its Runtime-generation source and own the terminal unmap.
// This object is not selected by the current RTM-v1 profile.
func BuildActorTaskOwnerBootstrapObjectV2() (*tobj.Object, error) {
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1,
	)
	if !ok || shape.ArenaBytes != 3_670_016 || shape.RowBytes != 896 ||
		shape.RowCount != 4096 || shape.OwnerKindMask != 6 ||
		shape.StateOffset != 8 || shape.GenerationOffset != 0 ||
		shape.DomainOffset != 464 || shape.AuthorityOffset != 472 ||
		shape.ResolverProfile != 1 {
		return nil, fmt.Errorf("Actor/Task owner bootstrap: closed composite shape changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, fmt.Errorf("Actor/Task owner bootstrap profile: %w", err)
	}
	e := &x64.Emitter{}
	var relocations []tobj.Reloc
	// Three pushes and a 112-byte frame leave RSP 16-aligned at the call.
	e.PushRbp()
	e.PushR12()
	e.PushR13()
	e.SubRspImm32(112)
	e.Emit(0xfc)             // cld
	e.Emit(0x49, 0x89, 0xfd) // mov r13,rdi: complete Runtime generation
	e.Emit(0x4d, 0x85, 0xed) // test r13,r13
	badGeneration := e.JzRel32()
	e.Emit(0x49, 0x83, 0xfd, 0xff) // cmp r13,-1: generation cannot wrap
	maxGeneration := e.JzRel32()

	appendActorTaskGuardLEAV2(e, &relocations)
	e.Emit(0x31, 0xc0) // xor eax,eax
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // lock cmpxchg [r10],ecx
	usedGuard := e.JnzRel32()

	// mmap(NULL, exact length, RW, PRIVATE|ANONYMOUS, -1, 0).
	e.Emit(0x31, 0xff) // xor edi,edi
	e.MovEsiImm32(shape.ArenaBytes)
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8,-1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d,r9d
	e.MovEaxImm32(9)
	e.Emit(0x0f, 0x05)       // syscall
	e.Emit(0x48, 0x85, 0xc0) // test rax,rax
	mmapError := e.JlRel32()
	e.Emit(0x49, 0x89, 0xc4) // mov r12,rax
	zeroBase := e.JzRel32()
	e.Emit(0x49, 0xf7, 0xc4, 0xff, 0x0f, 0, 0) // test r12,4095
	unalignedBase := e.JnzRel32()

	// Anonymous mmap guarantees all other bytes are zero. Initialize the five
	// persistent row words used by NewActorTaskRegistryV1 before publication.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovEcxImm32(shape.RowCount)
	e.MovRaxImm64(1)       // Slot.Generation and JoinGeneration
	e.MovRdxImm64(0x10000) // FREE/NONE/1 lifecycle word
	e.MovR8dImm32(0x10)    // IDLE/NONE/1 waiter word
	e.MovR9dImm32(0x100)   // EMPTY/IDLE/1 completion word
	loop := len(e.Buf)
	e.Emit(0x48, 0x89, 0x07)                   // mov [rdi],rax
	e.Emit(0x48, 0x89, 0x57, 0x08)             // mov [rdi+8],rdx
	e.Emit(0x4c, 0x89, 0x47, 0x60)             // mov [rdi+96],r8
	e.Emit(0x4c, 0x89, 0x8f, 0x68, 0x01, 0, 0) // mov [rdi+360],r9
	e.Emit(0x48, 0x89, 0x87, 0, 0x02, 0, 0)    // mov [rdi+512],rax
	e.AddRdiImm32(int32(shape.RowBytes))
	e.Emit(0xff, 0xc9) // dec ecx
	loopBack := e.JnzRel32()

	// The 96-byte ABI descriptor is private stack data. Its base is the mmap
	// result, not a caller-provided pointer. The binder rechecks Runtime handle
	// 3 and its full generation under the Memory registry lock.
	fields := [12]uint64{
		uint64(runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2)<<32 |
			uint64(runtimeabi.MemoryTypedOwnerDirectoryABIVersionV2),
		uint64(shape.OwnerKindMask)<<32 | uint64(shape.ResolverClass),
		0, // filled from the actual mmap base
		0, // filled from the complete Runtime handle-3 generation
		uint64(shape.RowBytes)<<32 | uint64(shape.ArenaBytes),
		uint64(shape.StateOffset)<<32 | uint64(shape.RowCount),
		uint64(shape.DomainOffset)<<32 | uint64(shape.GenerationOffset),
		uint64(shape.ResolverProfile)<<32 | uint64(shape.AuthorityOffset),
	}
	for word := 0; word < 4; word++ {
		fields[8+word] = binary.LittleEndian.Uint64(
			shape.LayoutDigest[word*8 : (word+1)*8],
		)
	}
	for word, value := range fields {
		if word == 2 {
			e.Emit(0x4c, 0x89, 0xe0) // mov rax,r12
		} else if word == 3 {
			e.Emit(0x4c, 0x89, 0xe8) // mov rax,r13
		} else {
			e.MovRaxImm64(value)
		}
		e.MovMem64RspDispRax(int32(word * 8))
	}
	e.Emit(0x48, 0x89, 0xe7) // mov rdi,rsp
	e.MovEsiImm32(runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2)
	callAt := e.CallRel32()
	relocations = append(relocations, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(callAt),
		Name: runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol,
	})
	e.TestEaxEax()
	bindFailed := e.JnzRel32()

	appendActorTaskGuardLEAV2(e, &relocations)
	e.MovEaxImm32(2)
	e.Emit(0x41, 0x87, 0x02) // xchg [r10],eax: publish one-shot completion
	e.CmpEaxImm32(1)
	guardCorrupt := e.JnzRel32()
	e.Emit(0x4c, 0x89, 0xe0) // mov rax,r12: only success exposes base
	successReturn := e.JmpRel32()

	cleanup := len(e.Buf)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovEsiImm32(shape.ArenaBytes)
	e.MovEaxImm32(11)
	e.Emit(0x0f, 0x05) // munmap the one complete original mapping
	e.TestEaxEax()
	cleanupCorrupt := e.JnzRel32()
	failure := len(e.Buf)
	e.Emit(0x31, 0xc0) // xor eax,eax; guard stays claimed after any failure
	commonReturn := len(e.Buf)
	e.AddRspImm32(112)
	e.PopR13()
	e.PopR12()
	e.PopRbp()
	e.Ret()
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b) // cleanup or one-shot-state corruption is fatal

	for _, edge := range []struct{ at, target int }{
		{badGeneration, failure}, {maxGeneration, failure},
		{usedGuard, failure}, {mmapError, failure},
		{zeroBase, cleanup}, {unalignedBase, cleanup},
		{loopBack, loop}, {bindFailed, cleanup},
		{guardCorrupt, trap}, {cleanupCorrupt, trap},
		{successReturn, commonReturn},
	} {
		if err := x64.PatchRel32(e.Buf, edge.at, edge.target); err != nil {
			return nil, fmt.Errorf("Actor/Task owner bootstrap branch: %w", err)
		}
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: actorTaskOwnerBootstrapModuleV2,
		CompilerVersion:    "tetra-actor-task-owner-bootstrap-v2",
		RequirementProfile: &profile,
		Code:               e.Buf, Data: make([]byte, 8),
		Symbols: []tobj.Symbol{{
			Name:         ActorTaskOwnerBootstrapSymbolV2,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
		}},
		Relocs: relocations,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Actor/Task owner bootstrap object: %w", err)
	}
	return object, nil
}

func appendActorTaskGuardLEAV2(e *x64.Emitter, relocations *[]tobj.Reloc) {
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0) // lea r10,[rip+private one-shot guard]
	*relocations = append(*relocations, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4),
	})
}

// ValidateActorTaskOwnerBootstrapObjectV2 matches the complete versioned
// constructor wire. It does not prove the object's source or caller origin.
func ValidateActorTaskOwnerBootstrapObjectV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("Actor/Task owner bootstrap object is missing")
	}
	want, err := BuildActorTaskOwnerBootstrapObjectV2()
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
		return fmt.Errorf("Actor/Task owner bootstrap differs from the closed constructor")
	}
	return nil
}
