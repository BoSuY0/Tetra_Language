package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownInitialManifestValidationV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.privilegedLEAV1(4, 0, 5, runtimeTrustedManifestBytesV1)
	x64.mov64(runtimeTrustedX64RBXV1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 8, 3, 8)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireSamePointerV1(
		x64,
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBXV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)

	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64RBXV1, 0, 5, emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64RBXV1,
		4,
		runtimeTrustedManifestBytesV1,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 8, 1, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 16, 1, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 40, 1, emitter)
	for _, offset := range []int{80, 88, 96} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64RBXV1,
			offset,
			0,
			emitter,
		)
	}
	for _, offset := range []int{104, 108, 112} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64RBXV1,
			offset,
			0,
			emitter,
		)
	}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 116)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireDigestNonzeroV1(
		x64,
		runtimeTrustedX64RBXV1,
		120,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 152, 0, emitter)

	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64R13V1,
		runtimeTrustedPlanLogicalBytesV1,
		runtimeTrustedShutdownPlanDigestOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RBXV1,
		48,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownPlanDigestOffsetV1,
		emitter,
	)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootPlanDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownPlanDigestOffsetV1,
		emitter,
	)
	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64RBXV1,
		runtimeTrustedManifestBytesV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	emitter.privilegedLEAV1(
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 48, 3, runtimeTrustedManifestDigestV1)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestGenerationOffsetV1,
		1,
		emitter,
	)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownAdvanceEmptyStagesV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.label("shutdown_empty_stage_loop")
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.load32(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.je("shutdown_empty_stage_done")
	emitter.ja("fatal")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 8)
	emitter.ja("fatal")
	x64.mov32(runtimeTrustedX64RCXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RDXV1, 1)
	x64.rex(true, 0, 0, runtimeTrustedX64RDXV1)
	emitter.code = append(emitter.code, 0xd3)
	x64.modRM(3, 4, runtimeTrustedX64RDXV1) // shl rdx,cl
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 80)
	appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x64.store64(runtimeTrustedX64RBXV1, 80, runtimeTrustedX64RAXV1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(runtimeTrustedX64RBXV1, 108, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 88, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 0)
	emitter.call("shutdown_manifest_reseal_preroot")
	emitter.jmp("shutdown_empty_stage_loop")
	emitter.label("shutdown_empty_stage_done")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownPrepareTargetManifestV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.load32(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 96)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64RBXV1,
		104,
		0,
		emitter,
	)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("shutdown_target_retained")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 8)
	emitter.je("shutdown_target_root")
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 2)
	emitter.jmp("shutdown_target_kind_done")
	emitter.label("shutdown_target_retained")
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 1)
	emitter.jmp("shutdown_target_kind_done")
	emitter.label("shutdown_target_root")
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 3)
	emitter.label("shutdown_target_kind_done")
	emitter.call("shutdown_manifest_reseal_preroot")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownPostSuccessManifestV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R15V1)
	emitter.jne("shutdown_root_already_retry")
	x64.mov32Imm(runtimeTrustedX64RAXV1, 3)
	x64.mov32Imm(runtimeTrustedX64R10V1, 4)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		false,
		runtimeTrustedX64R8V1,
		runtimeTrustedX64R10V1,
		runtimeTrustedRootStateOffsetV1,
	)
	emitter.jne("fatal")
	emitter.jmp("shutdown_root_retry_ready")
	emitter.label("shutdown_root_already_retry")
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootStateOffsetV1,
		4,
		emitter,
	)
	emitter.label("shutdown_root_retry_ready")

	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 96)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(runtimeTrustedX64RBXV1, 96, runtimeTrustedX64RAXV1)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 88)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(runtimeTrustedX64RBXV1, 88, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 0)
	emitter.appendShutdownRecordBatchSuccessV1("shutdown_nonroot")

	x64.mov32(runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	emitter.je("fatal")
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64R10V1, 4, 7)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R10V1, runtimeTrustedX64R13V1)
	x64.add64Imm32(runtimeTrustedX64R10V1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 8)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64RBXV1, 108)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RCXV1)
	emitter.je("shutdown_stage_progress_ready")
	emitter.jb("fatal")
	x64.mov32(runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	x64.mov32(runtimeTrustedX64RCXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RDXV1, 1)
	x64.rex(true, 0, 0, runtimeTrustedX64RDXV1)
	emitter.code = append(emitter.code, 0xd3)
	x64.modRM(3, 4, runtimeTrustedX64RDXV1) // shl rdx,cl
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 80)
	appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x64.store64(runtimeTrustedX64RBXV1, 80, runtimeTrustedX64RAXV1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(runtimeTrustedX64RBXV1, 108, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 88, 0)
	emitter.label("shutdown_stage_progress_ready")
	emitter.call("shutdown_manifest_reseal_preroot")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownAuthenticateFixedTargetV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 0, 1, emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R10V1,
		4,
		runtimeTrustedPlanEntryBytesV1,
		emitter,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 44, 0, emitter)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 8)
	x64.load32(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	x64.add32Imm32(runtimeTrustedX64RCXV1, 1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 40)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		48,
		runtimeTrustedX64R13V1,
		32,
		emitter,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R13V1,
		32,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootConfigurationDigestOffsetV1,
		emitter,
	)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.jne("shutdown_authenticate_fixed")
	emitter.appendShutdownAuthenticateRetainedTargetV1()
	emitter.jmp("shutdown_authenticate_done")
	emitter.label("shutdown_authenticate_fixed")
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 12, 0, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 120, 0, emitter)

	type fixedSource struct {
		stage                     uint32
		pointerOffset             int
		length                    uint32
		rootLengthOffset          int
		generationOffset          int
		generationMayBeZero       bool
		identityOffset            int
		identityValue             uint32
		configurationDigestOffset int
	}
	sources := []fixedSource{
		{
			stage: 1, pointerOffset: runtimeTrustedMemrtAuthorityArenaOffsetV1,
			length:           runtimeTrustedMemrtAuthorityArenaBytesV1,
			rootLengthOffset: runtimeTrustedRootAuthorityArenaBytesOffsetV1,
			generationOffset: runtimeTrustedRootAuthorityGenerationOffsetV1,
			identityOffset:   -1, identityValue: 65_536,
			configurationDigestOffset: runtimeTrustedConfigurationAllocatorLayoutOffsetV1,
		},
		{
			stage: 2, pointerOffset: runtimeTrustedRootRemoteArenaOffsetV1,
			length: 17_825_792, rootLengthOffset: runtimeTrustedRootRemoteArenaBytesOffsetV1,
			generationOffset: runtimeTrustedRootGenerationOffsetV1,
			identityOffset:   -1, identityValue: 17_825_792,
			configurationDigestOffset: runtimeTrustedConfigurationRemoteLayoutOffsetV1,
		},
		{
			stage: 3, pointerOffset: runtimeTrustedRootWorkerArenaOffsetV1,
			length: 8_388_608, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootWorkerGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootWorkerCountOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 4, pointerOffset: runtimeTrustedRootDomainArenaOffsetV1,
			length: 8_392_704, rootLengthOffset: runtimeTrustedRootDomainArenaBytesOffsetV1,
			generationOffset: runtimeTrustedRootDomainGenerationOffsetV1,
			identityOffset:   -1, identityValue: 65_536,
			configurationDigestOffset: runtimeTrustedConfigurationDomainLayoutOffsetV1,
		},
		{
			stage: 5, pointerOffset: runtimeTrustedRootPageMapArenaOffsetV1,
			length: 536_870_912, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootPageMapNodeCountOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 6, pointerOffset: runtimeTrustedRootDirectMetadataOffsetV1,
			length: 4_194_304, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootDirectEpochOffsetV1,
			generationMayBeZero:       true,
			identityOffset:            runtimeTrustedRootDirectIssuedOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 7, pointerOffset: runtimeTrustedRootSpanBlockArenaOffsetV1,
			length: 536_870_912, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootSpanIssuedOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 8, pointerOffset: -1,
			length: runtimeTrustedMemrtRootBytesV1, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootLifecycleGenerationOffsetV1,
			configurationDigestOffset: runtimeTrustedConfigurationProcessLayoutOffsetV1,
		},
	}
	for _, source := range sources {
		x64.load32(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RBPV1,
			runtimeTrustedShutdownTargetStageOffsetV1,
		)
		x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, source.stage)
		emitter.je(fmt.Sprintf("shutdown_authenticate_stage_%d", source.stage))
	}
	emitter.jmp("fatal")

	for _, source := range sources {
		emitter.label(fmt.Sprintf("shutdown_authenticate_stage_%d", source.stage))
		if source.pointerOffset < 0 {
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RDIV1, runtimeTrustedX64R8V1)
			emitter.jne("fatal")
		} else {
			x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, source.pointerOffset)
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDIV1)
			emitter.jne("fatal")
		}
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RSIV1, source.length)
		emitter.jne("fatal")
		if source.rootLengthOffset >= 0 {
			x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, source.rootLengthOffset)
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RSIV1)
			emitter.jne("fatal")
		}
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 32)
		x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R8V1, source.generationOffset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
		emitter.jne("fatal")
		if !source.generationMayBeZero {
			appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
		}
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 112)
		if source.identityOffset >= 0 {
			x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R8V1, source.identityOffset)
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
			emitter.jne("fatal")
		} else {
			appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, source.identityValue)
			emitter.jne("fatal")
		}
		if source.configurationDigestOffset >= 0 {
			emitter.privilegedLEAV1(
				2,
				0,
				2,
				512,
			)
			appendRuntimeTrustedRequireDigestEqualV1(
				x64,
				runtimeTrustedX64R10V1,
				80,
				runtimeTrustedX64R11V1,
				source.configurationDigestOffset,
				emitter,
			)
			x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		} else {
			appendRuntimeTrustedRequireDigestEqualV1(
				x64,
				runtimeTrustedX64R10V1,
				80,
				runtimeTrustedX64R13V1,
				32,
				emitter,
			)
		}
		emitter.jmp("shutdown_authenticate_done")
	}
	emitter.label("shutdown_authenticate_done")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownRecordBatchSuccessV1(
	labelPrefix string,
) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownBatchSuccessOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.jne(labelPrefix + "_batch_active")
	x64.load32(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownProductiveBatchOffsetV1,
	)
	x64.add32Imm32(runtimeTrustedX64RCXV1, 1)
	x64.groupImm32(false, 7, runtimeTrustedX64RCXV1, 17)
	emitter.ja("fatal")
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownProductiveBatchOffsetV1,
		runtimeTrustedX64RCXV1,
	)
	emitter.label(labelPrefix + "_batch_active")
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 256)
	emitter.jb(labelPrefix + "_batch_partial")
	emitter.ja("fatal")
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	emitter.label(labelPrefix + "_batch_partial")
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownBatchSuccessOffsetV1,
		runtimeTrustedX64RAXV1,
	)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownFailureSubroutineV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.label("shutdown_record_unmap_failure")
	x64.sub64Imm32(runtimeTrustedX64RSPV1, 8)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.js("shutdown_unmap_negative_errno")
	emitter.jmp("fatal")
	emitter.label("shutdown_unmap_negative_errno")
	emitter.code = append(emitter.code, 0xf7, 0xd8) // neg eax
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 4_095)
	emitter.ja("fatal")
	x64.store32(runtimeTrustedX64RBXV1, 104, runtimeTrustedX64RAXV1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 112)
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 1)
	emitter.jb("fatal")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 3)
	emitter.ja("fatal")
	emitter.call("shutdown_manifest_reseal_preroot")

	emitter.privilegedLEAV1(3, 200, 3, 4)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 204, 3, 4)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		64,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 216, 3, 4)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 0)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 220, 3, 4)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		64,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
	)
	x64.add32(runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jb("fatal")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 64)
	emitter.ja("fatal")
	emitter.je("fatal")
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
	)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.privilegedLEAV1(3, 200, 3, 4)
	x64.store32(runtimeTrustedX64R11V1, 0, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	emitter.call("shutdown_manifest_reseal_preroot")
	x64.add64Imm32(runtimeTrustedX64RSPV1, 8)
	emitter.code = append(emitter.code, 0xc3)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownPrerootResealSubroutineV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.label("shutdown_manifest_reseal_preroot")
	x64.sub64Imm32(runtimeTrustedX64RSPV1, 8)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 16)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.store64(runtimeTrustedX64RBXV1, 16, runtimeTrustedX64RAXV1)
	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64RBXV1,
		runtimeTrustedManifestBytesV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	emitter.privilegedLEAV1(
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 80)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestStageBitmapOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 88)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestCursorOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 96)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestUnmapCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 104)
	x64.store32(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestLastErrnoOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 16)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestGenerationOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.privilegedLEAV1(3, 48, 3, runtimeTrustedManifestDigestV1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.add64Imm32(runtimeTrustedX64RSPV1, 8)
	emitter.code = append(emitter.code, 0xc3)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownDeadlineCheckV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.mov32Imm(runtimeTrustedX64RAXV1, 228) // SYS_clock_gettime
	x64.mov32Imm(runtimeTrustedX64RDIV1, 1)   // CLOCK_MONOTONIC
	x64.lea64(
		runtimeTrustedX64RSIV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
	)
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.js("fatal")
	x64.load64(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1+8,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RCXV1, 999_999_999)
	emitter.ja("fatal")
	x64.mov32Imm(runtimeTrustedX64R10V1, 1_000_000_000)
	x64.rex(true, 0, 0, runtimeTrustedX64R10V1)
	emitter.code = append(emitter.code, 0xf7)
	x64.modRM(3, 4, runtimeTrustedX64R10V1) // mul r10 -> rdx:rax
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jb("fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
		runtimeTrustedX64RAXV1,
	)

	emitter.privilegedLEAV1(3, 208, 3, 8)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownDeadlineOffsetV1,
		runtimeTrustedX64RDXV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 224, 3, 8)
	x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RCXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 232, 3, 8)
	x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 0)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jb("fatal")
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownDeadlineOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.ja("fatal")
	emitter.je("fatal")
	x64.store64(runtimeTrustedX64R11V1, 0, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownTerminalManifestV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 16)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.store64(runtimeTrustedX64RBXV1, 16, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 80, 0x1ff)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 88, 0)
	x64.store64(runtimeTrustedX64RBXV1, 96, runtimeTrustedX64R14V1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 108, 8)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 0)
	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64RBXV1,
		runtimeTrustedManifestBytesV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	appendRuntimeTrustedRequireDigestNonzeroV1(
		x64,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	emitter.privilegedLEAV1(
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 48, 3, runtimeTrustedManifestDigestV1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownHashToLocalV1(
	base int,
	bytes uint32,
	localOffset int,
) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.mov64(runtimeTrustedX64RDIV1, base)
	x64.mov32Imm(runtimeTrustedX64RSIV1, bytes)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBPV1, localOffset)
	emitter.call("shutdown_sha256")
	emitter.code = append(emitter.code, 0x85, 0xc0) // test eax,eax
	emitter.jne("fatal")
}

func (emitter *runtimeTrustedGateEmitterV1) rootSlotAddressV1() {
	emitter.code = append(emitter.code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	emitter.rootSlotPatchAt = append(emitter.rootSlotPatchAt, uint32(len(emitter.code)-4))
}

func (emitter *runtimeTrustedGateEmitterV1) ensureRootMappingV1() {
	emitter.code = append(emitter.code, 0x57) // push rdi: preserve init out_binding16
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x49, 0x83, 0x3b, 0) // cmp qword [r11],0
	emitter.jne("fatal")
	emitter.code = append(emitter.code, 0x31, 0xff) // xor edi,edi
	emitter.code = append(emitter.code, 0xbe)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, runtimeTrustedMemrtRootBytesV1)
	emitter.code = append(emitter.code, 0xba, 3, 0, 0, 0)          // PROT_READ|PROT_WRITE
	emitter.code = append(emitter.code, 0x41, 0xba, 0x22, 0, 0, 0) // MAP_PRIVATE|ANONYMOUS
	emitter.code = append(emitter.code, 0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	emitter.code = append(emitter.code, 0x45, 0x31, 0xc9) // xor r9d,r9d
	emitter.code = append(emitter.code, 0xb8, 9, 0, 0, 0, 0x0f, 0x05)
	emitter.code = append(emitter.code, 0x48, 0x85, 0xc0) // test rax,rax
	emitter.js("root_map_failure")
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x49, 0x89, 0x03) // mov [r11],rax
	emitter.code = append(emitter.code, 0x4d, 0x31, 0xdb)
	emitter.code = append(emitter.code, 0x5f) // pop rdi
	emitter.jmp("root_map_ready")
	emitter.label("root_map_failure")
	emitter.code = append(emitter.code, 0x5f)                   // pop rdi
	emitter.code = append(emitter.code, 0xf7, 0xd8)             // neg eax
	emitter.code = append(emitter.code, 0x89, 0xc1)             // mov ecx,eax
	emitter.code = append(emitter.code, 0x48, 0xc1, 0xe1, 0x20) // shl rcx,32
	emitter.code = append(emitter.code, 0x48, 0x81, 0xc9)
	emitter.code = binary.LittleEndian.AppendUint32(
		emitter.code,
		uint32(runtimeabi.MemoryRuntimeV2StatusOSError),
	)
	emitter.code = append(emitter.code, 0x49, 0x89, 0xca) // mov r10,rcx
	emitter.code = append(emitter.code, 0x45, 0x31, 0xc9) // xor r9d,r9d
	emitter.jmp("init_failure_saved")
	emitter.label("root_map_ready")
}

func (emitter *runtimeTrustedGateEmitterV1) cleanupRootMappingV1() {
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x4d, 0x8b, 0x03) // mov r8,[r11]
	emitter.code = append(emitter.code, 0x4d, 0x85, 0xc0)
	emitter.je("fatal")
	emitter.code = append(emitter.code, 0x4c, 0x89, 0xc7) // mov rdi,r8
	emitter.code = append(emitter.code, 0xbe)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, runtimeTrustedMemrtRootBytesV1)
	emitter.code = append(emitter.code, 0xb8, 11, 0, 0, 0, 0x0f, 0x05)
	emitter.code = append(emitter.code, 0x48, 0x85, 0xc0)
	emitter.jne("fatal")
	emitter.clearRootSlotV1()
}

func (emitter *runtimeTrustedGateEmitterV1) clearRootSlotV1() {
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x49, 0xc7, 0x03, 0, 0, 0, 0)
	emitter.code = append(emitter.code, 0x4d, 0x31, 0xdb)
}

func appendRuntimeTrustedAdd64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	destination int,
	source int,
) {
	x64.rex(true, source, 0, destination)
	x64.gate.code = append(x64.gate.code, 0x01)
	x64.modRM(3, source, destination)
}

func (emitter *runtimeTrustedGateEmitterV1) saveProviderResultV1() {
	emitter.code = append(emitter.code, 0x49, 0x89, 0xc2) // mov r10,rax
	emitter.code = append(emitter.code, 0x49, 0x89, 0xd1) // mov r9,rdx
}

func (emitter *runtimeTrustedGateEmitterV1) restoreProviderResultAndReturnV1() {
	emitter.code = append(emitter.code, 0x4c, 0x89, 0xd0) // mov rax,r10
	emitter.code = append(emitter.code, 0x4c, 0x89, 0xca) // mov rdx,r9
	emitter.restoreAuthorityAndReturnV1()
}

func (emitter *runtimeTrustedGateEmitterV1) restoreAuthorityAndReturnV1() {
	emitter.code = append(emitter.code, 0x41, 0x5c, 0xc3) // pop r12; ret
}

func (emitter *runtimeTrustedGateEmitterV1) appendStatusReturnV1(
	contract runtimeabi.MemoryRuntimeV2SymbolContract,
	status runtimeabi.MemoryRuntimeV2StatusCode,
	zeroOutput bool,
) {
	if zeroOutput {
		switch contract.Name {
		case runtimeabi.MemoryRuntimeInitV2Symbol:
			emitter.zeroRDIQwordsV1(2)
		case runtimeabi.MemoryRuntimeAllocateV2Symbol:
			emitter.zeroRDIQwordsV1(5)
		case runtimeabi.MemoryRuntimeDomainOpenV2Symbol:
			emitter.code = append(emitter.code, 0x4c, 0x8b, 0x54, 0x24, 0x10) // mov r10,[rsp+16]
			emitter.code = append(emitter.code, 0x4d, 0x85, 0xd2)             // test r10,r10
			emitter.code = append(emitter.code, 0x74, 0x0f)
			emitter.code = append(emitter.code, 0x49, 0xc7, 0x02, 0, 0, 0, 0)
			emitter.code = append(emitter.code, 0x49, 0xc7, 0x42, 0x08, 0, 0, 0, 0)
		}
	}
	if contract.ReturnSlots == 2 {
		emitter.code = append(emitter.code, 0x31, 0xd2) // xor edx,edx
	}
	emitter.code = append(emitter.code, 0xb8)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, uint32(status))
	emitter.code = append(emitter.code, 0xc3)
}

func (emitter *runtimeTrustedGateEmitterV1) zeroRDIQwordsV1(count int) {
	emitter.code = append(emitter.code, 0x48, 0x85, 0xff) // test rdi,rdi
	storeBytes := count * 8
	if count > 0 {
		storeBytes--
	}
	emitter.code = append(emitter.code, 0x74, byte(storeBytes))
	for index := 0; index < count; index++ {
		offset := byte(index * 8)
		if offset == 0 {
			emitter.code = append(emitter.code, 0x48, 0xc7, 0x07, 0, 0, 0, 0)
		} else {
			emitter.code = append(emitter.code, 0x48, 0xc7, 0x47, offset, 0, 0, 0, 0)
		}
	}
}

func (emitter *runtimeTrustedGateEmitterV1) patch() error {
	for _, patch := range emitter.patches {
		target, ok := emitter.labels[patch.label]
		if !ok || patch.at < 0 || patch.at+4 > len(emitter.code) {
			return fmt.Errorf("runtime trusted gate label %q is absent", patch.label)
		}
		delta := int64(target) - int64(patch.at+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			return fmt.Errorf("runtime trusted gate branch exceeds rel32")
		}
		binary.LittleEndian.PutUint32(emitter.code[patch.at:patch.at+4], uint32(int32(delta)))
	}
	return nil
}

func runtimeTrustedMemrtDataTargetNameV1(offset uint32) string {
	return fmt.Sprintf("__rtm_memrt_data_%08x", offset)
}

func runtimeTrustedMemrtRDataTargetNameV1(offset uint32) string {
	return fmt.Sprintf("__rtm_memrt_rdata_%08x", offset)
}

// runtimeTrustedMemrtInternalCallV1 is a call the producer resolves itself.
// Both offsets are already final unit Code offsets.
type runtimeTrustedMemrtInternalCallV1 struct {
	at     uint32
	target uint32
}

// Lifecycle region offsets inside the linker-synthesized NOBITS region, as
// docs/architecture/execution_kernel_memrt_binding_v1.md fixes them. The full
// Memory provider addends carry exactly these four values.
// runtimeTrustedMemrtIsRecordLoadV1 reports whether an RData reference names a
// link-time lifecycle record through the privileged `lea r11` template. Every
// other read-only reference is provider-private table data.
func runtimeTrustedMemrtIsRecordLoadV1(code []byte, at uint32, addend uint32) bool {
	if addend != runtimeTrustedMemrtRecordProfileV1 &&
		addend != runtimeTrustedMemrtRecordConfigurationV1 {
		return false
	}
	return at >= 3 && bytes.Equal(code[at-3:at], []byte{0x4c, 0x8d, 0x1d})
}

const (
	runtimeTrustedMemrtRecordProfileV1       uint32 = 0
	runtimeTrustedMemrtRecordConfigurationV1 uint32 = 256

	runtimeTrustedMemrtRegionAuthorityV1 uint32 = 0
	runtimeTrustedMemrtRegionMutableV1   uint32 = 256
	runtimeTrustedMemrtRegionEvidenceV1  uint32 = 4096
	runtimeTrustedMemrtRegionPlanV1      uint32 = 8192
)

// runtimeTrustedMemrtLifecycleSiteV1 converts one NOBITS displacement into the
// privileged site that replaces it. The instruction must be the exact `lea r11`
// template, which is the only shape a declared site may carry, and the region
// the addend names fixes the privileged target and the access the provider is
// permitted to make through it.
// runtimeTrustedMemrtRecordSiteV1 declares one privileged read of a link-time
// lifecycle record. The provider hashes each record whole, so the only shape it
// declares is the record base with its exact extent.
func runtimeTrustedMemrtRecordSiteV1(
	code []byte,
	at uint32,
	record uint32,
) (RuntimeTrustedSiteV1, error) {
	site, err := runtimeTrustedMemrtPrivilegedSiteV1(code, at)
	if err != nil {
		return RuntimeTrustedSiteV1{}, err
	}
	switch record {
	case runtimeTrustedMemrtRecordProfileV1:
		site.TargetKind = runtimeTrustedTargetLifecycleProfileV1
		site.AccessBytes = 256
	case runtimeTrustedMemrtRecordConfigurationV1:
		site.TargetKind = runtimeTrustedTargetTeardownConfigurationV1
		site.AccessBytes = 512
	default:
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt record %d is not privileged",
			record,
		)
	}
	site.AccessClass = runtimeTrustedAccessImmutableHashReadV1
	return site, nil
}

// runtimeTrustedMemrtPrivilegedSiteV1 recognises the `lea r11` template every
// privileged site patch is written over.
func runtimeTrustedMemrtPrivilegedSiteV1(
	code []byte,
	at uint32,
) (RuntimeTrustedSiteV1, error) {
	if at < 3 {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt privileged load at %d has no instruction prefix",
			at,
		)
	}
	instruction := at - 3
	if !bytes.Equal(code[instruction:instruction+3], []byte{0x4c, 0x8d, 0x1d}) {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt privileged load at %d is not lea r11",
			instruction,
		)
	}
	return RuntimeTrustedSiteV1{
		PatchKind:         RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: uint64(instruction),
		PatchOffset:       uint64(at),
		PatchWidth:        4, TargetOffset: 0,
		InstructionBytes: 7, DisplacementOffset: 3,
	}, nil
}

// runtimeTrustedMemrtPlanSealTemplateV1 is the only instruction sequence a
// class-10 site may carry: the privileged register hands the plan base to an
// inline mprotect of the exact page extent with PROT_READ. No memory of the
// region is touched, so the seal reads nothing and writes nothing.
func runtimeTrustedMemrtPlanSealTemplateV1() []byte {
	template := []byte{0x4c, 0x89, 0xdf, 0xbe} // mov rdi,r11; mov esi,imm32
	template = binary.LittleEndian.AppendUint32(template, runtimeTrustedPlanPageExtentV1)
	template = append(template, 0xba, 1, 0, 0, 0)  // mov edx,PROT_READ
	template = append(template, 0xb8, 10, 0, 0, 0) // mov eax,SYS_mprotect
	return append(template, 0x0f, 0x05)            // syscall
}

// runtimeTrustedMemrtIsPlanSealV1 reports whether the plan-region load at the
// given displacement opens the whole-VMA seal instead of ordinary plan
// construction. Both start from the same region base, so the shape that follows
// is what separates them.
func runtimeTrustedMemrtIsPlanSealV1(code []byte, at uint32) bool {
	template := runtimeTrustedMemrtPlanSealTemplateV1()
	start := int(at) + 4
	if start+len(template) > len(code) {
		return false
	}
	return bytes.Equal(code[start:start+len(template)], template)
}

func runtimeTrustedMemrtLifecycleSiteV1(
	code []byte,
	at uint32,
	region uint32,
) (RuntimeTrustedSiteV1, error) {
	if at < 3 {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt lifecycle load at %d has no instruction prefix",
			at,
		)
	}
	instruction := at - 3
	if !bytes.Equal(code[instruction:instruction+3], []byte{0x4c, 0x8d, 0x1d}) {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt lifecycle load at %d is not lea r11",
			instruction,
		)
	}
	var targetKind, accessClass, accessBytes uint32
	switch region {
	case runtimeTrustedMemrtRegionAuthorityV1:
		targetKind = runtimeTrustedTargetLifecycleAuthorityV1
		accessClass = runtimeTrustedAccessAuthorityRecordBaseV1
		accessBytes = 256
	case runtimeTrustedMemrtRegionMutableV1:
		targetKind = runtimeTrustedTargetLifecycleMutableV1
		accessClass = runtimeTrustedAccessMutableBootstrapRWV1
		accessBytes = 192
	case runtimeTrustedMemrtRegionEvidenceV1:
		targetKind = runtimeTrustedTargetLifecycleEvidenceV1
		accessClass = runtimeTrustedAccessEvidenceRecordRWV1
		accessBytes = 128
	case runtimeTrustedMemrtRegionPlanV1:
		targetKind = runtimeTrustedTargetTeardownPlanV1
		accessClass = runtimeTrustedAccessPlanBuildRWV1
		accessBytes = runtimeTrustedPlanLogicalBytesV1
		if runtimeTrustedMemrtIsPlanSealV1(code, at) {
			accessClass = runtimeTrustedAccessWholeVMAMprotectReadV1
			accessBytes = runtimeTrustedPlanPageExtentV1
		}
	default:
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt lifecycle region %d is not privileged",
			region,
		)
	}
	return RuntimeTrustedSiteV1{
		PatchKind:         RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: uint64(instruction),
		PatchOffset:       uint64(at),
		PatchWidth:        4, TargetKind: targetKind, TargetOffset: 0,
		InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: accessClass, AccessBytes: accessBytes,
	}, nil
}

func runtimeTrustedProviderEntryDigestsV1() ([32]byte, [32]byte) {
	return sha256.Sum256([]byte("tetra.runtime-trusted.memrt-provider-entry.contract.v1\n")),
		sha256.Sum256([]byte("tetra.runtime-trusted.memrt-provider-entry.call-abi.v1\n"))
}

func runtimeTrustedMemrtSymbolCallABIDigestV1(symbol tobj.Symbol) [32]byte {
	return sha256.Sum256([]byte(fmt.Sprintf(
		"schema=tetra.runtime-trusted.memrt-sysv-call-abi.v1\n"+
			"target=linux-x64\n"+
			"name=%s\n"+
			"param_slots=%d\n"+
			"return_slots=%d\n"+
			"calling_convention=sysv-amd64\n",
		symbol.Name,
		symbol.ParamSlots,
		symbol.ReturnSlots,
	)))
}

func runtimeTrustedCoordinatorEntryDigestsV1() ([32]byte, [32]byte) {
	return sha256.Sum256([]byte("tetra.runtime-trusted.lifecycle-coordinator-entry.contract.v1\n")),
		sha256.Sum256([]byte("tetra.runtime-trusted.lifecycle-coordinator-entry.call-abi.v1\n"))
}

func sortRuntimeTrustedClosedTargetsV1(rows []RuntimeTrustedClosedTargetV1) {
	sort.Slice(rows, func(left, right int) bool {
		if rows[left].Namespace != rows[right].Namespace {
			return rows[left].Namespace < rows[right].Namespace
		}
		if compared := bytes.Compare([]byte(rows[left].Name), []byte(rows[right].Name)); compared != 0 {
			return compared < 0
		}
		if rows[left].UseMask != rows[right].UseMask {
			return rows[left].UseMask < rows[right].UseMask
		}
		return rows[left].RelocKindMask < rows[right].RelocKindMask
	})
}
