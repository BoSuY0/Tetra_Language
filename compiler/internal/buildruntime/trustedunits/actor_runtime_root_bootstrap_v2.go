package trustedunits

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// ActorRuntimeRootBootstrapSymbolV2 is a private bootstrap stage. RDI and RSI
// are the authenticated process-domain pair returned by the coordinator, RDX
// is the bound 4,096-byte Runtime owner arena, and RCX is the complete, new
// Runtime handle-3 generation. The caller must establish these origins. RAX
// returns the Actor/Task composite base, or zero on a recoverable failure.
// No source or default entry selects this stage yet.
const ActorRuntimeRootBootstrapSymbolV2 = "__rtm_actor_runtime_root_bootstrap_v2"

const actorRuntimeRootBootstrapModuleV2 = "__tetra_actor_runtime_root_bootstrap_v2"

// BuildActorRuntimeRootBootstrapObjectV2 opens the real Memory Runtime handle
// 3 and binds the Actor/Task composite through its separate one-shot producer.
// The Runtime row is claimed once. A failed domain open retires it. If Actor
// binding fails after the open, this stage closes that domain and clears its
// pair before it returns failure. Any failed rollback traps; no caller can
// proceed with a live, unreported domain. The successful mapping must remain
// live until the complete Actor terminal proof and rank-1 unmap exist.
func BuildActorRuntimeRootBootstrapObjectV2() (*tobj.Object, error) {
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, fmt.Errorf("Actor Runtime bootstrap profile: %w", err)
	}
	var actorRuntimeDigest [32]byte
	found := false
	for _, row := range profile.Rows {
		if row.Kind != tobj.ObjectContractActorRuntimeIntegratedV1 {
			continue
		}
		if found || row.Digest == ([32]byte{}) {
			return nil, fmt.Errorf("Actor Runtime bootstrap has ambiguous kind-32 identity")
		}
		actorRuntimeDigest = row.Digest
		found = true
	}
	if !found {
		return nil, fmt.Errorf("Actor Runtime bootstrap lacks kind-32 identity")
	}
	if budget, ok := runtimeabi.MemoryDomainRuntimeRootBudgetV2(
		runtimeabi.MemoryRuntimeOwnerActorRuntimeRootV2,
	); !ok || budget != 536_870_912 ||
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 != 4096 ||
		runtimeabi.RuntimeDomainOwnerSlotBytesV1 != 64 {
		return nil, fmt.Errorf("Actor Runtime bootstrap closed ABI changed")
	}

	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	// Five pushes and the 128-byte frame leave RSP aligned at each CALL.
	e.PushRbp()
	e.Emit(0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56) // rbx,r12,r13,r14
	e.SubRspImm32(128)
	e.Emit(0xfc)             // cld for the physical Memory ABI
	e.Emit(0x48, 0x89, 0xd3) // mov rbx,rdx: exact Runtime mapping
	e.Emit(0x49, 0x89, 0xcc) // mov r12,rcx: full owner generation
	e.Emit(0x49, 0x89, 0xfd) // mov r13,rdi: process domain
	e.Emit(0x49, 0x89, 0xf6) // mov r14,rsi: process authority
	var inputFailure []int
	for _, instruction := range [][]byte{
		{0x4d, 0x85, 0xed}, // test r13,r13
		{0x4d, 0x85, 0xf6}, // test r14,r14
		{0x48, 0x85, 0xdb}, // test rbx,rbx
		{0x4d, 0x85, 0xe4}, // test r12,r12
	} {
		e.Emit(instruction...)
		inputFailure = append(inputFailure, e.JzRel32())
	}
	e.Emit(0x49, 0x83, 0xfc, 0xff) // cmp r12,-1
	maxGeneration := e.JzRel32()
	e.Emit(0x48, 0xf7, 0xc3, 0xff, 0x0f, 0, 0) // test rbx,4095
	unalignedBase := e.JnzRel32()
	e.Emit(0x48, 0x89, 0xd8)          // mov rax,rbx
	e.Emit(0x48, 0x05, 0, 0x10, 0, 0) // add rax,4096
	baseOverflow := e.JbRel32()

	appendActorRuntimeBootstrapGuardLEAV2(e, &relocs)
	e.XorEaxEax()
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // lock cmpxchg dword [r10],ecx
	usedGuard := e.JnzRel32()

	// Runtime handle 3 owns row index 2. The existing combined entry has
	// already bound this 4,096-byte arena and opened handle 1 in row index 0.
	// This stage does not touch that row. It requires every byte of row 2 to
	// retain its canonical FREE image before its own CAS.
	e.Emit(0x4c, 0x8d, 0x93, 0x80, 0, 0, 0) // lea r10,[rbx+128]
	e.Emit(0x49, 0x8b, 0x02)                // mov rax,[r10]
	e.MovRdxImm64(2 << 32)
	e.CmpRaxRdx()
	rowNotFree := []int{e.JnzRel32()}
	for offset := byte(8); offset < 64; offset += 8 {
		e.Emit(0x49, 0x8b, 0x42, offset) // mov rax,[r10+offset]
		e.TestRaxRax()
		rowNotFree = append(rowNotFree, e.JnzRel32())
	}
	e.XorEaxEax()
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // FREE -> INITIALIZING
	claimFailed := e.JnzRel32()
	e.Emit(0x4d, 0x89, 0x62, 0x08) // mov [r10+8],r12
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(actorRuntimeDigest[word*8 : word*8+8]))
		e.Emit(0x49, 0x89, 0x42, byte(32+word*8))
	}

	// domain_open8 takes the fixed Actor Runtime budget and out16 pointer in
	// the two SysV stack slots. The Memory provider authenticates the process
	// parent, Runtime row, owner handle 3, generation and kind-32 digest.
	e.XorEaxEax()
	e.MovMem64RspDispRax(16)
	e.MovMem64RspDispRax(24)
	e.MovRaxImm64(536_870_912)
	e.MovMem64RspDispRax(0)
	e.Emit(0x48, 0x8d, 0x84, 0x24, 16, 0, 0, 0) // lea rax,[rsp+16]
	e.MovMem64RspDispRax(8)
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.Emit(0x4c, 0x89, 0xf6) // mov rsi,r14
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainExternalV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovR8dImm32(uint32(runtimeabi.MemoryRuntimeOwnerActorRuntimeRootV2))
	e.Emit(0x4d, 0x89, 0xe1) // mov r9,r12
	openAt := e.CallRel32()
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(openAt),
		Name: runtimeabi.MemoryRuntimeDomainOpenV2Symbol,
	})
	e.TestRaxRax()
	openFailed := e.JnzRel32()
	e.MovRaxFromRspDisp(16)
	e.TestRaxRax()
	badOpenHandle := e.JzRel32()
	e.MovRaxFromRspDisp(24)
	e.TestRaxRax()
	badOpenAuthority := e.JzRel32()
	e.Emit(0x4c, 0x8d, 0x93, 0x80, 0, 0, 0) // rederive row pointer
	e.MovRaxFromRspDisp(16)
	e.Emit(0x49, 0x89, 0x42, 0x10) // row.domain = out16.domain
	e.MovRaxFromRspDisp(24)
	e.Emit(0x49, 0x89, 0x42, 0x18) // row.authority = out16.authority
	e.MovEaxImm32(1)
	e.MovEcxImm32(2)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // INITIALIZING -> ACTIVE
	activeCASFailed := e.JnzRel32()

	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12: full generation
	actorAt := e.CallRel32()
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(actorAt),
		Name: ActorTaskOwnerBootstrapSymbolV2,
	})
	e.TestRaxRax()
	actorFailed := e.JzRel32()
	e.MovMem64RspDispRax(32) // save Actor base across guard publication
	appendActorRuntimeBootstrapGuardLEAV2(e, &relocs)
	e.MovEaxImm32(2)
	e.Emit(0x41, 0x87, 0x02) // xchg [r10],eax
	e.CmpEaxImm32(1)
	guardCorrupt := e.JnzRel32()
	e.MovRaxFromRspDisp(32)
	successReturn := e.JmpRel32()

	// On Actor bind failure, consume the Runtime row and close the independent
	// handle-3 domain while Memory is still ACTIVE. A failed close cannot be
	// returned as an ordinary failure because it would leave a live domain.
	closeAfterActorFailure := len(e.Buf)
	e.Emit(0x4c, 0x8d, 0x93, 0x80, 0, 0, 0)
	e.MovEaxImm32(2)
	e.MovEcxImm32(3)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // ACTIVE -> QUIESCING
	closeCASFailed := e.JnzRel32()
	e.Emit(0x48, 0x8b, 0x7c, 0x24, 16) // mov rdi,[rsp+16]
	e.MovRsiFromRspDisp(24)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeOwnerActorRuntimeRootV2))
	e.Emit(0x4d, 0x89, 0xe0) // mov r8,r12: complete generation
	closeAt := e.CallRel32()
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(closeAt),
		Name: runtimeabi.MemoryRuntimeDomainCloseV2Symbol,
	})
	e.TestRaxRax()
	closeFailed := e.JnzRel32()
	e.Emit(0x4c, 0x8d, 0x93, 0x80, 0, 0, 0)
	e.XorEaxEax()
	e.Emit(0x49, 0x89, 0x42, 0x10, 0x49, 0x89, 0x42, 0x18)
	closeComplete := e.JmpRel32()

	// A failed open must leave out16 zero; otherwise the caller cannot prove
	// that no child domain escaped. Retire row 2 so this process cannot reuse it.
	openRollback := len(e.Buf)
	e.MovRaxFromRspDisp(16)
	e.TestRaxRax()
	badOpenOutputA := e.JnzRel32()
	e.MovRaxFromRspDisp(24)
	e.TestRaxRax()
	badOpenOutputB := e.JnzRel32()
	e.Emit(0x4c, 0x8d, 0x93, 0x80, 0, 0, 0)
	e.MovEaxImm32(1)
	e.MovEcxImm32(4)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // INITIALIZING -> RETIRED
	retireFailed := e.JnzRel32()
	failure := len(e.Buf)
	e.XorEaxEax() // the one-shot guard remains claimed
	commonReturn := len(e.Buf)
	e.AddRspImm32(128)
	e.Emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b)
	e.PopRbp()
	e.Ret()
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)

	for _, at := range inputFailure {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			return nil, fmt.Errorf("Actor Runtime bootstrap input branch: %w", err)
		}
	}
	for _, at := range rowNotFree {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			return nil, fmt.Errorf("Actor Runtime bootstrap row branch: %w", err)
		}
	}
	for _, edge := range []struct{ at, target int }{
		{maxGeneration, failure}, {unalignedBase, failure}, {baseOverflow, failure},
		{usedGuard, failure}, {claimFailed, failure},
		{openFailed, openRollback}, {badOpenHandle, trap}, {badOpenAuthority, trap},
		{activeCASFailed, trap}, {actorFailed, closeAfterActorFailure},
		{guardCorrupt, trap}, {closeCASFailed, trap}, {closeFailed, trap},
		{closeComplete, failure}, {badOpenOutputA, trap}, {badOpenOutputB, trap},
		{retireFailed, trap}, {successReturn, commonReturn},
	} {
		if err := x64.PatchRel32(e.Buf, edge.at, edge.target); err != nil {
			return nil, fmt.Errorf("Actor Runtime bootstrap branch: %w", err)
		}
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: actorRuntimeRootBootstrapModuleV2,
		CompilerVersion:    "tetra-actor-runtime-root-bootstrap-v2",
		RequirementProfile: &profile,
		Code:               e.Buf, Data: make([]byte, 8),
		Symbols: []tobj.Symbol{{
			Name:         ActorRuntimeRootBootstrapSymbolV2,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: 4, ReturnSlots: 1,
		}},
		Relocs: relocs,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Actor Runtime bootstrap object: %w", err)
	}
	return object, nil
}

func appendActorRuntimeBootstrapGuardLEAV2(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4),
	})
}

// ValidateActorRuntimeRootBootstrapObjectV2 rejects every wire substitution.
// It does not authenticate the private caller or grant runtime selection.
func ValidateActorRuntimeRootBootstrapObjectV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("Actor Runtime bootstrap object is missing")
	}
	want, err := BuildActorRuntimeRootBootstrapObjectV2()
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
		return fmt.Errorf("Actor Runtime bootstrap differs from the closed constructor")
	}
	return nil
}
