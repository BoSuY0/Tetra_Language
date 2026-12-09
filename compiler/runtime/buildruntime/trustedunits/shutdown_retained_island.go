package trustedunits

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownAuthenticateRetainedTargetV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 12)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_535)
	emitter.ja("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 112)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4096)
	emitter.ja("fatal")

	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootTypedDirectoryBoundMaskOffsetV1,
	)
	x64.groupImm32(true, 4, runtimeTrustedX64RAXV1, 1<<2)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandEntryOffsetV1,
		1<<32|2,
		emitter,
	)
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandEntryOffsetV1+16,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R9V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R9V1, emitter)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 12)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 7)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R9V1, runtimeTrustedX64RAXV1)

	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R9V1, 0, 5, emitter)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, 4)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64R10V1, 12)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, 8)
	x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R10V1, 32)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, 16)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.mov64(runtimeTrustedX64RCXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RCXV1, 5, 48)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RCXV1, emitter)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 16)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64R10V1, 12)
	appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R10V1, 120)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")

	for _, field := range []struct {
		rowOffset  int
		planOffset int
	}{
		{48, 16}, {112, 24}, {104, 112},
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, field.rowOffset)
		x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R10V1, field.planOffset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
		emitter.jne("fatal")
	}
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R9V1, 32, 0, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R9V1, 40, 0, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R9V1, 80, 1<<63, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R9V1, 88, 3<<32|4096, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R9V1, 96, 0, emitter)

	emitter.privilegedLEAV1(2, 0, 2, 512)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		80,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationIslandLayoutOffsetV1,
		emitter,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationIslandLayoutOffsetV1,
		emitter,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandProviderDigestOffsetV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationIslandProviderOffsetV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)

	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandReservedMappingOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandRetainedMappingOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandReservedVirtualOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandRetainedVirtualOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RSIV1)
	emitter.jb("fatal")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownRetainedSuccessV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	for _, offset := range []int{
		runtimeTrustedRootIslandReservedMappingOffsetV1,
		runtimeTrustedRootIslandRetainedMappingOffsetV1,
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, offset)
		appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
		x64.add64Imm32(runtimeTrustedX64RAXV1, -1)
		x64.store64(runtimeTrustedX64R8V1, offset, runtimeTrustedX64RAXV1)
	}
	for _, offset := range []int{
		runtimeTrustedRootIslandReservedVirtualOffsetV1,
		runtimeTrustedRootIslandRetainedVirtualOffsetV1,
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, offset)
		x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R10V1, 24)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
		emitter.jb("fatal")
		appendRuntimeTrustedSub64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
		x64.store64(runtimeTrustedX64R8V1, offset, runtimeTrustedX64RAXV1)
	}
	for _, pair := range [][2]int{
		{
			runtimeTrustedRootIslandReservedMappingOffsetV1,
			runtimeTrustedRootIslandRetainedMappingOffsetV1,
		},
		{
			runtimeTrustedRootIslandReservedVirtualOffsetV1,
			runtimeTrustedRootIslandRetainedVirtualOffsetV1,
		},
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, pair[0])
		x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R8V1, pair[1])
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
		emitter.jne("fatal")
	}

	x64.mov32(runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	emitter.je("fatal")
	x64.mov64(runtimeTrustedX64R9V1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64R9V1, 4, 7)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R9V1, runtimeTrustedX64R13V1)
	x64.add64Imm32(runtimeTrustedX64R9V1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, 8)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("shutdown_retained_suffix_nonempty")
	for _, offset := range []int{
		runtimeTrustedRootIslandReservedMappingOffsetV1,
		runtimeTrustedRootIslandRetainedMappingOffsetV1,
		runtimeTrustedRootIslandReservedVirtualOffsetV1,
		runtimeTrustedRootIslandRetainedVirtualOffsetV1,
	} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R8V1,
			offset,
			0,
			emitter,
		)
	}
	emitter.jmp("shutdown_retained_suffix_valid")
	emitter.label("shutdown_retained_suffix_nonempty")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandReservedMappingOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandReservedVirtualOffsetV1,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	emitter.label("shutdown_retained_suffix_valid")
}

func appendRuntimeTrustedSub64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	destination int,
	source int,
) {
	x64.rex(true, source, 0, destination)
	x64.gate.code = append(x64.gate.code, 0x29)
	x64.modRM(3, source, destination)
}
