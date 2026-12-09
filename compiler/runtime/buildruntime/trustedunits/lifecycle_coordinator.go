package trustedunits

import (
	"fmt"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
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
