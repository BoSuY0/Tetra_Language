package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This is a distinct unselected native service. The canonical image constructor
// must itself generate the six source constructors and authenticate every fixed
// source Data and E8 return edge. A catalog proves identity projection only.
// This fragment cannot supply a linker permit or select any predecessor.
const (
	ActorChildNativeCreateSymbolV2          = "__rtm_actor_child_create_v2"
	ActorChildNativeMarkSymbolV2            = "__rtm_actor_child_mark_initialized_v2"
	ActorChildNativeCommitSymbolV2          = "__rtm_actor_children_commit_exposure_v2"
	ActorChildNativeAbortSymbolV2           = "__rtm_actor_child_abort_unpublished_v2"
	ActorChildNativePrepareSymbolV2         = "__rtm_actor_child_prepare_v2"
	ActorChildNativeUnmapSymbolV2           = "__rtm_actor_child_unmap_once_v2"
	ActorChildNativeReleaseSymbolV2         = "__rtm_actor_child_release_charge_v2"
	ActorChildNativeCoordinatorSymbolV2     = "__rtm_actor_children_coordinator_source_v3"
	ActorChildNativeTerminalScratchSymbolV2 = "__rtm_actor_terminal_scratch_v3"
	ActorChildNativeLedgerSymbolV2          = "__memrt_actor_child_native_ledger_candidate_v2"
)

const (
	actorChildCoordinatorCreatingV2           = 1
	actorChildCoordinatorInitializingV2       = 2
	actorChildCoordinatorExposingV2           = 3
	actorChildCoordinatorAbortingV2           = 5
	actorChildNativeFrameBytesV2              = 896
	actorChildNativeKindV2              int32 = -840
	actorChildNativeSourceV2            int32 = -848
	actorChildNativeCoordinatorV2       int32 = -856
	actorChildNativeChargedBytesV2      int32 = -864
	actorChildNativeChargedBlocksV2     int32 = -872
	actorChildNativeCloneLedgerV2       int32 = -880
)

type actorChildNativeOperationV2 uint8

const (
	actorChildNativeCreateV2 actorChildNativeOperationV2 = iota
	actorChildNativeMarkV2
	actorChildNativeCommitV2
	actorChildNativeAbortV2
	actorChildNativePrepareV2
	actorChildNativeUnmapV2
	actorChildNativeReleaseV2
)

type actorChildNativeEmitterV2 struct {
	e             *x64.Emitter
	relocs        *[]tobj.Reloc
	failAt        int
	operation     actorChildNativeOperationV2
	symbol        string
	descriptors   [runtimeabi.MemoryActorChildCountV1]runtimeabi.MemoryActorChildDescriptorV1
	runtimeDigest [32]byte
	abortKind     actorChildAbortKindV3
}

// A compiler-owned Data offset must not wrap into an unsigned relocation.
// Every nonnegative int32 fits in the uint32 relocation addend.
func actorNativeRelocDataAddendV2(value int32) uint32 {
	if value < 0 {
		panic("actor native v2: negative compiler-owned Data relocation addend")
	}
	return uint32(value)
}

// BuildLinuxX64ActorChildNativeCandidateV2 emits real uncached child mappings,
// ordered initialization admission, one all-six exposure, and reverse abort.
// Its terminal entries deliberately return BUSY. No native join/drain or final
// census producer is established by identity metadata, a return address, or this
// builder. The public V1 constructor and selected providers remain unchanged.
func BuildLinuxX64ActorChildNativeCandidateV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return nil, err
	}
	integrated, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok || integrated.SuccessorDigest == ([32]byte{}) {
		return nil, fmt.Errorf("Actor native child v2: successor Runtime identity absent")
	}
	var descriptors [runtimeabi.MemoryActorChildCountV1]runtimeabi.MemoryActorChildDescriptorV1
	for index := range descriptors {
		kind := runtimeabi.MemoryActorChildKindV1(index + 1)
		binding, present := bindings.BindingV2(kind)
		parent, frozen := runtimeabi.MemoryActorChildDescriptorForKindV1(kind)
		if !present || !frozen || binding.ParentDescriptor != parent ||
			binding.IdentityCatalogDigest != identity.DigestV2() ||
			binding.Source.SuccessorDigest == ([32]byte{}) {
			return nil, fmt.Errorf("Actor native child v2: exact six-binding catalog differs")
		}
		descriptors[index] = parent
		descriptors[index].LayoutDigest = binding.Source.SuccessorDigest
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	// V1 requirement metadata is retained only as the validated parent
	// projection context. It is not a selectable successor requirement row.
	object := &tobj.Object{
		Target: "linux-x64", Module: "__memrt_actor_child_native_candidate_v2",
		CompilerVersion:    "tetra-runtime-trusted-actor-child-native-candidate-v2",
		RequirementProfile: &profile,
		Data:               make([]byte, runtimeabi.MemoryActorChildLedgerBytesV1),
		BSSBytes:           linuxX64MemoryLifecycleBSSBytes, BSSAlign: linuxX64MemoryLifecycleBSSAlign,
	}
	e := &x64.Emitter{}
	symbols := []struct {
		name   string
		params int
	}{
		{ActorChildNativeCreateSymbolV2, 5}, {ActorChildNativeMarkSymbolV2, 1},
		{ActorChildNativeCommitSymbolV2, 3}, {ActorChildNativeAbortSymbolV2, 1},
		{ActorChildNativePrepareSymbolV2, 4}, {ActorChildNativeUnmapSymbolV2, 1},
		{ActorChildNativeReleaseSymbolV2, 3},
	}
	for index, symbol := range symbols {
		digest := sha256.Sum256([]byte(fmt.Sprintf(
			"tetra.memrt.actor-child-native-private.v2\nname=%s\nparams=%d\nreturns=1\nidentity="+
				"%x\nbindings=%x\nterminal=closed\n",
			symbol.name, symbol.params, identity.DigestV2(), bindings.DigestV2())))
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name: symbol.name, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf)),
			HasSignature: true, ParamSlots: symbol.params, ReturnSlots: 1,
			HasContractDigest: true, ContractDigest: digest,
		})
		c := actorChildNativeEmitterV2{
			e: e, relocs: &object.Relocs, operation: actorChildNativeOperationV2(index),
			symbol: symbol.name, descriptors: descriptors, runtimeDigest: integrated.SuccessorDigest,
		}
		switch c.operation {
		case actorChildNativeCreateV2:
			c.emitCreateV2()
		case actorChildNativeMarkV2:
			c.emitMarkInitializedV2()
		case actorChildNativeCommitV2:
			c.emitCommitV2()
		case actorChildNativeAbortV2:
			c.emitAbortV2()
		case actorChildNativePrepareV2:
			c.emitPrepareV2()
		case actorChildNativeUnmapV2:
			c.emitUnmapOnceV2()
		case actorChildNativeReleaseV2:
			c.emitReleaseChargeV2()
		}
	}
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name: ActorChildNativeLedgerSymbolV2, Section: tobj.SymbolSectionDataV1, Offset: 0,
	})
	object.Code = e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

// ValidateLinuxX64ActorChildNativeCandidateV2 replays the complete constructor.
// It cannot replace the canonical image's source and final-mapping proof.
func ValidateLinuxX64ActorChildNativeCandidateV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	candidate *tobj.Object,
) error {
	if candidate == nil {
		return fmt.Errorf("Actor native child v2: object absent")
	}
	want, err := BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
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
		return fmt.Errorf("Actor native child v2: object differs from actual constructor")
	}
	return nil
}

func (c actorChildNativeEmitterV2) descriptorV2(
	kind int,
) (runtimeabi.MemoryActorChildDescriptorV1, bool) {
	if kind < 1 || kind > len(c.descriptors) {
		return runtimeabi.MemoryActorChildDescriptorV1{}, false
	}
	return c.descriptors[kind-1], true
}

func (c actorChildNativeEmitterV2) emitCreateV2() {
	e := c.e
	c.beginV2(func() {
		e.MovMem64RbpDispRdi(actorChildDomain)
		e.MovMem64RbpDispRsi(actorChildAuthority)
		e.MovMem64RbpDispRdx(actorChildOwnerGeneration)
		e.MovMem64RbpDispRcx(actorChildKindOrToken)
		e.MovMem64RbpDispR8(actorChildOutOrTuple)
	}, nil)
	c.authenticateRuntimeV2()
	c.requireCoordinatorV2(actorChildCoordinatorCreatingV2)
	c.requireCreatingSourceV2()
	c.zeroCreateOutputV2()
	c.rowForKindV2()
	e.MovRaxFromRbpDisp(actorChildDomain)
	c.requireRaxLocalV2(domainActorRuntimeDomain)
	e.MovRaxFromRbpDisp(actorChildAuthority)
	c.requireRaxLocalV2(domainActorRuntimeAuthority)
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildLedgerEmptyV1))
	initial := e.JzRel32()
	c.requireRaxLiteralV2(uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	c.requireHeaderOwnerV2()
	ready := e.JmpRel32()
	patchMemoryRuntimeJump(e, initial, len(e.Buf))
	// Only kind 1 can open this single-use construction transaction.
	e.MovRaxFromRbpDisp(actorChildKindOrToken)
	c.requireRaxLiteralV2(1)
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, offset := range []int32{
		runtimeabi.MemoryActorChildHeaderDomainOffsetV1,
		runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1,
		runtimeabi.MemoryActorChildHeaderOwnerGenerationV1,
		runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1,
		runtimeabi.MemoryActorChildHeaderInitializedMaskV1,
		runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1,
		runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1,
		runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1,
	} {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildHeaderDomainOffsetV1, actorChildDomain},
		{runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1, actorChildAuthority},
		{runtimeabi.MemoryActorChildHeaderOwnerGenerationV1, actorChildOwnerGeneration},
	} {
		e.MovRaxFromRbpDisp(pair.local)
		e.MovMem64RdiDispRax(pair.offset)
	}
	e.MovRaxImm64(1 << 32)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderNextGenerationV1)
	emitDomainLoadRootToRdi(e, actorChildRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	c.requireRaxNonzeroV2()
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderRootGenerationV1)
	c.storeStateV2(true, uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	patchMemoryRuntimeJump(e, ready, len(e.Buf))
	// Construction order fixes one row per kind and forbids duplicates.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x39, 0xd0) // cmp created_mask, kind bit
	less := emitWorkerJbRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, less, len(e.Buf))
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x83, 0xea, 0x01) // rdx = all earlier kind bits
	e.Emit(0x48, 0x39, 0xd0)
	ordered := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, ordered, len(e.Buf))
	c.requireStateV2(false, uint64(runtimeabi.MemoryActorChildRowEmptyV1))
	c.requireChargeLedgerV2()
	// The one-use transaction fixes the complete generation before mmap.
	e.MovRaxImm64((1 << 32) - 1)
	e.MovRdxFromRbpDisp(actorChildNativeKindV2)
	e.AddRaxRdx()
	e.MovRdxRax()
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderNextGenerationV1)
	e.CmpRaxRdx()
	generationReady := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, generationReady, len(e.Buf))
	c.preflightChargeV2()
	c.accountChargeV2(true)
	// This raw mmap is the sole native origin for the exact child VMA. It has
	// no public direct-allocation metadata and never enters the remote cache.
	e.XorEaxEax()
	e.MovRdiRax()
	e.Emit(0x48, 0x8b, 0xb5) // mov rsi,[rbp+extent]
	disp := actorChildExtent
	emitDomainUint32(e, uint32(disp))
	e.MovEdxImm32(3)     // PROT_READ|PROT_WRITE
	e.MovR10dImm32(0x22) // MAP_PRIVATE|MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mapped := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(actorChildErrno)
	c.accountChargeV2(false)
	c.osErrorFromLocalV2()
	patchMemoryRuntimeJump(e, mapped, len(e.Buf))
	e.MovMem64RbpDispRax(actorChildBase)
	c.updatePeakAfterMapV2()
	// The mapping generation is full-width and distinct from the Runtime
	// owner generation. Token equality is an identity check, never authority.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderNextGenerationV1)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderNextGenerationV1)
	e.MovMem64RbpDispRax(actorChildMappingGeneration)
	e.MovRdiFromRbpDisp(actorChildRow)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildRowDomainOffsetV1, actorChildDomain},
		{runtimeabi.MemoryActorChildRowAuthorityOffsetV1, actorChildAuthority},
		{runtimeabi.MemoryActorChildRowOwnerGenerationV1, actorChildOwnerGeneration},
		{runtimeabi.MemoryActorChildRowMappingGenerationV1, actorChildMappingGeneration},
		{runtimeabi.MemoryActorChildRowBaseOffsetV1, actorChildBase},
		{runtimeabi.MemoryActorChildRowExtentOffsetV1, actorChildExtent},
	} {
		e.MovRaxFromRbpDisp(pair.local)
		e.MovMem64RdiDispRax(pair.offset)
	}
	e.MovRaxFromRbpDisp(actorChildMappingGeneration)
	e.ShlRaxImm8(3)
	e.MovRdxFromRbpDisp(actorChildKindOrToken)
	e.Emit(0x48, 0x09, 0xd0) // token = (full mapping generation << 3) | kind
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildRowTokenOffsetV1)
	for index := 1; index <= runtimeabi.MemoryActorChildCountV1; index++ {
		e.MovRdxFromRbpDisp(actorChildKindOrToken)
		e.CmpEdxImm32(int32(index))
		next := e.JnzRel32()
		descriptor, _ := c.descriptorV2(index)
		e.MovEaxImm32(uint32(index))
		e.MovMem32RdiDispEax(runtimeabi.MemoryActorChildRowKindOffsetV1)
		e.MovEaxImm32(descriptor.GroupRank)
		e.MovMem32RdiDispEax(runtimeabi.MemoryActorChildRowRankOffsetV1)
		e.MovEaxImm32(descriptor.EntryKind)
		e.MovMem32RdiDispEax(runtimeabi.MemoryActorChildRowEntryKindOffsetV1)
		c.storeDigestAtRdiV2(runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
			descriptor.LayoutDigest)
		patchMemoryRuntimeJump(e, next, len(e.Buf))
	}
	c.storeStateV2(false, uint64(runtimeabi.MemoryActorChildRowConstructingV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	c.publishCreateOutputV2()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildNativeEmitterV2) emitMarkInitializedV2() {
	e := c.e
	c.beginV2(func() {
		e.MovMem64RbpDispRdi(actorChildKindOrToken)
	}, nil)
	c.rowForTokenV2()
	c.requireCoordinatorV2(actorChildCoordinatorInitializingV2)
	c.requireSourceForRowV2(uint64(runtimeabi.ActorChildSourceCreatedV2))
	c.requireStateV2(true, uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	c.requireStateV2(false, uint64(runtimeabi.MemoryActorChildRowConstructingV1))
	// Initialization is a second, ordered pass after all real maps exist.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	c.requireRaxLiteralV2(runtimeabi.MemoryActorChildRequiredMaskV1)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
	c.requireRaxLiteralV2(0)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0xff, 0xca) // dec rdx
	e.CmpRaxRdx()
	ordered := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, ordered, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x85, 0xd0) // test created mask, this kind
	created := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, created, len(e.Buf))
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	e.Emit(0x48, 0x85, 0xd0)
	notInitialized := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, notInitialized, len(e.Buf))
	c.storeStateV2(false, uint64(runtimeabi.MemoryActorChildRowInitializedV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildNativeEmitterV2) emitCommitV2() {
	e := c.e
	c.beginV2(func() {
		e.MovMem64RbpDispRdi(actorChildDomain)
		e.MovMem64RbpDispRsi(actorChildAuthority)
		e.MovMem64RbpDispRdx(actorChildOwnerGeneration)
	}, nil)
	c.authenticateRuntimeV2()
	c.requireCoordinatorV2(actorChildCoordinatorExposingV2)
	e.MovRaxFromRbpDisp(actorChildDomain)
	c.requireRaxLocalV2(domainActorRuntimeDomain)
	e.MovRaxFromRbpDisp(actorChildAuthority)
	c.requireRaxLocalV2(domainActorRuntimeAuthority)
	c.requireHeaderOwnerV2()
	c.requireStateV2(true, uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1, runtimeabi.MemoryActorChildRequiredMaskV1},
		{runtimeabi.MemoryActorChildHeaderInitializedMaskV1, runtimeabi.MemoryActorChildRequiredMaskV1},
		{runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1, 0},
		{runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, 132_964_352},
		{runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 6},
		{runtimeabi.MemoryActorChildHeaderNextGenerationV1, (1 << 32) + 6},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxLiteralV2(field.value)
	}
	for _, field := range []struct {
		base, offset int32
		value        uint64
	}{
		{actorChildDomainSlot, linuxX64MemoryDomainRequestedBytesOffset, 132_964_352},
		{actorChildDomainSlot, linuxX64MemoryDomainUsableBytesOffset, 132_964_352},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBytesOffset, 132_964_352},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 6},
		{actorChildRoot, linuxX64MemoryRootLiveLogicalBytesOffset, 132_964_352},
		{actorChildRoot, linuxX64MemoryRootLiveCountOffset, 6},
	} {
		e.MovRdiFromRbpDisp(field.base)
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxImm64(e, field.value)
		e.Emit(0x48, 0x39, 0xd0)
		enough := e.JaeRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, enough, len(e.Buf))
	}
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		c.rowAtIndexV2(index)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowTokenOffsetV1)
		e.MovMem64RbpDispRax(actorChildKindOrToken)
		c.requireRowOwnerV2()
		c.requireRowDescriptorV2()
		c.requireStateV2(false, uint64(runtimeabi.MemoryActorChildRowInitializedV1))
		c.selectSourceV2(index + 1)
		c.requireSourceForRowV2(uint64(runtimeabi.ActorChildSourceInitializedV2))
	}
	for first := 0; first < runtimeabi.MemoryActorChildCountV1; first++ {
		for second := first + 1; second < runtimeabi.MemoryActorChildCountV1; second++ {
			c.requireDistinctCommitRowsV2(first, second)
		}
	}
	c.requireChargeLedgerV2()
	// The one release-CAS is the only transition that exposes the set. No
	// row changes from INITIALIZED to LIVE one at a time.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovEaxImm32(uint32(runtimeabi.MemoryActorChildLedgerOpenV1))
	e.MovR8dImm32(uint32(runtimeabi.MemoryActorChildLedgerCommittedV1))
	e.LockCmpxchgMem64RdiPtrR8()
	committed := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, committed, len(e.Buf))
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildNativeEmitterV2) emitAbortV2() {
	e := c.e
	c.beginV2(func() {
		e.MovMem64RbpDispRdi(actorChildKindOrToken)
	}, nil)
	c.rowForTokenV2()
	c.requireCoordinatorV2(actorChildCoordinatorAbortingV2)
	c.requireSourceForRowV2(uint64(runtimeabi.ActorChildSourceAbortingV2))
	c.requireReverseAbortV2()
	c.requireChargeLedgerV2()
	if c.abortKind == actorChildPartialAbortV3 {
		c.requirePartialStartupAdmissionV3()
	} else {
		c.requireUnpublishedCloneLifetimeV2()
	}
	c.preflightDebitV2()
	if c.abortKind == actorChildPartialAbortV3 {
		c.emitPartialStartupClosureFenceV3()
		c.claimPartialStartupAdmissionV3()
	}
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildLedgerOpenV1))
	opening := e.JzRel32()
	c.requireRaxLiteralV2(uint64(runtimeabi.MemoryActorChildLedgerAbortingV1))
	ready := e.JmpRel32()
	patchMemoryRuntimeJump(e, opening, len(e.Buf))
	c.storeStateV2(true, uint64(runtimeabi.MemoryActorChildLedgerAbortingV1))
	patchMemoryRuntimeJump(e, ready, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x85, 0xd0)
	created := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, created, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildRow)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowStateOffsetV1)
	e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildRowConstructingV1))
	constructing := e.JzRel32()
	c.requireRaxLiteralV2(uint64(runtimeabi.MemoryActorChildRowInitializedV1))
	patchMemoryRuntimeJump(e, constructing, len(e.Buf))
	c.storeStateV2(false, uint64(runtimeabi.MemoryActorChildRowAbortInflightV1))
	// The in-flight state is stored before the only raw syscall. Even a
	// successful syscall followed by interruption cannot authorize a retry.
	e.MovRdiFromRbpDisp(actorChildBase)
	e.Emit(0x48, 0x8b, 0xb5) // mov rsi,[rbp+extent]
	disp := actorChildExtent
	emitDomainUint32(e, uint32(disp))
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmapped := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
	c.accountChargeV2(false)
	c.storeStateV2(false, uint64(runtimeabi.MemoryActorChildRowAbortedV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
	e.MovRdxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.Emit(0x48, 0x39, 0xd0)
	pending := e.JnzRel32()
	c.storeStateV2(true, uint64(runtimeabi.MemoryActorChildLedgerAbortedV1))
	patchMemoryRuntimeJump(e, pending, len(e.Buf))
	if c.abortKind == actorChildPartialAbortV3 {
		c.completePartialStartupAdmissionV3()
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}

// Terminal operations remain closed until the Kernel candidate supplies a
// genuine generation-bound join/drain source and the terminal constructor
// proves the frozen census and owned receipt chain. An incoming CALL is not
// that authority.
func (c actorChildNativeEmitterV2) emitPrepareV2() {
	c.beginV2(func() {}, nil)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
}
func (c actorChildNativeEmitterV2) emitUnmapOnceV2() {
	c.beginV2(func() {}, nil)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
}
func (c actorChildNativeEmitterV2) emitReleaseChargeV2() {
	c.beginV2(func() {}, nil)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
}

func (c *actorChildNativeEmitterV2) beginV2(save func(), beforeGate func()) {
	e := c.e
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(c.abortFrameBytesV3())
	save()
	e.XorEaxEax()
	for _, local := range []int32{actorChildHeld, actorChildLocked, actorChildRoot,
		actorChildRootSlot,
		actorChildLedger, actorChildRow, actorChildDomainSlot} {
		e.MovMem64RbpDispRax(local)
	}
	body := e.JmpRel32()
	c.failAt = len(e.Buf)
	c.epilogueV2()
	patchMemoryRuntimeJump(e, body, len(e.Buf))
	c.requireIncomingV2()
	if beforeGate != nil {
		beforeGate()
	}
	// The hidden authority must be ACTIVE before the root slot is read.
	emitMemoryRuntimeLifecycleGate(e, c.relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
		c.failV2(status)
	})
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(at),
		Name: runtimeabi.MemoryActorChildRootSlotV1Symbol,
	})
	e.MovMem64RbpDispRax(actorChildRootSlot)
	e.Emit(0x48, 0x8b, 0x00) // mov rax,[rax]: exact wrapped provider root slot
	e.TestRaxRax()
	good := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
	e.MovMem64RbpDispRax(actorChildRoot)
	at = e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(at), Name: c.abortLedgerNameV3(),
	})
	e.MovMem64RbpDispRax(actorChildLedger)
	emitDomainDirectoryOperationAcquire(e, actorChildRoot, c.failAt)
	emitDomainSetFlag(e, actorChildHeld)
	emitWorkerAcquireRegistryLock(e, actorChildRoot)
	emitDomainSetFlag(e, actorChildLocked)
	emitDomainRequireActiveLifecycle(e, actorChildRoot, true, c.failAt, nil)
	// A foreign worker cannot own a constructor or a retained-main teardown.
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	e.TestEaxEax()
	mainPresent := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, mainPresent, len(e.Buf))
	e.MovMem32RbpDispEax(actorChildStatus)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.MovEcxEax()
	e.MovEaxFromRbpDisp(actorChildStatus)
	e.Emit(0x39, 0xc1) // cmp ecx,eax
	main := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, main, len(e.Buf))
	// The directory address is derived from the authenticated provider root.
	emitDomainLoadRootToRdi(e, actorChildRoot)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainActorDirectory)
}

func (c actorChildNativeEmitterV2) epilogueV2() {
	e := c.e
	e.MovMem64RbpDispRax(actorChildStatus)
	e.MovRaxFromRbpDisp(actorChildLocked)
	e.TestRaxRax()
	unlocked := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, actorChildRoot)
	patchMemoryRuntimeJump(e, unlocked, len(e.Buf))
	e.MovRaxFromRbpDisp(actorChildHeld)
	e.TestRaxRax()
	released := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, actorChildRoot)
	patchMemoryRuntimeJump(e, released, len(e.Buf))
	e.MovRaxFromRbpDisp(actorChildStatus)
	e.Leave()
	e.Ret()
}

func (c actorChildNativeEmitterV2) failV2(status runtimeabi.MemoryRuntimeV2StatusCode) {
	emitDomainFail(c.e, c.failAt, status)
}

func (c actorChildNativeEmitterV2) osErrorV2() {
	e := c.e
	e.NegEax()
	e.MovEcxEax()
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8)
	patchMemoryRuntimeJump(e, e.JmpRel32(), c.failAt)
}

func (c actorChildNativeEmitterV2) fatalV2() {
	emitWorkerFatalDiagnostic(c.e, "ACTCHILD3001", func(code string) (string, bool) {
		return "actor_child_external_state_error\n", code == "ACTCHILD3001"
	})
}

func (c actorChildNativeEmitterV2) authenticateRuntimeV2() {
	// The shared authenticator has bare invalid branches. They do not set a
	// status in RAX, so give them one local rejection target before the common
	// epilogue. No caller output is written before this authentication.
	start := c.e.JmpRel32()
	rejected := len(c.e.Buf)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, start, len(c.e.Buf))
	emitActorRuntimeAuthentication(c.e, actorRuntimeAuthLocals{
		root: actorChildRoot, directory: domainActorDirectory,
		generation: actorChildOwnerGeneration,
		entry:      domainActorRuntimeEntry, row: domainActorRuntimeRow,
		domain: domainActorRuntimeDomain, authority: domainActorRuntimeAuthority,
		arena: domainActorRuntimeArena, slot: domainActorRuntimeSlot,
		ordinal: domainActorRuntimeOrdinal, failAt: rejected,
	}, func(kind tobj.ObjectContractKindV1, offset int32, invalid *[]int) {
		var digest [32]byte
		if kind == tobj.ObjectContractRuntimeOwnerLayoutV1 {
			shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
				runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1)
			if !ok {
				panic("missing Runtime owner descriptor")
			}
			digest = shape.LayoutDigest
		} else {
			if kind != tobj.ObjectContractActorRuntimeIntegratedV1 {
				panic("unexpected Actor Runtime owner contract")
			}
			digest = c.runtimeDigest
		}
		emitDomainActorDigestLiteral(c.e, offset, digest, invalid)
	})
	c.e.MovRaxFromRbpDisp(domainActorRuntimeSlot)
	c.e.MovMem64RbpDispRax(actorChildDomainSlot)
}

func (c actorChildNativeEmitterV2) requireRaxLocalV2(local int32) {
	emitDomainMovRdxFromRbp(c.e, local)
	c.e.Emit(0x48, 0x39, 0xd0)
	good := c.e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildNativeEmitterV2) requireRaxLiteralV2(value uint64) {
	emitDomainMovRdxImm64(c.e, value)
	c.e.Emit(0x48, 0x39, 0xd0)
	good := c.e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildNativeEmitterV2) requireRaxNonzeroV2() {
	c.e.TestRaxRax()
	good := c.e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildNativeEmitterV2) requirePointerV2(local int32, alignMask uint32) {
	e := c.e
	e.MovRaxFromRbpDisp(local)
	c.requireRaxNonzeroV2()
	e.Emit(0x48, 0xa9) // test rax,imm32
	emitDomainUint32(e, alignMask)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
}

func (c actorChildNativeEmitterV2) requireTerminalPointerV2(local int32) {
	e := c.e
	e.MovRaxFromRbpDisp(local)
	e.TestRaxRax()
	present := e.JnzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, present, len(e.Buf))
	e.Emit(0x48, 0xa9, 0x07, 0, 0, 0)
	aligned := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
}

func (c actorChildNativeEmitterV2) recheckReceiptCopyV2() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildReceipt)
	for word := int32(0); word < runtimeabi.MemoryActorChildReceiptBytesV1; word += 8 {
		e.MovRaxFromRdiDisp(word)
		e.MovRdxFromRbpDisp(actorChildReceiptCopy + word)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV2()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
}

func (c actorChildNativeEmitterV2) requireReceiptCopyV2() {
	e := c.e
	for _, field := range []struct {
		offset int32
		value  uint32
	}{
		{0, 1}, {4, runtimeabi.MemoryActorChildReceiptBytesV1},
		{112, 0}, {116, 0}, {120, 0}, {124, 2}, // UNMAPPED2 last
	} {
		e.MovEaxFromRbpDisp(actorChildReceiptCopy + field.offset)
		e.CmpEaxImm32(int32(field.value))
		matched := e.JzRel32()
		c.fatalV2()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for _, field := range []struct{ receipt, row int32 }{
		{8, runtimeabi.MemoryActorChildRowRankOffsetV1},
		{12, runtimeabi.MemoryActorChildRowEntryKindOffsetV1},
	} {
		e.MovEaxFromRbpDisp(actorChildReceiptCopy + field.receipt)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovEdxFromRdiDisp(field.row)
		e.Emit(0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV2()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for _, field := range []struct{ receipt, row int32 }{
		{16, runtimeabi.MemoryActorChildRowLifecycleGenerationV1},
		{24, runtimeabi.MemoryActorChildRowMappingGenerationV1},
		{32, runtimeabi.MemoryActorChildRowBaseOffsetV1},
		{40, runtimeabi.MemoryActorChildRowExtentOffsetV1},
	} {
		e.MovRaxFromRbpDisp(actorChildReceiptCopy + field.receipt)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovRdxFromRdiDisp(field.row)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV2()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for word := int32(0); word < 32; word += 8 {
		for _, field := range []struct{ receipt, row int32 }{
			{48, runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1},
			{80, runtimeabi.MemoryActorChildRowContentDigestOffsetV1},
		} {
			e.MovRaxFromRbpDisp(actorChildReceiptCopy + field.receipt + word)
			e.MovRdiFromRbpDisp(actorChildRow)
			e.MovRdxFromRdiDisp(field.row + word)
			e.Emit(0x48, 0x39, 0xd0)
			matched := e.JzRel32()
			c.fatalV2()
			patchMemoryRuntimeJump(e, matched, len(e.Buf))
		}
	}
}

func (c actorChildNativeEmitterV2) requireRetainedMainV2() {
	c.e.MovRdiFromRbpDisp(actorChildRoot)
	c.e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerCountOffset)
	c.requireRaxLiteralV2(1)
}

func (c actorChildNativeEmitterV2) requirePrepareTupleV2() {
	e := c.e
	c.requirePointerV2(actorChildOutOrTuple, 7)
	for _, field := range []struct{ tuple, row int32 }{
		{runtimeabi.MemoryActorChildOutBaseOffsetV1, runtimeabi.MemoryActorChildRowBaseOffsetV1},
		{runtimeabi.MemoryActorChildOutExtentOffsetV1, runtimeabi.MemoryActorChildRowExtentOffsetV1},
		{
			runtimeabi.MemoryActorChildOutMappingGenerationV1,
			runtimeabi.MemoryActorChildRowMappingGenerationV1,
		},
		{runtimeabi.MemoryActorChildOutTokenOffsetV1, runtimeabi.MemoryActorChildRowTokenOffsetV1},
		{runtimeabi.MemoryActorChildOutDomainOffsetV1, runtimeabi.MemoryActorChildRowDomainOffsetV1},
		{
			runtimeabi.MemoryActorChildOutAuthorityOffsetV1,
			runtimeabi.MemoryActorChildRowAuthorityOffsetV1,
		},
	} {
		e.MovRdiFromRbpDisp(actorChildOutOrTuple)
		e.MovRaxFromRdiDisp(field.tuple)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovRdxFromRdiDisp(field.row)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for _, field := range []struct{ tuple, row int32 }{
		{runtimeabi.MemoryActorChildOutKindOffsetV1, runtimeabi.MemoryActorChildRowKindOffsetV1},
		{runtimeabi.MemoryActorChildOutRankOffsetV1, runtimeabi.MemoryActorChildRowRankOffsetV1},
		{
			runtimeabi.MemoryActorChildOutEntryKindOffsetV1,
			runtimeabi.MemoryActorChildRowEntryKindOffsetV1,
		},
	} {
		e.MovRdiFromRbpDisp(actorChildOutOrTuple)
		e.MovEaxFromRdiDisp(field.tuple)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovEdxFromRdiDisp(field.row)
		e.Emit(0x39, 0xd0)
		matched := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildOutOrTuple)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildOutReservedOffsetV1)
	c.requireRaxLiteralV2(0)
}

func (c actorChildNativeEmitterV2) requireHeaderOwnerV2() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildHeaderDomainOffsetV1, domainActorRuntimeDomain},
		{runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1, domainActorRuntimeAuthority},
		{runtimeabi.MemoryActorChildHeaderOwnerGenerationV1, actorChildOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(pair.offset)
		c.requireRaxLocalV2(pair.local)
	}
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderRootGenerationV1)
	emitDomainMovRdxFromRbp(e, actorChildRoot)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, linuxX64MemoryRootGenerationOffset)
	e.Emit(0x48, 0x39, 0xd0)
	good := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
}

func (c actorChildNativeEmitterV2) requireRowOwnerV2() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildRow)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildRowDomainOffsetV1, domainActorRuntimeDomain},
		{runtimeabi.MemoryActorChildRowAuthorityOffsetV1, domainActorRuntimeAuthority},
		{runtimeabi.MemoryActorChildRowOwnerGenerationV1, actorChildOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(pair.offset)
		c.requireRaxLocalV2(pair.local)
	}
}

func (c actorChildNativeEmitterV2) rowForKindV2() {
	e := c.e
	e.MovRaxFromRbpDisp(actorChildKindOrToken)
	var at [runtimeabi.MemoryActorChildCountV1]int
	for index := range at {
		e.CmpRaxImm32(int32(index + 1))
		at[index] = e.JzRel32()
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	var done []int
	for index, branch := range at {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
		e.MovRaxFromRbpDisp(actorChildLedger)
		e.AddRaxImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
			int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
		e.MovMem64RbpDispRax(actorChildRow)
		e.MovRaxImm64(uint64(1 << index))
		e.MovMem64RbpDispRax(actorChildMask)
		row, _ := c.descriptorV2(index + 1)
		e.MovRaxImm64(row.Extent)
		e.MovMem64RbpDispRax(actorChildExtent)
		done = append(done, e.JmpRel32())
	}
	for _, branch := range done {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
}

func (c actorChildNativeEmitterV2) rowForTokenV2() {
	e := c.e
	e.MovRaxFromRbpDisp(actorChildKindOrToken)
	c.requireRaxNonzeroV2()
	var found []int
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		e.MovRdiFromRbpDisp(actorChildLedger)
		e.AddRdiImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
			int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
		e.MovRdxFromRdiDisp(runtimeabi.MemoryActorChildRowTokenOffsetV1)
		e.MovRaxFromRbpDisp(actorChildKindOrToken)
		e.Emit(0x48, 0x39, 0xc2) // cmp rdx,rax
		found = append(found, e.JzRel32())
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	var done []int
	for index, branch := range found {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
		e.MovRaxFromRbpDisp(actorChildLedger)
		e.AddRaxImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
			int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
		e.MovMem64RbpDispRax(actorChildRow)
		e.MovRaxImm64(uint64(1 << index))
		e.MovMem64RbpDispRax(actorChildMask)
		done = append(done, e.JmpRel32())
	}
	for _, branch := range done {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildRow)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowOwnerGenerationV1)
	e.MovMem64RbpDispRax(actorChildOwnerGeneration)
	c.authenticateRuntimeV2()
	c.requireHeaderOwnerV2()
	c.requireRowOwnerV2()
	c.requireRowDescriptorV2()
	c.e.MovRdiFromRbpDisp(actorChildRow)
	c.e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowBaseOffsetV1)
	c.e.MovMem64RbpDispRax(actorChildBase)
	c.e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowExtentOffsetV1)
	c.e.MovMem64RbpDispRax(actorChildExtent)
}

func (c actorChildNativeEmitterV2) rowAtIndexV2(index int) {
	if index < 0 || index >= runtimeabi.MemoryActorChildCountV1 {
		panic("Actor child row index is outside the closed set")
	}
	c.e.MovRaxFromRbpDisp(actorChildLedger)
	c.e.AddRaxImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
		int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
	c.e.MovMem64RbpDispRax(actorChildRow)
	c.e.MovRaxImm64(uint64(1 << index))
	c.e.MovMem64RbpDispRax(actorChildMask)
}

func (c actorChildNativeEmitterV2) requireDistinctCommitRowsV2(first, second int) {
	e := c.e
	left := int32(runtimeabi.MemoryActorChildHeaderBytesV1 +
		first*runtimeabi.MemoryActorChildRowBytesV1)
	right := int32(runtimeabi.MemoryActorChildHeaderBytesV1 +
		second*runtimeabi.MemoryActorChildRowBytesV1)
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, offset := range []int32{
		runtimeabi.MemoryActorChildRowMappingGenerationV1,
		runtimeabi.MemoryActorChildRowTokenOffsetV1,
	} {
		e.MovRaxFromRdiDisp(left + offset)
		e.MovRdxFromRdiDisp(right + offset)
		e.Emit(0x48, 0x39, 0xd0)
		distinct := e.JnzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, distinct, len(e.Buf))
	}
	leftDescriptor, _ := c.descriptorV2(first + 1)
	rightDescriptor, _ := c.descriptorV2(second + 1)
	e.MovRaxFromRdiDisp(left + runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.AddRaxImm32(int32(leftDescriptor.Extent))
	leftEndValid := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, leftEndValid, len(e.Buf))
	e.MovRdxFromRdiDisp(right + runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.Emit(0x48, 0x39, 0xd0)
	leftBefore := emitAllocateJbeRel32(e)
	e.MovRaxRdx()
	e.AddRaxImm32(int32(rightDescriptor.Extent))
	rightEndValid := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, rightEndValid, len(e.Buf))
	e.MovRdxFromRdiDisp(left + runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.Emit(0x48, 0x39, 0xd0)
	rightBefore := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, leftBefore, len(e.Buf))
	patchMemoryRuntimeJump(e, rightBefore, len(e.Buf))
}

func (c actorChildNativeEmitterV2) requireRowDescriptorV2() {
	e := c.e
	var done []int
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		e.MovRaxFromRbpDisp(actorChildMask)
		e.CmpRaxImm32(1 << index)
		next := e.JnzRel32()
		descriptor, _ := c.descriptorV2(index + 1)
		e.MovRdiFromRbpDisp(actorChildRow)
		for _, field := range []struct {
			offset int32
			value  uint64
		}{
			{runtimeabi.MemoryActorChildRowKindOffsetV1, uint64(index + 1)},
			{runtimeabi.MemoryActorChildRowRankOffsetV1, uint64(descriptor.GroupRank)},
			{runtimeabi.MemoryActorChildRowEntryKindOffsetV1, uint64(descriptor.EntryKind)},
		} {
			e.MovEaxFromRdiDisp(field.offset)
			c.requireRaxLiteralV2(field.value)
		}
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowExtentOffsetV1)
		c.requireRaxLiteralV2(descriptor.Extent)
		c.requireDigestAtRdiV2(runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
			descriptor.LayoutDigest)
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowBaseOffsetV1)
		c.requireRaxNonzeroV2()
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // page-aligned base
		aligned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, aligned, len(e.Buf))
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowMappingGenerationV1)
		// Exact full generation equality precedes token shifting. Upper-bit
		// aliases and a matching low32 token cannot authenticate a row.
		c.requireRaxLiteralV2((uint64(1) << 32) + uint64(index+1))
		e.ShlRaxImm8(3)
		e.Emit(0x48, 0x83, 0xc8, byte(index+1)) // or rax, exact kind
		c.requireRaxLocalV2(actorChildKindOrToken)
		done = append(done, e.JmpRel32())
		patchMemoryRuntimeJump(e, next, len(e.Buf))
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, branch := range done {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
}

func (c actorChildNativeEmitterV2) requireStateV2(header bool, state uint64) {
	e := c.e
	local := actorChildRow
	offset := int32(runtimeabi.MemoryActorChildRowStateOffsetV1)
	if header {
		local = actorChildLedger
		offset = runtimeabi.MemoryActorChildHeaderStateOffsetV1
	}
	e.MovRdiFromRbpDisp(local)
	e.MovRaxFromRdiDisp(offset)
	c.requireRaxLiteralV2(state)
}

func (c actorChildNativeEmitterV2) storeStateV2(header bool, state uint64) {
	local := actorChildRow
	offset := int32(runtimeabi.MemoryActorChildRowStateOffsetV1)
	if header {
		local = actorChildLedger
		offset = runtimeabi.MemoryActorChildHeaderStateOffsetV1
	}
	c.e.MovRdiFromRbpDisp(local)
	c.e.MovRaxImm64(state)
	c.e.MovMem64RdiDispRax(offset)
}

func (c actorChildNativeEmitterV2) requireDigestAtRdiV2(offset int32, digest [32]byte) {
	var mismatch []int
	for word := 0; word < 4; word++ {
		c.e.MovRaxFromRdiDisp(offset + int32(word*8))
		emitDomainMovRdxImm64(c.e, binary.LittleEndian.Uint64(digest[word*8:]))
		c.e.Emit(0x48, 0x39, 0xd0)
		mismatch = append(mismatch, c.e.JnzRel32())
	}
	good := c.e.JmpRel32()
	for _, branch := range mismatch {
		patchMemoryRuntimeJump(c.e, branch, len(c.e.Buf))
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildNativeEmitterV2) storeDigestAtRdiV2(offset int32, digest [32]byte) {
	for word := 0; word < 4; word++ {
		c.e.MovRaxImm64(binary.LittleEndian.Uint64(digest[word*8:]))
		c.e.MovMem64RdiDispRax(offset + int32(word*8))
	}
}

func (c actorChildNativeEmitterV2) zeroCreateOutputV2() {
	e := c.e
	runtimeArena, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1)
	if !ok {
		panic("missing Runtime owner descriptor")
	}
	e.MovRaxFromRbpDisp(actorChildOutOrTuple)
	e.TestRaxRax()
	nonzero := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzero, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0) // test rax,7
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.AddRaxImm32(runtimeabi.MemoryActorChildOutBytesV1)
	bounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.MovMem64RbpDispRax(actorChildOutEnd)
	// All these extents come from the closed provider layout. Authentication
	// precedes them, and no caller output is written until every overlap check
	// succeeds. This does not prove general caller-buffer writability.
	for _, region := range []struct{ local, size int32 }{
		{actorChildRootSlot, 8},
		{actorChildRoot, linuxX64MemoryRootBytes},
		{actorChildLedger, runtimeabi.MemoryActorChildLedgerBytesV1},
	} {
		e.MovRaxFromRbpDisp(region.local)
		c.requireCreateOutputSeparateFromRaxV2(region.size)
	}
	// domainActorRuntimeArena is the domain arena, not the typed-owner arena.
	// The authenticated Runtime directory entry carries the latter base.
	e.MovRdiFromRbpDisp(domainActorRuntimeEntry)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	c.requireCreateOutputSeparateFromRaxV2(int32(runtimeArena.ArenaBytes))
	e.MovRdiFromRbpDisp(actorChildRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	c.requireCreateOutputSeparateFromRaxV2(linuxX64MemoryDomainArenaBytes)
	e.MovRdiFromRbpDisp(actorChildRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	c.requireCreateOutputSeparateFromRaxV2(linuxX64MemoryRootAllocatorAuthorityArenaSize)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	c.requireCreateOutputSeparateFromRaxV2(linuxX64MemoryLifecycleBSSBytes)
	e.MovRaxFromRbpDisp(actorChildOutOrTuple)
	e.MovRdiRax()
	e.XorEaxEax()
	for offset := int32(0); offset < runtimeabi.MemoryActorChildOutBytesV1; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
}

func (c actorChildNativeEmitterV2) requireCreateOutputSeparateFromRaxV2(size int32) {
	e := c.e
	c.requireRaxNonzeroV2()
	e.MovRdiRax() // protected base
	e.AddRaxImm32(size)
	bounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.MovRdxFromRbpDisp(actorChildOutOrTuple)
	e.Emit(0x48, 0x39, 0xc2) // cmp out,protected_end
	separate := e.JaeRel32()
	e.MovRaxFromRbpDisp(actorChildOutEnd)
	e.Emit(0x48, 0x39, 0xf8) // cmp out_end,protected_base
	before := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, separate, len(e.Buf))
	patchMemoryRuntimeJump(e, before, len(e.Buf))
}

func (c actorChildNativeEmitterV2) publishCreateOutputV2() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildOutOrTuple)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildOutBaseOffsetV1, actorChildBase},
		{runtimeabi.MemoryActorChildOutExtentOffsetV1, actorChildExtent},
		{runtimeabi.MemoryActorChildOutMappingGenerationV1, actorChildMappingGeneration},
		{runtimeabi.MemoryActorChildOutDomainOffsetV1, actorChildDomain},
		{runtimeabi.MemoryActorChildOutAuthorityOffsetV1, actorChildAuthority},
	} {
		e.MovRaxFromRbpDisp(pair.local)
		e.MovMem64RdiDispRax(pair.offset)
	}
	e.Emit(0x48, 0x89, 0xfa) // mov rdx,rdi: out64
	e.MovRaxFromRbpDisp(actorChildRow)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowTokenOffsetV1)
	e.Emit(0x48, 0x89, 0x82) // mov [rdx+token],rax
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildRowKindOffsetV1)
	e.Emit(0x89, 0x82)
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutKindOffsetV1)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildRowRankOffsetV1)
	e.Emit(0x89, 0x82)
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutRankOffsetV1)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildRowEntryKindOffsetV1)
	e.Emit(0x89, 0x82)
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutEntryKindOffsetV1)
}

func (c actorChildNativeEmitterV2) osErrorFromLocalV2() {
	e := c.e
	e.MovEaxFromRbpDisp(actorChildErrno)
	e.MovEcxEax()
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8)
	patchMemoryRuntimeJump(e, e.JmpRel32(), c.failAt)
}

func (c actorChildNativeEmitterV2) preflightCounterV2(baseLocal, offset, valueLocal int32) {
	e := c.e
	e.MovRdiFromRbpDisp(baseLocal)
	e.MovRaxFromRdiDisp(offset)
	if valueLocal == 0 {
		e.AddRaxImm32(1)
	} else {
		emitDomainMovRdxFromRbp(e, valueLocal)
		e.AddRaxRdx()
	}
	noOverflow := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
}

func (c actorChildNativeEmitterV2) preflightChargeV2() {
	e := c.e
	for _, counter := range []struct{ base, offset, value int32 }{
		{actorChildDomainSlot, linuxX64MemoryDomainRequestedBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainUsableBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 0},
		{actorChildRoot, linuxX64MemoryRootLiveLogicalBytesOffset, actorChildExtent},
		{actorChildRoot, linuxX64MemoryRootLiveCountOffset, 0},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, actorChildExtent},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 0},
	} {
		c.preflightCounterV2(counter.base, counter.offset, counter.value)
	}
	e.MovRdiFromRbpDisp(actorChildDomainSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	emitDomainMovRdxFromRbp(e, actorChildExtent)
	e.AddRaxRdx()
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
	e.Emit(0x48, 0x39, 0xd0) // exact Runtime handle-3 budget is nonzero
	within := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, within, len(e.Buf))
}

func (c actorChildNativeEmitterV2) accountChargeV2(add bool) {
	for _, counter := range []struct{ base, offset, value int32 }{
		{actorChildDomainSlot, linuxX64MemoryDomainRequestedBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainUsableBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 0},
		{actorChildRoot, linuxX64MemoryRootLiveLogicalBytesOffset, actorChildExtent},
		{actorChildRoot, linuxX64MemoryRootLiveCountOffset, 0},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, actorChildExtent},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 0},
	} {
		c.accountCounterV2(counter.base, counter.offset, counter.value, add)
	}
}

func (c actorChildNativeEmitterV2) updatePeakAfterMapV2() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildDomainSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainPeakLiveBytesOffset)
	e.Emit(0x48, 0x39, 0xd0)
	notPeak := emitAllocateJbeRel32(e)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainPeakLiveBytesOffset)
	patchMemoryRuntimeJump(e, notPeak, len(e.Buf))
}

func (c actorChildNativeEmitterV2) accountCounterV2(baseLocal, offset, valueLocal int32, add bool) {
	e := c.e
	e.MovRdiFromRbpDisp(baseLocal)
	e.MovRaxFromRdiDisp(offset)
	if valueLocal == 0 {
		e.MovEdxImm32(1)
	} else {
		emitDomainMovRdxFromRbp(e, valueLocal)
	}
	if add {
		e.AddRaxRdx()
	} else {
		e.Emit(0x48, 0x39, 0xd0) // cmp rax,rdx
		enough := e.JaeRel32()
		c.fatalV2()
		patchMemoryRuntimeJump(e, enough, len(e.Buf))
		e.Emit(0x48, 0x29, 0xd0) // sub rax,rdx
	}
	e.MovMem64RdiDispRax(offset)
}

// The return label and preceding E8 must both belong to the one fixed
// operation edge. The canonical image constructor separately proves the entire
// immutable caller body and Data placement; these runtime checks are not a
// caller-supplied provenance certificate.
func (c actorChildNativeEmitterV2) requireIncomingV2() {
	e := c.e
	prefix := ""
	switch c.operation {
	case actorChildNativeCreateV2:
		prefix = "__rtm_actor_child_create_return_"
	case actorChildNativeMarkV2:
		prefix = "__rtm_actor_child_mark_return_"
	case actorChildNativeAbortV2:
		prefix = "__rtm_actor_child_coordinator_abort_return_"
	case actorChildNativePrepareV2:
		prefix = "__rtm_actor_child_prepare_return_"
	case actorChildNativeUnmapV2:
		prefix = "__rtm_actor_child_unmap_return_"
	case actorChildNativeReleaseV2:
		prefix = "__rtm_actor_child_release_return_"
	}
	suffix := "_v3"
	if c.abortKind == actorChildPartialAbortV3 {
		if c.operation != actorChildNativeAbortV2 {
			panic("actor child: partial mode requires its fixed abort entry")
		}
		prefix = "__rtm_actor_child_coordinator_partial_abort_return_"
		suffix = "_v4"
	}
	count := runtimeabi.MemoryActorChildCountV1
	if c.operation == actorChildNativeCommitV2 {
		count = 1
	}
	var matches []int
	for index := 0; index < count; index++ {
		name := fmt.Sprintf("%s%02d%s", prefix, index+1, suffix)
		if c.operation == actorChildNativeCommitV2 {
			name = "__rtm_actor_children_commit_return_v3"
		}
		at := e.LeaRaxRipDisp()
		*c.relocs = append(
			*c.relocs,
			tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: uint32(at), Name: name},
		)
		e.MovRdxFromRbpDisp(8)
		e.CmpRaxRdx()
		matches = append(matches, e.JzRel32())
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	var ready []int
	for index, branch := range matches {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
		if c.operation != actorChildNativeCommitV2 {
			c.selectSourceV2(index + 1)
		}
		ready = append(ready, e.JmpRel32())
	}
	for _, branch := range ready {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(8)
	e.Emit(0x80, 0x7f, 0xfb, 0xe8) // cmp byte [return-5],E8
	callPresent := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, callPresent, len(e.Buf))
	e.Emit(0x48, 0x63, 0x4f, 0xfc) // movsxd rcx,dword [return-4]
	e.Emit(0x48, 0x01, 0xf9)       // add rcx,rdi: actual direct CALL target
	at := e.LeaRdxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: uint32(at), Name: c.symbol},
	)
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx,rdx
	ownTarget := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, ownTarget, len(e.Buf))
}

func (c actorChildNativeEmitterV2) selectSourceV2(kind int) {
	e := c.e
	e.MovRaxImm64(uint64(kind))
	e.MovMem64RbpDispRax(actorChildNativeKindV2)
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
		Name: fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind)})
	e.MovMem64RbpDispRax(actorChildNativeSourceV2)
}

func (c actorChildNativeEmitterV2) requireCoordinatorV2(state uint64) {
	e := c.e
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
		Name: ActorChildNativeCoordinatorSymbolV2})
	e.MovMem64RbpDispRax(actorChildNativeCoordinatorV2)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	c.requireRaxLiteralV2(state)
	for _, field := range []struct{ offset, local int32 }{
		{8, actorChildOwnerGeneration}, {16, domainActorRuntimeDomain}, {24, domainActorRuntimeAuthority},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxLocalV2(field.local)
	}
	c.requireDigestAtRdiV2(32, c.runtimeDigest)
}

func (c actorChildNativeEmitterV2) requireCreatingSourceV2() {
	e := c.e
	e.MovRaxFromRbpDisp(actorChildKindOrToken)
	c.requireRaxLocalV2(actorChildNativeKindV2)
	e.MovRaxFromRbpDisp(actorChildOutOrTuple)
	c.requireRaxLocalV2(actorChildNativeSourceV2)
	c.requirePointerV2(actorChildNativeSourceV2, 63)
	e.MovRdiFromRbpDisp(actorChildNativeSourceV2)
	e.MovRaxFromRdiDisp(runtimeabi.ActorChildSourceControlOffsetV2)
	c.requireRaxLiteralV2(uint64(runtimeabi.ActorChildSourceClaimingV2))
	for offset := int32(0); offset < runtimeabi.ActorChildSourceRecordBytesV2; offset += 8 {
		if offset == runtimeabi.ActorChildSourceControlOffsetV2 {
			continue
		}
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
}

func (c actorChildNativeEmitterV2) requireSourceForRowV2(state uint64) {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildRow)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildRowKindOffsetV1)
	c.requireRaxLocalV2(actorChildNativeKindV2)
	c.requirePointerV2(actorChildNativeSourceV2, 63)
	e.MovRaxFromRbpDisp(actorChildNativeSourceV2)
	e.MovMem64RbpDispRax(actorChildOutOrTuple)
	c.requirePrepareTupleV2()
	e.MovRdiFromRbpDisp(actorChildNativeSourceV2)
	e.MovRaxFromRdiDisp(runtimeabi.ActorChildSourceControlOffsetV2)
	c.requireRaxLiteralV2(state)
	e.MovRaxFromRdiDisp(runtimeabi.ActorChildSourceOwnerGenerationOffsetV2)
	c.requireRaxLocalV2(actorChildOwnerGeneration)
	for word := int32(0); word < 32; word += 8 {
		e.MovRaxFromRdiDisp(runtimeabi.ActorChildSourceLayoutDigestOffsetV2 + word)
		e.MovRdxFromRbpDisp(actorChildRow)
		e.Emit(0x48, 0x8b, 0x92) // mov rdx,[rdx+row layout word]
		emitDomainUint32(e, uint32(runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1+word))
		e.CmpRaxRdx()
		matched := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for _, offset := range []int32{112, 120} {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
}

func (c actorChildNativeEmitterV2) requireReverseAbortV2() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRdiDisp(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
	e.Emit(0x48, 0xf7, 0xd2) // not rdx
	e.Emit(0x48, 0x21, 0xd0) // and rax,rdx: still-owned children
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0xd1, 0xe2, 0x48, 0xff, 0xca) // 2*kind_bit-1
	e.CmpRaxRdx()
	reverse := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, reverse, len(e.Buf))
}

// Recompute the owned charge from protected, exact real mapping rows. The
// header cannot release an unrelated count or a caller-selected mapping extent.
// All checks precede any syscall or debit; the Memory registry lock is held.
func (c actorChildNativeEmitterV2) requireChargeLedgerV2() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, offset := range []int32{
		runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1,
		runtimeabi.MemoryActorChildHeaderInitializedMaskV1,
		runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.CmpRaxImm32(runtimeabi.MemoryActorChildRequiredMaskV1)
		valid := emitAllocateJbeRel32(e)
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, valid, len(e.Buf))
	}
	// Initialized and aborted bits must be a subset of genuinely created bits.
	for _, offset := range []int32{
		runtimeabi.MemoryActorChildHeaderInitializedMaskV1,
		runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1,
	} {
		e.MovRaxFromRdiDisp(offset)
		e.MovRdxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
		e.Emit(0x48, 0xf7, 0xd2, 0x48, 0x21, 0xd0) // selected & ~created
		c.requireRaxLiteralV2(0)
	}
	e.XorEaxEax()
	e.MovMem64RbpDispRax(actorChildNativeChargedBytesV2)
	e.MovMem64RbpDispRax(actorChildNativeChargedBlocksV2)
	for index, descriptor := range c.descriptors {
		bit := int32(1 << index)
		base := int32(
			runtimeabi.MemoryActorChildHeaderBytesV1 + index*runtimeabi.MemoryActorChildRowBytesV1,
		)
		e.MovRdiFromRbpDisp(actorChildLedger)
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
		e.Emit(0x48, 0xa9)
		emitDomainUint32(e, uint32(bit))
		notCreated := e.JzRel32()
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
		e.Emit(0x48, 0xa9)
		emitDomainUint32(e, uint32(bit))
		aborted := e.JnzRel32()
		e.AddRdiImm32(base)
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowStateOffsetV1)
		e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildRowConstructingV1))
		constructing := e.JzRel32()
		c.requireRaxLiteralV2(uint64(runtimeabi.MemoryActorChildRowInitializedV1))
		patchMemoryRuntimeJump(e, constructing, len(e.Buf))
		for _, field := range []struct{ offset, local int32 }{
			{runtimeabi.MemoryActorChildRowDomainOffsetV1, domainActorRuntimeDomain},
			{runtimeabi.MemoryActorChildRowAuthorityOffsetV1, domainActorRuntimeAuthority},
			{runtimeabi.MemoryActorChildRowOwnerGenerationV1, actorChildOwnerGeneration},
		} {
			e.MovRaxFromRdiDisp(field.offset)
			c.requireRaxLocalV2(field.local)
		}
		for _, field := range []struct {
			offset int32
			value  uint64
		}{
			{runtimeabi.MemoryActorChildRowExtentOffsetV1, descriptor.Extent},
			{runtimeabi.MemoryActorChildRowMappingGenerationV1, (1 << 32) + uint64(index+1)},
			{
				runtimeabi.MemoryActorChildRowTokenOffsetV1,
				(((1 << 32) + uint64(index+1)) << 3) | uint64(index+1),
			},
		} {
			e.MovRaxFromRdiDisp(field.offset)
			c.requireRaxLiteralV2(field.value)
		}
		c.requireDigestAtRdiV2(
			runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
			descriptor.LayoutDigest,
		)
		for _, field := range []struct {
			offset int32
			value  uint64
		}{
			{runtimeabi.MemoryActorChildRowKindOffsetV1, uint64(index + 1)},
			{runtimeabi.MemoryActorChildRowRankOffsetV1, uint64(descriptor.GroupRank)},
			{runtimeabi.MemoryActorChildRowEntryKindOffsetV1, uint64(descriptor.EntryKind)},
			{76, 0},
		} {
			e.MovEaxFromRdiDisp(field.offset)
			c.requireRaxLiteralV2(field.value)
		}
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowBaseOffsetV1)
		c.requireRaxNonzeroV2()
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		aligned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, aligned, len(e.Buf))
		e.AddRaxImm32(int32(descriptor.Extent))
		bounded := e.JaeRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, bounded, len(e.Buf))
		e.MovRaxFromRbpDisp(actorChildNativeChargedBytesV2)
		e.AddRaxImm32(int32(descriptor.Extent))
		e.MovMem64RbpDispRax(actorChildNativeChargedBytesV2)
		e.MovRaxFromRbpDisp(actorChildNativeChargedBlocksV2)
		e.AddRaxImm32(1)
		e.MovMem64RbpDispRax(actorChildNativeChargedBlocksV2)
		done := e.JmpRel32()
		patchMemoryRuntimeJump(e, aborted, len(e.Buf))
		e.MovRaxFromRdiDisp(base + runtimeabi.MemoryActorChildRowStateOffsetV1)
		c.requireRaxLiteralV2(uint64(runtimeabi.MemoryActorChildRowAbortedV1))
		abortedDone := e.JmpRel32()
		patchMemoryRuntimeJump(e, notCreated, len(e.Buf))
		for offset := int32(0); offset < runtimeabi.MemoryActorChildRowBytesV1; offset += 8 {
			e.MovRaxFromRdiDisp(base + offset)
			c.requireRaxLiteralV2(0)
		}
		patchMemoryRuntimeJump(e, done, len(e.Buf))
		patchMemoryRuntimeJump(e, abortedDone, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1)
	c.requireRaxLocalV2(actorChildNativeChargedBytesV2)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1)
	c.requireRaxLocalV2(actorChildNativeChargedBlocksV2)
}

func (c actorChildNativeEmitterV2) preflightDebitV2() {
	e := c.e
	for _, counter := range []struct{ base, offset, value int32 }{
		{actorChildDomainSlot, linuxX64MemoryDomainRequestedBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainUsableBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 0},
		{actorChildRoot, linuxX64MemoryRootLiveLogicalBytesOffset, actorChildExtent},
		{actorChildRoot, linuxX64MemoryRootLiveCountOffset, 0},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, actorChildExtent},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 0},
	} {
		e.MovRdiFromRbpDisp(counter.base)
		e.MovRaxFromRdiDisp(counter.offset)
		if counter.value == 0 {
			e.MovEdxImm32(1)
		} else {
			e.MovRdxFromRbpDisp(counter.value)
		}
		e.CmpRaxRdx()
		enough := e.JaeRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, enough, len(e.Buf))
	}
}

// Reverse abort owns only unpublished mappings. A possible clone makes that
// lifetime irreversible. This protected Memory record is a distinct V2 ledger;
// neither a V1 lease token nor a caller's joined flag can bypass the refusal.
func (c actorChildNativeEmitterV2) requireUnpublishedCloneLifetimeV2() {
	e := c.e
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
		Name: KernelNormalStackCloneOwnerLedgerSymbolV2})
	e.MovMem64RbpDispRax(actorChildNativeCloneLedgerV2)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(cloneStackLedgerStateOffsetV2)
	e.TestRaxRax()
	empty := e.JzRel32()
	e.CmpRaxImm32(int32(cloneStackLiveV2))
	live := e.JzRel32()
	e.CmpRaxImm32(int32(cloneStackRetiredV2))
	retired := e.JzRel32()
	// ARMED, RUNNING and every in-flight state conserve all six child charges.
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, empty, len(e.Buf))
	for offset := int32(8); offset < KernelNormalStackCloneOwnerLedgerBytesV2; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	emptyDone := e.JmpRel32()
	patchMemoryRuntimeJump(e, retired, len(e.Buf))
	e.MovRaxFromRdiDisp(cloneStackLedgerChargedBytesV2)
	c.requireRaxLiteralV2(0)
	e.MovRaxFromRdiDisp(cloneStackLedgerRuntimeGenerationV2)
	e.TestRaxRax()
	published := e.JnzRel32()
	// A mmap/protection failure can retire before publishing any tuple. The
	// complete remaining ledger must still be virgin, with no possible clone.
	for offset := int32(8); offset < KernelNormalStackCloneOwnerLedgerBytesV2; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	unpublishedDone := e.JmpRel32()
	patchMemoryRuntimeJump(e, live, len(e.Buf))
	e.MovRaxFromRdiDisp(cloneStackLedgerChargedBytesV2)
	c.requireRaxLiteralV2(runtimeabi.KernelNormalStackCandidateExtentV1)
	patchMemoryRuntimeJump(e, published, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildNativeCloneLedgerV2)
	e.MovRaxFromRdiDisp(cloneStackLedgerRuntimeGenerationV2)
	c.requireRaxLocalV2(actorChildOwnerGeneration)
	e.MovRaxFromRdiDisp(cloneStackLedgerRootGenerationV2)
	e.MovRdxFromRbpDisp(actorChildRoot)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{cloneStackLedgerProcessDomainV2, runtimeabi.MemoryProcessRootDomainHandleV2},
		{cloneStackLedgerProcessAuthorityV2, runtimeabi.MemoryProcessRootAllocatorAuthorityV1},
		{cloneStackLedgerActivationV2, cloneStackIssuedActivationGenerationV2},
		{cloneStackLedgerTokenV2, cloneStackIssuedActivationGenerationV2},
		{cloneStackLedgerContextGenerationV2, cloneStackIssuedContextGenerationV2},
		{cloneStackLedgerMappingExtentV2, runtimeabi.KernelNormalStackCandidateExtentV1},
		{cloneStackLedgerGuardBytesV2, runtimeabi.KernelNormalStackCandidateGuardBytesV1},
		{cloneStackLedgerReaderBoundV2, 0},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxLiteralV2(field.value)
	}
	for offset := int32(216); offset < KernelNormalStackCloneOwnerLedgerBytesV2; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	for _, field := range []struct {
		offset int32
		name   string
		addend int32
	}{
		{cloneStackLedgerCloneSourceV2, KernelNormalStackCloneOwnerSourceSymbolV2, 0},
		{cloneStackLedgerCaptureV2, KernelNormalStackCloneOwnerCaptureSymbolV2, 0},
		{cloneStackLedgerIssuerV2, KernelNormalStackCloneOwnerFDSourceSymbolV2, 128},
		{cloneStackLedgerJoinSourceV2, KernelNormalStackCloneOwnerSourceSymbolV2, 256},
	} {
		e.MovRdiFromRbpDisp(actorChildNativeCloneLedgerV2)
		e.MovRaxFromRdiDisp(field.offset)
		at = e.LeaRdxRipDisp()
		*c.relocs = append(
			*c.relocs,
			tobj.Reloc{
				Kind:   tobj.RelocDataDisp32,
				At:     uint32(at),
				Name:   field.name,
				Addend: actorNativeRelocDataAddendV2(field.addend),
			},
		)
		e.CmpRaxRdx()
		owned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, owned, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildNativeCloneLedgerV2)
	e.MovRaxFromRdiDisp(cloneStackLedgerPositiveTIDV2)
	e.TestRaxRax()
	joined := e.JnzRel32()
	for offset :=
		cloneStackLedgerStartupJoinedV2; offset <= cloneStackLedgerStartupChildMaskV2; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	e.MovRaxFromRdiDisp(cloneStackLedgerRawCloneResultV2)
	e.TestRaxRax()
	negative := e.JlRel32()
	c.requireRaxLiteralV2(0)
	at = e.LeaRaxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerSourceSymbolV2,
		},
	)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	c.requireRaxLiteralV2(1) // still PREPARED, no irreversible arm
	for offset := int32(8); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	for offset := int32(256); offset < 384; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	neverClonedDone := e.JmpRel32()
	patchMemoryRuntimeJump(e, negative, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildNativeCloneLedgerV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxLiteralV2(cloneStackRetiredV2)
	e.MovRaxFromRdiDisp(cloneStackLedgerRawCloneResultV2)
	e.Emit(0x48, 0x3d, 0x01, 0xf0, 0xff, 0xff)
	errno := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, errno, len(e.Buf))
	// The negative value came from the fixed native clone syscall and was
	// classified by Memory before its exact stack release. It is not an input.
	at = e.LeaRdxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerSourceSymbolV2,
		},
	)
	e.MovRdiRdx()
	e.MovRdxFromRdiDisp(8)
	e.CmpRaxRdx()
	nativeNegative := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, nativeNegative, len(e.Buf))
	e.MovRaxFromRdiDisp(0)
	c.requireRaxLiteralV2(6)
	for offset := int32(16); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	negativeDone := e.JmpRel32()
	patchMemoryRuntimeJump(e, joined, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildNativeCloneLedgerV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxLiteralV2(cloneStackRetiredV2)
	e.MovRaxFromRdiDisp(cloneStackLedgerStartupJoinedV2)
	c.requireRaxLiteralV2(1)
	e.MovRaxFromRdiDisp(cloneStackLedgerStartupChildLedgerV2)
	c.requireRaxLocalV2(actorChildLedger)
	e.MovRaxFromRdiDisp(cloneStackLedgerStartupChildDomainV2)
	c.requireRaxLocalV2(domainActorRuntimeDomain)
	e.MovRaxFromRdiDisp(cloneStackLedgerStartupChildAuthorityV2)
	c.requireRaxLocalV2(domainActorRuntimeAuthority)
	e.MovRaxFromRdiDisp(cloneStackLedgerStartupChildMaskV2)
	c.requireRaxLiteralV2(runtimeabi.MemoryActorChildRequiredMaskV1)
	at = e.LeaRaxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerStartupJoinedSymbolV2,
		},
	)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 2}, {24, cloneStackIssuedActivationGenerationV2}, {32, cloneStackIssuedContextGenerationV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxLiteralV2(field.value)
	}
	e.MovRaxFromRdiDisp(8)
	c.requireRaxLocalV2(actorChildOwnerGeneration)
	e.MovRaxFromRdiDisp(16)
	e.MovRdxFromRbpDisp(actorChildNativeCloneLedgerV2)
	e.Emit(0x48, 0x8b, 0x52, byte(cloneStackLedgerRootGenerationV2))
	e.CmpRaxRdx()
	joinedRoot := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, joinedRoot, len(e.Buf))
	for _, field := range []struct {
		offset int32
		name   string
	}{
		{40, KernelNormalStackCloneOwnerSourceSymbolV2}, {48, KernelNormalStackCloneOwnerDrainSymbolV2},
		{56, KernelNormalStackCloneOwnerReaderSymbolV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		at = e.LeaRdxRipDisp()
		*c.relocs = append(
			*c.relocs,
			tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: field.name},
		)
		e.CmpRaxRdx()
		owned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, owned, len(e.Buf))
	}
	// Admission176 is written only after actual cold join, full FD/table
	// census, no-borrow constructor closure and all-six protected identity
	// checks. Recheck the live native publications; stack join alone is absent.
	for _, source := range []struct {
		name  string
		state uint64
	}{
		{KernelNormalStackCloneOwnerSourceSymbolV2, 5}, {KernelNormalStackCloneOwnerDrainSymbolV2, 2},
		{KernelNormalStackCloneOwnerFDSourceSymbolV2, 6},
	} {
		at = e.LeaRaxRipDisp()
		*c.relocs = append(
			*c.relocs,
			tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: source.name},
		)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(0)
		c.requireRaxLiteralV2(source.state)
	}
	at = e.LeaRaxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerReaderSymbolV2,
		},
	)
	e.MovRdiRax()
	for offset := int32(0); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV2(0)
	}
	for _, branch := range []int{emptyDone, unpublishedDone, neverClonedDone, negativeDone} {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
}
