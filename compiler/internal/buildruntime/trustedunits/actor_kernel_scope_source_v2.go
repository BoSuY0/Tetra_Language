package trustedunits

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorKernelScopeSourceCreateSymbolV2 = "__rtm_actor_kernel_scope_create_v2"
	ActorKernelScopeSourceAbortSymbolV2  = "__rtm_actor_kernel_scope_abort_v2"
	ActorKernelScopeSourceDataSymbolV2   = "__rtm_actor_kernel_scope_source_v2"
	actorKernelScopeSourceModuleV2       = "__tetra_actor_kernel_scope_source_v2"
)

// BuildActorKernelScopeSourceObjectV2 creates the actual kind-5 Memory VMA,
// checks every one of its 2,113,536 virgin bytes, then marks it initialized.
// Both entries take no caller tuple. The private create is one-use and the
// private abort raw-unmaps/debits only an unexposed Memory row. A selected
// retained-main six-map coordinator, exact bridge/Data/CALL origin proof, and
// Memory provider selection are still required before this can run in RTM.
func BuildActorKernelScopeSourceObjectV2() (*tobj.Object, error) {
	descriptor, ok := runtimeabi.MemoryActorChildDescriptorForKindV1(
		runtimeabi.MemoryActorChildKernelScopeV1,
	)
	if !ok || descriptor.Kind != 5 || descriptor.GroupRank != 5 ||
		descriptor.EntryKind != 1 || descriptor.Extent != 2_113_536 ||
		2_113_536 != 33_024*64 ||
		descriptor.LayoutDigest == ([32]byte{}) ||
		runtimeabi.ActorChildSourceRecordBytesV2 != 128 ||
		runtimeabi.ActorChildSourceAlignmentV2 != 64 {
		return nil, fmt.Errorf("Actor Kernel scope source: closed kind-5 layout changed")
	}
	actorShape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1,
	)
	if !ok || actorShape.ArenaBytes != 3_670_016 ||
		actorShape.RowBytes != 896 || actorShape.RowCount != 4096 ||
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 != 4096 {
		return nil, fmt.Errorf("Actor Kernel scope source: bridge owner layout changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, fmt.Errorf("Actor Kernel scope source profile: %w", err)
	}
	rootDigest, err := actorKernelScopeContractV2(descriptor, profile)
	if err != nil {
		return nil, err
	}
	c := actorChildSourceCodeV2{e: &x64.Emitter{}}
	createAt, err := emitActorKernelScopeCreateV2(&c, descriptor, actorShape, rootDigest)
	if err != nil {
		return nil, err
	}
	abortAt, err := emitActorKernelScopeAbortV2(&c)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: actorKernelScopeSourceModuleV2,
		CompilerVersion:    "tetra-actor-kernel-scope-source-v2",
		RequirementProfile: &profile,
		Code:               c.e.Buf,
		Data:               make([]byte, runtimeabi.ActorChildSourceRecordBytesV2),
		Symbols: []tobj.Symbol{
			{Name: ActorKernelScopeSourceCreateSymbolV2, Section: tobj.SymbolSectionCodeV1,
				Offset: uint32(createAt), HasSignature: true, ReturnSlots: 1},
			{Name: ActorKernelScopeSourceAbortSymbolV2, Section: tobj.SymbolSectionCodeV1,
				Offset: uint32(abortAt), HasSignature: true, ReturnSlots: 1},
			{Name: ActorKernelScopeSourceDataSymbolV2, Section: tobj.SymbolSectionDataV1},
		},
		Relocs: c.relocs,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Actor Kernel scope source object: %w", err)
	}
	return object, nil
}

// The terminal rank-5 inventory calls the 377b... Kernel contract its VMA
// layout identity. The current generic Kernel TOBJ row is 6051... . Until a
// source-backed successor projection proves the relation, neither digest can
// substitute for the other. Keep the emitted producer unreachable on drift.
func actorKernelScopeContractV2(
	candidate runtimeabi.MemoryActorChildDescriptorV1,
	profile tobj.ObjectRequirementProfileV1,
) ([32]byte, error) {
	frozen, ok := runtimeabi.MemoryActorChildDescriptorForKindV1(
		runtimeabi.MemoryActorChildKernelScopeV1,
	)
	if !ok || candidate != frozen {
		return [32]byte{}, fmt.Errorf("Actor Kernel scope source: terminal descriptor was substituted")
	}
	var rootDigest, kernelDigest [32]byte
	var rootCount, kernelCount int
	for _, row := range profile.Rows {
		switch row.Kind {
		case tobj.ObjectContractActorRuntimeIntegratedV1:
			rootDigest, rootCount = row.Digest, rootCount+1
		case tobj.ObjectContractKernelCombinedV1:
			kernelDigest, kernelCount = row.Digest, kernelCount+1
		}
	}
	if rootCount != 1 || rootDigest == ([32]byte{}) || kernelCount != 1 ||
		kernelDigest == ([32]byte{}) {
		return [32]byte{}, fmt.Errorf("Actor Kernel scope source: required contract row is absent")
	}
	if kernelDigest != frozen.LayoutDigest {
		return [32]byte{}, fmt.Errorf(
			"Actor Kernel scope source: terminal/kernel digest identity is unproved",
		)
	}
	return rootDigest, nil
}

// ValidateActorKernelScopeSourceObjectV2 rejects substitutions in the entire
// source wire. It does not establish the final linked origin or call closure.
func ValidateActorKernelScopeSourceObjectV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("Actor Kernel scope source object is missing")
	}
	want, err := BuildActorKernelScopeSourceObjectV2()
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
		return fmt.Errorf("Actor Kernel scope source differs from the closed constructor")
	}
	return nil
}

func emitActorKernelScopeCreateV2(c *actorChildSourceCodeV2,
	descriptor runtimeabi.MemoryActorChildDescriptorV1,
	actorShape runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
	rootDigest [32]byte,
) (int, error) {
	e := c.e
	start := len(e.Buf)
	var preclaim, rejected, corrupt, rollback []int
	// Three saved registers make nested SysV CALLs 16-byte aligned.
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.Emit(0xfc)             // cld before the full-page scan
	e.Emit(0x4d, 0x85, 0xff) // test r15,r15: no worker is attached
	preclaim = append(preclaim, e.JnzRel32())
	c.ownRecordV2()
	e.Emit(0x48, 0x85, 0xdb) // test rbx,rbx
	preclaim = append(preclaim, e.JzRel32())
	e.Emit(0x48, 0xf7, 0xc3, 0x3f, 0, 0, 0) // 64-aligned own Data
	preclaim = append(preclaim, e.JnzRel32())
	e.Emit(0x48, 0x89, 0xd8) // mov rax,rbx
	e.AddRaxImm32(runtimeabi.ActorChildSourceRecordBytesV2)
	preclaim = append(preclaim, e.JbRel32())
	c.bridgeSourceV2()
	e.Emit(0x4d, 0x85, 0xe4) // test r12,r12
	preclaim = append(preclaim, e.JzRel32())
	e.Emit(0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0) // 64-aligned bridge Data
	preclaim = append(preclaim, e.JnzRel32())
	e.Emit(0x4c, 0x89, 0xe0) // mov rax,r12
	separate, err := actorChildSourceSeparateOwnV2(e, actorRuntimeEntrySourceBytesV2)
	if err != nil {
		return 0, err
	}
	preclaim = append(preclaim, separate...)
	// The entire record is one-use. Invalid attempts burn it; they never get
	// a second create that might allocate a second charged mapping.
	e.XorEaxEax()
	e.MovEcxImm32(uint32(runtimeabi.ActorChildSourceClaimingV2))
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x8b) // lock cmpxchg [rbx+64],rcx
	actorChildSourceDispV2(e, runtimeabi.ActorChildSourceControlOffsetV2)
	preclaim = append(preclaim, e.JnzRel32())
	for offset := int32(0); offset < runtimeabi.ActorChildSourceRecordBytesV2; offset += 8 {
		if offset == runtimeabi.ActorChildSourceControlOffsetV2 {
			continue
		}
		c.ownWordV2(offset)
		e.TestRaxRax()
		rejected = append(rejected, e.JnzRel32())
	}
	c.bridgeWordV2(0)
	e.CmpRaxImm32(2) // exact successful bridge publication
	rejected = append(rejected, e.JnzRel32())
	for _, field := range []struct {
		offset int32
		value  uint64
	}{{16, uint64(actorShape.ArenaBytes)}, {24, 1}} {
		c.bridgeWordV2(field.offset)
		e.MovRdxImm64(field.value)
		e.CmpRaxRdx()
		rejected = append(rejected, e.JnzRel32())
	}
	for _, offset := range []int32{48, 56, 64, 72} {
		c.bridgeWordV2(offset)
		e.TestRaxRax()
		rejected = append(rejected, e.JzRel32())
	}
	for word := 0; word < 4; word++ {
		c.bridgeWordV2(int32(80 + 8*word))
		e.MovRdxImm64(binary.LittleEndian.Uint64(actorShape.LayoutDigest[word*8:]))
		e.CmpRaxRdx()
		rejected = append(rejected, e.JnzRel32())
	}
	for _, offset := range []int32{112, 120} {
		c.bridgeWordV2(offset)
		e.TestRaxRax()
		rejected = append(rejected, e.JnzRel32())
	}
	// Both mappings come from the retained bridge. Check their complete
	// numeric ranges before reading the Runtime row or calling Memory.
	for _, mapping := range []struct {
		offset, size int32
	}{{8, int32(actorShape.ArenaBytes)}, {32, runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2}} {
		c.bridgeWordV2(mapping.offset)
		e.TestRaxRax()
		rejected = append(rejected, e.JzRel32())
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // page aligned
		rejected = append(rejected, e.JnzRel32())
		separate, err := actorChildSourceSeparateOwnV2(e, mapping.size)
		if err != nil {
			return 0, err
		}
		rejected = append(rejected, separate...)
	}
	// Runtime handle 3 is row index 2. Its complete, live generation and
	// domain/authority must match the bridge record, not just low 32 bits.
	c.bridgeWordV2(32)
	e.AddRaxImm32(128)
	rejected = append(rejected, e.JbRel32())
	e.Emit(0x49, 0x89, 0xc5) // mov r13,rax: Runtime row 2
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.MovRaxFromRdiDisp(0)
	e.MovRdxImm64(uint64(2)<<32 | 2)
	e.CmpRaxRdx()
	rejected = append(rejected, e.JnzRel32())
	for _, pair := range []struct{ row, source int32 }{{8, 40}, {16, 48}, {24, 56}} {
		e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
		e.MovRaxFromRdiDisp(pair.row)
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
		e.MovRdxFromRdiDisp(pair.source)
		e.CmpRaxRdx()
		rejected = append(rejected, e.JnzRel32())
	}
	for word := 0; word < 4; word++ {
		e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
		e.MovRaxFromRdiDisp(int32(32 + 8*word))
		e.MovRdxImm64(binary.LittleEndian.Uint64(rootDigest[word*8:]))
		e.CmpRaxRdx()
		rejected = append(rejected, e.JnzRel32())
	}
	// RDI/RSI/RDX come from the one retained bridge and live Runtime row.
	// R8 is exclusively this object's aligned, initially zero own Data.
	c.bridgeWordV2(40)
	e.MovRdxRax()
	c.bridgeWordV2(56)
	e.MovRsiRax()
	c.bridgeWordV2(48)
	e.MovRdiRax()
	e.MovEcxImm32(uint32(descriptor.Kind))
	e.Emit(0x49, 0x89, 0xd8) // mov r8,rbx
	c.callV2(runtimeabi.MemoryActorChildCreateV1Symbol)
	e.TestRaxRax()
	createFailed := e.JnzRel32()
	c.publishOwnStateV2(runtimeabi.ActorChildSourceCreatedV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceClaimingV2))
	corrupt = append(corrupt, e.JnzRel32())
	// A successful create must have returned the closed, full-width Memory
	// tuple. If it violates that contract, no token is safe to abort: trap.
	c.ownWordV2(runtimeabi.MemoryActorChildOutBaseOffsetV1)
	e.TestRaxRax()
	corrupt = append(corrupt, e.JzRel32())
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	corrupt = append(corrupt, e.JnzRel32())
	e.Emit(0x49, 0x89, 0xc5) // mov r13,rax: actual Memory mmap base
	separate, err = actorChildSourceSeparateOwnV2(e, int32(descriptor.Extent))
	if err != nil {
		return 0, err
	}
	corrupt = append(corrupt, separate...)
	c.ownWordV2(runtimeabi.MemoryActorChildOutExtentOffsetV1)
	e.MovRdxImm64(descriptor.Extent)
	e.CmpRaxRdx()
	corrupt = append(corrupt, e.JnzRel32())
	c.ownWordV2(runtimeabi.MemoryActorChildOutMappingGenerationV1)
	e.TestRaxRax()
	corrupt = append(corrupt, e.JzRel32())
	e.MovRdxImm64(^uint64(0) >> 3)
	e.CmpRaxRdx()
	corrupt = append(corrupt, e.JaRel32())
	e.Emit(0x48, 0xc1, 0xe0, 0x03) // shl rax,3
	e.Emit(0x48, 0x83, 0xc8, 0x05) // or rax,5
	e.Emit(0x48, 0x89, 0xc2)       // mov rdx,rax
	c.ownWordV2(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.CmpRaxRdx()
	corrupt = append(corrupt, e.JnzRel32())
	for _, pair := range []struct{ out, source int32 }{
		{runtimeabi.MemoryActorChildOutDomainOffsetV1, 48},
		{runtimeabi.MemoryActorChildOutAuthorityOffsetV1, 56},
	} {
		c.ownWordV2(pair.out)
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
		e.MovRdxFromRdiDisp(pair.source)
		e.CmpRaxRdx()
		corrupt = append(corrupt, e.JnzRel32())
	}
	for _, pair := range []struct {
		offset int32
		want   uint32
	}{
		{runtimeabi.MemoryActorChildOutKindOffsetV1, uint32(descriptor.Kind)},
		{runtimeabi.MemoryActorChildOutRankOffsetV1, descriptor.GroupRank},
		{runtimeabi.MemoryActorChildOutEntryKindOffsetV1, descriptor.EntryKind},
		{runtimeabi.MemoryActorChildOutReservedOffsetV1, 0},
	} {
		e.Emit(0x48, 0x89, 0xdf) // mov rdi,rbx
		e.MovEaxFromRdiDisp(pair.offset)
		e.CmpEaxImm32(int32(pair.want))
		corrupt = append(corrupt, e.JnzRel32())
	}
	// KernelScopeOperationBindingV1 is all zero in its virgin state. Scan
	// every qword before mark_initialized; no sparse witness can suffice.
	e.Emit(0x4c, 0x89, 0xef) // mov rdi,r13
	e.MovEcxImm32(uint32(descriptor.Extent / 8))
	e.XorEaxEax()
	e.Emit(0xf3, 0x48, 0xaf) // repe scasq
	rollback = append(rollback, e.JnzRel32())
	c.ownWordV2(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.MovRdiRax()
	c.callV2(runtimeabi.MemoryActorChildMarkInitializedV1Symbol)
	e.TestRaxRax()
	rollback = append(rollback, e.JnzRel32())
	// The Memory mark call reauthenticates its ledger. Recheck the source
	// generation and pair before publishing the locally initialized state.
	c.bridgeWordV2(0)
	e.CmpRaxImm32(2)
	rollback = append(rollback, e.JnzRel32())
	c.bridgeWordV2(32)
	e.AddRaxImm32(128)
	rollback = append(rollback, e.JbRel32())
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(8)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovRdxFromRdiDisp(40)
	e.CmpRaxRdx()
	rollback = append(rollback, e.JnzRel32())
	for _, pair := range []struct{ row, source int32 }{{16, 48}, {24, 56}} {
		c.bridgeWordV2(32)
		e.AddRaxImm32(128)
		rollback = append(rollback, e.JbRel32())
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(pair.row)
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
		e.MovRdxFromRdiDisp(pair.source)
		e.CmpRaxRdx()
		rollback = append(rollback, e.JnzRel32())
	}
	c.bridgeWordV2(40)
	c.storeOwnWordV2(runtimeabi.ActorChildSourceOwnerGenerationOffsetV2)
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(descriptor.LayoutDigest[word*8:]))
		c.storeOwnWordV2(int32(runtimeabi.ActorChildSourceLayoutDigestOffsetV2 + word*8))
	}
	c.publishOwnStateV2(runtimeabi.ActorChildSourceInitializedV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceCreatedV2))
	corrupt = append(corrupt, e.JnzRel32())
	e.XorEaxEax()
	success := e.JmpRel32()
	// Every recoverable failure after create must use Memory abort exactly
	// once. A failed abort is fatal; it cannot return with a charged mapping.
	rollbackAt := len(e.Buf)
	c.publishOwnStateV2(runtimeabi.ActorChildSourceAbortingV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceCreatedV2))
	corrupt = append(corrupt, e.JnzRel32())
	c.ownWordV2(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.MovRdiRax()
	c.callV2(runtimeabi.MemoryActorChildAbortV1Symbol)
	e.TestRaxRax()
	corrupt = append(corrupt, e.JnzRel32())
	c.publishOwnStateV2(runtimeabi.ActorChildSourceAbortedV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceAbortingV2))
	corrupt = append(corrupt, e.JnzRel32())
	rolledBack := e.JmpRel32()
	createFailedAt := len(e.Buf)
	for offset := int32(0); offset < runtimeabi.MemoryActorChildOutBytesV1; offset += 8 {
		c.ownWordV2(offset)
		e.TestRaxRax()
		corrupt = append(corrupt, e.JnzRel32())
	}
	rejectedAt := len(e.Buf)
	c.publishOwnStateV2(runtimeabi.ActorChildSourceFailedV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceClaimingV2))
	corrupt = append(corrupt, e.JnzRel32())
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	returnAt := len(e.Buf)
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b) // acquired-state or rollback corruption is fatal
	if err := actorChildSourcePatchManyV2(e, preclaim, failure); err != nil {
		return 0, err
	}
	if err := actorChildSourcePatchManyV2(e, rejected, rejectedAt); err != nil {
		return 0, err
	}
	if err := actorChildSourcePatchManyV2(e, rollback, rollbackAt); err != nil {
		return 0, err
	}
	if err := actorChildSourcePatchManyV2(e, corrupt, trap); err != nil {
		return 0, err
	}
	for _, edge := range []struct{ from, to int }{
		{createFailed, createFailedAt}, {success, returnAt},
		{rolledBack, failure},
	} {
		if err := actorChildSourcePatchV2(e, edge.from, edge.to); err != nil {
			return 0, err
		}
	}
	return start, nil
}

func emitActorKernelScopeAbortV2(c *actorChildSourceCodeV2) (int, error) {
	e := c.e
	start := len(e.Buf)
	var rejected, corrupt []int
	e.PushRbx()              // one push aligns the nested SysV abort CALL
	e.Emit(0xfc)             // cld for Memory's physical ABI
	e.Emit(0x4d, 0x85, 0xff) // test r15,r15
	rejected = append(rejected, e.JnzRel32())
	c.ownRecordV2()
	e.Emit(0x48, 0x85, 0xdb)
	rejected = append(rejected, e.JzRel32())
	e.Emit(0x48, 0xf7, 0xc3, 0x3f, 0, 0, 0)
	rejected = append(rejected, e.JnzRel32())
	e.Emit(0x48, 0x89, 0xd8)
	e.AddRaxImm32(runtimeabi.ActorChildSourceRecordBytesV2)
	rejected = append(rejected, e.JbRel32())
	c.ownWordV2(runtimeabi.ActorChildSourceControlOffsetV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceCreatedV2))
	created := e.JzRel32()
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceInitializedV2))
	rejected = append(rejected, e.JnzRel32())
	claimAt := len(e.Buf)
	e.MovEdxImm32(uint32(runtimeabi.ActorChildSourceAbortingV2))
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x93) // lock cmpxchg [rbx+64],rdx
	actorChildSourceDispV2(e, runtimeabi.ActorChildSourceControlOffsetV2)
	rejected = append(rejected, e.JnzRel32())
	c.ownWordV2(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.TestRaxRax()
	corrupt = append(corrupt, e.JzRel32())
	e.MovRdiRax()
	c.callV2(runtimeabi.MemoryActorChildAbortV1Symbol)
	e.TestRaxRax()
	corrupt = append(corrupt, e.JnzRel32())
	c.publishOwnStateV2(runtimeabi.ActorChildSourceAbortedV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceAbortingV2))
	corrupt = append(corrupt, e.JnzRel32())
	e.XorEaxEax()
	success := e.JmpRel32()
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	returnAt := len(e.Buf)
	e.PopRbx()
	e.Ret()
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	if err := actorChildSourcePatchV2(e, created, claimAt); err != nil {
		return 0, err
	}
	if err := actorChildSourcePatchManyV2(e, rejected, failure); err != nil {
		return 0, err
	}
	if err := actorChildSourcePatchManyV2(e, corrupt, trap); err != nil {
		return 0, err
	}
	if err := actorChildSourcePatchV2(e, success, returnAt); err != nil {
		return 0, err
	}
	return start, nil
}
