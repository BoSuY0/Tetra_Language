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

// This separate, unselected fragment owns only its admission640. Named shared
// ledgers must resolve to their genuine complete Memory producers. Native
// sources, getters and all final writer/alias/CFG proofs are separate inputs to
// canonical composition. No host snapshot or source-shaped row grants them.
const (
	KernelPartialStartupReclaimSymbolV3       = "__memrt_kernel_partial_startup_reclaim_candidate_v3"
	KernelPartialStartupReclaimReturnSymbolV3 = "__tetra_actor_reactor_partial_startup_reclaim_" +
		"return_candidate_v4"
	KernelPartialStartupAdmissionSymbolV3 = "__memrt_kernel_partial_startup_admission_" +
		"candidate_v3"
	KernelPartialStartupAbortGetReturnSymbolV3 = "__memrt_kernel_deadline_construction_abort_" +
		"get_return_candidate_v3"
	KernelPartialStartupCapabilityGetterSymbolV3 = "__tetra_actor_reactor_partial_fd_capability_" +
		"table_get_candidate_v4"
	KernelPartialStartupRegistrationGetterSymbolV3 = "__tetra_actor_reactor_partial_fd_registration_" +
		"table_get_candidate_v4"
	KernelPartialStartupCapabilityReturnSymbolV3 = "__memrt_kernel_partial_capability_get_return_" +
		"candidate_v3"
	KernelPartialStartupRegistrationReturnSymbolV3 = "__memrt_kernel_partial_registration_get_" +
		"return_candidate_v3"
	KernelPartialStartupResourceReturnSymbolV3 = "__memrt_kernel_partial_process_image_resource_get_" +
		"return_candidate_v3"
	KernelPartialStartupAdmissionBytesV3       = 640
	KernelPartialStartupAdmissionHeaderBytesV3 = 256
	KernelPartialStartupAdmissionAlignmentV3   = 64
)

const (
	kernelPartialVirginV3 uint64 = iota
	kernelPartialClaimingV3
	kernelPartialAdmittedV3
	kernelPartialConsumingV3
	kernelPartialConsumedV3
	kernelPartialPoisonedV3
)

const (
	partialAdmissionLocalV3 int32 = -784
	partialCompanionLocalV3 int32 = -792
	partialLedgerLocalV3    int32 = -800
	partialKindLocalV3      int32 = -808
	partialPrefixLocalV3    int32 = -816
	partialScratchLocalV3   int32 = -824
)

// These are copied observations of real constructor instructions, not permits.
type KernelPartialStartupReclaimSitesV3 struct {
	CodeOffset, CodeBytes                    uint32
	GetterReturn, CensusOffset, FinalOffset  uint32
	FenceOffset, FenceTarget, MutationOffset uint32
	FenceTemplate                            [10]byte
	Capture, Activation, Context             KernelNormalStackCloneOwnerReceiverCompareV2
}

type kernelPartialStartupEmitterV3 struct {
	*kernelNormalStackCloneOwnerEmitterV2
	sites       *KernelPartialStartupReclaimSitesV3
	abortDigest [32]byte
}

func verifyKernelPartialStartupABIV3() error {
	preimage := runtimeabi.KernelDeadlineConstructionAbortContractPreimageV3()
	digest, err := tobj.ParseContractDigest(
		"sha256:" + runtimeabi.KernelDeadlineConstructionAbortContractSHA256V3,
	)
	if err != nil {
		return err
	}
	if len(preimage) != runtimeabi.KernelDeadlineConstructionAbortContractPreimageBytesV3 ||
		runtimeabi.KernelDeadlineConstructionAbortContractDigestV3() != digest ||
		runtimeabi.KernelDeadlineConstructionAbortBytesV3 != 256 ||
		runtimeabi.KernelDeadlineConstructionRollbackBytesV3 != 512 ||
		runtimeabi.KernelDeadlineConstructionReactorDataPrefixBytesV3 != 2112 ||
		runtimeabi.KernelDeadlineConstructionReactorDataBytesV3 != 2624 ||
		runtimeabi.KernelDeadlineConstructionReactorBSSBytesV3 != 8425472 {
		return fmt.Errorf("partial startup v3: fixed abort ABI differs")
	}
	return verifyKernelNormalStackCloneOwnerProcessImageABIV3()
}

// BuildLinuxX64KernelPartialStartupReclaimCandidateV3 emits authentic receiver
// checks, whole subset census and the owned release/record sequence. Its
// unconditional BUSY precedes every release or admission write. Complete V2
// StartupJoined176, its six operations and public geometry stay unchanged.
func BuildLinuxX64KernelPartialStartupReclaimCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	object, _, err := buildLinuxX64KernelPartialStartupReclaimCandidateV3(identity, bindings)
	return object, err
}

func buildLinuxX64KernelPartialStartupReclaimCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, KernelPartialStartupReclaimSitesV3, error) {
	var sites KernelPartialStartupReclaimSitesV3
	if err := verifyKernelPartialStartupABIV3(); err != nil {
		return nil, sites, err
	}
	runtimeDigest, descriptors, err := actorChildNativeConstructorContextV3(identity, bindings)
	if err != nil {
		return nil, sites, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, sites, err
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__memrt_kernel_partial_startup_reclaim_candidate_v3",
		CompilerVersion:    "tetra-memrt-kernel-partial-startup-reclaim-candidate-v3",
		RequirementProfile: &profile, Data: make([]byte, KernelPartialStartupAdmissionBytesV3),
		BSSBytes: linuxX64MemoryLifecycleBSSBytes, BSSAlign: linuxX64MemoryLifecycleBSSAlign,
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf(
		"tetra.memrt.kernel-partial-startup-reclaim-private.v3\nidentity=%x\nbindings=%x\nabort="+
			"%x\nrecord=640\nclass=actual-unarmed-negative-joined\ninit=31\ncomplete176=unchanged\nsubset="+
			"issued-retired-generation1\nresource-policy=%x\nmutation=busy-until-whole-origin-writer-"+
			"closure\n",
		identity.DigestV2(),
		bindings.DigestV2(),
		runtimeabi.KernelDeadlineConstructionAbortContractDigestV3(),
		runtimeabi.RuntimeProcessImageResourcePolicyDigestV2(),
	)))
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name:              KernelPartialStartupReclaimSymbolV3,
		Section:           tobj.SymbolSectionCodeV1,
		HasSignature:      true,
		ParamSlots:        0,
		ReturnSlots:       1,
		HasContractDigest: true,
		ContractDigest:    digest,
	})
	e := &x64.Emitter{}
	commonSite := KernelNormalStackCloneOwnerReceiverEntryV2{Name: KernelPartialStartupReclaimSymbolV3}
	c := &kernelPartialStartupEmitterV3{
		kernelNormalStackCloneOwnerEmitterV2: &kernelNormalStackCloneOwnerEmitterV2{
			e:                   e,
			relocs:              &object.Relocs,
			symbols:             &object.Symbols,
			operation:           KernelPartialStartupReclaimSymbolV3,
			returnName:          KernelPartialStartupReclaimReturnSymbolV3,
			runtimeDigest:       runtimeDigest,
			childDescriptors:    descriptors,
			internalOwnerDigest: runtimeabi.KernelDeadlineInternalOwnerContractDigestV2(),
			imageOriginDigest:   runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2(),
			imagePolicyDigest:   runtimeabi.RuntimeProcessImageResourcePolicyDigestV2(),
			resourceKind:        cloneStackProcessImageResourceV3,
			receiverSite:        &commonSite,
			dataKind:            cloneStackSharedDataForPartialV3,
		}, sites: &sites, abortDigest: runtimeabi.KernelDeadlineConstructionAbortContractDigestV3(),
	}
	c.emitV3()
	sites.CodeBytes = uint32(len(e.Buf))
	sites.Capture = commonSite.Capture
	sites.Activation = commonSite.Activation
	sites.Context = commonSite.Context
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name: KernelPartialStartupAdmissionSymbolV3, Section: tobj.SymbolSectionDataV1, Offset: 0,
	})
	object.Code = e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, sites, err
	}
	if err := validateKernelPartialStartupSitesV3(object, sites); err != nil {
		return nil, sites, err
	}
	return object, sites, nil
}

func ValidateLinuxX64KernelPartialStartupReclaimCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2, candidate *tobj.Object,
) error {
	if candidate == nil {
		return fmt.Errorf("partial startup v3: object absent")
	}
	want, err := BuildLinuxX64KernelPartialStartupReclaimCandidateV3(identity, bindings)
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
		return fmt.Errorf("partial startup v3: actual constructor differs")
	}
	return nil
}

func LinuxX64KernelPartialStartupReclaimSitesV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (KernelPartialStartupReclaimSitesV3, error) {
	_, sites, err := buildLinuxX64KernelPartialStartupReclaimCandidateV3(identity, bindings)
	return sites, err
}

func validateKernelPartialStartupSitesV3(
	object *tobj.Object,
	sites KernelPartialStartupReclaimSitesV3,
) error {
	if object == nil || sites.CodeOffset != 0 || uint64(sites.CodeBytes) != uint64(len(object.Code)) ||
		sites.GetterReturn <= 4 || sites.GetterReturn >= sites.CensusOffset ||
		sites.CensusOffset >= sites.FinalOffset || sites.FinalOffset >= sites.FenceOffset ||
		uint64(
			sites.FenceOffset,
		)+10 != uint64(
			sites.MutationOffset,
		) || sites.MutationOffset >= sites.CodeBytes ||
		sites.FenceTarget >= sites.FenceOffset {
		return fmt.Errorf("partial startup v3: receiver/fence order differs")
	}
	template := []byte{0xb8, byte(runtimeabi.MemoryRuntimeV2StatusBusy), 0, 0, 0, 0xe9, 0, 0, 0, 0}
	disp := int64(sites.FenceTarget) - int64(sites.FenceOffset+10)
	if disp < -1<<31 || disp > 1<<31-1 {
		return fmt.Errorf("partial startup v3: refusal target differs")
	}
	binary.LittleEndian.PutUint32(template[6:], uint32(int32(disp)))
	if !bytes.Equal(object.Code[sites.FenceOffset:sites.FenceOffset+10], template) ||
		!bytes.Equal(sites.FenceTemplate[:], template) {
		return fmt.Errorf("partial startup v3: unconditional mutation refusal differs")
	}
	entry := KernelNormalStackCloneOwnerReceiverEntryV2{
		Name:      KernelPartialStartupReclaimSymbolV3,
		CodeBytes: sites.CodeBytes,
	}
	for _, observed := range []struct {
		site           KernelNormalStackCloneOwnerReceiverCompareV2
		source         string
		addend, offset int32
		value          uint64
	}{
		{sites.Capture, KernelNormalStackCloneOwnerCaptureSymbolV2, 0, 0, 2},
		{
			sites.Activation,
			KernelNormalStackCloneOwnerFDSourceSymbolV2,
			128,
			8,
			cloneStackIssuedActivationGenerationV2,
		},
		{
			sites.Context,
			KernelNormalStackCloneOwnerFDSourceSymbolV2,
			128,
			16,
			cloneStackIssuedContextGenerationV2,
		},
	} {
		if err := validateKernelNormalStackCloneOwnerReceiverCompareV2(
			object,
			entry,
			sites.CodeBytes,
			observed.site,
			observed.source,
			observed.addend,
			observed.offset,
			observed.value,
		); err != nil {
			return err
		}
	}
	return nil
}

func (c *kernelPartialStartupEmitterV3) fixedDataV3(name string, local int32) {
	at := c.e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: name})
	c.e.MovMem64RbpDispRax(local)
	c.e.Emit(0x48, 0xa9, 0x3f, 0, 0, 0)
	good := c.e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c *kernelPartialStartupEmitterV3) wordV3(local, offset int32, value uint64) {
	c.e.MovRdiFromRbpDisp(local)
	c.e.MovRaxFromRdiDisp(offset)
	c.requireRaxConstantV2(value)
}
func (c *kernelPartialStartupEmitterV3) equalV3(local, offset, wantLocal int32) {
	c.e.MovRdiFromRbpDisp(local)
	c.e.MovRaxFromRdiDisp(offset)
	c.requireRaxEqualsLocalV2(wantLocal)
}
func (c *kernelPartialStartupEmitterV3) maskV3(offset int32) {
	c.e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	c.e.MovEaxFromRdiDisp(offset)
}
func (c *kernelPartialStartupEmitterV3) maskWidthV3(offset int32, bits uint32) {
	c.maskV3(offset)
	c.e.Emit(0x25)
	emitDomainUint32(c.e, ^bits)
	c.requireRaxConstantV2(0)
}
func (c *kernelPartialStartupEmitterV3) masksEqualV3(a, b int32) {
	c.maskV3(a)
	c.e.MovEdxFromRdiDisp(b)
	c.e.CmpRaxRdx()
	good := c.e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}
func (c *kernelPartialStartupEmitterV3) subsetV3(child, parent int32) {
	c.maskV3(child)
	c.e.MovEdxFromRdiDisp(parent)
	c.e.Emit(0xf7, 0xd2, 0x21, 0xd0)
	c.requireRaxConstantV2(0)
}
func (c *kernelPartialStartupEmitterV3) maskSetV3(offset int32, bit uint32) int {
	c.maskV3(offset)
	c.e.Emit(0xa9)
	emitDomainUint32(c.e, bit)
	return c.e.JnzRel32()
}
func (c *kernelPartialStartupEmitterV3) requireSignedNegativeV3() {
	c.e.TestRaxRax()
	good := c.e.JlRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c *kernelPartialStartupEmitterV3) requireGetterV3(
	name, returned string,
	local int32,
	expected string,
) {
	e := c.e
	at := e.CallRel32()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: name})
	*c.symbols = append(
		*c.symbols,
		tobj.Symbol{Name: returned, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf))},
	)
	if returned == KernelPartialStartupAbortGetReturnSymbolV3 {
		c.sites.GetterReturn = uint32(len(e.Buf))
	}
	e.TestRaxRax()
	good := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
	if expected != "" {
		at = e.LeaRdxRipDisp()
		*c.relocs = append(
			*c.relocs,
			tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: expected},
		)
		e.CmpRaxRdx()
		own := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, own, len(e.Buf))
	}
	e.Emit(0x48, 0xa9, 0x3f, 0, 0, 0)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovMem64RbpDispRax(local)
}

func (c *kernelPartialStartupEmitterV3) emitV3() {
	c.beginV2()
	c.fixedDataV3(KernelPartialStartupAdmissionSymbolV3, partialAdmissionLocalV3)
	c.fixedDataV3(runtimeabi.KernelDeadlineConstructionRollbackSourceSymbolV3, partialLedgerLocalV3)
	c.requireGetterV3(
		runtimeabi.KernelDeadlineConstructionAbortGetSymbolV3,
		KernelPartialStartupAbortGetReturnSymbolV3,
		partialCompanionLocalV3,
		runtimeabi.KernelDeadlineConstructionAbortSourceSymbolV3,
	)
	c.requireCompanionAndOwnerV3()
	c.requireRollbackV3()
	c.requireChildSetV2(false, true)
	// The actual partial constructor currently fails before final mark06.
	c.wordV3(cloneStackChildLedgerLocalV2, runtimeabi.MemoryActorChildHeaderInitializedMaskV1, 31)
	c.requireTerminationV3()
	c.requireVirginReaderV2()
	c.requireUnboundLedgerV2()
	c.requireSubsetTablesV3()
	c.requireGetterV3(
		KernelNormalStackCloneOwnerProcessImageResourceGetterSymbolV3,
		KernelPartialStartupResourceReturnSymbolV3,
		cloneStackImageResourceLocalV2,
		"",
	)
	c.requireImageResourceSourceV2()
	c.requireVirginAdmissionV3()
	c.sites.FinalOffset = uint32(len(c.e.Buf))
	c.requireFinalProtectedSourceV2()
	c.requireCompanionAndOwnerV3()
	c.requireRollbackV3()
	c.requireTerminationV3()
	c.requireChildSetV2(false, true)
	c.wordV3(cloneStackChildLedgerLocalV2, runtimeabi.MemoryActorChildHeaderInitializedMaskV1, 31)
	c.requireVirginReaderV2()
	c.requireUnboundLedgerV2()
	c.requireImageResourceSourceV2()
	// Repeat the complete physical census after the resource getter. Repeated
	// loads still do not prove exclusion of a parent/alias/handler writer.
	c.requireTableCensusV3()
	c.requireOwnedRangesAndChargesV3()
	c.requireVirginAdmissionV3()
	c.sites.FenceOffset = uint32(len(c.e.Buf))
	c.sites.FenceTarget = uint32(c.end)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	copy(c.sites.FenceTemplate[:], c.e.Buf[c.sites.FenceOffset:c.sites.FenceOffset+10])
	c.sites.MutationOffset = uint32(len(c.e.Buf))
	c.issueAdmissionV3()
}

func (c *kernelPartialStartupEmitterV3) requireCompanionAndOwnerV3() {
	e := c.e
	c.wordV3(partialCompanionLocalV3, 0, 0x100000007)
	c.wordV3(partialCompanionLocalV3, 8, 1)
	c.wordV3(partialCompanionLocalV3, 24, 1)
	c.wordV3(partialCompanionLocalV3, 32, 0x100000002)
	c.fixedDataV3(KernelNormalStackCloneOwnerInternalOwnerSymbolV2, cloneStackInternalOwnerLocalV2)
	for _, field := range []struct{ offset, local int32 }{
		{16, cloneStackInternalOwnerLocalV2}, {48, domainActorRuntimeArena}, {
			56,
			cloneStackRuntimeGenerationLocalV2,
		},
		{64, cloneStackAuthorityControlLocalV2}, {80, cloneStackPIDTIDLocalV2},
		{88, cloneStackGenerationLocalV2}, {
			96,
			cloneStackContextGenerationLocalV2,
		}, {104, cloneStackShadowRowLocalV2},
		{112, cloneStackCaptureLocalV2}, {
			120,
			cloneStackKernelGlobalLocalV2,
		}, {128, partialLedgerLocalV3},
		{136, cloneStackSourceLocalV2}, {
			144,
			cloneStackReaderSourceLocalV2,
		}, {168, cloneStackGenerationLocalV2},
	} {
		c.equalV3(partialCompanionLocalV3, field.offset, field.local)
	}
	e.MovRdiFromRbpDisp(partialCompanionLocalV3)
	e.MovRaxFromRdiDisp(72)
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	e.MovRdxFromRdiDisp(56)
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	e.MovRdiFromRbpDisp(partialCompanionLocalV3)
	c.requireDigestAtRdiV2(224, c.abortDigest)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 0x100000002}, {8, 0x444c4e3200000000}, {16, 1}, {24, 1},
	} {
		c.wordV3(cloneStackInternalOwnerLocalV2, field.offset, field.value)
	}
	for _, field := range []struct{ owner, companion int32 }{
		{
			32,
			112,
		}, {40, 120}, {48, 64}, {56, 72}, {64, 48}, {72, 56}, {80, 80}, {88, 0}, {96, 88}, {104, 96}, {
			112,
			104,
		}, {120, 40},
	} {
		e.MovRdiFromRbpDisp(cloneStackInternalOwnerLocalV2)
		e.MovRaxFromRdiDisp(field.owner)
		if field.owner == 88 {
			c.requireRaxEqualsLocalV2(cloneStackIssuerLocalV2)
			continue
		}
		e.MovRdiFromRbpDisp(partialCompanionLocalV3)
		e.MovRdxFromRdiDisp(field.companion)
		e.CmpRaxRdx()
		matched := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(cloneStackInternalOwnerLocalV2)
	c.requireDigestAtRdiV2(160, c.internalOwnerDigest)
}

func (c *kernelPartialStartupEmitterV3) requireRollbackV3() {
	e := c.e
	e.MovRaxFromRbpDisp(cloneStackFDSourceLocalV2)
	e.AddRaxImm32(2112)
	noOverflow := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
	c.requireRaxEqualsLocalV2(partialLedgerLocalV3)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 5}, {104, 1}, {128, 0}, {440, 0}, {464, 0}, {472, 0}, {488, 0}, {496, 0}, {504, 0},
	} {
		c.wordV3(partialLedgerLocalV3, field.offset, field.value)
	}
	for _, field := range []struct{ offset, local int32 }{
		{8, cloneStackRuntimeGenerationLocalV2}, {24, cloneStackGenerationLocalV2}, {
			32,
			cloneStackContextGenerationLocalV2,
		},
		{40, cloneStackCaptureLocalV2}, {48, cloneStackIssuerLocalV2}, {56, cloneStackSourceLocalV2},
		{64, cloneStackReaderSourceLocalV2}, {72, cloneStackFDSourceLocalV2}, {
			96,
			cloneStackInternalOwnerLocalV2,
		},
		{112, cloneStackPIDTIDLocalV2}, {
			456,
			cloneStackGenerationLocalV2,
		}, {480, partialCompanionLocalV3},
	} {
		c.equalV3(partialLedgerLocalV3, field.offset, field.local)
	}
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovRaxFromRdiDisp(16)
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	e.MovRdxFromRdiDisp(56)
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovEaxFromRdiDisp(236)
	c.requireRaxConstantV2(0)
	e.MovEaxFromRdiDisp(452)
	c.requireRaxConstantV2(1)
	e.MovEaxFromRdiDisp(448)
	e.MovMem64RbpDispRax(partialKindLocalV3)
	e.MovRdiFromRbpDisp(partialCompanionLocalV3)
	e.MovRdxFromRdiDisp(176)
	e.CmpRaxRdx()
	kind := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, kind, len(e.Buf))
	e.MovRaxFromRdiDisp(216)
	c.requireRaxEqualsLocalV2(partialKindLocalV3)
	e.MovRaxFromRdiDisp(208)
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovRdxFromRdiDisp(120)
	e.CmpRaxRdx()
	cause := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, cause, len(e.Buf))
	e.MovRaxFromRdiDisp(344)
	e.MovMem64RbpDispRax(partialPrefixLocalV3)
	e.MovRdiFromRbpDisp(partialCompanionLocalV3)
	e.MovRaxFromRdiDisp(40)
	c.requireRaxEqualsLocalV2(partialPrefixLocalV3)
	var ready []int
	for prefix := uint64(0); prefix <= 2; prefix++ {
		e.MovRaxFromRbpDisp(partialPrefixLocalV3)
		e.CmpRaxImm32(int32(prefix))
		next := e.JnzRel32()
		admitted := uint64(1<<prefix) - 1
		c.maskV3(136)
		c.requireRaxConstantV2(admitted)
		controlSeq, timerSeq := uint64(0), uint64(0)
		if prefix > 0 {
			controlSeq = 1
		}
		if prefix == 2 {
			timerSeq = 2
		}
		c.wordV3(partialLedgerLocalV3, 328, controlSeq)
		c.wordV3(partialLedgerLocalV3, 336, timerSeq)
		ready = append(ready, e.JmpRel32())
		patchMemoryRuntimeJump(e, next, len(e.Buf))
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, branch := range ready {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
	for _, off := range []int32{136, 152, 156, 160, 164, 168, 172, 176, 180, 184, 188, 192, 196, 200} {
		c.maskWidthV3(off, 3)
	}
	for _, off := range []int32{140, 144, 148, 204, 208, 212} {
		c.maskWidthV3(off, 7)
	}
	for _, pair := range [][2]int32{
		{144, 140},
		{208, 204},
		{212, 148},
		{204, 148},
		{176, 172},
		{196, 192},
		{200, 180},
		{192, 180},
	} {
		c.masksEqualV3(pair[0], pair[1])
	}
	for _, pair := range [][2]int32{
		{148, 140},
		{152, 148},
		{156, 152},
		{160, 156},
		{164, 160},
		{168, 164},
		{172, 168},
		{180, 172},
		{184, 180},
		{188, 184},
	} {
		c.subsetV3(pair[0], pair[1])
	}
	c.maskV3(140)
	e.Emit(0x83, 0xe0, 3)
	e.MovEdxFromRdiDisp(136)
	e.Emit(0xf7, 0xd2, 0x21, 0xd0)
	c.requireRaxConstantV2(0)
	for _, pair := range [][2]int32{{192, 212}, {196, 156}, {200, 160}, {204, 152}} {
		e.MovRdiFromRbpDisp(partialCompanionLocalV3)
		e.MovEaxFromRdiDisp(pair[0])
		e.MovRdiFromRbpDisp(partialLedgerLocalV3)
		e.MovEdxFromRdiDisp(pair[1])
		e.CmpRaxRdx()
		matched := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for slot := 0; slot < 3; slot++ {
		c.requireCreateResultV3(slot)
	}
	for slot := 0; slot < 3; slot++ {
		for other := slot + 1; other < 3; other++ {
			c.maskV3(148)
			e.Emit(0x25)
			emitDomainUint32(e, uint32(1<<slot|1<<other))
			e.CmpRaxImm32(int32(1<<slot | 1<<other))
			unused := e.JnzRel32()
			e.MovEaxFromRdiDisp(int32(224 + slot*4))
			e.MovEdxFromRdiDisp(int32(224 + other*4))
			e.CmpRaxRdx()
			distinct := e.JnzRel32()
			c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			patchMemoryRuntimeJump(e, distinct, len(e.Buf))
			patchMemoryRuntimeJump(e, unused, len(e.Buf))
		}
	}
	for slot := 0; slot < 2; slot++ {
		c.requireAddResultV3(slot)
	}
	c.maskV3(148)
	e.Emit(0x83, 0xe0, 2, 0xd1, 0xe8) // actual created timer bit -> boolean
	e.MovEdxFromRdiDisp(216)
	e.CmpRaxRdx()
	disarm := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, disarm, len(e.Buf))
	c.masksEqualV3(216, 220)
	c.wordV3(partialLedgerLocalV3, 320, 0)
}

func (c *kernelPartialStartupEmitterV3) requireCreateResultV3(slot int) {
	e := c.e
	bit := uint32(1 << slot)
	c.wordV3(partialLedgerLocalV3, int32(296+slot*8), 0)
	created := c.maskSetV3(148, bit)
	attempted := c.maskSetV3(140, bit)
	c.wordV3(partialLedgerLocalV3, int32(240+slot*8), 0)
	noAttempt := e.JmpRel32()
	patchMemoryRuntimeJump(e, attempted, len(e.Buf))
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovRaxFromRdiDisp(int32(240 + slot*8))
	c.requireSignedNegativeV3()
	patchMemoryRuntimeJump(e, noAttempt, len(e.Buf))
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovEaxFromRdiDisp(int32(224 + slot*4))
	c.requireRaxConstantV2(0xffffffff)
	done := e.JmpRel32()
	patchMemoryRuntimeJump(e, created, len(e.Buf))
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovRaxFromRdiDisp(int32(240 + slot*8))
	e.TestRaxRax()
	nonnegative := e.JgeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, nonnegative, len(e.Buf))
	e.CmpRaxImm32(0x7fffffff)
	bounded := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.MovEdxFromRdiDisp(int32(224 + slot*4))
	e.CmpRaxRdx()
	exact := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, exact, len(e.Buf))
	patchMemoryRuntimeJump(e, done, len(e.Buf))
}
func (c *kernelPartialStartupEmitterV3) requireAddResultV3(slot int) {
	e := c.e
	bit := uint32(1 << slot)
	c.wordV3(partialLedgerLocalV3, int32(280+slot*8), 0)
	attempted := c.maskSetV3(172, bit)
	c.wordV3(partialLedgerLocalV3, int32(264+slot*8), 0)
	done := e.JmpRel32()
	patchMemoryRuntimeJump(e, attempted, len(e.Buf))
	registered := c.maskSetV3(180, bit)
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovRaxFromRdiDisp(int32(264 + slot*8))
	c.requireSignedNegativeV3()
	failed := e.JmpRel32()
	patchMemoryRuntimeJump(e, registered, len(e.Buf))
	c.wordV3(partialLedgerLocalV3, int32(264+slot*8), 0)
	patchMemoryRuntimeJump(e, failed, len(e.Buf))
	patchMemoryRuntimeJump(e, done, len(e.Buf))
}

func (c *kernelPartialStartupEmitterV3) requireTerminationV3() {
	e := c.e
	var done []int
	for kind := uint64(1); kind <= 3; kind++ {
		e.MovRaxFromRbpDisp(partialKindLocalV3)
		e.CmpRaxImm32(int32(kind))
		next := e.JnzRel32()
		if kind == 3 {
			c.requireLedgerStateV2(cloneStackRunningV2)
			c.requireLedgerTupleV2()
			c.equalV3(partialCompanionLocalV3, 184, cloneStackJoinLocalV2)
			c.requireJoinedCloneForKindV3(cloneStackPartialJoinV3)
		} else {
			c.requireRetiredNormalV3()
			c.wordV3(partialCompanionLocalV3, 184, 0)
			c.wordV3(partialLedgerLocalV3, 344, 0)
			c.wordV3(partialLedgerLocalV3, 328, 0)
			c.wordV3(partialLedgerLocalV3, 336, 0)
			for off := int32(136); off <= 220; off += 4 {
				c.maskV3(off)
				c.requireRaxConstantV2(0)
			}
			c.wordV3(partialLedgerLocalV3, 432, 0)
			if kind == 1 {
				c.requireSourceStateV2(1)
				c.requireNoCloneHistoryV2()
				e.MovRdiFromRbpDisp(cloneStackShadowRowLocalV2)
				for off := int32(0); off < 64; off += 8 {
					e.MovRaxFromRdiDisp(off)
					c.requireRaxConstantV2(0)
				}
				c.wordV3(cloneStackLedgerLocalV2, 160, 0)
			} else {
				c.requireSourceStateV2(6)
				e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
				e.MovRaxFromRdiDisp(8)
				c.requireSignedNegativeV3()
				e.MovMem64RbpDispRax(cloneStackRawResultLocalV2)
				c.equalV3(cloneStackLedgerLocalV2, 160, cloneStackRawResultLocalV2)
				c.equalV3(partialLedgerLocalV3, 120, cloneStackRawResultLocalV2)
				c.requireSyscallSiteV2("__tetra_actor_reactor_clone_syscall_candidate_v3", 435)
				e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
				for off := int32(16); off < 64; off += 8 {
					e.MovRaxFromRdiDisp(off)
					c.requireRaxConstantV2(0)
				}
				e.AddRdiImm32(256)
				for off := int32(0); off < 128; off += 8 {
					e.MovRaxFromRdiDisp(off)
					c.requireRaxConstantV2(0)
				}
				c.requirePreparedShadowV2()
			}
		}
		done = append(done, e.JmpRel32())
		patchMemoryRuntimeJump(e, next, len(e.Buf))
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, branch := range done {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
}
func (c *kernelPartialStartupEmitterV3) requireRetiredNormalV3() {
	e := c.e
	c.requireLedgerStateV2(cloneStackRetiredV2)
	for _, field := range []struct{ off, local int32 }{
		{
			16,
			cloneStackGenerationLocalV2,
		}, {24, cloneStackTokenLocalV2}, {48, cloneStackDomainLocalV2}, {56, cloneStackAuthorityLocalV2},
		{64, cloneStackMainTIDLocalV2}, {
			88,
			cloneStackContextGenerationLocalV2,
		}, {96, cloneStackIssuerLocalV2},
		{
			112,
			cloneStackRuntimeGenerationLocalV2,
		}, {120, cloneStackSourceLocalV2}, {128, cloneStackCaptureLocalV2},
		{136, cloneStackPIDTIDLocalV2}, {144, cloneStackShadowRowLocalV2}, {152, cloneStackJoinLocalV2},
	} {
		c.equalV3(cloneStackLedgerLocalV2, field.off, field.local)
	}
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.MovRaxFromRdiDisp(8)
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	e.MovRdxFromRdiDisp(56)
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	for _, field := range []struct {
		off   int32
		value uint64
	}{
		{40, 270336}, {72, 0}, {80, 8192}, {104, 0},
	} {
		c.wordV3(cloneStackLedgerLocalV2, field.off, field.value)
	}
	c.requireUnboundLedgerV2()
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.MovRaxFromRdiDisp(32)
	c.requireRaxNonzeroV2()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackBaseLocalV2)
	e.AddRaxImm32(270336)
	bounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	for off := int32(216); off < 256; off += 8 {
		c.wordV3(cloneStackLedgerLocalV2, off, 0)
	}
	e.MovRdiFromRbpDisp(cloneStackOutputLocalV2)
	for off := int32(0); off < 64; off += 8 {
		e.MovRaxFromRdiDisp(off)
		c.requireRaxConstantV2(0)
	}
}

func (c *kernelPartialStartupEmitterV3) requireSubsetTablesV3() {
	e := c.e
	if c.sites.CensusOffset == 0 {
		c.sites.CensusOffset = uint32(len(e.Buf))
	}
	c.requireGetterV3(
		KernelPartialStartupCapabilityGetterSymbolV3,
		KernelPartialStartupCapabilityReturnSymbolV3,
		cloneStackCapTableLocalV2,
		"",
	)
	c.requireGetterV3(
		KernelPartialStartupRegistrationGetterSymbolV3,
		KernelPartialStartupRegistrationReturnSymbolV3,
		cloneStackRegTableLocalV2,
		"",
	)
	// Final repetition uses the retained authentic bases without adding a
	// second identically named return symbol to the object.
	c.requireTableCensusV3()
}
func (c *kernelPartialStartupEmitterV3) requireTableCensusV3() {
	e := c.e
	for _, local := range []int32{cloneStackCapTableLocalV2, cloneStackRegTableLocalV2} {
		e.MovRaxFromRbpDisp(local)
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		aligned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	}
	e.MovRaxFromRbpDisp(cloneStackCapTableLocalV2)
	e.AddRaxImm32(4194304)
	noOverflow := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
	c.requireRaxEqualsLocalV2(cloneStackRegTableLocalV2)
	e.MovRaxFromRbpDisp(cloneStackCapTableLocalV2)
	e.AddRaxImm32(8425472)
	whole := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, whole, len(e.Buf))
	for _, field := range []struct{ local, ledger, companion int32 }{
		{cloneStackCapTableLocalV2, 80, 152}, {cloneStackRegTableLocalV2, 88, 160},
	} {
		c.equalV3(partialLedgerLocalV3, field.ledger, field.local)
		c.equalV3(partialCompanionLocalV3, field.companion, field.local)
	}
	c.wordV3(
		cloneStackFDSourceLocalV2,
		0,
		1,
	) // incomplete source; complete FD6 is never partial authority
	for _, field := range []struct{ off, local int32 }{
		{8, cloneStackRuntimeGenerationLocalV2}, {16, cloneStackGenerationLocalV2}, {
			24,
			cloneStackContextGenerationLocalV2,
		}, {32, cloneStackShadowRowLocalV2},
	} {
		c.equalV3(cloneStackFDSourceLocalV2, field.off, field.local)
	}
	for off := int32(0); off < 64; off += 8 {
		c.wordV3(cloneStackStartupSourceLocalV2, off, 0)
	}
	for off := int32(0); off < 128; off += 8 {
		c.wordV3(cloneStackFDDrainLocalV2, off, 0)
	}
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovRaxFromRdiDisp(432)
	e.TestRaxRax()
	virgin := e.JzRel32()
	c.requireRaxConstantV2(2)
	for _, table := range []struct {
		base, offset, bytes, rawFD, reserved, control, handles int32
		retired                                                uint64
		count                                                  int
	}{
		{cloneStackCapTableLocalV2, 0, 64, 8, 156, 400, 352, 0x100000005, 65536},
		{cloneStackRegTableLocalV2, 0, 64, 16, 160, 416, 368, 0x100000004, 65536},
		{cloneStackCapTableLocalV2, 8388608, 128, 48, 152, 384, -1, 0x100000006, 256},
	} {
		e.MovRaxFromRbpDisp(table.base)
		e.AddRaxImm32(table.offset)
		e.MovMem64RbpDispRax(partialScratchLocalV3)
		for slot := 0; slot < 2; slot++ {
			reserved := c.maskSetV3(table.reserved, uint32(1<<slot))
			e.MovRaxImm64(1 << 32)
			unused := e.JmpRel32()
			patchMemoryRuntimeJump(e, reserved, len(e.Buf))
			e.MovRaxImm64(table.retired)
			patchMemoryRuntimeJump(e, unused, len(e.Buf))
			e.MovMem64RbpDispRax(cloneStackRawResultLocalV2)
			e.MovRdiFromRbpDisp(partialLedgerLocalV3)
			e.MovRaxFromRdiDisp(table.control + int32(slot*8))
			c.requireRaxEqualsLocalV2(cloneStackRawResultLocalV2)
			if table.handles >= 0 {
				reserved = c.maskSetV3(table.reserved, uint32(1<<slot))
				e.XorEaxEax()
				unused = e.JmpRel32()
				patchMemoryRuntimeJump(e, reserved, len(e.Buf))
				e.MovRaxImm64(0x100000001 + uint64(slot))
				patchMemoryRuntimeJump(e, unused, len(e.Buf))
				e.MovMem64RbpDispRax(cloneStackRawResultLocalV2)
				e.MovRdiFromRbpDisp(partialLedgerLocalV3)
				e.MovRaxFromRdiDisp(table.handles + int32(slot*8))
				c.requireRaxEqualsLocalV2(cloneStackRawResultLocalV2)
			}
			e.MovRdiFromRbpDisp(partialScratchLocalV3)
			e.MovRaxFromRdiDisp(0)
			e.MovRdxFromRbpDisp(partialLedgerLocalV3)
			e.Emit(0x48, 0x8b, 0x92)
			emitDomainUint32(e, uint32(table.control+int32(slot*8)))
			e.CmpRaxRdx()
			control := e.JzRel32()
			c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			patchMemoryRuntimeJump(e, control, len(e.Buf))
			c.requireZeroPayloadV3(table.bytes, table.rawFD)
			e.AddRdiImm32(table.bytes)
			e.MovRaxRdi()
			e.MovMem64RbpDispRax(partialScratchLocalV3)
		}
		e.MovEcxImm32(uint32(table.count - 2))
		loop := len(e.Buf)
		c.requireDrainedTableRowV2(table.bytes, table.rawFD, 1)
		e.AddRdiImm32(table.bytes)
		e.Emit(0x48, 0xff, 0xc9)
		patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
	}
	e.MovRdiFromRbpDisp(cloneStackCapTableLocalV2)
	e.AddRdiImm32(8421376)
	e.MovEcxImm32(16)
	importLoop := len(e.Buf)
	c.requireDrainedTableRowV2(128, -1, 1)
	e.AddRdiImm32(128)
	e.Emit(0x48, 0xff, 0xc9)
	patchMemoryRuntimeJump(e, e.JnzRel32(), importLoop)
	e.MovEcxImm32(256)
	c.zeroRangeV3()
	initialized := e.JmpRel32()
	patchMemoryRuntimeJump(e, virgin, len(e.Buf))
	for off := int32(136); off <= 220; off += 4 {
		c.maskV3(off)
		c.requireRaxConstantV2(0)
	}
	for _, off := range []int32{328, 336, 344, 352, 360, 368, 376, 384, 392, 400, 408, 416, 424} {
		c.wordV3(partialLedgerLocalV3, off, 0)
	}
	e.MovRdiFromRbpDisp(cloneStackCapTableLocalV2)
	e.MovEcxImm32(8425472 / 8)
	c.zeroRangeV3()
	patchMemoryRuntimeJump(e, initialized, len(e.Buf))
}
func (c *kernelPartialStartupEmitterV3) requireZeroPayloadV3(size, rawFD int32) {
	for off := int32(8); off < size; off += 8 {
		c.e.MovRaxFromRdiDisp(off)
		value := uint64(0)
		if off == rawFD {
			value = 0xffffffff
		}
		c.requireRaxConstantV2(value)
	}
}
func (c *kernelPartialStartupEmitterV3) zeroRangeV3() {
	e := c.e
	loop := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(0)
	e.AddRdiImm32(8)
	e.Emit(0x48, 0xff, 0xc9)
	patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
}

func (c *kernelPartialStartupEmitterV3) requireOwnedRangesAndChargesV3() {
	e := c.e
	var total uint64
	for index, descriptor := range c.childDescriptors {
		total += descriptor.Extent
		e.MovRdiFromRbpDisp(cloneStackChildLedgerLocalV2)
		e.MovRaxFromRdiDisp(128 + int32(index)*192 + 40)
		e.MovMem64RbpDispRax(partialScratchLocalV3)
		for other := 0; other < index; other++ {
			e.MovRdiFromRbpDisp(cloneStackChildLedgerLocalV2)
			e.MovRaxFromRdiDisp(128 + int32(other)*192 + 40)
			e.MovMem64RbpDispRax(cloneStackChildCopyLocalV2)
			c.requireSeparateRangesV3(
				partialScratchLocalV3,
				int32(descriptor.Extent),
				cloneStackChildCopyLocalV2,
				int32(c.childDescriptors[other].Extent),
			)
		}
		for _, span := range []struct{ local, bytes int32 }{
			{cloneStackBaseLocalV2, 270336}, {cloneStackCapTableLocalV2, 8425472},
			{
				cloneStackFDSourceLocalV2,
				2624,
			}, {partialCompanionLocalV3, 256}, {partialAdmissionLocalV3, 640},
		} {
			c.requireSeparateRangesV3(
				partialScratchLocalV3,
				int32(descriptor.Extent),
				span.local,
				span.bytes,
			)
		}
	}
	// These are live lower bounds, not invented credits. The separate child
	// ledger has exactly six charged maps. Only class3 still owns one normal
	// stack charge; classes1/2 already retired it through genuine Memory Code.
	e.MovRaxFromRbpDisp(partialKindLocalV3)
	e.CmpRaxImm32(3)
	retired := e.JnzRel32()
	c.requireCounterAtLeastV3(
		cloneStackRootLocalV2,
		linuxX64MemoryRootLiveLogicalBytesOffset,
		total+270336,
	)
	c.requireCounterAtLeastV3(cloneStackRootLocalV2, linuxX64MemoryRootLiveCountOffset, 7)
	positive := e.JmpRel32()
	patchMemoryRuntimeJump(e, retired, len(e.Buf))
	c.requireCounterAtLeastV3(cloneStackRootLocalV2, linuxX64MemoryRootLiveLogicalBytesOffset, total)
	c.requireCounterAtLeastV3(cloneStackRootLocalV2, linuxX64MemoryRootLiveCountOffset, 6)
	patchMemoryRuntimeJump(e, positive, len(e.Buf))
	for _, offset := range []int32{
		linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset,
		linuxX64MemoryDomainLiveBytesOffset,
	} {
		c.requireCounterAtLeastV3(domainActorRuntimeSlot, offset, total)
	}
	c.requireCounterAtLeastV3(domainActorRuntimeSlot, linuxX64MemoryDomainLiveBlocksOffset, 6)
}
func (c *kernelPartialStartupEmitterV3) requireCounterAtLeastV3(local, offset int32, value uint64) {
	e := c.e
	e.MovRdiFromRbpDisp(local)
	e.MovRaxFromRdiDisp(offset)
	e.MovRdxImm64(value)
	e.CmpRaxRdx()
	enough := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, enough, len(e.Buf))
}

func (c *kernelPartialStartupEmitterV3) requireSeparateRangesV3(
	aLocal, aBytes, bLocal, bBytes int32,
) {
	e := c.e
	e.MovRaxFromRbpDisp(aLocal)
	e.AddRaxImm32(aBytes)
	aBounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aBounded, len(e.Buf))
	e.MovRdxFromRbpDisp(bLocal)
	e.CmpRaxRdx()
	aBefore := emitAllocateJbeRel32(e)
	e.MovRaxFromRbpDisp(bLocal)
	e.AddRaxImm32(bBytes)
	bBounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bBounded, len(e.Buf))
	e.MovRdxFromRbpDisp(aLocal)
	e.CmpRaxRdx()
	bBefore := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aBefore, len(e.Buf))
	patchMemoryRuntimeJump(e, bBefore, len(e.Buf))
}

func (c *kernelPartialStartupEmitterV3) requireVirginAdmissionV3() {
	c.e.MovRdiFromRbpDisp(partialAdmissionLocalV3)
	for off := int32(0); off < 640; off += 8 {
		c.e.MovRaxFromRdiDisp(off)
		c.requireRaxConstantV2(0)
	}
}
func (c *kernelPartialStartupEmitterV3) admissionStoreV3(offset int32, local int32, value uint64) {
	e := c.e
	e.MovRdiFromRbpDisp(partialAdmissionLocalV3)
	if local != 0 {
		e.MovRaxFromRbpDisp(local)
	} else {
		e.MovRaxImm64(value)
	}
	e.MovMem64RdiDispRax(offset)
}
func (c *kernelPartialStartupEmitterV3) issueAdmissionV3() {
	e := c.e
	// A claim precedes the irreversible dynamic release. A partial failure
	// remains CLAIMING/in-flight; it can never publish or replay admission2.
	e.MovRdiFromRbpDisp(partialAdmissionLocalV3)
	e.XorEaxEax()
	e.MovR8dImm32(1)
	e.Emit(0xf0, 0x4c, 0x0f, 0xb1, 0x07)
	claimed := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, claimed, len(e.Buf))
	c.admissionStoreV3(8, 0, 1)
	for _, field := range []struct{ off, local int32 }{
		{16, cloneStackRootLocalV2}, {32, domainActorRuntimeArena}, {
			40,
			cloneStackRuntimeGenerationLocalV2,
		},
		{48, cloneStackDomainLocalV2}, {56, cloneStackAuthorityLocalV2}, {64, domainActorRuntimeDomain}, {
			72,
			domainActorRuntimeAuthority,
		},
		{
			80,
			cloneStackChildLedgerLocalV2,
		}, {88, cloneStackLedgerLocalV2}, {96, cloneStackCaptureLocalV2}, {104, partialLedgerLocalV3},
		{112, partialCompanionLocalV3}, {120, cloneStackSourceLocalV2}, {
			128,
			cloneStackGenerationLocalV2,
		}, {
			136,
			cloneStackContextGenerationLocalV2,
		},
		{144, partialKindLocalV3}, {152, cloneStackGenerationLocalV2}, {232, partialPrefixLocalV3},
	} {
		c.admissionStoreV3(field.off, field.local, 0)
	}
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	e.MovRaxFromRdiDisp(56)
	e.MovMem64RbpDispRax(partialScratchLocalV3)
	c.admissionStoreV3(24, partialScratchLocalV3, 0)
	var bytes uint64
	for _, descriptor := range c.childDescriptors {
		bytes += descriptor.Extent
	}
	for _, field := range []struct {
		off   int32
		value uint64
	}{
		{160, 63}, {168, 31}, {176, bytes}, {184, 6}, {192, 63}, {200, bytes}, {208, 6}, {216, 1}, {
			224,
			0x100000002,
		}, {248, 0},
	} {
		c.admissionStoreV3(field.off, 0, field.value)
	}
	e.MovRdiFromRbpDisp(partialLedgerLocalV3)
	e.MovRaxFromRdiDisp(120)
	e.MovMem64RbpDispRax(partialScratchLocalV3)
	c.admissionStoreV3(240, partialScratchLocalV3, 0)
	for index := 0; index < 6; index++ {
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
			e.MovRdiFromRbpDisp(cloneStackChildLedgerLocalV2)
			e.MovRaxFromRdiDisp(128 + int32(index)*192 + field.row)
			e.MovMem64RbpDispRax(partialScratchLocalV3)
			c.admissionStoreV3(256+int32(index)*64+field.tuple, partialScratchLocalV3, 0)
		}
	}
	e.MovRaxFromRbpDisp(partialKindLocalV3)
	e.CmpRaxImm32(3)
	alreadyReleased := e.JnzRel32()
	c.preflightDebitV2()
	c.storeLedgerStateV2(cloneStackJoinedUnmapInflightV2)
	c.unmapOrFatalV2()
	c.debitV2()
	c.retireOutputV2()
	patchMemoryRuntimeJump(e, alreadyReleased, len(e.Buf))
	c.requireLedgerStateV2(cloneStackRetiredV2)
	c.wordV3(cloneStackLedgerLocalV2, 72, 0)
	// Native ledger/control publication belongs to its real reactor writer
	// after this actual status0 return. Memory never writes source phase6.
	e.MovRdiFromRbpDisp(partialAdmissionLocalV3)
	e.MovEaxImm32(1)
	e.MovR8dImm32(2)
	e.Emit(0xf0, 0x4c, 0x0f, 0xb1, 0x07)
	admitted := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, admitted, len(e.Buf))
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}
