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

const ActorChildPartialStartupAbortSymbolV3 = "__rtm_actor_child_abort_after_partial_startup_" +
	"candidate_v3"

type actorChildAbortKindV3 uint8

const (
	actorChildCompleteAbortV2 actorChildAbortKindV3 = iota
	actorChildPartialAbortV3
)
const (
	actorChildPartialAdmissionV3 int32 = -904
	actorChildPartialCaptureV3   int32 = -912
	actorChildPartialLedgerV3    int32 = -920
	actorChildPartialCompanionV3 int32 = -928
	actorChildPartialScratchV3   int32 = -936
	actorChildPartialFSV3        int32 = -944
	actorChildPartialFDSourceV3  int32 = -952
	actorChildPartialReaderV3    int32 = -960
	actorChildPartialOwnerV3     int32 = -968
)

func (c actorChildNativeEmitterV2) abortFrameBytesV3() int32 {
	switch c.abortKind {
	case actorChildCompleteAbortV2:
		return actorChildNativeFrameBytesV2
	case actorChildPartialAbortV3:
		if c.operation != actorChildNativeAbortV2 {
			panic("actor child: partial constructor has a foreign operation")
		}
		return 1024
	default:
		panic("actor child: unknown compiler abort kind")
	}
}
func (c actorChildNativeEmitterV2) abortLedgerNameV3() string {
	switch c.abortKind {
	case actorChildCompleteAbortV2:
		return ""
	case actorChildPartialAbortV3:
		return ActorChildNativeLedgerSymbolV2
	default:
		panic("actor child: unknown compiler abort kind")
	}
}

// Catalog verification fixes literal comparisons. It authenticates neither a
// source pointer nor native initialization, CALL provenance or map ownership.
func actorChildNativeConstructorContextV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) ([32]byte, [runtimeabi.MemoryActorChildCountV1]runtimeabi.MemoryActorChildDescriptorV1, error) {
	var descriptors [runtimeabi.MemoryActorChildCountV1]runtimeabi.MemoryActorChildDescriptorV1
	if err := identity.VerifyV2(); err != nil {
		return [32]byte{}, descriptors, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return [32]byte{}, descriptors, err
	}
	integrated, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok || integrated.SuccessorDigest == ([32]byte{}) {
		return [32]byte{}, descriptors, fmt.Errorf("partial child v3: successor Runtime identity absent")
	}
	for index := range descriptors {
		kind := runtimeabi.MemoryActorChildKindV1(index + 1)
		binding, present := bindings.BindingV2(kind)
		parent, frozen := runtimeabi.MemoryActorChildDescriptorForKindV1(kind)
		if !present || !frozen || binding.ParentDescriptor != parent ||
			binding.IdentityCatalogDigest != identity.DigestV2() ||
			binding.Source.SuccessorDigest == ([32]byte{}) {
			return [32]byte{}, descriptors, fmt.Errorf("partial child v3: exact binding differs")
		}
		descriptors[index] = parent
		descriptors[index].LayoutDigest = binding.Source.SuccessorDigest
	}
	return integrated.SuccessorDigest, descriptors, nil
}

// BuildLinuxX64ActorChildPartialAbortCandidateV3 emits only the separate
// token-in/status-out consumer. It owns no second child or normal-stack ledger.
// Six incoming origins are the actual fixed coordinator E8s. Admission640 is
// issued only by the separate protected native receiver, never by callers.
// The unconditional BUSY precedes its claim, munmap and every debit.
func BuildLinuxX64ActorChildPartialAbortCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	if err := verifyKernelPartialStartupABIV3(); err != nil {
		return nil, err
	}
	runtimeDigest, descriptors, err := actorChildNativeConstructorContextV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf(
		"tetra.memrt.actor-child-partial-abort-private.v3\nparams=1\nreturns=1\nidentity=%x\nbindings="+
			"%x\nabort=%x\nadmission=640-oneuse\norder=06-to-01\ninit=31\ncomplete176=unchanged\nclaim="+
			"before-irreversible-unmap\nfailure=inflight-no-replay-no-credit\nmutation=busy-until-whole-"+
			"origin-writer-closure\n",
		identity.DigestV2(),
		bindings.DigestV2(),
		runtimeabi.KernelDeadlineConstructionAbortContractDigestV3(),
	)))
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__memrt_actor_child_partial_abort_candidate_v3",
		CompilerVersion:    "tetra-memrt-actor-child-partial-abort-candidate-v3",
		RequirementProfile: &profile,
		BSSBytes:           linuxX64MemoryLifecycleBSSBytes,
		BSSAlign:           linuxX64MemoryLifecycleBSSAlign,
		Symbols: []tobj.Symbol{
			{
				Name:              ActorChildPartialStartupAbortSymbolV3,
				Section:           tobj.SymbolSectionCodeV1,
				HasSignature:      true,
				ParamSlots:        1,
				ReturnSlots:       1,
				HasContractDigest: true,
				ContractDigest:    digest,
			},
		},
	}
	e := &x64.Emitter{}
	c := actorChildNativeEmitterV2{
		e:             e,
		relocs:        &object.Relocs,
		operation:     actorChildNativeAbortV2,
		symbol:        ActorChildPartialStartupAbortSymbolV3,
		descriptors:   descriptors,
		runtimeDigest: runtimeDigest,
		abortKind:     actorChildPartialAbortV3,
	}
	c.emitAbortV2()
	object.Code = e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, err
	}
	return object, nil
}
func ValidateLinuxX64ActorChildPartialAbortCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	candidate *tobj.Object,
) error {
	if candidate == nil {
		return fmt.Errorf("partial child v3: object absent")
	}
	want, err := BuildLinuxX64ActorChildPartialAbortCandidateV3(identity, bindings)
	if err != nil {
		return err
	}
	a, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	b, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(a, b) {
		return fmt.Errorf("partial child v3: actual constructor differs")
	}
	return nil
}

func (c actorChildNativeEmitterV2) partialFixedDataV3(name string, local int32) {
	at := c.e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: name})
	c.e.MovMem64RbpDispRax(local)
	c.requirePointerV2(local, 63)
}
func (c actorChildNativeEmitterV2) partialWordV3(local, offset int32, value uint64) {
	c.e.MovRdiFromRbpDisp(local)
	c.e.MovRaxFromRdiDisp(offset)
	c.requireRaxLiteralV2(value)
}
func (c actorChildNativeEmitterV2) partialEqualV3(local, offset, wantLocal int32) {
	c.e.MovRdiFromRbpDisp(local)
	c.e.MovRaxFromRdiDisp(offset)
	c.requireRaxLocalV2(wantLocal)
}

func (c actorChildNativeEmitterV2) requirePartialStartupAdmissionV3() {
	e := c.e
	c.partialFixedDataV3(KernelPartialStartupAdmissionSymbolV3, actorChildPartialAdmissionV3)
	c.partialFixedDataV3(KernelNormalStackCloneOwnerLedgerSymbolV2, actorChildNativeCloneLedgerV2)
	c.partialFixedDataV3(KernelNormalStackCloneOwnerCaptureSymbolV2, actorChildPartialCaptureV3)
	c.partialFixedDataV3(
		runtimeabi.KernelDeadlineConstructionRollbackSourceSymbolV3,
		actorChildPartialLedgerV3,
	)
	c.partialFixedDataV3(
		runtimeabi.KernelDeadlineConstructionAbortSourceSymbolV3,
		actorChildPartialCompanionV3,
	)
	for _, field := range []struct {
		off   int32
		value uint64
	}{
		{0, 2}, {8, 1}, {48, runtimeabi.MemoryProcessRootDomainHandleV2}, {
			56,
			runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		{
			128,
			cloneStackIssuedActivationGenerationV2,
		}, {136, cloneStackIssuedContextGenerationV2}, {152, cloneStackIssuedActivationGenerationV2},
		{160, 63}, {168, 31}, {184, 6}, {216, 1}, {224, 0x100000002}, {248, 0},
	} {
		c.partialWordV3(actorChildPartialAdmissionV3, field.off, field.value)
	}
	for _, field := range []struct{ off, local int32 }{
		{16, actorChildRoot}, {32, domainActorRuntimeArena}, {40, actorChildOwnerGeneration},
		{64, domainActorRuntimeDomain}, {72, domainActorRuntimeAuthority}, {80, actorChildLedger},
		{
			88,
			actorChildNativeCloneLedgerV2,
		}, {96, actorChildPartialCaptureV3}, {104, actorChildPartialLedgerV3}, {
			112,
			actorChildPartialCompanionV3,
		},
	} {
		c.partialEqualV3(actorChildPartialAdmissionV3, field.off, field.local)
	}
	e.MovRdiFromRbpDisp(actorChildRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	e.MovMem64RbpDispRax(actorChildPartialScratchV3)
	c.partialEqualV3(actorChildPartialAdmissionV3, 24, actorChildPartialScratchV3)
	c.requireHeaderOwnerV2()
	c.partialWordV3(actorChildLedger, runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1, 63)
	c.partialWordV3(actorChildLedger, runtimeabi.MemoryActorChildHeaderInitializedMaskV1, 31)
	c.partialWordV3(actorChildLedger, runtimeabi.MemoryActorChildHeaderNextGenerationV1, (1<<32)+6)
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
	e.MovEdxImm32(63)
	e.Emit(0x48, 0x31, 0xd0) // exact remaining subset = 63 xor actual aborted mask
	e.MovMem64RbpDispRax(actorChildPartialScratchV3)
	c.partialEqualV3(actorChildPartialAdmissionV3, 192, actorChildPartialScratchV3)
	c.partialEqualV3(actorChildPartialAdmissionV3, 200, actorChildNativeChargedBytesV2)
	c.partialEqualV3(actorChildPartialAdmissionV3, 208, actorChildNativeChargedBlocksV2)
	var originalBytes uint64
	for _, descriptor := range c.descriptors {
		originalBytes += descriptor.Extent
	}
	c.partialWordV3(actorChildPartialAdmissionV3, 176, originalBytes)
	// Every retained tuple stays identical even after a higher kind is unmapped.
	// Neither these retained addresses nor snapshots are dereferenced as maps.
	for index, descriptor := range c.descriptors {
		row := int32(
			runtimeabi.MemoryActorChildHeaderBytesV1 + index*runtimeabi.MemoryActorChildRowBytesV1,
		)
		tuple := int32(256 + index*64)
		for _, field := range []struct{ row, tuple int32 }{
			{40, 0},
			{48, 8},
			{32, 16},
			{56, 24},
			{8, 32},
			{16, 40},
			{64, 48},
			{72, 56},
		} {
			e.MovRdiFromRbpDisp(actorChildLedger)
			e.MovRaxFromRdiDisp(row + field.row)
			e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
			e.MovRdxFromRdiDisp(tuple + field.tuple)
			e.CmpRaxRdx()
			equal := e.JzRel32()
			c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			patchMemoryRuntimeJump(e, equal, len(e.Buf))
		}
		e.MovRdiFromRbpDisp(actorChildLedger)
		e.AddRdiImm32(row)
		c.requireDigestAtRdiV2(80, descriptor.LayoutDigest)
		for off := int32(112); off < 192; off += 8 {
			e.MovRaxFromRdiDisp(off)
			c.requireRaxLiteralV2(0)
		}
	}
	c.requirePartialNativeContinuationV3()
	c.requirePartialAttachedMainV3()
	// Recheck live Runtime and coordinator after all external source reads.
	c.authenticateRuntimeV2()
	c.requireCoordinatorV2(actorChildCoordinatorAbortingV2)
	c.requireSourceForRowV2(uint64(runtimeabi.ActorChildSourceAbortingV2))
	c.requireReverseAbortV2()
	c.requireChargeLedgerV2()
	c.partialEqualV3(actorChildPartialAdmissionV3, 200, actorChildNativeChargedBytesV2)
	c.partialEqualV3(actorChildPartialAdmissionV3, 208, actorChildNativeChargedBlocksV2)
}

func (c actorChildNativeEmitterV2) requirePartialNativeContinuationV3() {
	e := c.e
	c.partialFixedDataV3(KernelNormalStackCloneOwnerFDSourceSymbolV2, actorChildPartialFDSourceV3)
	c.partialFixedDataV3(KernelNormalStackCloneOwnerReaderSymbolV2, actorChildPartialReaderV3)
	c.partialFixedDataV3(KernelNormalStackCloneOwnerInternalOwnerSymbolV2, actorChildPartialOwnerV3)
	c.partialFixedDataV3(KernelNormalStackCloneOwnerSourceSymbolV2, actorChildPartialScratchV3)
	c.partialEqualV3(actorChildPartialAdmissionV3, 120, actorChildPartialScratchV3)
	c.partialEqualV3(actorChildNativeCloneLedgerV2, 120, actorChildPartialScratchV3)
	c.partialEqualV3(actorChildPartialCompanionV3, 136, actorChildPartialScratchV3)
	for _, field := range []struct{ delta, local int32 }{
		{192, actorChildPartialScratchV3},
		{1984, actorChildPartialReaderV3},
		{2112, actorChildPartialLedgerV3},
	} {
		e.MovRaxFromRbpDisp(actorChildPartialFDSourceV3)
		e.AddRaxImm32(field.delta)
		bounded := e.JaeRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, bounded, len(e.Buf))
		c.requireRaxLocalV2(field.local)
	}
	c.partialEqualV3(actorChildPartialCompanionV3, 16, actorChildPartialOwnerV3)
	c.partialEqualV3(actorChildPartialCompanionV3, 144, actorChildPartialReaderV3)
	c.partialWordV3(actorChildPartialOwnerV3, 0, 0x100000002)
	c.partialWordV3(actorChildPartialOwnerV3, 24, 1)
	e.MovRdiFromRbpDisp(actorChildPartialOwnerV3)
	c.requireDigestAtRdiV2(160, runtimeabi.KernelDeadlineInternalOwnerContractDigestV2())
	for _, pair := range [][2]int32{{120, 232}, {56, 24}, {72, 40}, {96, 128}, {104, 136}} {
		e.MovRdiFromRbpDisp(actorChildPartialOwnerV3)
		e.MovRaxFromRdiDisp(pair[0])
		e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
		e.MovRdxFromRdiDisp(pair[1])
		e.CmpRaxRdx()
		match := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, match, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildPartialReaderV3)
	for off := int32(0); off < 64; off += 8 {
		e.MovRaxFromRdiDisp(off)
		c.requireRaxLiteralV2(0)
	}
	e.MovRdiFromRbpDisp(actorChildPartialFDSourceV3)
	e.AddRdiImm32(1024)
	for off := int32(0); off < 768; off += 8 {
		e.MovRaxFromRdiDisp(off)
		c.requireRaxLiteralV2(0)
	}
	c.partialWordV3(actorChildNativeCloneLedgerV2, 0, cloneStackRetiredV2)
	c.partialWordV3(actorChildNativeCloneLedgerV2, 72, 0)
	c.partialEqualV3(actorChildNativeCloneLedgerV2, 112, actorChildOwnerGeneration)
	c.partialEqualV3(actorChildNativeCloneLedgerV2, 128, actorChildPartialCaptureV3)
	for off := int32(168); off < 256; off += 8 {
		c.partialWordV3(actorChildNativeCloneLedgerV2, off, 0)
	} // complete176 never acts as partial admission
	c.partialWordV3(actorChildPartialCaptureV3, 0, 2)
	c.partialEqualV3(actorChildPartialCaptureV3, 72, actorChildOwnerGeneration)
	c.partialEqualV3(actorChildPartialCaptureV3, 64, domainActorRuntimeArena)
	e.MovRdiFromRbpDisp(actorChildPartialCaptureV3)
	e.MovRaxFromRdiDisp(56)
	e.MovMem64RbpDispRax(actorChildPartialScratchV3)
	c.partialEqualV3(actorChildPartialAdmissionV3, 24, actorChildPartialScratchV3)
	c.partialWordV3(actorChildPartialCompanionV3, 0, 0x100000007)
	c.partialWordV3(actorChildPartialCompanionV3, 8, 1)
	c.partialWordV3(actorChildPartialCompanionV3, 24, 1)
	c.partialWordV3(actorChildPartialCompanionV3, 32, 0x100000002)
	for _, field := range []struct{ off, local int32 }{
		{48, domainActorRuntimeArena}, {56, actorChildOwnerGeneration}, {
			112,
			actorChildPartialCaptureV3,
		}, {128, actorChildPartialLedgerV3},
	} {
		c.partialEqualV3(actorChildPartialCompanionV3, field.off, field.local)
	}
	e.MovRdiFromRbpDisp(actorChildPartialCompanionV3)
	c.requireDigestAtRdiV2(224, runtimeabi.KernelDeadlineConstructionAbortContractDigestV3())
	for _, pair := range [][2]int32{
		{40, 232},
		{72, 24},
		{88, 128},
		{96, 136},
		{136, 120},
		{168, 152},
		{176, 144},
		{208, 240},
		{216, 144},
	} {
		e.MovRdiFromRbpDisp(actorChildPartialCompanionV3)
		e.MovRaxFromRdiDisp(pair[0])
		e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
		e.MovRdxFromRdiDisp(pair[1])
		e.CmpRaxRdx()
		equal := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, equal, len(e.Buf))
	}
	c.partialWordV3(actorChildPartialLedgerV3, 0, 6)
	c.partialWordV3(actorChildPartialLedgerV3, 104, 1)
	c.partialWordV3(actorChildPartialLedgerV3, 440, 0)
	c.partialWordV3(actorChildPartialLedgerV3, 464, 0)
	c.partialWordV3(actorChildPartialLedgerV3, 472, 0)
	c.partialWordV3(actorChildPartialLedgerV3, 488, 0)
	c.partialEqualV3(actorChildPartialLedgerV3, 8, actorChildOwnerGeneration)
	c.partialEqualV3(actorChildPartialLedgerV3, 40, actorChildPartialCaptureV3)
	c.partialEqualV3(actorChildPartialLedgerV3, 480, actorChildPartialCompanionV3)
	// The native terminated sources and issued subset census were checked by
	// the protected issuer. Full immutable writer/CFG proof must keep them so
	// through this separate consumer. Native phase6/zero alone cannot prove it.
}

func (c actorChildNativeEmitterV2) requirePartialAttachedMainV3() {
	e := c.e
	c.partialWordV3(actorChildRoot, linuxX64MemoryRootWorkerCountOffset, 1)
	c.partialWordV3(
		actorChildRoot,
		linuxX64MemoryRootProcessHandleOffset,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	c.partialWordV3(
		actorChildRoot,
		linuxX64MemoryRootProcessAllocatorAuthorityOffset,
		runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
	)
	emitWorkerArchGetFS(e, actorChildPartialFSV3)
	fsOK := e.JgeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, fsOK, len(e.Buf))
	e.MovRaxFromRbpDisp(actorChildPartialFSV3)
	c.requireRaxNonzeroV2()
	e.MovRdiFromRbpDisp(actorChildRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.CmpRaxRdx()
	main := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, main, len(e.Buf))
	e.MovRdiRax()
	e.MovR8dImm32(1)
	emitWorkerValidateTLSControlAtRdi(
		e,
		func() { c.failV2(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached) },
	)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	active := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, active, len(e.Buf))
	c.partialEqualV3(actorChildPartialFSV3, linuxX64MemoryWorkerSelfOffset, actorChildPartialFSV3)
	c.partialWordV3(actorChildPartialFSV3, linuxX64MemoryWorkerIDOffset, 1)
	c.partialWordV3(
		actorChildPartialFSV3,
		linuxX64MemoryWorkerDomainOffset,
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityControlOffset)
	e.MovMem64RbpDispRax(actorChildPartialScratchV3)
	c.partialEqualV3(actorChildPartialCompanionV3, 64, actorChildPartialScratchV3)
}

// This unconditional instruction fence is part of the actual constructor,
// not an arming flag. The final binding must not remove or bypass it.
func (c actorChildNativeEmitterV2) emitPartialStartupClosureFenceV3() {
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
}

func (c actorChildNativeEmitterV2) claimPartialStartupAdmissionV3() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
	e.MovEaxImm32(2)
	e.MovR8dImm32(3)
	e.Emit(0xf0, 0x4c, 0x0f, 0xb1, 0x07)
	claimed := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, claimed, len(e.Buf))
	// CONSUMING3 remains irreversible after any ambiguous syscall/debit or
	// interruption. ABORT_INFLIGHT is also published before actual munmap.
}

func (c actorChildNativeEmitterV2) completePartialStartupAdmissionV3() {
	e := c.e
	c.partialWordV3(actorChildPartialAdmissionV3, 0, 3)
	e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
	e.MovRaxFromRdiDisp(192)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x31, 0xd0)
	e.MovMem64RdiDispRax(192)
	e.MovMem64RbpDispRax(actorChildPartialScratchV3)
	e.MovRaxFromRdiDisp(200)
	e.MovRdxFromRbpDisp(actorChildExtent)
	e.CmpRaxRdx()
	bytes := e.JaeRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, bytes, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.MovMem64RdiDispRax(200)
	e.MovRaxFromRdiDisp(208)
	e.TestRaxRax()
	blocks := e.JnzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, blocks, len(e.Buf))
	e.SubRaxImm32(1)
	e.MovMem64RdiDispRax(208)
	// Compare post-debit exact ledger balances before the sole success receipt.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1)
	e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
	e.MovRdxFromRdiDisp(200)
	e.CmpRaxRdx()
	balanced := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, balanced, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1)
	e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
	e.MovRdxFromRdiDisp(208)
	e.CmpRaxRdx()
	count := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, count, len(e.Buf))
	e.MovRaxFromRbpDisp(actorChildPartialScratchV3)
	e.TestRaxRax()
	more := e.JnzRel32()
	e.MovR8dImm32(4)
	final := e.JmpRel32()
	patchMemoryRuntimeJump(e, more, len(e.Buf))
	e.MovR8dImm32(2)
	patchMemoryRuntimeJump(e, final, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildPartialAdmissionV3)
	e.MovEaxImm32(3)
	e.Emit(0xf0, 0x4c, 0x0f, 0xb1, 0x07)
	published := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, published, len(e.Buf))
}

// This exported diagnostic validates serialized structure only. It is never
// called to grant native admission or to authorize unmap, debit or a receipt.
func ValidateKernelPartialStartupAdmissionSnapshotV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	raw []byte,
	phase uint64,
) error {
	_, descriptors, err := actorChildNativeConstructorContextV3(identity, bindings)
	if err != nil {
		return err
	}
	if len(raw) != 640 {
		return fmt.Errorf("partial admission snapshot: extent differs")
	}
	word := func(off int) uint64 { return binary.LittleEndian.Uint64(raw[off : off+8]) }
	if phase != 2 &&
		phase != 3 &&
		phase != 4 &&
		phase != 5 ||
		word(0) != phase ||
		word(8) != 1 ||
		word(160) != 63 ||
		word(168) != 31 ||
		word(184) != 6 || word(216) != 1 || word(224) != 0x100000002 || word(232) > 2 || word(248) != 0 {
		return fmt.Errorf("partial admission snapshot: state/oneuse/prefix differs")
	}
	for _, off := range []int{16, 32, 80, 88, 96, 104, 112, 120} {
		if word(off) == 0 || word(off)&63 != 0 {
			return fmt.Errorf("partial admission snapshot: source geometry differs")
		}
	}
	if word(32)&4095 != 0 || word(24) == 0 || word(40) == 0 || word(64) == 0 || word(72) == 0 ||
		word(
			48,
		) != runtimeabi.MemoryProcessRootDomainHandleV2 ||
		word(56) != runtimeabi.MemoryProcessRootAllocatorAuthorityV1 ||
		word(
			128,
		) != cloneStackIssuedActivationGenerationV2 ||
		word(136) != cloneStackIssuedContextGenerationV2 ||
		word(152) != word(128) ||
		word(144) < 1 || word(144) > 3 || word(144) == 2 && int64(word(240)) >= 0 {
		return fmt.Errorf("partial admission snapshot: complete generation/termination binding differs")
	}
	remaining := word(192)
	switch remaining {
	case 63, 31, 15, 7, 3, 1, 0:
	default:
		return fmt.Errorf("partial admission snapshot: reverse subset differs")
	}
	if phase == 2 && remaining == 0 || phase == 4 && remaining != 0 {
		return fmt.Errorf("partial admission snapshot: terminal replay differs")
	}
	var original, live, blocks uint64
	for index, descriptor := range descriptors {
		off := 256 + index*64
		base, extent, generation, token := word(off), word(off+8), word(off+16), word(off+24)
		if base == 0 || base&4095 != 0 || base > ^uint64(0)-extent || extent != descriptor.Extent ||
			generation != (1<<32)+uint64(index+1) || token != (generation<<3)|uint64(index+1) ||
			word(off+32) != word(64) || word(off+40) != word(72) ||
			word(
				off+48,
			) != uint64(
				index+1,
			)|uint64(
				descriptor.GroupRank,
			)<<32 || word(off+56) != uint64(descriptor.EntryKind) {
			return fmt.Errorf("partial admission snapshot: full tuple differs")
		}
		for other := 0; other < index; other++ {
			start, end := word(256+other*64), word(256+other*64)+word(264+other*64)
			if base < end && start < base+extent {
				return fmt.Errorf("partial admission snapshot: owned mappings overlap")
			}
		}
		original += extent
		if remaining&(1<<index) != 0 {
			live += extent
			blocks++
		}
	}
	if word(176) != original || word(200) != live || word(208) != blocks {
		return fmt.Errorf("partial admission snapshot: exact charge conservation differs")
	}
	return nil
}
