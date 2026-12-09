package trustedunits

import (
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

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
