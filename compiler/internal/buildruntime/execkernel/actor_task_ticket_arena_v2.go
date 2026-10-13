package execkernel

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// KernelTicketArenaBootstrapSymbolV2 initializes the fixed linked Kernel
// ticket arena. It returns its base in RAX once, or zero on failure. The arena
// is a page-aligned NOBITS extent in the final image, not a dynamic mmap.
// The P68 startup verifier still needs its separate, nonserialized, patched
// Code-LEA capability to this exact final BSS offset. This constructor alone
// does not create or authorize that capability.
const KernelTicketArenaBootstrapSymbolV2 = "__tetra_kernel_ticket_arena_bootstrap_v2"

const (
	kernelTicketArenaModuleV2 = "__tetra_kernel_ticket_arena_v2"
	KernelTicketArenaBytesV2  = runtimeabi.MaximumTicketsV1 * runtimeabi.KernelTicketSlotBytesV1
)

// BuildLinuxX64KernelTicketArenaObjectV2 owns one 8192-by-192 ticket arena.
// Its NOBITS allocation is exactly the page-aligned arena extent; its separate
// mutable guard permits one initialization before Actor admission. The fixed
// mapping remains in the image until process exit and must never be unmapped.
// The current Kernel-v1 object selector does not include this successor.
func BuildLinuxX64KernelTicketArenaObjectV2() (*tobj.Object, error) {
	if KernelTicketArenaBytesV2 != 1_572_864 ||
		KernelTicketArenaBytesV2%4096 != 0 ||
		runtimeabi.ActivationTicketCapacityV1 != 4096 ||
		runtimeabi.BatchTicketCapacityV1 != 4096 ||
		runtimeabi.KernelTicketSlotAlignV1 != 64 {
		return nil, fmt.Errorf("Kernel ticket arena: closed capacity or alignment changed")
	}
	activationControl, ok := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindActivationV1,
		runtimeabi.ActivationTicketUnboundV1, 1,
	)
	if !ok {
		return nil, fmt.Errorf("Kernel ticket arena: activation control is invalid")
	}
	batchControl, ok := runtimeabi.PackKernelTicketControlV1(
		runtimeabi.TicketKindBatchV1,
		runtimeabi.BatchTicketFreeV1, 1,
	)
	if !ok {
		return nil, fmt.Errorf("Kernel ticket arena: batch control is invalid")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, fmt.Errorf("Kernel ticket arena profile: %w", err)
	}
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	e.Emit(0xfc) // cld: virgin scan is independent of caller DF
	appendKernelTicketGuardLEAV2(e, &relocs)
	e.Emit(0x31, 0xc0) // xor eax,eax
	e.MovEcxImm32(1)
	e.Emit(0xf0, 0x41, 0x0f, 0xb1, 0x0a) // lock cmpxchg [r10],ecx
	usedGuard := e.JnzRel32()

	e.Emit(0x4c, 0x8d, 0x05, 0, 0, 0, 0) // lea r8,[rip+own NOBITS]
	relocs = append(relocs, tobj.Reloc{
		Kind: tobj.RelocBSSDisp32, At: uint32(len(e.Buf) - 4),
	})
	e.Emit(0x4d, 0x85, 0xc0) // test r8,r8
	zeroBase := e.JzRel32()
	e.Emit(0x49, 0xf7, 0xc0, 0xff, 0x0f, 0, 0) // test r8,4095
	unalignedBase := e.JnzRel32()
	// Verify all NOBITS bytes are virgin before any ticket field is changed.
	e.Emit(0x4c, 0x89, 0xc7) // mov rdi,r8
	e.MovEcxImm32(KernelTicketArenaBytesV2 / 8)
	e.Emit(0x31, 0xc0)       // xor eax,eax
	e.Emit(0xf3, 0x48, 0xaf) // repe scasq
	nonzeroArena := e.JnzRel32()

	e.Emit(0x4c, 0x89, 0xc7) // mov rdi,r8
	e.MovEcxImm32(runtimeabi.ActivationTicketCapacityV1)
	e.MovRdxImm64(uint64(1) << 32) // cancel generation one
	e.MovRaxImm64(activationControl)
	activationLoop := len(e.Buf)
	appendKernelTicketRowInitializationV2(e)
	activationBack := e.JnzRel32()
	e.MovEcxImm32(runtimeabi.BatchTicketCapacityV1)
	e.MovRaxImm64(batchControl)
	batchLoop := len(e.Buf)
	appendKernelTicketRowInitializationV2(e)
	batchBack := e.JnzRel32()

	appendKernelTicketGuardLEAV2(e, &relocs)
	e.MovEaxImm32(2)
	e.Emit(0x41, 0x87, 0x02) // xchg [r10],eax: release-publish completed arena
	e.CmpEaxImm32(1)
	guardCorrupt := e.JnzRel32()
	e.Emit(0x4c, 0x89, 0xc0) // mov rax,r8
	e.Ret()
	failure := len(e.Buf)
	e.Emit(0x31, 0xc0) // xor eax,eax; failed initialization cannot retry
	e.Ret()
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	for _, edge := range []struct{ at, target int }{
		{usedGuard, failure}, {zeroBase, failure},
		{unalignedBase, failure}, {nonzeroArena, failure},
		{activationBack, activationLoop}, {batchBack, batchLoop},
		{guardCorrupt, trap},
	} {
		if err := x64.PatchRel32(e.Buf, edge.at, edge.target); err != nil {
			return nil, fmt.Errorf("Kernel ticket arena branch: %w", err)
		}
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: kernelTicketArenaModuleV2,
		CompilerVersion:    "tetra-kernel-ticket-arena-v2",
		RequirementProfile: &profile,
		Code:               e.Buf, Data: make([]byte, 8),
		BSSBytes: KernelTicketArenaBytesV2, BSSAlign: 4096,
		Symbols: []tobj.Symbol{{
			Name:         KernelTicketArenaBootstrapSymbolV2,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: relocs,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Kernel ticket arena object: %w", err)
	}
	return object, nil
}

func appendKernelTicketGuardLEAV2(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0) // lea r10,[rip+private one-shot guard]
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(len(e.Buf) - 4),
	})
}

func appendKernelTicketRowInitializationV2(e *x64.Emitter) {
	e.Emit(0x48, 0x89, 0x07)                // mov [rdi],rax: kind/state/generation
	e.Emit(0x48, 0x89, 0x97, 0xa8, 0, 0, 0) // mov [rdi+168],rdx: cancel generation
	e.AddRdiImm32(runtimeabi.KernelTicketSlotBytesV1)
	e.Emit(0xff, 0xc9) // dec ecx
	// The caller emits the conditional branch to its loop start.
}

// ValidateLinuxX64KernelTicketArenaObjectV2 compares every serialized object
// byte to this closed constructor. Source and permit origin remain separate.
func ValidateLinuxX64KernelTicketArenaObjectV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("Kernel ticket arena object is missing")
	}
	want, err := BuildLinuxX64KernelTicketArenaObjectV2()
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
		return fmt.Errorf("Kernel ticket arena differs from the closed constructor")
	}
	return nil
}
