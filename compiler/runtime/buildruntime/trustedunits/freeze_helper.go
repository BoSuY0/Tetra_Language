package trustedunits

import (
	"encoding/binary"
	"fmt"
)

const (
	runtimeTrustedPlanLogicalBytesV1 = 525_376
	runtimeTrustedPlanPageExtentV1   = 528_384
	runtimeTrustedPlanHeaderBytesV1  = 64
	runtimeTrustedPlanEntryBytesV1   = 128
	runtimeTrustedFreezeStackBytesV1 = 248
	runtimeTrustedManifestBytesV1    = 160
	runtimeTrustedManifestDigestV1   = 32
)

const (
	runtimeTrustedFreezeConfigurationDigestOffsetV1 = 0
	runtimeTrustedFreezePlanDigestOffsetV1          = 32
	runtimeTrustedFreezeSealedDigestOffsetV1        = 64
	runtimeTrustedFreezeEntryCountOffsetV1          = 96
	runtimeTrustedFreezeSerializedBytesOffsetV1     = 100
	runtimeTrustedFreezeAuthorityPointerOffsetV1    = 104
	runtimeTrustedFreezeProfileDigestOffsetV1       = 112
	runtimeTrustedFreezeManifestDigestOffsetV1      = 144
	runtimeTrustedFreezeClockOffsetV1               = 176
	runtimeTrustedFreezeDeadlineOffsetV1            = 184
	runtimeTrustedFreezeRetainedCountOffsetV1       = 192
	runtimeTrustedFreezeRetainedBytesOffsetV1       = 200
	runtimeTrustedFreezeFreeCountOffsetV1           = 208
	runtimeTrustedFreezeRetiredCountOffsetV1        = 216
	runtimeTrustedFreezeOwnerOrdinalOffsetV1        = 224
	runtimeTrustedFreezeVirginCursorOffsetV1        = 232
	runtimeTrustedFreezeIslandHeaderOffsetV1        = 240
)

const (
	runtimeTrustedRootStateOffsetV1                   = 8
	runtimeTrustedRootGenerationOffsetV1              = 120
	runtimeTrustedRootWorkerCountOffsetV1             = 128
	runtimeTrustedRootLiveCountOffsetV1               = 136
	runtimeTrustedRootLiveLogicalBytesOffsetV1        = 144
	runtimeTrustedRootRemoteCountOffsetV1             = 152
	runtimeTrustedRootRemoteLogicalBytesOffsetV1      = 160
	runtimeTrustedRootNonprocessCountOffsetV1         = 168
	runtimeTrustedRootWorkerGenerationOffsetV1        = 192
	runtimeTrustedRootWorkerArenaOffsetV1             = 200
	runtimeTrustedRootDomainGenerationOffsetV1        = 208
	runtimeTrustedRootDomainArenaOffsetV1             = 216
	runtimeTrustedRootDirectIssuedOffsetV1            = 224
	runtimeTrustedRootDirectEpochOffsetV1             = 232
	runtimeTrustedRootDirectMetadataOffsetV1          = 240
	runtimeTrustedRootPageMapArenaOffsetV1            = 248
	runtimeTrustedRootPageMapNodeCountOffsetV1        = 256
	runtimeTrustedRootSpanBlockArenaOffsetV1          = 264
	runtimeTrustedRootSpanIssuedOffsetV1              = 272
	runtimeTrustedRootRemoteArenaOffsetV1             = 280
	runtimeTrustedRootRemoteArenaBytesOffsetV1        = 288
	runtimeTrustedRootRemoteRouteDigestOffsetV1       = 296
	runtimeTrustedRootCachedVirtualBytesOffsetV1      = 328
	runtimeTrustedRootCachedMappingCountOffsetV1      = 336
	runtimeTrustedRootManifestDigestOffsetV1          = 424
	runtimeTrustedRootAuthorityArenaBytesOffsetV1     = 11_744
	runtimeTrustedRootAuthorityCountOffsetV1          = 11_752
	runtimeTrustedRootAuthorityGenerationOffsetV1     = 11_760
	runtimeTrustedRootManifestStageBitmapOffsetV1     = 11_768
	runtimeTrustedRootManifestCursorOffsetV1          = 11_776
	runtimeTrustedRootManifestUnmapCountOffsetV1      = 11_784
	runtimeTrustedRootManifestLastErrnoOffsetV1       = 11_792
	runtimeTrustedRootConfigurationDigestOffsetV1     = 11_800
	runtimeTrustedRootAllocatorLayoutDigestOffsetV1   = 11_832
	runtimeTrustedRootProcessLayoutDigestOffsetV1     = 11_864
	runtimeTrustedRootPlanDigestOffsetV1              = 11_896
	runtimeTrustedRootPlanPointerOffsetV1             = 11_928
	runtimeTrustedRootPlanBytesOffsetV1               = 11_936
	runtimeTrustedRootPlanEntryCountOffsetV1          = 11_944
	runtimeTrustedRootPlanSerializedBytesOffsetV1     = 11_948
	runtimeTrustedRootLifecycleGenerationOffsetV1     = 11_952
	runtimeTrustedRootManifestGenerationOffsetV1      = 11_960
	runtimeTrustedRootDomainArenaBytesOffsetV1        = 12_008
	runtimeTrustedRootLifecycleAuthorityOffsetV1      = 12_016
	runtimeTrustedRootLifecycleAuthorityBytesOffsetV1 = 12_024
	runtimeTrustedRootLifecycleMutableBytesOffsetV1   = 12_028
	runtimeTrustedRootBootstrapDigestOffsetV1         = 12_120
	runtimeTrustedRootProfileDigestOffsetV1           = 12_152
	runtimeTrustedRootExpectedBoundMaskOffsetV1       = 12_184
	runtimeTrustedRootExpectedPresentMaskOffsetV1     = 12_192
	runtimeTrustedRootCoordinatorMainTIDOffsetV1      = 12_200
	runtimeTrustedRootKernelMainHandleOffsetV1        = 12_208
	runtimeTrustedRootTypedDirectoryControlOffsetV1   = 12_296
	runtimeTrustedRootTypedDirectoryBoundMaskOffsetV1 = 12_312
	runtimeTrustedRootIslandEntryOffsetV1             = 12_608
	runtimeTrustedRootIslandReservedVirtualOffsetV1   = 13_056
	runtimeTrustedRootIslandReservedMappingOffsetV1   = 13_064
	runtimeTrustedRootIslandRetainedVirtualOffsetV1   = 13_072
	runtimeTrustedRootIslandRetainedMappingOffsetV1   = 13_080
	runtimeTrustedRootIslandVirtualCapOffsetV1        = 13_088
	runtimeTrustedRootIslandMappingCapOffsetV1        = 13_096
	runtimeTrustedRootIslandRetentionSequenceOffsetV1 = 13_104
	runtimeTrustedRootIslandProviderDigestOffsetV1    = 13_112
	runtimeTrustedRootIslandLayoutDigestOffsetV1      = 13_144
)

const (
	runtimeTrustedConfigurationProcessLayoutOffsetV1   = 112
	runtimeTrustedConfigurationDomainLayoutOffsetV1    = 144
	runtimeTrustedConfigurationAllocatorLayoutOffsetV1 = 176
	runtimeTrustedConfigurationRemoteLayoutOffsetV1    = 240
	runtimeTrustedConfigurationIslandLayoutOffsetV1    = 272
	runtimeTrustedConfigurationIslandProviderOffsetV1  = 304
	runtimeTrustedConfigurationPresentMaskOffsetV1     = 480
	runtimeTrustedConfigurationBoundMaskOffsetV1       = 488
)

type runtimeTrustedFixedPlanEntryV1 struct {
	stage              uint32
	length             uint32
	sourceKind         uint32
	sourceDigestBase   int
	sourceDigestOffset int
}

func buildRuntimeTrustedFreezeHelperV1(
	profile uint32,
) ([]byte, []RuntimeTrustedSiteV1, []uint32, error) {
	if profile != RuntimeTrustedProfileStandaloneV1 &&
		profile != RuntimeTrustedProfileKernelCombinedV1 {
		return nil, nil, nil, fmt.Errorf(
			"runtime trusted freeze helper has unknown profile %d",
			profile,
		)
	}
	emitter := runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: &emitter}
	sites := make([]RuntimeTrustedSiteV1, 0, 8)
	rootSlotPatchAt := make([]uint32, 0, 1)

	for _, register := range []int{
		runtimeTrustedX64RBPV1,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64R12V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedX64R14V1,
		runtimeTrustedX64R15V1,
	} {
		x64.push(register)
	}
	x64.sub64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedFreezeStackBytesV1)
	x64.mov64(runtimeTrustedX64RBPV1, runtimeTrustedX64RSPV1)

	// Load the provider-private root pointer through its closed Data relocation.
	emitter.code = append(emitter.code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	rootSlotPatchAt = append(rootSlotPatchAt, uint32(len(emitter.code)-4))
	emitter.code = append(emitter.code, 0x4d, 0x8b, 0x23) // mov r12,[r11]
	emitter.code = append(emitter.code, 0x4d, 0x31, 0xdb) // xor r11,r11
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R12V1, &emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R12V1, &emitter)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R12V1, 0, 2, &emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R12V1,
		4,
		runtimeTrustedMemrtRootBytesV1,
		&emitter,
	)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootStateOffsetV1,
		2,
		&emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootGenerationOffsetV1,
		1,
		&emitter,
	)
	for _, offset := range []int{
		runtimeTrustedRootWorkerCountOffsetV1,
		runtimeTrustedRootLiveCountOffsetV1,
		runtimeTrustedRootLiveLogicalBytesOffsetV1,
		runtimeTrustedRootRemoteCountOffsetV1,
		runtimeTrustedRootRemoteLogicalBytesOffsetV1,
		runtimeTrustedRootNonprocessCountOffsetV1,
		runtimeTrustedRootCachedVirtualBytesOffsetV1,
		runtimeTrustedRootCachedMappingCountOffsetV1,
	} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R12V1,
			offset,
			0,
			&emitter,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootAuthorityArenaBytesOffsetV1,
		runtimeTrustedMemrtAuthorityArenaBytesV1,
		&emitter,
	)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootAuthorityCountOffsetV1,
		65_536,
		&emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDomainArenaBytesOffsetV1,
		8_392_704,
		&emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootRemoteArenaBytesOffsetV1,
		17_825_792,
		&emitter,
	)

	appendRuntimeTrustedOpenLEASiteV1(&emitter.code, &sites, 1, 0, 2, 256)
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R10V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 256)
	x64.lea64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeProfileDigestOffsetV1,
	)
	emitter.call("sha256")

	appendRuntimeTrustedOpenLEASiteV1(&emitter.code, &sites, 2, 0, 2, 512)
	x64.mov64(runtimeTrustedX64R14V1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedValidateConfigurationV1(x64, profile, &emitter)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R14V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 512)
	x64.lea64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeConfigurationDigestOffsetV1,
	)
	emitter.call("sha256")

	// Freeze the Memory root and typed-owner directory before publishing the
	// lifecycle FREEZING state. Both controls have generation one and no pins.
	x64.mov32Imm(runtimeTrustedX64RAXV1, 2)
	x64.mov32Imm(runtimeTrustedX64R10V1, 3)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		false,
		runtimeTrustedX64R12V1,
		runtimeTrustedX64R10V1,
		runtimeTrustedRootStateOffsetV1,
	)
	emitter.jne("fatal")
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64RAXV1, 1<<32|1)
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64R10V1, 1<<32|2)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		true,
		runtimeTrustedX64R12V1,
		runtimeTrustedX64R10V1,
		runtimeTrustedRootTypedDirectoryControlOffsetV1,
	)
	emitter.jne("fatal")
	appendRuntimeTrustedInitializeDeadlineV1(x64, &emitter, &sites)

	appendRuntimeTrustedOpenLEASiteV1(&emitter.code, &sites, 3, 0, 3, 8)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeAuthorityPointerOffsetV1,
		runtimeTrustedX64R11V1,
	)
	x64.mov32Imm(
		runtimeTrustedX64RAXV1,
		uint32(runtimeTrustedMemrtControlQuiescingV1),
	)
	x64.mov32Imm(
		runtimeTrustedX64R10V1,
		uint32(runtimeTrustedMemrtControlFreezingV1),
	)
	emitter.code = append(emitter.code, 0xf0, 0x4d, 0x0f, 0xb1, 0x13)
	emitter.jne("fatal")
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)

	appendRuntimeTrustedOpenLEASiteV1(
		&emitter.code,
		&sites,
		6,
		0,
		8,
		runtimeTrustedPlanLogicalBytesV1,
	)
	x64.mov64(runtimeTrustedX64R13V1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R13V1, &emitter)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R13V1)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(
		runtimeTrustedX64RCXV1,
		runtimeTrustedPlanLogicalBytesV1/8,
	)
	emitter.code = append(emitter.code, 0xf3, 0x48, 0xab) // rep stosq

	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R13V1, 0, 5)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R13V1,
		4,
		runtimeTrustedPlanLogicalBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R13V1, 16, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R13V1, 24, 1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R13V1,
		32,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeConfigurationDigestOffsetV1,
	)
	x64.lea64(
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64R13V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	appendRuntimeTrustedRetainedIslandEntriesV1(x64, &emitter)

	// Mandatory allocator-authority arena.
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedMemrtAuthorityArenaOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, &emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, &emitter)
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootAuthorityGenerationOffsetV1,
	)
	appendRuntimeTrustedRequireRegisterQwordV1(x64, runtimeTrustedX64R9V1, 1, &emitter)
	x64.mov32Imm(runtimeTrustedX64R8V1, 65_536)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 1, length: runtimeTrustedMemrtAuthorityArenaBytesV1, sourceKind: 2,
		sourceDigestBase:   runtimeTrustedX64R14V1,
		sourceDigestOffset: runtimeTrustedConfigurationAllocatorLayoutOffsetV1,
	})

	appendRuntimeTrustedOptionalFixedEntriesV1(x64, &emitter)

	// Mandatory private root mapping is always the final row.
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64R12V1)
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootGenerationOffsetV1,
	)
	x64.mov32Imm(runtimeTrustedX64R8V1, 1)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 8, length: runtimeTrustedMemrtRootBytesV1, sourceKind: 9,
		sourceDigestBase:   runtimeTrustedX64R14V1,
		sourceDigestOffset: runtimeTrustedConfigurationProcessLayoutOffsetV1,
	})

	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	x64.store32(runtimeTrustedX64R13V1, 8, runtimeTrustedX64RAXV1)
	x64.mov32(runtimeTrustedX64RCXV1, runtimeTrustedX64RAXV1)
	x64.shift32Imm8(runtimeTrustedX64RCXV1, 4, 7)
	x64.add32Imm32(runtimeTrustedX64RCXV1, runtimeTrustedPlanHeaderBytesV1)
	x64.store32(runtimeTrustedX64R13V1, 12, runtimeTrustedX64RCXV1)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeSerializedBytesOffsetV1,
		runtimeTrustedX64RCXV1,
	)
	appendRuntimeTrustedOpenLEASiteV1(&emitter.code, &sites, 5, 0, 7, 128)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeIslandHeaderOffsetV1,
		runtimeTrustedX64R11V1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedValidatePlanExtentsV1(x64, &emitter)

	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R13V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, runtimeTrustedPlanLogicalBytesV1)
	x64.lea64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezePlanDigestOffsetV1,
	)
	emitter.call("sha256")
	appendRuntimeTrustedPublishRootPlanMirrorsV1(x64)
	appendRuntimeTrustedBuildInitialManifestV1(
		x64,
		&emitter,
		&sites,
		profile,
	)

	appendRuntimeTrustedOpenLEASiteV1(
		&emitter.code,
		&sites,
		6,
		0,
		10,
		runtimeTrustedPlanPageExtentV1,
	)
	appendRuntimeTrustedRequireSamePointerV1(
		x64,
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R13V1,
		&emitter,
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, runtimeTrustedPlanPageExtentV1)
	x64.mov32Imm(runtimeTrustedX64RDXV1, 1) // PROT_READ
	x64.mov32Imm(runtimeTrustedX64RAXV1, 10)
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, &emitter)

	appendRuntimeTrustedOpenLEASiteV1(
		&emitter.code,
		&sites,
		6,
		0,
		9,
		runtimeTrustedPlanLogicalBytesV1,
	)
	appendRuntimeTrustedRequireSamePointerV1(
		x64,
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R13V1,
		&emitter,
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, runtimeTrustedPlanLogicalBytesV1)
	x64.lea64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeSealedDigestOffsetV1,
	)
	emitter.call("sha256")
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezePlanDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeSealedDigestOffsetV1,
		&emitter,
	)

	x64.load64(
		runtimeTrustedX64R15V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeIslandHeaderOffsetV1,
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R15V1)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, 16)
	emitter.code = append(emitter.code, 0xf3, 0x48, 0xab) // rep stosq
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R15V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R15V1, 4, 128)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R15V1, 8, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R15V1, 16, 1)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	x64.store32(runtimeTrustedX64R15V1, 24, runtimeTrustedX64RAXV1)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeSerializedBytesOffsetV1,
	)
	x64.store32(runtimeTrustedX64R15V1, 28, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R15V1,
		32,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezePlanDigestOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R15V1,
		64,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeConfigurationDigestOffsetV1,
	)
	x64.store64(runtimeTrustedX64R15V1, 96, runtimeTrustedX64R13V1)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64R15V1,
		104,
		runtimeTrustedPlanLogicalBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64R15V1,
		112,
		runtimeTrustedPlanPageExtentV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R15V1, 120, 1)

	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.add64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedFreezeStackBytesV1)
	for _, register := range []int{
		runtimeTrustedX64R15V1,
		runtimeTrustedX64R14V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64RBPV1,
	} {
		x64.pop(register)
	}
	emitter.code = append(emitter.code, 0xc3)

	emitter.label("fatal")
	emitter.code = append(emitter.code, 0xb8, 231, 0, 0, 0) // SYS_exit_group
	emitter.code = append(emitter.code, 0xbf, 70, 0, 0, 0)
	emitter.code = append(emitter.code, 0x0f, 0x05, 0x0f, 0x0b)

	sha256Code, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		return nil, nil, nil, err
	}
	emitter.label("sha256")
	emitter.code = append(emitter.code, sha256Code...)
	if err := emitter.patch(); err != nil {
		return nil, nil, nil, err
	}
	return emitter.code, sites, rootSlotPatchAt, nil
}

func appendRuntimeTrustedInitializeDeadlineV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
	sites *[]RuntimeTrustedSiteV1,
) {
	// Sample CLOCK_MONOTONIC exactly once. Convert the timespec with checked
	// arithmetic, then retain the one absolute 30-second deadline for both the
	// pre-root and post-root teardown owners.
	x64.mov32Imm(runtimeTrustedX64RAXV1, 228) // SYS_clock_gettime
	x64.mov32Imm(runtimeTrustedX64RDIV1, 1)   // CLOCK_MONOTONIC
	x64.lea64(
		runtimeTrustedX64RSIV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeClockOffsetV1,
	)
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeClockOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.js("fatal")
	x64.load64(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeDeadlineOffsetV1,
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
		runtimeTrustedFreezeClockOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64RDXV1, 30_000_000_000)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	emitter.jb("fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeDeadlineOffsetV1,
		runtimeTrustedX64RDXV1,
	)

	// Every progress and retry field must still be zero at the one freeze
	// transaction. Publish the fixed budgets and the shared deadline without a
	// second clock sample or an extension path.
	appendRuntimeTrustedOpenLEASiteV1(&emitter.code, sites, 3, 144, 3, 32)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	for _, field := range []struct {
		offset uint64
		bytes  uint32
	}{
		{176, 4}, {180, 4}, {184, 4}, {188, 4}, {192, 8},
		{200, 4}, {204, 4}, {208, 8}, {216, 4}, {220, 4}, {224, 8},
		{232, 8}, {240, 4},
	} {
		appendRuntimeTrustedOpenLEASiteV1(
			&emitter.code,
			sites,
			3,
			field.offset,
			3,
			field.bytes,
		)
		if field.bytes == 8 {
			appendRuntimeTrustedRequireQwordV1(
				x64,
				runtimeTrustedX64R11V1,
				0,
				0,
				emitter,
			)
		} else {
			appendRuntimeTrustedRequireDwordV1(
				x64,
				runtimeTrustedX64R11V1,
				0,
				0,
				emitter,
			)
		}
		switch field.offset {
		case 204, 220:
			appendRuntimeTrustedStoreDwordImmV1(
				x64,
				runtimeTrustedX64R11V1,
				0,
				64,
			)
		case 208, 224:
			x64.load64(
				runtimeTrustedX64RAXV1,
				runtimeTrustedX64RBPV1,
				runtimeTrustedFreezeDeadlineOffsetV1,
			)
			x64.store64(runtimeTrustedX64R11V1, 0, runtimeTrustedX64RAXV1)
		case 232:
			x64.load64(
				runtimeTrustedX64RAXV1,
				runtimeTrustedX64RBPV1,
				runtimeTrustedFreezeClockOffsetV1,
			)
			x64.store64(runtimeTrustedX64R11V1, 0, runtimeTrustedX64RAXV1)
		}
		x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	}
}

func appendRuntimeTrustedBuildInitialManifestV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
	sites *[]RuntimeTrustedSiteV1,
	profile uint32,
) {
	// Both mutable subranges are exact zero before the first publication. The
	// two separate sites preserve the manifest/digest ownership boundary.
	appendRuntimeTrustedOpenLEASiteV1(
		&emitter.code,
		sites,
		4,
		0,
		5,
		runtimeTrustedManifestBytesV1,
	)
	x64.mov64(runtimeTrustedX64R15V1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	for offset := 0; offset < runtimeTrustedManifestBytesV1; offset += 8 {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1, offset)
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	}
	appendRuntimeTrustedOpenLEASiteV1(
		&emitter.code,
		sites,
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)

	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootManifestDigestOffsetV1,
		emitter,
	)
	for _, offset := range []int{
		runtimeTrustedRootManifestStageBitmapOffsetV1,
		runtimeTrustedRootManifestCursorOffsetV1,
		runtimeTrustedRootManifestUnmapCountOffsetV1,
		runtimeTrustedRootManifestGenerationOffsetV1,
	} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R12V1,
			offset,
			0,
			emitter,
		)
	}
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootManifestLastErrnoOffsetV1,
		0,
		emitter,
	)

	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R15V1, 0, 5)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R15V1,
		4,
		runtimeTrustedManifestBytesV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R15V1, 8, 1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R15V1, 16, 1)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeAuthorityPointerOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, emitter)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 28)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.store32(runtimeTrustedX64R15V1, 24, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R10V1,
		24,
		profile,
		emitter,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R15V1, 28, profile)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 32)
	if profile == RuntimeTrustedProfileStandaloneV1 {
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	} else {
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	}
	x64.store64(runtimeTrustedX64R15V1, 32, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R10V1,
		40,
		1,
		emitter,
	)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64R15V1, 40, 1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R15V1,
		48,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezePlanDigestOffsetV1,
	)
	// stage_bitmap, cursor, unmap_count, errno, stage and cursor_kind remain
	// exact zero in the pre-zeroed initial generation.
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	x64.store32(runtimeTrustedX64R15V1, 116, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R15V1,
		120,
		runtimeTrustedX64R14V1,
		runtimeTrustedConfigurationRemoteLayoutOffsetV1,
	)

	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R15V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, runtimeTrustedManifestBytesV1)
	x64.lea64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeManifestDigestOffsetV1,
	)
	emitter.call("sha256")
	appendRuntimeTrustedRequireDigestNonzeroV1(
		x64,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeManifestDigestOffsetV1,
		emitter,
	)

	// Publish the mutable digest first, then its root mirrors, and publish the
	// authority digest last. Ordinary x86-64 stores provide release ordering.
	appendRuntimeTrustedOpenLEASiteV1(
		&emitter.code,
		sites,
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		emitter,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootManifestDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeManifestDigestOffsetV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootManifestGenerationOffsetV1,
		1,
	)
	appendRuntimeTrustedOpenLEASiteV1(
		&emitter.code,
		sites,
		3,
		48,
		3,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		emitter,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func appendRuntimeTrustedOptionalFixedEntriesV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
) {
	// REMOTE_ARENA: its immutable size is present even when the pointer is zero.
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootRemoteArenaOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R10V1)
	emitter.je("remote_absent")
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, emitter)
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R12V1, runtimeTrustedRootGenerationOffsetV1)
	x64.mov32Imm(runtimeTrustedX64R8V1, 17_825_792)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 2, length: 17_825_792, sourceKind: 3,
		sourceDigestBase:   runtimeTrustedX64R14V1,
		sourceDigestOffset: runtimeTrustedConfigurationRemoteLayoutOffsetV1,
	})
	emitter.jmp("remote_done")
	emitter.label("remote_absent")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootRemoteCountOffsetV1,
		0,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootRemoteLogicalBytesOffsetV1,
		0,
		emitter,
	)
	emitter.label("remote_done")

	// WORKER_ARENA.
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootWorkerArenaOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R10V1)
	emitter.je("worker_absent")
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, emitter)
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootWorkerGenerationOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R9V1, emitter)
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R12V1, runtimeTrustedRootWorkerCountOffsetV1)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 3, length: 8_388_608, sourceKind: 4,
		sourceDigestBase:   runtimeTrustedX64RBPV1,
		sourceDigestOffset: runtimeTrustedFreezeConfigurationDigestOffsetV1,
	})
	emitter.jmp("worker_done")
	emitter.label("worker_absent")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootWorkerGenerationOffsetV1,
		0,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootWorkerCountOffsetV1,
		0,
		emitter,
	)
	emitter.label("worker_done")

	// DOMAIN_ARENA.
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDomainArenaOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R10V1)
	emitter.je("domain_absent")
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, emitter)
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDomainGenerationOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R9V1, emitter)
	x64.mov32Imm(runtimeTrustedX64R8V1, 65_536)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 4, length: 8_392_704, sourceKind: 5,
		sourceDigestBase:   runtimeTrustedX64R14V1,
		sourceDigestOffset: runtimeTrustedConfigurationDomainLayoutOffsetV1,
	})
	emitter.jmp("domain_done")
	emitter.label("domain_absent")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDomainGenerationOffsetV1,
		0,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootNonprocessCountOffsetV1,
		0,
		emitter,
	)
	emitter.label("domain_done")

	// PAGE_MAP_ARENA.
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPageMapArenaOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R10V1)
	emitter.je("page_map_absent")
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, emitter)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPageMapNodeCountOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, emitter)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64R8V1, 16_384)
	emitter.ja("fatal")
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R12V1, runtimeTrustedRootGenerationOffsetV1)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 5, length: 536_870_912, sourceKind: 6,
		sourceDigestBase:   runtimeTrustedX64RBPV1,
		sourceDigestOffset: runtimeTrustedFreezeConfigurationDigestOffsetV1,
	})
	emitter.jmp("page_map_done")
	emitter.label("page_map_absent")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPageMapNodeCountOffsetV1,
		0,
		emitter,
	)
	emitter.label("page_map_done")

	// DIRECT_METADATA_ARENA.
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDirectMetadataOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R10V1)
	emitter.je("direct_absent")
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, emitter)
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R12V1, runtimeTrustedRootDirectEpochOffsetV1)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDirectIssuedOffsetV1,
	)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 6, length: 4_194_304, sourceKind: 7,
		sourceDigestBase:   runtimeTrustedX64RBPV1,
		sourceDigestOffset: runtimeTrustedFreezeConfigurationDigestOffsetV1,
	})
	emitter.jmp("direct_done")
	emitter.label("direct_absent")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDirectIssuedOffsetV1,
		0,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootDirectEpochOffsetV1,
		0,
		emitter,
	)
	emitter.label("direct_done")

	// SPAN_BLOCK_ARENA.
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootSpanBlockArenaOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R10V1)
	emitter.je("span_absent")
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, emitter)
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R12V1, runtimeTrustedRootGenerationOffsetV1)
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R12V1, runtimeTrustedRootSpanIssuedOffsetV1)
	appendRuntimeTrustedFixedPlanEntryV1(x64, runtimeTrustedFixedPlanEntryV1{
		stage: 7, length: 536_870_912, sourceKind: 8,
		sourceDigestBase:   runtimeTrustedX64RBPV1,
		sourceDigestOffset: runtimeTrustedFreezeConfigurationDigestOffsetV1,
	})
	emitter.jmp("span_done")
	emitter.label("span_absent")
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootSpanIssuedOffsetV1,
		0,
		emitter,
	)
	emitter.label("span_done")
}

func appendRuntimeTrustedFixedPlanEntryV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	entry runtimeTrustedFixedPlanEntryV1,
) {
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64RBXV1,
		4,
		runtimeTrustedPlanEntryBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 8, entry.stage)
	x64.store64(runtimeTrustedX64RBXV1, 16, runtimeTrustedX64R10V1)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64RBXV1,
		24,
		entry.length,
	)
	x64.store64(runtimeTrustedX64RBXV1, 32, runtimeTrustedX64R9V1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64RBXV1,
		40,
		entry.sourceKind,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64RBXV1,
		48,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeConfigurationDigestOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64RBXV1,
		80,
		entry.sourceDigestBase,
		entry.sourceDigestOffset,
	)
	x64.store64(runtimeTrustedX64RBXV1, 112, runtimeTrustedX64R8V1)
	x64.add64Imm32(runtimeTrustedX64RBXV1, runtimeTrustedPlanEntryBytesV1)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
}

func appendRuntimeTrustedPublishRootPlanMirrorsV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
) {
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootConfigurationDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeConfigurationDigestOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootAllocatorLayoutDigestOffsetV1,
		runtimeTrustedX64R14V1,
		runtimeTrustedConfigurationAllocatorLayoutOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootProcessLayoutDigestOffsetV1,
		runtimeTrustedX64R14V1,
		runtimeTrustedConfigurationProcessLayoutOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPlanDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezePlanDigestOffsetV1,
	)
	x64.store64(
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPlanPointerOffsetV1,
		runtimeTrustedX64R13V1,
	)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPlanBytesOffsetV1,
		runtimeTrustedPlanLogicalBytesV1,
	)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	x64.store32(
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPlanEntryCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeSerializedBytesOffsetV1,
	)
	x64.store32(
		runtimeTrustedX64R12V1,
		runtimeTrustedRootPlanSerializedBytesOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	appendRuntimeTrustedStoreQwordImmV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootLifecycleGenerationOffsetV1,
		1,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeAuthorityPointerOffsetV1,
	)
	x64.store64(
		runtimeTrustedX64R12V1,
		runtimeTrustedRootLifecycleAuthorityOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootLifecycleAuthorityBytesOffsetV1,
		256,
	)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootLifecycleMutableBytesOffsetV1,
		192,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootProfileDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeProfileDigestOffsetV1,
	)
	for _, field := range []struct {
		root          int
		configuration int
	}{
		{runtimeTrustedRootExpectedBoundMaskOffsetV1, runtimeTrustedConfigurationBoundMaskOffsetV1},
		{runtimeTrustedRootExpectedPresentMaskOffsetV1, runtimeTrustedConfigurationPresentMaskOffsetV1},
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, field.root)
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R14V1, field.configuration)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		x64.gate.jne("fatal")
	}
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeAuthorityPointerOffsetV1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 28)
	x64.store32(
		runtimeTrustedX64R12V1,
		runtimeTrustedRootCoordinatorMainTIDOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 32)
	x64.store64(
		runtimeTrustedX64R12V1,
		runtimeTrustedRootKernelMainHandleOffsetV1,
		runtimeTrustedX64RAXV1,
	)
}

func appendRuntimeTrustedValidateConfigurationV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	profile uint32,
	emitter *runtimeTrustedGateEmitterV1,
) {
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 3}, {4, 512}, {8, 1}, {12, 4096}, {432, profile},
		{436, 8192}, {440, 4096}, {444, 4104}, {448, 4104},
		{452, 5}, {456, 16384}, {460, 128},
	} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R14V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{464, 1 << 32},
		{496, runtimeTrustedPlanLogicalBytesV1},
		{504, runtimeTrustedPlanPageExtentV1},
	} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R14V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	for _, offset := range []int{
		runtimeTrustedConfigurationProcessLayoutOffsetV1,
		runtimeTrustedConfigurationDomainLayoutOffsetV1,
		runtimeTrustedConfigurationAllocatorLayoutOffsetV1,
		runtimeTrustedConfigurationRemoteLayoutOffsetV1,
		400,
	} {
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R14V1,
			offset,
			emitter,
		)
	}
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootRemoteRouteDigestOffsetV1,
		runtimeTrustedX64R14V1,
		runtimeTrustedConfigurationRemoteLayoutOffsetV1,
		emitter,
	)
}

func appendRuntimeTrustedStoreDwordImmV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	value uint32,
) {
	x64.mov32Imm(runtimeTrustedX64RAXV1, value)
	x64.store32(base, offset, runtimeTrustedX64RAXV1)
}

func appendRuntimeTrustedStoreQwordImmV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	value uint32,
) {
	x64.mov32Imm(runtimeTrustedX64RAXV1, value)
	x64.store64(base, offset, runtimeTrustedX64RAXV1)
}

func appendRuntimeTrustedStoreBytesV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	value []byte,
) {
	for index := 0; index < len(value); index += 8 {
		var raw [8]byte
		end := index + len(raw)
		if end > len(value) {
			end = len(value)
		}
		copy(raw[:], value[index:end])
		appendRuntimeTrustedMov64ImmV1(
			x64,
			runtimeTrustedX64RAXV1,
			binary.LittleEndian.Uint64(raw[:]),
		)
		x64.store64(base, offset+index, runtimeTrustedX64RAXV1)
	}
}

func appendRuntimeTrustedCopy32V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	destinationBase int,
	destinationOffset int,
	sourceBase int,
	sourceOffset int,
) {
	for index := 0; index < 4; index++ {
		x64.load64(runtimeTrustedX64RAXV1, sourceBase, sourceOffset+index*8)
		x64.store64(destinationBase, destinationOffset+index*8, runtimeTrustedX64RAXV1)
	}
}

func appendRuntimeTrustedRequireDigestNonzeroV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	emitter *runtimeTrustedGateEmitterV1,
) {
	x64.load64(runtimeTrustedX64RAXV1, base, offset)
	for index := 1; index < 4; index++ {
		x64.load64(runtimeTrustedX64RDXV1, base, offset+index*8)
		appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	}
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("fatal")
}

func appendRuntimeTrustedRequireDigestZeroV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	emitter *runtimeTrustedGateEmitterV1,
) {
	for index := 0; index < 4; index++ {
		x64.load64(runtimeTrustedX64RAXV1, base, offset+index*8)
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	}
}

func appendRuntimeTrustedRequireDigestEqualV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	leftBase int,
	leftOffset int,
	rightBase int,
	rightOffset int,
	emitter *runtimeTrustedGateEmitterV1,
) {
	for index := 0; index < 4; index++ {
		x64.load64(runtimeTrustedX64RAXV1, leftBase, leftOffset+index*8)
		x64.load64(runtimeTrustedX64RDXV1, rightBase, rightOffset+index*8)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		emitter.jne("fatal")
	}
}

func appendRuntimeTrustedRequireDigestValueV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	digest [32]byte,
	emitter *runtimeTrustedGateEmitterV1,
) {
	for index := 0; index < 4; index++ {
		x64.load64(runtimeTrustedX64RAXV1, base, offset+index*8)
		appendRuntimeTrustedMov64ImmV1(
			x64,
			runtimeTrustedX64RDXV1,
			binary.LittleEndian.Uint64(digest[index*8:index*8+8]),
		)
		appendRuntimeTrustedCmp64V1(
			x64,
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RDXV1,
		)
		emitter.jne("fatal")
	}
}

func appendRuntimeTrustedStoreDigestValueV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	digest [32]byte,
) {
	for index := 0; index < 4; index++ {
		appendRuntimeTrustedMov64ImmV1(
			x64,
			runtimeTrustedX64RAXV1,
			binary.LittleEndian.Uint64(digest[index*8:index*8+8]),
		)
		x64.store64(base, offset+index*8, runtimeTrustedX64RAXV1)
	}
}

func appendRuntimeTrustedRequireDwordV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	value uint32,
	emitter *runtimeTrustedGateEmitterV1,
) {
	x64.load32(runtimeTrustedX64RAXV1, base, offset)
	x64.mov32Imm(runtimeTrustedX64RDXV1, value)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
}

func appendRuntimeTrustedRequireQwordV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	base int,
	offset int,
	value uint64,
	emitter *runtimeTrustedGateEmitterV1,
) {
	x64.load64(runtimeTrustedX64RAXV1, base, offset)
	appendRuntimeTrustedRequireRegisterQwordV1(x64, runtimeTrustedX64RAXV1, value, emitter)
}

func appendRuntimeTrustedRequireRegisterQwordV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
	value uint64,
	emitter *runtimeTrustedGateEmitterV1,
) {
	appendRuntimeTrustedMov64ImmV1(x64, runtimeTrustedX64RDXV1, value)
	appendRuntimeTrustedCmp64V1(x64, register, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
}

func appendRuntimeTrustedRequireNonzeroV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
	emitter *runtimeTrustedGateEmitterV1,
) {
	appendRuntimeTrustedTest64V1(x64, register)
	emitter.je("fatal")
}

func appendRuntimeTrustedRequireZeroV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
	emitter *runtimeTrustedGateEmitterV1,
) {
	appendRuntimeTrustedTest64V1(x64, register)
	emitter.jne("fatal")
}

func appendRuntimeTrustedRequirePageAlignedV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
	emitter *runtimeTrustedGateEmitterV1,
) {
	x64.rex(true, 0, 0, register)
	emitter.code = append(emitter.code, 0xf7)
	x64.modRM(3, 0, register)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, 4095)
	emitter.jne("fatal")
}

func appendRuntimeTrustedRequireSamePointerV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	left int,
	right int,
	emitter *runtimeTrustedGateEmitterV1,
) {
	appendRuntimeTrustedCmp64V1(x64, left, right)
	emitter.jne("fatal")
}

func appendRuntimeTrustedMov64ImmV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
	value uint64,
) {
	x64.rex(true, 0, 0, register)
	x64.gate.code = append(x64.gate.code, byte(0xb8|register&7))
	x64.gate.code = binary.LittleEndian.AppendUint64(x64.gate.code, value)
}

func appendRuntimeTrustedLockCmpxchgDispV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	qword bool,
	base int,
	source int,
	offset int,
) {
	x64.gate.code = append(x64.gate.code, 0xf0)
	x64.rex(qword, source, 0, base)
	x64.gate.code = append(x64.gate.code, 0x0f, 0xb1)
	x64.modRM(2, source, base)
	if base&7 == runtimeTrustedX64RSPV1 {
		x64.gate.code = append(x64.gate.code, 0x24)
	}
	x64.gate.code = binary.LittleEndian.AppendUint32(x64.gate.code, uint32(int32(offset)))
}

func appendRuntimeTrustedTest64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
) {
	x64.rex(true, register, 0, register)
	x64.gate.code = append(x64.gate.code, 0x85)
	x64.modRM(3, register, register)
}

func appendRuntimeTrustedCmp32V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	left int,
	right int,
) {
	x64.rex(false, right, 0, left)
	x64.gate.code = append(x64.gate.code, 0x39)
	x64.modRM(3, right, left)
}

func appendRuntimeTrustedCmp64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	left int,
	right int,
) {
	x64.rex(true, right, 0, left)
	x64.gate.code = append(x64.gate.code, 0x39)
	x64.modRM(3, right, left)
}

func appendRuntimeTrustedCmp64Imm32V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
	value uint32,
) {
	x64.groupImm32(true, 7, register, value)
}

func appendRuntimeTrustedOr64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	destination int,
	source int,
) {
	x64.rex(true, source, 0, destination)
	x64.gate.code = append(x64.gate.code, 0x09)
	x64.modRM(3, source, destination)
}

func appendRuntimeTrustedOpenLEASiteV1(
	code *[]byte,
	sites *[]RuntimeTrustedSiteV1,
	targetKind uint32,
	targetOffset uint64,
	accessClass uint32,
	accessBytes uint32,
) {
	instructionOffset := uint64(len(*code))
	*code = append(*code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	*sites = append(*sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(*sites)), PatchKind: RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 3,
		PatchWidth: 4, TargetKind: targetKind, TargetOffset: targetOffset,
		InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: accessClass, AccessBytes: accessBytes,
	})
}
