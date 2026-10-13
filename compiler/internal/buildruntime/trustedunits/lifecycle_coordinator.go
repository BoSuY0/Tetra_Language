package trustedunits

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const runtimeTrustedCoordinatorDiagnosticV1 = "memrt_lifecycle_coordinator_error\n"

const (
	runtimeTrustedCoordinatorEvidenceStackBytesV1         = 176
	runtimeTrustedCoordinatorPlanDigestStackOffsetV1      = 0
	runtimeTrustedCoordinatorFreezeDigestStackOffsetV1    = 32
	runtimeTrustedCoordinatorExternalDigestStackOffsetV1  = 64
	runtimeTrustedCoordinatorScratchDigestStackOffsetV1   = 96
	runtimeTrustedCoordinatorPlanPointerStackOffsetV1     = 128
	runtimeTrustedCoordinatorEntryCountStackOffsetV1      = 136
	runtimeTrustedCoordinatorSerializedBytesStackOffsetV1 = 140
	runtimeTrustedCoordinatorConfigurationStackOffsetV1   = 144
	runtimeTrustedCoordinatorFreezeSetEvidenceOffsetV1    = 128
	runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1 = 960
	runtimeTrustedCoordinatorFreezeSetBytesV1             = 832
	runtimeTrustedCoordinatorFreezeSetHeaderBytesV1       = 192
	runtimeTrustedCoordinatorFreezeReceiptBytesV1         = 128
	runtimeTrustedCoordinatorExternalPlanBytesV1          = 384
	runtimeTrustedCoordinatorExternalPlanHeaderBytesV1    = 64
	runtimeTrustedCoordinatorExternalPlanEntryBytesV1     = 64
	runtimeTrustedCoordinatorEvidenceLogicalBytesV1       = 1344
	runtimeTrustedCoordinatorEvidencePageBytesV1          = 4096
	runtimeTrustedCoordinatorFreezeSetReceiptCapacityV1   = 5
	runtimeTrustedCoordinatorExternalPlanEntryCapacityV1  = 5
	runtimeTrustedCoordinatorPlanEntryCapacityV1          = 4104

	runtimeTrustedCoordinatorCombinedStackBytesV1                        = 1856
	runtimeTrustedCoordinatorRequestBaseStackOffsetV1                    = 176
	runtimeTrustedCoordinatorIslandBaseStackOffsetV1                     = 184
	runtimeTrustedCoordinatorRuntimeBaseStackOffsetV1                    = 192
	runtimeTrustedCoordinatorRequestLayoutStackOffsetV1                  = 200
	runtimeTrustedCoordinatorIslandLayoutStackOffsetV1                   = 232
	runtimeTrustedCoordinatorRuntimeLayoutStackOffsetV1                  = 264
	runtimeTrustedCoordinatorRequestContentStackOffsetV1                 = 296
	runtimeTrustedCoordinatorIslandContentStackOffsetV1                  = 328
	runtimeTrustedCoordinatorRuntimeContentStackOffsetV1                 = 360
	runtimeTrustedCoordinatorRequestProofStackOffsetV1                   = 392
	runtimeTrustedCoordinatorIslandProofStackOffsetV1                    = 424
	runtimeTrustedCoordinatorRuntimeProofStackOffsetV1                   = 456
	runtimeTrustedCoordinatorChildReceiptStackOffsetV1                   = 488
	runtimeTrustedCoordinatorChildDigestStackOffsetV1                    = 616
	runtimeTrustedCoordinatorChildPreimageStackOffsetV1                  = 648
	runtimeTrustedCoordinatorChildRootStackOffsetV1                      = 728
	runtimeTrustedCoordinatorTerminalProofStackOffsetV1                  = 760
	runtimeTrustedCoordinatorProgressStackOffsetV1                       = 960
	runtimeTrustedCoordinatorAuthorityMainTIDPointerStackOffsetV1        = 384
	runtimeTrustedCoordinatorAuthorityFreezeDigestPointerStackOffsetV1   = 392
	runtimeTrustedCoordinatorAuthorityExternalDigestPointerStackOffsetV1 = 400
	runtimeTrustedCoordinatorAuthorityProgressDigestPointerStackOffsetV1 = 408
	runtimeTrustedCoordinatorAuthorityCursorPointerStackOffsetV1         = 416
	runtimeTrustedCoordinatorAuthorityStatePointerStackOffsetV1          = 424
	runtimeTrustedCoordinatorAuthorityErrnoPointerStackOffsetV1          = 432
	runtimeTrustedCoordinatorAuthorityUnmapPointerStackOffsetV1          = 440
	runtimeTrustedCoordinatorAuthoritySequencePointerStackOffsetV1       = 448
	runtimeTrustedCoordinatorAuthorityPreCountPointerStackOffsetV1       = 456
	runtimeTrustedCoordinatorAuthorityPreMaxPointerStackOffsetV1         = 464
	runtimeTrustedCoordinatorAuthorityPreDeadlinePointerStackOffsetV1    = 472
	runtimeTrustedCoordinatorAuthorityPostCountPointerStackOffsetV1      = 480
	runtimeTrustedCoordinatorAuthorityPostMaxPointerStackOffsetV1        = 488
	runtimeTrustedCoordinatorAuthorityPostDeadlinePointerStackOffsetV1   = 496
	runtimeTrustedCoordinatorAuthorityLastClockPointerStackOffsetV1      = 504
	runtimeTrustedCoordinatorAuthorityLastStatusPointerStackOffsetV1     = 512
	runtimeTrustedCoordinatorRetrySequenceStackOffsetV1                  = 520
	runtimeTrustedCoordinatorRetryOddSequenceStackOffsetV1               = 528
	runtimeTrustedCoordinatorRetryEvenSequenceStackOffsetV1              = 536
	runtimeTrustedCoordinatorRetryErrnoStackOffsetV1                     = 544
	runtimeTrustedCoordinatorRetryClockStackOffsetV1                     = 552
	runtimeTrustedCoordinatorRetryNowStackOffsetV1                       = 568
	runtimeTrustedCoordinatorExtentControlBaseStackOffsetV1              = 576
	runtimeTrustedCoordinatorExtentEvidenceBaseStackOffsetV1             = 584
	runtimeTrustedCoordinatorExtentPlanIndexStackOffsetV1                = 592
	runtimeTrustedCoordinatorExtentOuterBaseStackOffsetV1                = 600
	runtimeTrustedCoordinatorExtentOuterEndStackOffsetV1                 = 608
	runtimeTrustedCoordinatorIslandMerkleAccumulatorStackOffsetV1        = 1056
	runtimeTrustedCoordinatorIslandMerkleAccumulatorLevelsV1             = 13
	runtimeTrustedCoordinatorIslandMerkleRootStackOffsetV1               = 1472
	runtimeTrustedCoordinatorIslandChildCountStackOffsetV1               = 1504
	runtimeTrustedCoordinatorIslandIndexStackOffsetV1                    = 1512
	runtimeTrustedCoordinatorIslandLevelStackOffsetV1                    = 1520
	runtimeTrustedCoordinatorIslandRemainingStackOffsetV1                = 1528
	runtimeTrustedCoordinatorIslandCurrentDigestStackOffsetV1            = 1536
	runtimeTrustedCoordinatorIslandLeafPreimageStackOffsetV1             = 1568
	runtimeTrustedCoordinatorIslandNodePreimageStackOffsetV1             = 1648
	runtimeTrustedCoordinatorIslandVirginStackOffsetV1                   = 1744
	runtimeTrustedCoordinatorIslandFreeStackOffsetV1                     = 1752
	runtimeTrustedCoordinatorIslandRetiredStackOffsetV1                  = 1760
	runtimeTrustedCoordinatorIslandRetainedStackOffsetV1                 = 1768
	runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1                  = 1776
	runtimeTrustedCoordinatorIslandSemanticDigestStackOffsetV1           = 1792
	runtimeTrustedCoordinatorKernelTerminalProofStackOffsetV1            = 1824
)

type runtimeTrustedCoordinatorEmitterV1 struct {
	gate  runtimeTrustedGateEmitterV1
	sites []RuntimeTrustedSiteV1
}

type runtimeTrustedCoordinatorExternalClassV1 struct {
	class                       runtimeabi.MemrtExternalOwnerClassV1
	unmapRank                   uint32
	mappingBytes                uint32
	handoffBaseOffset           int
	handoffLayoutOffset         int
	baseStackOffset             int
	layoutStackOffset           int
	contentDigestStackOffset    int
	terminalDigestStackOffset   int
	receiptOffset               int
	semanticConfigurationOffset int
}

func runtimeTrustedCoordinatorCombinedExternalClassesV1() (
	classes [3]runtimeTrustedCoordinatorExternalClassV1,
) {
	return [3]runtimeTrustedCoordinatorExternalClassV1{
		{
			class: runtimeabi.MemrtExternalOwnerRuntimeV1, unmapRank: 2,
			mappingBytes:      runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2,
			handoffBaseOffset: 72, handoffLayoutOffset: 160,
			baseStackOffset:           runtimeTrustedCoordinatorRuntimeBaseStackOffsetV1,
			layoutStackOffset:         runtimeTrustedCoordinatorRuntimeLayoutStackOffsetV1,
			contentDigestStackOffset:  runtimeTrustedCoordinatorRuntimeContentStackOffsetV1,
			terminalDigestStackOffset: runtimeTrustedCoordinatorRuntimeProofStackOffsetV1,
			receiptOffset: runtimeTrustedCoordinatorFreezeSetHeaderBytesV1 +
				2*runtimeTrustedCoordinatorFreezeReceiptBytesV1,
			semanticConfigurationOffset: 400,
		},
		{
			class: runtimeabi.MemrtExternalOwnerIslandV1, unmapRank: 3,
			mappingBytes:      runtimeabi.MemoryTypedOwnerIslandMappingBytesV2,
			handoffBaseOffset: 48, handoffLayoutOffset: 128,
			baseStackOffset:           runtimeTrustedCoordinatorIslandBaseStackOffsetV1,
			layoutStackOffset:         runtimeTrustedCoordinatorIslandLayoutStackOffsetV1,
			contentDigestStackOffset:  runtimeTrustedCoordinatorIslandContentStackOffsetV1,
			terminalDigestStackOffset: runtimeTrustedCoordinatorIslandProofStackOffsetV1,
			receiptOffset: runtimeTrustedCoordinatorFreezeSetHeaderBytesV1 +
				3*runtimeTrustedCoordinatorFreezeReceiptBytesV1,
			semanticConfigurationOffset: runtimeTrustedConfigurationIslandLayoutOffsetV1,
		},
		{
			class: runtimeabi.MemrtExternalOwnerRequestV1, unmapRank: 4,
			mappingBytes:      runtimeabi.MemoryTypedOwnerRequestMappingBytesV2,
			handoffBaseOffset: 24, handoffLayoutOffset: 96,
			baseStackOffset:           runtimeTrustedCoordinatorRequestBaseStackOffsetV1,
			layoutStackOffset:         runtimeTrustedCoordinatorRequestLayoutStackOffsetV1,
			contentDigestStackOffset:  runtimeTrustedCoordinatorRequestContentStackOffsetV1,
			terminalDigestStackOffset: runtimeTrustedCoordinatorRequestProofStackOffsetV1,
			receiptOffset: runtimeTrustedCoordinatorFreezeSetHeaderBytesV1 +
				4*runtimeTrustedCoordinatorFreezeReceiptBytesV1,
			semanticConfigurationOffset: 400,
		},
	}
}

// Both native profiles use the same terminal Island proof and teardown. The
// standalone profile owns only Island; it must not synthesize Kernel owners.
func runtimeTrustedCoordinatorPresentExternalClassesV1(
	profile uint32,
) []runtimeTrustedCoordinatorExternalClassV1 {
	classes := runtimeTrustedCoordinatorCombinedExternalClassesV1()
	switch profile {
	case RuntimeTrustedProfileStandaloneV1:
		return classes[1:2]
	case RuntimeTrustedProfileKernelCombinedV1:
		return classes[:]
	default:
		panic("runtime trusted coordinator has unknown external-owner profile")
	}
}

func runtimeTrustedCoordinatorPresentExternalMasksV1(profile uint32) (uint64, uint64) {
	if profile == RuntimeTrustedProfileStandaloneV1 {
		return 1 << 2, 1 << 3
	}
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		return 0x0e, 0x1c
	}
	panic("runtime trusted coordinator has unknown external-owner profile")
}

func buildRuntimeTrustedLifecycleCoordinatorV1(
	profile uint32,
	requirements *tobj.ObjectRequirementProfileV1,
	unit *RuntimeTrustedUnitV1,
) (
	[]byte,
	[]byte,
	[]byte,
	[]tobj.Symbol,
	[]tobj.Reloc,
	[]RuntimeTrustedSiteV1,
	[]RuntimeTrustedClosedTargetV1,
	error,
) {
	return buildRuntimeTrustedLifecycleCoordinatorWithActorTaskV2(
		profile, requirements, unit, false,
	)
}

func buildRuntimeTrustedLifecycleCoordinatorWithActorTaskV2(
	profile uint32,
	requirements *tobj.ObjectRequirementProfileV1,
	unit *RuntimeTrustedUnitV1,
	actorTaskV2 bool,
) (
	[]byte,
	[]byte,
	[]byte,
	[]tobj.Symbol,
	[]tobj.Reloc,
	[]RuntimeTrustedSiteV1,
	[]RuntimeTrustedClosedTargetV1,
	error,
) {
	if requirements == nil || unit == nil {
		return nil, nil, nil, nil, nil, nil, nil,
			fmt.Errorf("runtime trusted lifecycle coordinator inputs are absent")
	}
	if profile != RuntimeTrustedProfileStandaloneV1 &&
		profile != RuntimeTrustedProfileKernelCombinedV1 {
		return nil, nil, nil, nil, nil, nil, nil,
			fmt.Errorf("runtime trusted lifecycle coordinator has unknown profile %d", profile)
	}
	sha256Code, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}
	emitter := runtimeTrustedCoordinatorEmitterV1{
		gate: runtimeTrustedGateEmitterV1{labels: make(map[string]int)},
	}
	e := &emitter.gate
	e.code = append(e.code, 0x41, 0x54)       // push r12; align nested calls
	e.code = append(e.code, 0x83, 0xff, 0x01) // cmp edi,1
	e.je("enter")
	e.code = append(e.code, 0x83, 0xff, 0x02) // cmp edi,2
	e.jne("fatal")

	e.label("shutdown")
	if actorTaskV2 {
		// There is no six-group Actor terminal proof producer yet. The
		// successor must not cross into the old three-owner freeze path.
		e.jmp("fatal")
	}
	runtimeTrustedSHA256X64EmitterV1{gate: e}.mov64(
		runtimeTrustedX64R12V1,
		runtimeTrustedX64RSIV1,
	)
	trimCallAt := emitter.providerCallV1(3)
	e.code = append(e.code, 0x85, 0xc0) // test eax,eax
	e.jne("fatal")
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlActiveV1,
		runtimeTrustedMemrtControlQuiescingV1,
	)
	emitter.freezeCallV1()
	e.code = append(e.code, 0x85, 0xc0) // test eax,eax
	e.jne("fatal")
	if profile == RuntimeTrustedProfileStandaloneV1 {
		// The immutable configuration selects the absent or Island-only path.
		// A caller-supplied handoff cannot add or remove an external owner.
		emitter.privilegedLEAV1(2, runtimeTrustedConfigurationBoundMaskOffsetV1, 1, 8)
		x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
		x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
		e.jne("standalone_island_external")
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64R12V1, e)
		emitter.buildStandaloneExternalEvidenceV1(profile)
		x64.xor32(runtimeTrustedX64R12V1, runtimeTrustedX64R12V1)
		e.jmp("standalone_evidence_ready")
		e.label("standalone_island_external")
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 1<<2)
		e.jne("fatal")
		emitter.buildPresentRuntimeExternalEvidenceV1(profile)
		x64.mov32Imm(runtimeTrustedX64R12V1, 1)
		// Both immutable configurations use one authenticated seal site. Keep
		// their distinct stack frames until the matching replay verifier runs.
		e.label("standalone_evidence_ready")
		emitter.wholeVMASealV1(5, runtimeTrustedCoordinatorEvidencePageBytesV1)
		appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R12V1)
		e.jne("standalone_island_verify")
		emitter.verifyStandaloneExternalEvidenceV1()
		e.jmp("standalone_external_ready")
		e.label("standalone_island_verify")
		emitter.verifyCombinedRuntimeExternalEvidenceV1()
		e.label("standalone_external_ready")
	} else {
		emitter.buildPresentRuntimeExternalEvidenceV1(profile)
		emitter.wholeVMASealV1(5, runtimeTrustedCoordinatorEvidencePageBytesV1)
		emitter.verifyCombinedRuntimeExternalEvidenceV1()
	}
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlFreezingV1,
		runtimeTrustedMemrtControlFrozenV1,
	)
	shutdownCallAt := emitter.providerCallV1(2)
	e.code = append(e.code, 0x85, 0xc0) // test eax,eax
	e.jne("fatal")
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlRootGoneV1,
		runtimeTrustedMemrtControlExternalTeardownV1,
	)
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		emitter.teardownPresentRuntimeExternalMappingV1(profile)
	} else {
		x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
		appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R12V1)
		e.je("standalone_external_done")
		emitter.teardownPresentRuntimeExternalMappingV1(profile)
		e.label("standalone_external_done")
	}
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlExternalTeardownV1,
		runtimeTrustedMemrtControlEvidenceV1,
	)
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlEvidenceV1,
		runtimeTrustedMemrtControlSealedV1,
	)
	emitter.wholeVMASealV1(3, 4096)
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		appendRuntimeEvidenceStopBlockV1(&e.code, unit)
	}
	e.code = append(e.code, 0x31, 0xc0, 0x41, 0x5c, 0xc3) // success; pop r12; ret

	e.label("enter")
	emitter.requireProfileFieldV1(0, 1)
	emitter.requireProfileFieldV1(4, 256)
	emitter.requireProfileFieldV1(8, profile)
	runtimeTrustedSHA256X64EmitterV1{gate: e}.mov64(
		runtimeTrustedX64R12V1,
		runtimeTrustedX64RSIV1,
	)
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlUnclaimedV1,
		runtimeTrustedMemrtControlClaimingV1,
	)
	emitter.publishBootstrapIdentityV1(profile)
	runtimeTrustedSHA256X64EmitterV1{gate: e}.mov64(
		runtimeTrustedX64RSIV1,
		runtimeTrustedX64R12V1,
	)
	initCallAt := emitter.providerCallV1(1)
	runtimeTrustedSHA256X64EmitterV1{gate: e}.mov64(
		runtimeTrustedX64R12V1,
		runtimeTrustedX64RAXV1,
	)
	emitter.verifyBootstrapHandoffV1()
	runtimeTrustedSHA256X64EmitterV1{gate: e}.mov64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R12V1,
	)
	e.code = append(e.code, 0x85, 0xc0) // test eax,eax
	e.je("enter_success")
	emitter.storeLastStatusV1()
	emitter.authorityCASV1(
		runtimeTrustedMemrtControlClaimingV1,
		runtimeTrustedMemrtControlInitializationAbort,
	)
	e.code = append(e.code, 0x4c, 0x89, 0xe0, 0x41, 0x5c, 0xc3) // status; pop r12; ret
	e.label("enter_success")
	e.code = append(e.code, 0x41, 0x5c, 0xc3) // pop r12; ret

	e.label("fatal")
	diagnosticPatchAt := e.appendFatalBytesV1(len(runtimeTrustedCoordinatorDiagnosticV1))
	e.label("coordinator_sha256")
	e.code = append(e.code, sha256Code...)
	if err := e.patch(); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	coordinatorContract, coordinatorCallABI := runtimeTrustedCoordinatorEntryDigestsV1()
	providerContract, providerCallABI := runtimeTrustedProviderEntryDigestsV1()
	diagnosticName := "__rtm_coordinator_data_00000000"
	symbols := []tobj.Symbol{
		{
			Name: "__rtm_lifecycle_coordinator_entry_v1", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
			HasContractDigest: true, ContractDigest: coordinatorContract,
			HasCallABIDigest: true, CallABIDigest: coordinatorCallABI,
		},
		{Name: diagnosticName, Section: tobj.SymbolSectionDataV1},
	}
	relocations := []tobj.Reloc{
		{Kind: tobj.RelocCallRel32, At: initCallAt, Name: "__rtm_memrt_provider_entry_v1"},
		{Kind: tobj.RelocCallRel32, At: trimCallAt, Name: "__rtm_memrt_provider_entry_v1"},
		{Kind: tobj.RelocCallRel32, At: shutdownCallAt, Name: "__rtm_memrt_provider_entry_v1"},
		{Kind: tobj.RelocDataDisp32, At: uint32(diagnosticPatchAt), Name: diagnosticName},
	}
	closed := []RuntimeTrustedClosedTargetV1{
		{Namespace: 1, RelocKindMask: 1 << 7, Name: diagnosticName, UseMask: 4},
		{
			Namespace: 2, RelocKindMask: 1, Name: "__rtm_memrt_provider_entry_v1",
			UseMask: 1, ContractDigest: providerContract, CallABIDigest: providerCallABI,
		},
	}
	sortRuntimeTrustedClosedTargetsV1(closed)
	return e.code, nil, []byte(runtimeTrustedCoordinatorDiagnosticV1), symbols,
		relocations, emitter.sites, closed, nil
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) buildPresentRuntimeExternalEvidenceV1(
	profile uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.sub64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedCoordinatorCombinedStackBytesV1)

	// The generated entry wrapper owns this fixed handoff. Authenticate every
	// scalar and final-union class digest before any mapping pointer is used.
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R12V1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R12V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R12V1, 4, 192, e)
	boundMask, presentMask := runtimeTrustedCoordinatorPresentExternalMasksV1(profile)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R12V1, 8, boundMask, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R12V1, 16, presentMask, e)
	emitter.privilegedLEAV1(2, 480, 1, 8)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 0, presentMask, e)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(2, 488, 1, 8)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 0, boundMask, e)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	if profile == RuntimeTrustedProfileStandaloneV1 {
		emitter.requireZeroQwordsV1(runtimeTrustedX64R12V1, 24, 3)
		emitter.requireZeroQwordsV1(runtimeTrustedX64R12V1, 72, 7)
		emitter.requireZeroQwordsV1(runtimeTrustedX64R12V1, 160, 4)
	}
	classes := runtimeTrustedCoordinatorPresentExternalClassesV1(profile)
	for _, class := range classes {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R12V1,
			class.handoffBaseOffset+8,
			uint64(class.mappingBytes),
			e,
		)
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R12V1,
			class.handoffBaseOffset+16,
			1,
			e,
		)
		x64.load64(
			runtimeTrustedX64R10V1,
			runtimeTrustedX64R12V1,
			class.handoffBaseOffset,
		)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
		appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, e)
		x64.store64(
			runtimeTrustedX64RSPV1,
			class.baseStackOffset,
			runtimeTrustedX64R10V1,
		)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R12V1,
			class.handoffLayoutOffset,
			e,
		)
		// These three directory-entry classes share the frozen domain-owner
		// contract. A nonzero caller digest alone is not proof of that contract.
		emitter.privilegedLEAV1(2, 144, 1, 32)
		appendRuntimeTrustedRequireDigestEqualV1(
			x64,
			runtimeTrustedX64R12V1,
			class.handoffLayoutOffset,
			runtimeTrustedX64R11V1,
			0,
			e,
		)
		x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		appendRuntimeTrustedCopy32V1(
			x64,
			runtimeTrustedX64RSPV1,
			class.layoutStackOffset,
			runtimeTrustedX64R12V1,
			class.handoffLayoutOffset,
		)
	}
	emitter.replayCombinedFreezeReceiptV1()
	emitter.validatePresentExternalExtentsV1(profile)

	// Validate, downgrade and hash the exact present mappings in fixed terminal
	// rank order: RUNTIME, ISLAND, REQUEST.
	for _, class := range classes {
		emitter.validateCombinedExternalMappingV1(class)
		x64.load64(
			runtimeTrustedX64R10V1,
			runtimeTrustedX64RSPV1,
			class.baseStackOffset,
		)
		x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R10V1)
		x64.mov32Imm(runtimeTrustedX64RSIV1, class.mappingBytes)
		x64.mov32Imm(runtimeTrustedX64RDXV1, 1)
		x64.mov32Imm(runtimeTrustedX64RAXV1, 10)
		e.code = append(e.code, 0x0f, 0x05)
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
		x64.load64(
			runtimeTrustedX64R10V1,
			runtimeTrustedX64RSPV1,
			class.baseStackOffset,
		)
		emitter.sha256ToStackV1(
			runtimeTrustedX64R10V1,
			0,
			class.mappingBytes,
			class.contentDigestStackOffset,
		)
	}

	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		emitter.sha256ToStackV1(
			runtimeTrustedX64R12V1,
			0,
			runtimeabi.KernelCombinedTerminalProofBytesV1,
			runtimeTrustedCoordinatorKernelTerminalProofStackOffsetV1,
		)
		emitter.buildCombinedRuntimeChildReceiptV1()
	}
	for _, class := range classes {
		emitter.buildCombinedExternalTerminalProofV1(class)
	}

	emitter.buildCombinedFreezeSetAndPlanV1(profile)
	emitter.initializeCombinedExternalProgressV1()
	emitter.prepareCombinedPostRootAuthorityPointersV1()
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedExternalMappingV1(
	class runtimeTrustedCoordinatorExternalClassV1,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	switch class.class {
	case runtimeabi.MemrtExternalOwnerRuntimeV1:
		appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 0, 3, e)
		appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 4, 0, e)
		appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 8, 1, e)
		appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 16, 0, e)
		appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 24, 0, e)
		emitter.privilegedLEAV1(2, 336, 1, 32)
		appendRuntimeTrustedRequireDigestEqualV1(
			x64,
			runtimeTrustedX64R10V1,
			32,
			runtimeTrustedX64R11V1,
			0,
			e,
		)
		x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		for ordinal := 1; ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
			offset := ordinal * runtimeabi.RuntimeDomainOwnerSlotBytesV1
			appendRuntimeTrustedRequireDwordV1(
				x64,
				runtimeTrustedX64R10V1,
				offset,
				0,
				e,
			)
			appendRuntimeTrustedRequireDwordV1(
				x64,
				runtimeTrustedX64R10V1,
				offset+4,
				uint32(ordinal),
				e,
			)
			emitter.requireZeroQwordsV1(
				runtimeTrustedX64R10V1,
				offset+8,
				(runtimeabi.RuntimeDomainOwnerSlotBytesV1-8)/8,
			)
		}
		emitter.requireZeroQwordsV1(
			runtimeTrustedX64R10V1,
			runtimeabi.RuntimeDomainOwnerSlotCountV1*
				runtimeabi.RuntimeDomainOwnerSlotBytesV1,
			(4096-runtimeabi.RuntimeDomainOwnerSlotCountV1*
				runtimeabi.RuntimeDomainOwnerSlotBytesV1)/8,
		)
	case runtimeabi.MemrtExternalOwnerIslandV1:
		emitter.validateCombinedIslandExternalMappingV1(class)
	case runtimeabi.MemrtExternalOwnerRequestV1:
		emitter.validateCombinedRequestExternalMappingV1(class)
	default:
		panic("runtime trusted coordinator has unsupported combined owner class")
	}
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedRequestExternalMappingV1(
	class runtimeTrustedCoordinatorExternalClassV1,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	for _, offset := range []int{
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
		runtimeTrustedCoordinatorIslandFreeStackOffsetV1,
		runtimeTrustedCoordinatorIslandRetiredStackOffsetV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	} {
		x64.store64(runtimeTrustedX64RSPV1, offset, runtimeTrustedX64RAXV1)
	}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 1}, {4, 4096},
		{8, uint32(runtimeabi.MemoryTypedOwnerResolverRequestV2)}, {12, 64},
		{16, 65_536}, {36, 0}, {40, 0}, {44, 0}, {64, 16}, {68, 0},
	} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R10V1,
			field.offset,
			field.value,
			e,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R10V1,
		56,
		1,
		e,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		72,
		runtimeTrustedX64RSPV1,
		class.layoutStackOffset,
		e,
	)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R10V1,
		104,
		(4096-104)/8,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 20)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	e.ja("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	for _, offset := range []int{24, 28, 32} {
		x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, offset)
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
		e.ja("fatal")
	}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 48)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RDXV1)
	e.je("combined_request_issue_zero")
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	e.jmp("combined_request_issue_valid")
	e.label("combined_request_issue_zero")
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	e.label("combined_request_issue_valid")

	e.label("combined_request_row_scan")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	e.je("combined_request_row_scan_done")
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 6)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	x64.lea64(runtimeTrustedX64R10V1, runtimeTrustedX64R10V1, 4096)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	e.jb("fatal")
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 0)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	e.je("combined_request_row_free_or_unclaimed")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4)
	e.je("combined_request_row_retired")
	e.jmp("fatal")

	e.label("combined_request_row_free_or_unclaimed")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb("combined_request_row_free")
	emitter.requireZeroQwordsV1(runtimeTrustedX64R10V1, 0, 64/8)
	e.jmp("combined_request_row_next")

	e.label("combined_request_row_free")
	emitter.validateCombinedRequestRowIdentityV1()
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 16)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	e.ja("fatal")
	for _, offset := range []int{24, 32, 40, 48, 56} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R10V1,
			offset,
			0,
			e,
		)
	}
	emitter.incrementCombinedIslandCounterV1(
		runtimeTrustedCoordinatorIslandFreeStackOffsetV1,
	)
	e.jmp("combined_request_row_next")

	e.label("combined_request_row_retired")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb("combined_request_retired_ordinal_valid")
	e.jmp("fatal")
	e.label("combined_request_retired_ordinal_valid")
	emitter.validateCombinedRequestRowIdentityV1()
	for _, offset := range []int{16, 24, 32, 40, 48, 56} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R10V1,
			offset,
			0,
			e,
		)
	}
	emitter.incrementCombinedIslandCounterV1(
		runtimeTrustedCoordinatorIslandRetiredStackOffsetV1,
	)

	e.label("combined_request_row_next")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	e.jb("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	e.jmp("combined_request_row_scan")

	e.label("combined_request_row_scan_done")
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	for _, field := range []struct {
		headerOffset int
		stackOffset  int
	}{
		{28, runtimeTrustedCoordinatorIslandFreeStackOffsetV1},
		{32, runtimeTrustedCoordinatorIslandRetiredStackOffsetV1},
	} {
		x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, field.headerOffset)
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, field.stackOffset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		e.jne("fatal")
	}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandFreeStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRetiredStackOffsetV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedRequestRowIdentityV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 4)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 8)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedIslandExternalMappingV1(
	class runtimeTrustedCoordinatorExternalClassV1,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleAccumulatorStackOffsetV1,
	)
	emitter.zeroQwordsV1(
		runtimeTrustedX64R8V1,
		(runtimeTrustedCoordinatorCombinedStackBytesV1-
			runtimeTrustedCoordinatorIslandMerkleAccumulatorStackOffsetV1)/8,
	)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 1}, {4, 4096},
		{8, uint32(runtimeabi.MemoryTypedOwnerResolverIslandV2)}, {12, 128},
		{16, 65_536}, {36, 0}, {44, 0}, {64, 96}, {68, 0},
	} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R10V1,
			field.offset,
			field.value,
			e,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R10V1,
		56,
		1,
		e,
	)
	emitter.privilegedLEAV1(
		2,
		runtimeTrustedConfigurationIslandLayoutOffsetV1,
		1,
		32,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		72,
		runtimeTrustedX64R11V1,
		0,
		e,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandSemanticDigestStackOffsetV1,
		runtimeTrustedX64R11V1,
		0,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R10V1,
		104,
		(4096-104)/8,
	)

	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 20)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	e.ja("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 24)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	e.ja("fatal")
	for _, offset := range []int{28, 32} {
		x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, offset)
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
		e.ja("fatal")
	}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 40)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4096)
	e.ja("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 48)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RDXV1)
	e.je("combined_island_issue_zero")
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	e.jmp("combined_island_issue_valid")
	e.label("combined_island_issue_zero")
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	e.label("combined_island_issue_valid")

	e.label("combined_island_row_scan")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	e.je("combined_island_row_scan_done")
	emitter.loadCombinedIslandRowPointerV1(class)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 0)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	e.je("combined_island_row_free_or_unclaimed")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 5)
	e.je("combined_island_row_retained")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 6)
	e.je("combined_island_row_retired")
	e.jmp("fatal")

	e.label("combined_island_row_free_or_unclaimed")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb("combined_island_row_free")
	emitter.requireZeroQwordsV1(runtimeTrustedX64R10V1, 0, 128/8)
	e.jmp("combined_island_row_next")

	e.label("combined_island_row_free")
	emitter.validateCombinedIslandRowIdentityV1()
	for _, offset := range []int{24, 32, 40, 48, 56, 64, 72, 80, 88, 104, 112, 120} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R10V1,
			offset,
			0,
			e,
		)
	}
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 100, 0, e)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 96)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	e.ja("fatal")
	emitter.incrementCombinedIslandCounterV1(
		runtimeTrustedCoordinatorIslandFreeStackOffsetV1,
	)
	e.jmp("combined_island_row_next")

	e.label("combined_island_row_retired")
	emitter.requireCombinedIslandClaimedOrdinalV1("combined_island_retired_ordinal_valid")
	emitter.validateCombinedIslandRowIdentityV1()
	for _, offset := range []int{24, 32, 40, 48, 56, 64, 72, 88, 96, 104, 112, 120} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R10V1,
			offset,
			0,
			e,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R10V1,
		80,
		1<<63,
		e,
	)
	emitter.incrementCombinedIslandCounterV1(
		runtimeTrustedCoordinatorIslandRetiredStackOffsetV1,
	)
	e.jmp("combined_island_row_next")

	e.label("combined_island_row_retained")
	emitter.requireCombinedIslandClaimedOrdinalV1("combined_island_retained_ordinal_valid")
	emitter.validateCombinedIslandRowIdentityV1()
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 24)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 2_147_483_631)
	e.ja("fatal")
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 72)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	e.ja("fatal")
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 32, 0, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 40, 0, e)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 48)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64RAXV1, e)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 24)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 4096)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 56)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 64)
	x64.mov32(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, e)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 5, 32)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 80, 1<<63, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 88, 3<<32|4096, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 96, 0, e)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 56)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 4095)
	e.jb("fatal")
	x64.groupImm32(true, 4, runtimeTrustedX64RAXV1, 0xfffff000)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 112)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, e)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 48)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 120)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	e.je("combined_island_retained_scrub_valid")
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 16)
	x64.add64Imm32(runtimeTrustedX64RDXV1, -1)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	e.label("combined_island_retained_scrub_valid")

	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 104)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4096)
	e.ja("fatal")
	x64.load32(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEntryCountStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.ja("fatal")
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.add64Imm32(runtimeTrustedX64RDXV1, -1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 4, 7)
	x64.load64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
	)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedPlanEntryBytesV1,
		e,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 8, 0, e)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 12)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	for _, field := range []struct {
		planOffset int
		rowOffset  int
	}{
		{16, 48}, {24, 112}, {32, 8}, {112, 104},
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, field.planOffset)
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, field.rowOffset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		e.jne("fatal")
	}
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 40, 1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 44, 0, e)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		48,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		e,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		80,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandSemanticDigestStackOffsetV1,
		e,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 16)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 16)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 120)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	emitter.incrementCombinedIslandCounterV1(
		runtimeTrustedCoordinatorIslandRetainedStackOffsetV1,
	)

	e.label("combined_island_row_next")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	e.jb("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	e.jmp("combined_island_row_scan")

	e.label("combined_island_row_scan_done")
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	for _, field := range []struct {
		headerOffset int
		stackOffset  int
	}{
		{28, runtimeTrustedCoordinatorIslandFreeStackOffsetV1},
		{32, runtimeTrustedCoordinatorIslandRetiredStackOffsetV1},
		{40, runtimeTrustedCoordinatorIslandRetainedStackOffsetV1},
	} {
		x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, field.headerOffset)
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, field.stackOffset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		e.jne("fatal")
	}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandFreeStackOffsetV1,
	)
	for _, offset := range []int{
		runtimeTrustedCoordinatorIslandRetiredStackOffsetV1,
		runtimeTrustedCoordinatorIslandRetainedStackOffsetV1,
	} {
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, offset)
		appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		e.jb("fatal")
	}
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRetainedStackOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4096)
	e.ja("fatal")
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 4, 7)
	x64.load64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
	)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedPlanEntryBytesV1,
		e,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 8, 1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 12, 0, e)

	e.label("combined_island_child_scan")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRetainedStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	e.je("combined_island_child_scan_done")
	e.ja("fatal")
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 4, 7)
	x64.load64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
	)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedPlanEntryBytesV1,
		e,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 8, 0, e)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 112)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedPlanEntryBytesV1,
		runtimeTrustedCoordinatorIslandCurrentDigestStackOffsetV1,
	)
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLeafPreimageStackOffsetV1,
	)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, 10)
	appendRuntimeTrustedStoreBytesV1(
		x64,
		runtimeTrustedX64R8V1,
		0,
		[]byte("tetra.memrt.child.v1\x00"),
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		21,
		uint32(runtimeabi.MemrtExternalOwnerIslandV1),
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(runtimeTrustedX64R8V1, 25, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		29,
		runtimeabi.MemrtTerminalChildReceiptBytesV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		33,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandCurrentDigestStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		65,
		runtimeTrustedCoordinatorIslandCurrentDigestStackOffsetV1,
	)
	emitter.appendCombinedIslandMerkleLeafV1()
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	e.jb("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	e.jmp("combined_island_child_scan")

	e.label("combined_island_child_scan_done")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandChildCountStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRetainedStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	emitter.finalizeCombinedIslandMerkleV1()
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) loadCombinedIslandRowPointerV1(
	class runtimeTrustedCoordinatorExternalClassV1,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 7)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	x64.lea64(runtimeTrustedX64R10V1, runtimeTrustedX64R10V1, 4096)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	e.jb("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireCombinedIslandClaimedOrdinalV1(
	validLabel string,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandVirginStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jb(validLabel)
	e.jmp("fatal")
	e.label(validLabel)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedIslandRowIdentityV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 4)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandOrdinalStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 8)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 16)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 5, 48)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RDXV1, e)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) incrementCombinedIslandCounterV1(
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, stackOffset)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	e.jb("fatal")
	x64.store64(runtimeTrustedX64RSPV1, stackOffset, runtimeTrustedX64RAXV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) appendCombinedIslandMerkleLeafV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandChildCountStackOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4096)
	e.ja("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	e.label("combined_island_merkle_merge")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(
		x64,
		runtimeTrustedX64RAXV1,
		runtimeTrustedCoordinatorIslandMerkleAccumulatorLevelsV1-1,
	)
	e.ja("fatal")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
	)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.groupImm32(true, 4, runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RDXV1)
	e.je("combined_island_merkle_store")
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandNodePreimageStackOffsetV1,
	)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, 12)
	appendRuntimeTrustedStoreBytesV1(
		x64,
		runtimeTrustedX64R8V1,
		0,
		[]byte("tetra.memrt.node.v1\x00"),
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 5)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleAccumulatorStackOffsetV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64RAXV1)
	e.jb("fatal")
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		20,
		runtimeTrustedX64R11V1,
		0,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		52,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandCurrentDigestStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		84,
		runtimeTrustedCoordinatorIslandCurrentDigestStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
	)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 5, 1)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	e.jmp("combined_island_merkle_merge")

	e.label("combined_island_merkle_store")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 5)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleAccumulatorStackOffsetV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64RAXV1)
	e.jb("fatal")
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandCurrentDigestStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandChildCountStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	e.jb("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandChildCountStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) finalizeCombinedIslandMerkleV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandChildCountStackOffsetV1,
	)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	for _, offset := range []int{
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	} {
		x64.store64(runtimeTrustedX64RSPV1, offset, runtimeTrustedX64RAXV1)
	}
	e.label("combined_island_merkle_finalize")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(
		x64,
		runtimeTrustedX64RAXV1,
		runtimeTrustedCoordinatorIslandMerkleAccumulatorLevelsV1,
	)
	e.je("combined_island_merkle_finalize_done")
	e.ja("fatal")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
	)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.groupImm32(true, 4, runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RDXV1)
	e.je("combined_island_merkle_finalize_next")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 5)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleAccumulatorStackOffsetV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64RAXV1)
	e.jb("fatal")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	e.jne("combined_island_merkle_finalize_merge")
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleRootStackOffsetV1,
		runtimeTrustedX64R11V1,
		0,
	)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
		1,
	)
	e.jmp("combined_island_merkle_finalize_next")

	e.label("combined_island_merkle_finalize_merge")
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandNodePreimageStackOffsetV1,
	)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, 12)
	appendRuntimeTrustedStoreBytesV1(
		x64,
		runtimeTrustedX64R8V1,
		0,
		[]byte("tetra.memrt.node.v1\x00"),
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		20,
		runtimeTrustedX64R11V1,
		0,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		52,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleRootStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		84,
		runtimeTrustedCoordinatorIslandMerkleRootStackOffsetV1,
	)

	e.label("combined_island_merkle_finalize_next")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
	)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 5, 1)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandLevelStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	e.jmp("combined_island_merkle_finalize")

	e.label("combined_island_merkle_finalize_done")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandRemainingStackOffsetV1,
		0,
		e,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandChildCountStackOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	e.je("combined_island_merkle_empty")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
		1,
		e,
	)
	appendRuntimeTrustedRequireDigestNonzeroV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleRootStackOffsetV1,
		e,
	)
	e.jmp("combined_island_merkle_complete")
	e.label("combined_island_merkle_empty")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandIndexStackOffsetV1,
		0,
		e,
	)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorIslandMerkleRootStackOffsetV1,
		e,
	)
	e.label("combined_island_merkle_complete")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validatePresentExternalExtentsV1(
	profile uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(3, 0, 9, 4096)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExtentControlBaseStackOffsetV1,
		runtimeTrustedX64R11V1,
	)
	emitter.privilegedLEAV1(5, 0, 9, runtimeTrustedCoordinatorEvidencePageBytesV1)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExtentEvidenceBaseStackOffsetV1,
		runtimeTrustedX64R11V1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)

	classes := runtimeTrustedCoordinatorPresentExternalClassesV1(profile)
	for index, class := range classes {
		prefix := fmt.Sprintf("combined_external_extent_%d", index)
		x64.load64(
			runtimeTrustedX64R8V1,
			runtimeTrustedX64RSPV1,
			class.baseStackOffset,
		)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, e)
		appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R8V1, e)
		x64.store64(
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentOuterBaseStackOffsetV1,
			runtimeTrustedX64R8V1,
		)
		x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64R8V1)
		x64.add64Imm32(runtimeTrustedX64RDXV1, int(class.mappingBytes))
		e.jb("fatal")
		x64.store64(
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentOuterEndStackOffsetV1,
			runtimeTrustedX64RDXV1,
		)

		emitter.validateCombinedOuterDisjointStackExtentV1(
			runtimeTrustedCoordinatorExtentControlBaseStackOffsetV1,
			4096,
			prefix+"_control",
		)
		emitter.validateCombinedOuterDisjointStackExtentV1(
			runtimeTrustedCoordinatorExtentEvidenceBaseStackOffsetV1,
			runtimeTrustedCoordinatorEvidencePageBytesV1,
			prefix+"_evidence",
		)
		emitter.validateCombinedOuterDisjointStackExtentV1(
			runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
			runtimeTrustedPlanPageExtentV1,
			prefix+"_plan",
		)
		for priorIndex := 0; priorIndex < index; priorIndex++ {
			prior := classes[priorIndex]
			emitter.validateCombinedOuterDisjointStackExtentV1(
				prior.baseStackOffset,
				int(prior.mappingBytes),
				fmt.Sprintf("%s_external_%d", prefix, priorIndex),
			)
		}

		x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
		x64.store64(
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentPlanIndexStackOffsetV1,
			runtimeTrustedX64RAXV1,
		)
		loopLabel := prefix + "_plan_row"
		overlapLabel := prefix + "_plan_row_overlap_check"
		nextLabel := prefix + "_plan_row_next"
		doneLabel := prefix + "_plan_rows_done"
		e.label(loopLabel)
		x64.load64(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentPlanIndexStackOffsetV1,
		)
		x64.load32(
			runtimeTrustedX64RCXV1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorEntryCountStackOffsetV1,
		)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
		e.je(doneLabel)
		e.ja("fatal")
		x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
		x64.shift64Imm8(runtimeTrustedX64R10V1, 4, 7)
		x64.load64(
			runtimeTrustedX64R11V1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
		)
		x64.lea64(
			runtimeTrustedX64R11V1,
			runtimeTrustedX64R11V1,
			runtimeTrustedPlanHeaderBytesV1,
		)
		appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64R10V1)
		e.jb("fatal")
		x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R11V1, 16)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R9V1, e)
		appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R9V1, e)
		x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 24)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RCXV1, e)
		x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64R9V1)
		appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RCXV1)
		e.jb("fatal")
		x64.load64(
			runtimeTrustedX64R8V1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentOuterEndStackOffsetV1,
		)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64R9V1)
		e.ja(overlapLabel)
		e.jmp(nextLabel)
		e.label(overlapLabel)
		x64.load64(
			runtimeTrustedX64R8V1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentOuterBaseStackOffsetV1,
		)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
		e.jb("fatal")
		e.label(nextLabel)
		x64.load64(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentPlanIndexStackOffsetV1,
		)
		x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
		e.jb("fatal")
		x64.store64(
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorExtentPlanIndexStackOffsetV1,
			runtimeTrustedX64RAXV1,
		)
		e.jmp(loopLabel)
		e.label(doneLabel)
	}
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedOuterDisjointStackExtentV1(
	baseStackOffset int,
	extent int,
	labelPrefix string,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	overlapLabel := labelPrefix + "_overlap_check"
	disjointLabel := labelPrefix + "_disjoint"
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RSPV1,
		baseStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R9V1, e)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R9V1, e)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64R9V1)
	x64.add64Imm32(runtimeTrustedX64RDXV1, extent)
	e.jb("fatal")
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExtentOuterEndStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64R9V1)
	e.ja(overlapLabel)
	e.jmp(disjointLabel)
	e.label(overlapLabel)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExtentOuterBaseStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	e.jb("fatal")
	e.label(disjointLabel)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) buildCombinedRuntimeChildReceiptV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorChildReceiptStackOffsetV1,
	)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, runtimeabi.MemrtTerminalChildReceiptBytesV1/8)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeabi.MemrtTerminalChildReceiptBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 8, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		12,
		uint32(tobj.ObjectContractKernelCombinedV1),
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 32, 1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 40, 3)
	emitter.copyConfigurationDigestV1(336, runtimeTrustedX64R8V1, 64)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		96,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorKernelTerminalProofStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeabi.MemrtTerminalChildReceiptBytesV1,
		runtimeTrustedCoordinatorChildDigestStackOffsetV1,
	)

	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorChildPreimageStackOffsetV1,
	)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, 10)
	appendRuntimeTrustedStoreBytesV1(
		x64,
		runtimeTrustedX64R8V1,
		0,
		[]byte("tetra.memrt.child.v1\x00"),
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 21, 3)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 25, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		29,
		runtimeabi.MemrtTerminalChildReceiptBytesV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		33,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorChildDigestStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		65,
		runtimeTrustedCoordinatorChildRootStackOffsetV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) buildCombinedExternalTerminalProofV1(
	class runtimeTrustedCoordinatorExternalClassV1,
) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorTerminalProofStackOffsetV1,
	)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, runtimeabi.MemrtExternalOwnerTerminalProofBytesV1/8)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeabi.MemrtExternalOwnerTerminalProofBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		8,
		uint32(class.class),
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 12, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		class.baseStackOffset,
	)
	x64.store64(runtimeTrustedX64R8V1, 32, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		40,
		class.mappingBytes,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		48,
		runtimeTrustedX64RSPV1,
		class.layoutStackOffset,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		80,
		runtimeTrustedX64RSPV1,
		class.contentDigestStackOffset,
	)
	switch class.class {
	case runtimeabi.MemrtExternalOwnerRuntimeV1:
		appendRuntimeTrustedCopy32V1(
			x64,
			runtimeTrustedX64R8V1,
			112,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorChildRootStackOffsetV1,
		)
		appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 188, 1)
	case runtimeabi.MemrtExternalOwnerIslandV1:
		appendRuntimeTrustedCopy32V1(
			x64,
			runtimeTrustedX64R8V1,
			112,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorIslandMerkleRootStackOffsetV1,
		)
		x64.load32(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorIslandChildCountStackOffsetV1,
		)
		x64.store32(runtimeTrustedX64R8V1, 188, runtimeTrustedX64RAXV1)
	}
	emitter.copyConfigurationDigestV1(
		uint64(class.semanticConfigurationOffset),
		runtimeTrustedX64R8V1,
		144,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeabi.MemrtExternalOwnerTerminalProofBytesV1,
		class.terminalDigestStackOffset,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) replayCombinedFreezeReceiptV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(6, 0, 9, runtimeTrustedPlanLogicalBytesV1)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 5, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedPlanLogicalBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 16, 1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 24, 1, e)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
		runtimeTrustedX64R11V1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 8)
	e.code = append(e.code, 0x83, 0xf8, 0x02)
	e.jb("fatal")
	e.code = append(e.code, 0x3d)
	e.code = binary.LittleEndian.AppendUint32(e.code, runtimeTrustedCoordinatorPlanEntryCapacityV1)
	e.ja("fatal")
	x64.store32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEntryCountStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.mov32(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift32Imm8(runtimeTrustedX64RDXV1, 4, 7)
	x64.add32Imm32(runtimeTrustedX64RDXV1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 12)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RCXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.store32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorSerializedBytesStackOffsetV1,
		runtimeTrustedX64RCXV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		runtimeTrustedX64R11V1,
		32,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedPlanLogicalBytesV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
	)
	emitter.privilegedLEAV1(2, 0, 2, 512)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		0,
		512,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		e,
	)

	emitter.privilegedLEAV1(5, 0, 9, runtimeTrustedCoordinatorEvidencePageBytesV1)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 8, 1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 16, 1, e)
	emitter.requireMemoryDwordEqualStackV1(24, runtimeTrustedCoordinatorEntryCountStackOffsetV1)
	emitter.requireMemoryDwordEqualStackV1(
		28,
		runtimeTrustedCoordinatorSerializedBytesStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		32,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
		e,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		e,
	)
	emitter.requireMemoryQwordEqualStackV1(96, runtimeTrustedCoordinatorPlanPointerStackOffsetV1)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R11V1,
		104,
		runtimeTrustedPlanLogicalBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R11V1,
		112,
		runtimeTrustedPlanPageExtentV1,
		e,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 120, 1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 124, 0, e)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
		(runtimeTrustedCoordinatorEvidencePageBytesV1-runtimeTrustedCoordinatorFreezeReceiptBytesV1)/8,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) buildCombinedFreezeSetAndPlanV1(
	profile uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	classes := runtimeTrustedCoordinatorPresentExternalClassesV1(profile)
	boundMask, presentMask := runtimeTrustedCoordinatorPresentExternalMasksV1(profile)
	emitter.privilegedLEAV1(
		5,
		runtimeTrustedCoordinatorFreezeSetEvidenceOffsetV1,
		7,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
	)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, runtimeTrustedCoordinatorFreezeSetBytesV1/8)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		8,
		runtimeTrustedCoordinatorFreezeSetHeaderBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		12,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 32, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 40, uint32(boundMask))
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 48, uint32(presentMask))
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 56, uint32(len(classes)))
	emitter.copyConfigurationProfileV1(profile, runtimeTrustedX64R8V1, 60)
	emitter.copyConfigurationDigestV1(400, runtimeTrustedX64R8V1, 64)
	emitter.copyConfigurationDigestV1(208, runtimeTrustedX64R8V1, 96)
	emitter.copyConfigurationDigestV1(368, runtimeTrustedX64R8V1, 128)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		160,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
	)
	for _, class := range classes {
		offset := class.receiptOffset
		appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, offset+0, 1)
		appendRuntimeTrustedStoreDwordImmV1(
			x64,
			runtimeTrustedX64R8V1,
			offset+4,
			runtimeTrustedCoordinatorFreezeReceiptBytesV1,
		)
		appendRuntimeTrustedStoreDwordImmV1(
			x64,
			runtimeTrustedX64R8V1,
			offset+8,
			uint32(class.class),
		)
		appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, offset+12, 1)
		appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, offset+16, 1)
		appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, offset+24, 1)
		x64.load64(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RSPV1,
			class.baseStackOffset,
		)
		x64.store64(runtimeTrustedX64R8V1, offset+32, runtimeTrustedX64RAXV1)
		appendRuntimeTrustedStoreQwordImmV1(
			x64,
			runtimeTrustedX64R8V1,
			offset+40,
			class.mappingBytes,
		)
		appendRuntimeTrustedCopy32V1(
			x64,
			runtimeTrustedX64R8V1,
			offset+48,
			runtimeTrustedX64RSPV1,
			class.layoutStackOffset,
		)
		appendRuntimeTrustedCopy32V1(
			x64,
			runtimeTrustedX64R8V1,
			offset+80,
			runtimeTrustedX64RSPV1,
			class.terminalDigestStackOffset,
		)
		appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, offset+124, 1)
	}
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)

	emitter.privilegedLEAV1(
		5,
		runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1,
		7,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
	)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, runtimeTrustedCoordinatorExternalPlanBytesV1/8)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 8, uint32(len(classes)))
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		12,
		runtimeTrustedCoordinatorExternalPlanEntryBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		32,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	for index, class := range classes {
		offset := runtimeTrustedCoordinatorExternalPlanHeaderBytesV1 +
			index*runtimeTrustedCoordinatorExternalPlanEntryBytesV1
		appendRuntimeTrustedStoreDwordImmV1(
			x64,
			runtimeTrustedX64R8V1,
			offset,
			uint32(class.class),
		)
		appendRuntimeTrustedStoreDwordImmV1(
			x64,
			runtimeTrustedX64R8V1,
			offset+4,
			class.unmapRank,
		)
		x64.load64(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RSPV1,
			class.baseStackOffset,
		)
		x64.store64(runtimeTrustedX64R8V1, offset+8, runtimeTrustedX64RAXV1)
		appendRuntimeTrustedStoreQwordImmV1(
			x64,
			runtimeTrustedX64R8V1,
			offset+16,
			class.mappingBytes,
		)
		appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, offset+24, 1)
		appendRuntimeTrustedCopy32V1(
			x64,
			runtimeTrustedX64R8V1,
			offset+32,
			runtimeTrustedX64RSPV1,
			class.layoutStackOffset,
		)
	}
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)
	emitter.publishAuthorityDigestV1(80, runtimeTrustedCoordinatorFreezeDigestStackOffsetV1)
	emitter.publishAuthorityDigestV1(112, runtimeTrustedCoordinatorExternalDigestStackOffsetV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) initializeCombinedExternalProgressV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorProgressStackOffsetV1,
	)
	emitter.zeroQwordsV1(runtimeTrustedX64R8V1, 96/8)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 4, 96)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 8, 1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		16,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 52, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 64, 2)
	emitter.privilegedLEAV1(3, 28, 3, 4)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	x64.store64(runtimeTrustedX64R8V1, 72, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		96,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	emitter.authorityQwordCASV1(192, 0, 1)
	emitter.publishAuthorityDigestV1(144, runtimeTrustedCoordinatorScratchDigestStackOffsetV1)
	emitter.storeAuthorityDwordImm32V1(176, 0)
	emitter.storeAuthorityDwordImm32V1(180, 1)
	emitter.storeAuthorityDwordImm32V1(184, 0)
	emitter.storeAuthorityDwordImm32V1(188, 0)
	emitter.authorityQwordCASV1(192, 1, 2)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) prepareCombinedPostRootAuthorityPointersV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	for _, field := range []struct {
		authorityOffset uint64
		accessBytes     uint32
		stackOffset     int
	}{
		{28, 4, runtimeTrustedCoordinatorAuthorityMainTIDPointerStackOffsetV1},
		{80, 32, runtimeTrustedCoordinatorAuthorityFreezeDigestPointerStackOffsetV1},
		{112, 32, runtimeTrustedCoordinatorAuthorityExternalDigestPointerStackOffsetV1},
		{144, 32, runtimeTrustedCoordinatorAuthorityProgressDigestPointerStackOffsetV1},
		{176, 4, runtimeTrustedCoordinatorAuthorityCursorPointerStackOffsetV1},
		{180, 4, runtimeTrustedCoordinatorAuthorityStatePointerStackOffsetV1},
		{184, 4, runtimeTrustedCoordinatorAuthorityErrnoPointerStackOffsetV1},
		{188, 4, runtimeTrustedCoordinatorAuthorityUnmapPointerStackOffsetV1},
		{192, 8, runtimeTrustedCoordinatorAuthoritySequencePointerStackOffsetV1},
		{200, 4, runtimeTrustedCoordinatorAuthorityPreCountPointerStackOffsetV1},
		{204, 4, runtimeTrustedCoordinatorAuthorityPreMaxPointerStackOffsetV1},
		{208, 8, runtimeTrustedCoordinatorAuthorityPreDeadlinePointerStackOffsetV1},
		{216, 4, runtimeTrustedCoordinatorAuthorityPostCountPointerStackOffsetV1},
		{220, 4, runtimeTrustedCoordinatorAuthorityPostMaxPointerStackOffsetV1},
		{224, 8, runtimeTrustedCoordinatorAuthorityPostDeadlinePointerStackOffsetV1},
		{232, 8, runtimeTrustedCoordinatorAuthorityLastClockPointerStackOffsetV1},
		{240, 4, runtimeTrustedCoordinatorAuthorityLastStatusPointerStackOffsetV1},
	} {
		emitter.privilegedLEAV1(3, field.authorityOffset, 3, field.accessBytes)
		x64.store64(
			runtimeTrustedX64RSPV1,
			field.stackOffset,
			runtimeTrustedX64R11V1,
		)
		x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	}
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) verifyCombinedRuntimeExternalEvidenceV1() {
	emitter.revalidateCombinedRuntimeEvidenceDigestsV1()
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(5, 0, 9, runtimeTrustedCoordinatorEvidencePageBytesV1)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
		(runtimeTrustedCoordinatorEvidencePageBytesV1-runtimeTrustedCoordinatorEvidenceLogicalBytesV1)/8,
	)
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorProgressStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		96,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	emitter.requireAuthorityDigestPointerV1(
		runtimeTrustedCoordinatorAuthorityProgressDigestPointerStackOffsetV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	emitter.requireAuthorityQwordPointerV1(
		runtimeTrustedCoordinatorAuthoritySequencePointerStackOffsetV1,
		2,
	)
	emitter.requireAuthorityDwordPointerV1(
		runtimeTrustedCoordinatorAuthorityCursorPointerStackOffsetV1,
		0,
	)
	emitter.requireAuthorityDwordPointerV1(
		runtimeTrustedCoordinatorAuthorityStatePointerStackOffsetV1,
		1,
	)
	emitter.requireAuthorityDwordPointerV1(
		runtimeTrustedCoordinatorAuthorityErrnoPointerStackOffsetV1,
		0,
	)
	emitter.requireAuthorityDwordPointerV1(
		runtimeTrustedCoordinatorAuthorityUnmapPointerStackOffsetV1,
		0,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) revalidateCombinedRuntimeEvidenceDigestsV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(5, 0, 9, runtimeTrustedCoordinatorEvidenceLogicalBytesV1)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorFreezeSetEvidenceOffsetV1,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
		e,
	)
	emitter.requireAuthorityDigestPointerV1(
		runtimeTrustedCoordinatorAuthorityFreezeDigestPointerStackOffsetV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	emitter.privilegedLEAV1(5, 0, 9, runtimeTrustedCoordinatorEvidenceLogicalBytesV1)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
		e,
	)
	emitter.requireAuthorityDigestPointerV1(
		runtimeTrustedCoordinatorAuthorityExternalDigestPointerStackOffsetV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) teardownPresentRuntimeExternalMappingV1(
	profile uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	classes := runtimeTrustedCoordinatorPresentExternalClassesV1(profile)
	for index, class := range classes {
		attemptLabel := fmt.Sprintf("combined_post_root_attempt_%d", index)
		stableLabel := fmt.Sprintf("combined_post_root_stable_%d", index)
		retryLabel := fmt.Sprintf("combined_post_root_retry_%d", index)
		beforeLabel := fmt.Sprintf("combined_post_root_before_syscall_%d", index)
		failureLabel := fmt.Sprintf("combined_post_root_failure_%d", index)
		successLabel := fmt.Sprintf("combined_post_root_success_%d", index)
		e.label(attemptLabel)
		emitter.revalidateCombinedRuntimeEvidenceDigestsV1()
		x64.lea64(
			runtimeTrustedX64R8V1,
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorProgressStackOffsetV1,
		)
		x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, 52)
		stableState := uint32(2)
		if index == 0 {
			stableState = 1
		}
		x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, stableState)
		e.je(stableLabel)
		x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 3)
		e.je(retryLabel)
		e.jmp("fatal")

		e.label(stableLabel)
		emitter.publishCombinedProgressTransitionV1(
			uint32(index),
			stableState,
			false,
			uint32(index),
			uint32(index),
			2,
			-1,
			uint32(index),
		)
		e.jmp(beforeLabel)

		e.label(retryLabel)
		emitter.publishCombinedProgressTransitionV1(
			uint32(index),
			3,
			true,
			uint32(index),
			uint32(index),
			2,
			-1,
			uint32(index),
		)

		e.label(beforeLabel)
		emitter.validateCombinedPostRootDeadlineV1(
			fmt.Sprintf("combined_post_root_attempt_deadline_valid_%d", index),
		)
		emitter.privilegedLEAV1(
			5,
			0,
			9,
			runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
		)
		x64.lea64(
			runtimeTrustedX64R11V1,
			runtimeTrustedX64R11V1,
			runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1+
				runtimeTrustedCoordinatorExternalPlanHeaderBytesV1+
				index*runtimeTrustedCoordinatorExternalPlanEntryBytesV1,
		)
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R11V1,
			0,
			uint32(class.class),
			e,
		)
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R11V1,
			4,
			class.unmapRank,
			e,
		)
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R11V1,
			16,
			uint64(class.mappingBytes),
			e,
		)
		appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 24, 1, e)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R11V1,
			32,
			e,
		)
		x64.load64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1, 8)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDIV1, e)
		appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64RDIV1, e)
		x64.load64(runtimeTrustedX64RSIV1, runtimeTrustedX64R11V1, 16)
		x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		x64.mov32Imm(runtimeTrustedX64RAXV1, 11)
		e.code = append(e.code, 0x0f, 0x05)
		appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
		e.je(successLabel)
		e.js(failureLabel)
		e.jmp("fatal")

		e.label(failureLabel)
		x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
		appendRuntimeTrustedNeg64V1(x64, runtimeTrustedX64RDXV1)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, e)
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RDXV1, 4095)
		e.ja("fatal")
		x64.store32(
			runtimeTrustedX64RSPV1,
			runtimeTrustedCoordinatorRetryErrnoStackOffsetV1,
			runtimeTrustedX64RDXV1,
		)
		emitter.validateCombinedProgressSnapshotV1(
			uint32(index),
			2,
			false,
			uint32(index),
		)
		emitter.validateCombinedPostRootDeadlineV1(
			fmt.Sprintf("combined_post_root_failure_deadline_valid_%d", index),
		)
		emitter.incrementCombinedPostRootRetryCountV1(
			fmt.Sprintf("combined_post_root_failure_budget_available_%d", index),
		)
		emitter.publishCombinedProgressTransitionV1(
			uint32(index),
			2,
			false,
			uint32(index),
			uint32(index),
			3,
			runtimeTrustedCoordinatorRetryErrnoStackOffsetV1,
			uint32(index),
		)
		e.jmp(attemptLabel)

		e.label(successLabel)
		desiredState := uint32(2)
		if index+1 == len(classes) {
			desiredState = 4
		}
		emitter.publishCombinedProgressTransitionV1(
			uint32(index),
			2,
			false,
			uint32(index),
			uint32(index+1),
			desiredState,
			-1,
			uint32(index+1),
		)
	}
	emitter.zeroQwordsV1(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorCombinedStackBytesV1/8,
	)
	x64.add64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedCoordinatorCombinedStackBytesV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) publishCombinedProgressTransitionV1(
	expectedCursor uint32,
	expectedState uint32,
	expectedErrnoPositive bool,
	expectedUnmapCount uint32,
	desiredCursor uint32,
	desiredState uint32,
	desiredErrnoStackOffset int,
	desiredUnmapCount uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.validateCombinedProgressSnapshotV1(
		expectedCursor,
		expectedState,
		expectedErrnoPositive,
		expectedUnmapCount,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetrySequenceStackOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	e.jb("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryOddSequenceStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	e.jb("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryEvenSequenceStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorProgressStackOffsetV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 48, desiredCursor)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 52, desiredState)
	if desiredErrnoStackOffset >= 0 {
		x64.load32(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RSPV1,
			desiredErrnoStackOffset,
		)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4095)
		e.ja("fatal")
		x64.store32(runtimeTrustedX64R8V1, 56, runtimeTrustedX64RAXV1)
	} else {
		appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 56, 0)
	}
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 60, desiredUnmapCount)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryEvenSequenceStackOffsetV1,
	)
	x64.store64(runtimeTrustedX64R8V1, 64, runtimeTrustedX64RAXV1)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		96,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	emitter.authorityQwordCASPointerStackV1(
		runtimeTrustedCoordinatorAuthoritySequencePointerStackOffsetV1,
		runtimeTrustedCoordinatorRetrySequenceStackOffsetV1,
		runtimeTrustedCoordinatorRetryOddSequenceStackOffsetV1,
	)
	emitter.replaceAuthorityDigestPointerV1(
		runtimeTrustedCoordinatorAuthorityProgressDigestPointerStackOffsetV1,
		runtimeTrustedCoordinatorChildDigestStackOffsetV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	emitter.storeAuthorityDwordPointerImm32V1(
		runtimeTrustedCoordinatorAuthorityCursorPointerStackOffsetV1,
		desiredCursor,
	)
	emitter.storeAuthorityDwordPointerImm32V1(
		runtimeTrustedCoordinatorAuthorityStatePointerStackOffsetV1,
		desiredState,
	)
	if desiredErrnoStackOffset >= 0 {
		emitter.storeAuthorityDwordPointerStackV1(
			runtimeTrustedCoordinatorAuthorityErrnoPointerStackOffsetV1,
			desiredErrnoStackOffset,
		)
		emitter.storeAuthorityDwordPointerImm32V1(
			runtimeTrustedCoordinatorAuthorityLastStatusPointerStackOffsetV1,
			uint32(runtimeabi.MemoryRuntimeV2StatusOSError),
		)
	} else {
		emitter.storeAuthorityDwordPointerImm32V1(
			runtimeTrustedCoordinatorAuthorityErrnoPointerStackOffsetV1,
			0,
		)
		emitter.storeAuthorityDwordPointerImm32V1(
			runtimeTrustedCoordinatorAuthorityLastStatusPointerStackOffsetV1,
			uint32(runtimeabi.MemoryRuntimeV2StatusOK),
		)
	}
	emitter.storeAuthorityDwordPointerImm32V1(
		runtimeTrustedCoordinatorAuthorityUnmapPointerStackOffsetV1,
		desiredUnmapCount,
	)
	emitter.authorityQwordCASPointerStackV1(
		runtimeTrustedCoordinatorAuthoritySequencePointerStackOffsetV1,
		runtimeTrustedCoordinatorRetryOddSequenceStackOffsetV1,
		runtimeTrustedCoordinatorRetryEvenSequenceStackOffsetV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedProgressSnapshotV1(
	expectedCursor uint32,
	expectedState uint32,
	expectedErrnoPositive bool,
	expectedUnmapCount uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorProgressStackOffsetV1,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R8V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R8V1, 4, 96, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R8V1, 8, 1, e)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		16,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
		e,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R8V1, 48, expectedCursor, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R8V1, 52, expectedState, e)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, 56)
	if expectedErrnoPositive {
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4095)
		e.ja("fatal")
	} else {
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	}
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R8V1,
		60,
		expectedUnmapCount,
		e,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, 64)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, e)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.groupImm32(true, 4, runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RDXV1, e)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetrySequenceStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorAuthorityMainTIDPointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 0)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, 72)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	emitter.requireZeroQwordsV1(runtimeTrustedX64R8V1, 80, 2)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		96,
		runtimeTrustedCoordinatorChildDigestStackOffsetV1,
	)
	emitter.requireAuthorityDigestPointerV1(
		runtimeTrustedCoordinatorAuthorityProgressDigestPointerStackOffsetV1,
		runtimeTrustedCoordinatorChildDigestStackOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorAuthoritySequencePointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 0)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetrySequenceStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorProgressStackOffsetV1,
	)
	for _, field := range []struct {
		authorityPointerStackOffset int
		progressOffset              int
	}{
		{runtimeTrustedCoordinatorAuthorityCursorPointerStackOffsetV1, 48},
		{runtimeTrustedCoordinatorAuthorityStatePointerStackOffsetV1, 52},
		{runtimeTrustedCoordinatorAuthorityErrnoPointerStackOffsetV1, 56},
		{runtimeTrustedCoordinatorAuthorityUnmapPointerStackOffsetV1, 60},
	} {
		x64.load64(
			runtimeTrustedX64R10V1,
			runtimeTrustedX64RSPV1,
			field.authorityPointerStackOffset,
		)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
		x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 0)
		x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R8V1, field.progressOffset)
		appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		e.jne("fatal")
	}
	if expectedErrnoPositive {
		emitter.requireAuthorityDwordPointerV1(
			runtimeTrustedCoordinatorAuthorityLastStatusPointerStackOffsetV1,
			uint32(runtimeabi.MemoryRuntimeV2StatusOSError),
		)
	} else {
		emitter.requireAuthorityDwordPointerV1(
			runtimeTrustedCoordinatorAuthorityLastStatusPointerStackOffsetV1,
			uint32(runtimeabi.MemoryRuntimeV2StatusOK),
		)
	}
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) validateCombinedPostRootDeadlineV1(
	validLabel string,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(
		runtimeTrustedX64RDIV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryClockStackOffsetV1,
	)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.store64(runtimeTrustedX64RDIV1, 0, runtimeTrustedX64RAXV1)
	x64.store64(runtimeTrustedX64RDIV1, 8, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RAXV1, 228)
	x64.mov32Imm(runtimeTrustedX64RDIV1, 1)
	x64.lea64(
		runtimeTrustedX64RSIV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryClockStackOffsetV1,
	)
	e.code = append(e.code, 0x0f, 0x05)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryClockStackOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	e.js("fatal")
	x64.load64(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryClockStackOffsetV1+8,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RCXV1, 999_999_999)
	e.ja("fatal")
	x64.mov32Imm(runtimeTrustedX64R10V1, 1_000_000_000)
	x64.rex(true, 0, 0, runtimeTrustedX64R10V1)
	e.code = append(e.code, 0xf7)
	x64.modRM(3, 4, runtimeTrustedX64R10V1)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RDXV1, e)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	e.jb("fatal")
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryNowStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorAuthorityPreDeadlinePointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R10V1, 0)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, e)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorAuthorityPostDeadlinePointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R10V1, 0)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64R9V1)
	e.jne("fatal")
	x64.load64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorAuthorityLastClockPointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R11V1, e)
	x64.load64(runtimeTrustedX64R10V1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorRetryNowStackOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	e.jb("fatal")
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1)
	e.jb(validLabel)
	e.jmp("fatal")
	e.label(validLabel)
	x64.store64(runtimeTrustedX64R11V1, 0, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) incrementCombinedPostRootRetryCountV1(
	availableLabel string,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorAuthorityPreCountPointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load32(runtimeTrustedX64R8V1, runtimeTrustedX64R10V1, 0)
	emitter.requireAuthorityDwordPointerV1(
		runtimeTrustedCoordinatorAuthorityPreMaxPointerStackOffsetV1,
		64,
	)
	x64.load64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorAuthorityPostCountPointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R11V1, e)
	x64.load32(runtimeTrustedX64R9V1, runtimeTrustedX64R11V1, 0)
	emitter.requireAuthorityDwordPointerV1(
		runtimeTrustedCoordinatorAuthorityPostMaxPointerStackOffsetV1,
		64,
	)
	x64.mov32(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1)
	x64.add32(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1)
	e.jb("fatal")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 64)
	e.jb(availableLabel)
	e.jmp("fatal")
	e.label(availableLabel)
	x64.add32Imm32(runtimeTrustedX64R9V1, 1)
	e.jb("fatal")
	x64.store32(runtimeTrustedX64R11V1, 0, runtimeTrustedX64R9V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) buildStandaloneExternalEvidenceV1(
	profile uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.sub64Imm32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEvidenceStackBytesV1,
	)

	// Recompute the sealed full-capacity Plan digest. Keep the exact Plan
	// identity fields needed to replay the private freeze receipt.
	emitter.privilegedLEAV1(6, 0, 9, runtimeTrustedPlanLogicalBytesV1)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 5, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedPlanLogicalBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 16, 1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 24, 1, e)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
		runtimeTrustedX64R11V1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 8)
	e.code = append(e.code, 0x83, 0xf8, 0x02) // cmp eax,2
	e.jb("fatal")
	e.code = append(e.code, 0x3d)
	e.code = binary.LittleEndian.AppendUint32(
		e.code,
		runtimeTrustedCoordinatorPlanEntryCapacityV1,
	)
	e.ja("fatal")
	x64.store32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEntryCountStackOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.mov32(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift32Imm8(runtimeTrustedX64RDXV1, 4, 7)
	x64.add32Imm32(runtimeTrustedX64RDXV1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 12)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RCXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
	x64.store32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorSerializedBytesStackOffsetV1,
		runtimeTrustedX64RCXV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		runtimeTrustedX64R11V1,
		32,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedPlanLogicalBytesV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
	)

	// Bind the Plan to the exact immutable configuration, not to copied root
	// state or a caller-supplied union.
	emitter.privilegedLEAV1(2, 0, 2, 512)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		0,
		512,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		e,
	)

	// The receipt is the only Memory-to-coordinator freeze handoff. Replay all
	// of its identity fields, and prove the still-unwritten evidence region and
	// its unaddressable page tail are zero before publication.
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidencePageBytesV1,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, e)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 8, 1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 16, 1, e)
	emitter.requireMemoryDwordEqualStackV1(
		24,
		runtimeTrustedCoordinatorEntryCountStackOffsetV1,
	)
	emitter.requireMemoryDwordEqualStackV1(
		28,
		runtimeTrustedCoordinatorSerializedBytesStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		32,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
		e,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorConfigurationStackOffsetV1,
		e,
	)
	emitter.requireMemoryQwordEqualStackV1(
		96,
		runtimeTrustedCoordinatorPlanPointerStackOffsetV1,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R11V1,
		104,
		runtimeTrustedPlanLogicalBytesV1,
		e,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R11V1,
		112,
		runtimeTrustedPlanPageExtentV1,
		e,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 120, 1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 124, 0, e)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
		(runtimeTrustedCoordinatorEvidencePageBytesV1-
			runtimeTrustedCoordinatorFreezeReceiptBytesV1)/8,
	)

	// The standalone profile has no external owner mappings. Its exact freeze
	// set therefore contains only the authenticated header and five zero slots.
	emitter.privilegedLEAV1(
		5,
		runtimeTrustedCoordinatorFreezeSetEvidenceOffsetV1,
		7,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
	)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.zeroQwordsV1(
		runtimeTrustedX64R8V1,
		runtimeTrustedCoordinatorFreezeSetBytesV1/8,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		8,
		runtimeTrustedCoordinatorFreezeSetHeaderBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		12,
		runtimeTrustedCoordinatorFreezeReceiptBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 32, 1)
	emitter.copyZeroConfigurationMaskV1(
		runtimeTrustedConfigurationBoundMaskOffsetV1,
		runtimeTrustedX64R8V1,
		40,
	)
	emitter.copyZeroConfigurationMaskV1(
		runtimeTrustedConfigurationPresentMaskOffsetV1,
		runtimeTrustedX64R8V1,
		48,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 56, 0)
	emitter.copyConfigurationProfileV1(profile, runtimeTrustedX64R8V1, 60)
	emitter.copyConfigurationDigestV1(400, runtimeTrustedX64R8V1, 64)
	emitter.copyConfigurationDigestV1(208, runtimeTrustedX64R8V1, 96)
	emitter.copyConfigurationDigestV1(368, runtimeTrustedX64R8V1, 128)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		160,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorPlanDigestStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)

	// Zero entries is the only valid standalone external plan. Its digest binds
	// the exact freeze set and remains immutable through process exit.
	emitter.privilegedLEAV1(
		5,
		runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1,
		7,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
	)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.zeroQwordsV1(
		runtimeTrustedX64R8V1,
		runtimeTrustedCoordinatorExternalPlanBytesV1/8,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		4,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 8, 0)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		12,
		runtimeTrustedCoordinatorExternalPlanEntryBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		32,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R8V1,
		0,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)

	emitter.publishAuthorityDigestV1(
		80,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	emitter.publishAuthorityDigestV1(
		112,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) verifyStandaloneExternalEvidenceV1() {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorFreezeSetEvidenceOffsetV1,
		runtimeTrustedCoordinatorFreezeSetBytesV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
		e,
	)
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
	)
	emitter.sha256ToStackV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorExternalPlanEvidenceOffsetV1,
		runtimeTrustedCoordinatorExternalPlanBytesV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorScratchDigestStackOffsetV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
		e,
	)

	// The logical evidence payload is sealed, and its page tail must still be
	// exact zero. Revalidate both authority bindings before FROZEN publication.
	emitter.privilegedLEAV1(
		5,
		0,
		9,
		runtimeTrustedCoordinatorEvidencePageBytesV1,
	)
	emitter.requireZeroQwordsV1(
		runtimeTrustedX64R11V1,
		runtimeTrustedCoordinatorEvidenceLogicalBytesV1,
		(runtimeTrustedCoordinatorEvidencePageBytesV1-
			runtimeTrustedCoordinatorEvidenceLogicalBytesV1)/8,
	)
	emitter.requireAuthorityDigestV1(
		80,
		runtimeTrustedCoordinatorFreezeDigestStackOffsetV1,
	)
	emitter.requireAuthorityDigestV1(
		112,
		runtimeTrustedCoordinatorExternalDigestStackOffsetV1,
	)

	// Scrub all pointer and digest temporaries before restoring the caller stack.
	emitter.zeroQwordsV1(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEvidenceStackBytesV1/8,
	)
	x64.add64Imm32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedCoordinatorEvidenceStackBytesV1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) sha256ToStackV1(
	base int,
	offset int,
	bytes uint32,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(runtimeTrustedX64RDIV1, base, offset)
	x64.mov32Imm(runtimeTrustedX64RSIV1, bytes)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, stackOffset)
	e.call("coordinator_sha256")
	e.code = append(e.code, 0x85, 0xc0) // test eax,eax
	e.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) zeroQwordsV1(base, count int) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	x64.mov64(runtimeTrustedX64RDIV1, base)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, uint32(count))
	emitter.gate.code = append(emitter.gate.code, 0xf3, 0x48, 0xab) // rep stosq
	x64.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireZeroQwordsV1(
	base int,
	offset int,
	count int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.lea64(runtimeTrustedX64RDIV1, base, offset)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, uint32(count))
	e.code = append(e.code, 0xf3, 0x48, 0xaf) // repe scasq
	e.jne("fatal")
	x64.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireMemoryDwordEqualStackV1(
	memoryOffset int,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, memoryOffset)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, stackOffset)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireMemoryQwordEqualStackV1(
	memoryOffset int,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, memoryOffset)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RSPV1, stackOffset)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	e.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) copyZeroConfigurationMaskV1(
	configurationOffset uint64,
	destinationBase int,
	destinationOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(2, configurationOffset, 1, 8)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	x64.store64(destinationBase, destinationOffset, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) copyConfigurationProfileV1(
	profile uint32,
	destinationBase int,
	destinationOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(2, 432, 1, 4)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, profile, e)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	x64.store32(destinationBase, destinationOffset, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) copyConfigurationDigestV1(
	configurationOffset uint64,
	destinationBase int,
	destinationOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(2, configurationOffset, 1, 32)
	appendRuntimeTrustedRequireDigestNonzeroV1(x64, runtimeTrustedX64R11V1, 0, e)
	appendRuntimeTrustedCopy32V1(
		x64,
		destinationBase,
		destinationOffset,
		runtimeTrustedX64R11V1,
		0,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) publishAuthorityDigestV1(
	authorityOffset uint64,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(3, authorityOffset, 3, 32)
	for index := 0; index < 4; index++ {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, index*8)
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, e)
	}
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		stackOffset,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDigestV1(
	authorityOffset uint64,
	stackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(3, authorityOffset, 3, 32)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		stackOffset,
		e,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) replaceAuthorityDigestV1(
	authorityOffset uint64,
	expectedStackOffset int,
	desiredStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	emitter.privilegedLEAV1(3, authorityOffset, 3, 32)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		expectedStackOffset,
		e,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RSPV1,
		desiredStackOffset,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityQwordV1(
	offset uint64,
	want uint64,
) {
	emitter.privilegedLEAV1(3, offset, 3, 8)
	appendRuntimeTrustedRequireQwordV1(
		runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate},
		runtimeTrustedX64R11V1,
		0,
		want,
		&emitter.gate,
	)
	runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}.xor32(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDwordV1(
	offset uint64,
	want uint32,
) {
	emitter.privilegedLEAV1(3, offset, 3, 4)
	appendRuntimeTrustedRequireDwordV1(
		runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate},
		runtimeTrustedX64R11V1,
		0,
		want,
		&emitter.gate,
	)
	runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}.xor32(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDigestPointerV1(
	pointerStackOffset int,
	digestStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		0,
		runtimeTrustedX64RSPV1,
		digestStackOffset,
		e,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityQwordPointerV1(
	pointerStackOffset int,
	want uint64,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 0, want, e)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireAuthorityDwordPointerV1(
	pointerStackOffset int,
	want uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 0, want, e)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) replaceAuthorityDigestPointerV1(
	pointerStackOffset int,
	expectedStackOffset int,
	desiredStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		0,
		runtimeTrustedX64RSPV1,
		expectedStackOffset,
		e,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R10V1,
		0,
		runtimeTrustedX64RSPV1,
		desiredStackOffset,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) authorityQwordCASPointerStackV1(
	pointerStackOffset int,
	expectedStackOffset int,
	desiredStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R11V1, e)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		expectedStackOffset,
	)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		desiredStackOffset,
	)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		true,
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R10V1,
		0,
	)
	e.jne("fatal")
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityDwordPointerImm32V1(
	pointerStackOffset int,
	value uint32,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R10V1, 0, value)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityDwordPointerStackV1(
	pointerStackOffset int,
	valueStackOffset int,
) {
	e := &emitter.gate
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: e}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RSPV1,
		pointerStackOffset,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, e)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RSPV1,
		valueStackOffset,
	)
	x64.store32(runtimeTrustedX64R10V1, 0, runtimeTrustedX64RAXV1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) privilegedLEAV1(
	targetKind uint32,
	targetOffset uint64,
	accessClass uint32,
	accessBytes uint32,
) {
	instructionOffset := uint64(len(emitter.gate.code))
	emitter.gate.code = append(emitter.gate.code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	emitter.sites = append(emitter.sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(emitter.sites)), PatchKind: RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 3,
		PatchWidth: 4, TargetKind: targetKind, TargetOffset: targetOffset,
		InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: accessClass, AccessBytes: accessBytes,
	})
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) requireProfileFieldV1(
	offset uint64,
	want uint32,
) {
	emitter.privilegedLEAV1(1, offset, 1, 4)
	emitter.gate.code = append(emitter.gate.code, 0x41, 0x81, 0x3b)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, want)
	emitter.gate.jne("fatal")
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb) // xor r11,r11
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) authorityCASV1(expected, desired uint64) {
	if expected > uint64(^uint32(0)) || desired > uint64(^uint32(0)) {
		panic("runtime trusted coordinator lifecycle word exceeds imm32")
	}
	emitter.privilegedLEAV1(3, 0, 3, 8)
	emitter.gate.code = append(emitter.gate.code, 0xb8)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, uint32(expected))
	emitter.gate.code = append(emitter.gate.code, 0x41, 0xba)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, uint32(desired))
	emitter.gate.code = append(emitter.gate.code, 0xf0, 0x4d, 0x0f, 0xb1, 0x13)
	emitter.gate.jne("fatal")
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb) // xor r11,r11
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) authorityQwordCASV1(
	offset uint64,
	expected uint64,
	desired uint64,
) {
	emitter.privilegedLEAV1(3, offset, 3, 8)
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64RAXV1, expected)
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64R10V1, desired)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		true,
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R10V1,
		0,
	)
	emitter.gate.jne("fatal")
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeLastStatusV1() {
	emitter.privilegedLEAV1(3, 240, 3, 4)
	emitter.gate.code = append(emitter.gate.code, 0x45, 0x89, 0x23) // mov [r11],r12d
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) publishBootstrapIdentityV1(profile uint32) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	// The entry thread must be the process main thread in both v1 profiles.
	emitter.gate.code = append(emitter.gate.code, 0xb8, 39, 0, 0, 0) // SYS_getpid
	emitter.gate.code = append(emitter.gate.code, 0x0f, 0x05)
	emitter.gate.code = append(emitter.gate.code, 0x85, 0xc0) // test eax,eax
	emitter.gate.js("fatal")
	x64.mov32(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	emitter.gate.code = append(emitter.gate.code, 0xb8, 186, 0, 0, 0) // SYS_gettid
	emitter.gate.code = append(emitter.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	emitter.gate.jne("fatal")
	x64.mov32(runtimeTrustedX64R9V1, runtimeTrustedX64RAXV1)

	emitter.privilegedLEAV1(4, 0, 4, 192)
	emitter.requireZeroQwordsV1(runtimeTrustedX64R11V1, 0, 24)
	x64.mov64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 8, 3, 8)
	x64.store64(runtimeTrustedX64R11V1, 0, runtimeTrustedX64R8V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.storeAuthorityQwordImm32V1(16, 192)
	emitter.storeAuthorityDwordImm32V1(24, profile)
	emitter.privilegedLEAV1(3, 28, 3, 4)
	x64.store32(runtimeTrustedX64R11V1, 0, runtimeTrustedX64R9V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	kernelMainHandle := uint32(0)
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		kernelMainHandle = 1
	}
	emitter.storeAuthorityQwordImm32V1(32, kernelMainHandle)
	emitter.storeAuthorityQwordImm32V1(40, 1)

	if profile == RuntimeTrustedProfileStandaloneV1 {
		return
	}

	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R8V1, 4, 128)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 8, 1)
	x64.store32(runtimeTrustedX64R8V1, 16, runtimeTrustedX64R9V1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R8V1,
		20,
		RuntimeTrustedProfileKernelCombinedV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 24, 1)
	for index, destination := range []int{32, 40, 48} {
		x64.load64(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64R12V1,
			128+index*8,
		)
		x64.store64(runtimeTrustedX64R8V1, destination, runtimeTrustedX64RAXV1)
	}
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R8V1, 56, 1)

	// Bind the identity to the exact immutable profile image.
	emitter.privilegedLEAV1(1, 0, 2, 256)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 256)
	emitter.privilegedLEAV1(4, 0, 4, 192)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 64)
	emitter.gate.call("coordinator_sha256")
	emitter.gate.code = append(emitter.gate.code, 0x85, 0xc0)
	emitter.gate.jne("fatal")

	emitter.privilegedLEAV1(4, 0, 4, 192)
	appendRuntimeTrustedStoreDigestValueV1(
		x64,
		runtimeTrustedX64R11V1,
		96,
		runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 128)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 128)
	emitter.gate.call("coordinator_sha256")
	emitter.gate.code = append(emitter.gate.code, 0x85, 0xc0)
	emitter.gate.jne("fatal")
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) verifyBootstrapHandoffV1() {
	emitter.privilegedLEAV1(4, 0, 4, 192)
	emitter.requireZeroQwordsV1(runtimeTrustedX64R11V1, 0, 24)
	runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}.xor32(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R11V1,
	)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityQwordImm32V1(
	offset uint64,
	value uint32,
) {
	emitter.privilegedLEAV1(3, offset, 3, 8)
	emitter.gate.code = append(emitter.gate.code, 0x49, 0xc7, 0x03)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, value)
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) storeAuthorityDwordImm32V1(
	offset uint64,
	value uint32,
) {
	emitter.privilegedLEAV1(3, offset, 3, 4)
	emitter.gate.code = append(emitter.gate.code, 0x41, 0xc7, 0x03)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, value)
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func appendRuntimeTrustedNeg64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
) {
	x64.rex(true, 0, 0, register)
	x64.gate.code = append(x64.gate.code, 0xf7)
	x64.modRM(3, 3, register)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) freezeCallV1() {
	instructionOffset := uint64(len(emitter.gate.code))
	emitter.gate.code = append(emitter.gate.code, 0xe8, 0, 0, 0, 0)
	emitter.sites = append(emitter.sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(emitter.sites)), PatchKind: RuntimeTrustedPatchCallV1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 1,
		PatchWidth: 4, TargetKind: 7,
		InstructionBytes: 5, DisplacementOffset: 1,
		AccessClass: 11,
	})
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) wholeVMASealV1(
	targetKind uint32,
	extent uint32,
) {
	emitter.privilegedLEAV1(targetKind, 0, 10, extent)
	emitter.gate.code = append(emitter.gate.code, 0x4c, 0x89, 0xdf) // mov rdi,r11
	emitter.gate.code = append(emitter.gate.code, 0xbe)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, extent)
	emitter.gate.code = append(emitter.gate.code, 0xba, 1, 0, 0, 0)
	emitter.gate.code = append(emitter.gate.code, 0xb8, 10, 0, 0, 0)
	emitter.gate.code = append(emitter.gate.code, 0x0f, 0x05)
	emitter.gate.code = append(emitter.gate.code, 0x48, 0x85, 0xc0)
	emitter.gate.jne("fatal")
	emitter.gate.code = append(emitter.gate.code, 0x4d, 0x31, 0xdb)
}

func (emitter *runtimeTrustedCoordinatorEmitterV1) providerCallV1(operation uint32) uint32 {
	emitter.gate.code = append(emitter.gate.code, 0xbf)
	emitter.gate.code = binary.LittleEndian.AppendUint32(emitter.gate.code, operation)
	if operation == 2 {
		emitter.gate.code = append(emitter.gate.code, 0x31, 0xf6) // xor esi,esi
	}
	emitter.gate.code = append(emitter.gate.code, 0xe8)
	patchAt := uint32(len(emitter.gate.code))
	emitter.gate.code = append(emitter.gate.code, 0, 0, 0, 0)
	return patchAt
}
