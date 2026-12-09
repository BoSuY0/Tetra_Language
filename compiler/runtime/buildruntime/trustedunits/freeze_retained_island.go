package trustedunits

func appendRuntimeTrustedRetainedIslandEntriesV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
) {
	// PlanV5 stage zero is a snapshot of the exact retained Island owner rows.
	// The plan was pre-zeroed, so each retention sequence selects one unique
	// slot without allocation or a second sort buffer.
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	for _, offset := range []int{
		runtimeTrustedFreezeRetainedCountOffsetV1,
		runtimeTrustedFreezeRetainedBytesOffsetV1,
		runtimeTrustedFreezeFreeCountOffsetV1,
		runtimeTrustedFreezeRetiredCountOffsetV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
		runtimeTrustedFreezeVirginCursorOffsetV1,
		runtimeTrustedFreezeIslandHeaderOffsetV1,
	} {
		x64.store64(runtimeTrustedX64RBPV1, offset, runtimeTrustedX64RAXV1)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandVirtualCapOffsetV1,
		1<<32,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandMappingCapOffsetV1,
		4096,
		emitter,
	)

	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootTypedDirectoryBoundMaskOffsetV1,
	)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 5, 6)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	x64.groupImm32(true, 4, runtimeTrustedX64RAXV1, 1<<2)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("island_directory_absent")

	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 3}, {4, 0x10}, {24, 8_388_608}, {28, 128},
		{32, 65_536}, {36, 0}, {40, 8}, {44, 32}, {48, 40}, {52, 3},
	} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R12V1,
			runtimeTrustedRootIslandEntryOffsetV1+8+field.offset,
			field.value,
			emitter,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandEntryOffsetV1,
		1<<32|2,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandEntryOffsetV1+24,
		1,
		emitter,
	)
	appendRuntimeTrustedRequireDigestNonzeroV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandEntryOffsetV1+64,
		emitter,
	)
	x64.load64(
		runtimeTrustedX64R10V1,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandEntryOffsetV1+16,
	)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R10V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R10V1, emitter)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64R10V1, 4096)
	emitter.ja("island_row_base_valid")
	emitter.jmp("fatal")
	emitter.label("island_row_base_valid")
	x64.mov64(runtimeTrustedX64R9V1, runtimeTrustedX64R10V1)
	x64.sub64Imm32(runtimeTrustedX64R9V1, 4096)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeIslandHeaderOffsetV1,
		runtimeTrustedX64R9V1,
	)

	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 1}, {4, 4096}, {8, 3}, {12, 128}, {16, 65_536},
		{36, 0}, {44, 0}, {64, 96}, {68, 0},
	} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R9V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R9V1,
		56,
		1,
		emitter,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R9V1,
		72,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
		emitter,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, 20)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	emitter.ja("fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeVirginCursorOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, 24)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	emitter.ja("fatal")

	x64.lea64(runtimeTrustedX64RDIV1, runtimeTrustedX64R9V1, 104)
	x64.mov32Imm(runtimeTrustedX64RCXV1, (4096-104)/8)
	emitter.label("island_header_tail_zero_loop")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RDIV1, 0)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.add64Imm32(runtimeTrustedX64RDIV1, 8)
	x64.add32Imm32(runtimeTrustedX64RCXV1, ^uint32(0))
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RCXV1)
	emitter.jne("island_header_tail_zero_loop")

	emitter.label("island_row_scan")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	emitter.je("island_row_scan_done")
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 0)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("island_row_free_or_unclaimed")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 5)
	emitter.je("island_row_retained")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 6)
	emitter.je("island_row_retired")
	emitter.jmp("fatal")

	emitter.label("island_row_free_or_unclaimed")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeVirginCursorOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jb("island_row_free")
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R10V1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, 128/8)
	emitter.label("island_unclaimed_row_zero_loop")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RDIV1, 0)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.add64Imm32(runtimeTrustedX64RDIV1, 8)
	x64.add32Imm32(runtimeTrustedX64RCXV1, ^uint32(0))
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RCXV1)
	emitter.jne("island_unclaimed_row_zero_loop")
	emitter.jmp("island_row_next")

	emitter.label("island_row_free")
	appendRuntimeTrustedValidateIslandRowIdentityV1(x64, emitter)
	for _, offset := range []int{24, 32, 40, 48, 56, 64, 72, 80, 88, 104, 112, 120} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R10V1,
			offset,
			0,
			emitter,
		)
	}
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R10V1,
		100,
		0,
		emitter,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 96)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 65_536)
	emitter.ja("fatal")
	appendRuntimeTrustedIncrementFreezeCounterV1(
		x64,
		emitter,
		runtimeTrustedFreezeFreeCountOffsetV1,
	)
	emitter.jmp("island_row_next")

	emitter.label("island_row_retired")
	appendRuntimeTrustedRequireIslandClaimedOrdinalV1(
		x64,
		emitter,
		"island_retired_ordinal_valid",
	)
	appendRuntimeTrustedValidateIslandRowIdentityV1(x64, emitter)
	for _, offset := range []int{24, 32, 40, 48, 56, 64, 72, 88, 96, 104, 112, 120} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R10V1,
			offset,
			0,
			emitter,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R10V1,
		80,
		1<<63,
		emitter,
	)
	appendRuntimeTrustedIncrementFreezeCounterV1(
		x64,
		emitter,
		runtimeTrustedFreezeRetiredCountOffsetV1,
	)
	emitter.jmp("island_row_next")

	emitter.label("island_row_retained")
	appendRuntimeTrustedRequireIslandClaimedOrdinalV1(
		x64,
		emitter,
		"island_retained_ordinal_valid",
	)
	appendRuntimeTrustedValidateIslandRowIdentityV1(x64, emitter)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 24)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 2_147_483_631)
	emitter.ja("fatal")
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 72)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	emitter.ja("fatal")
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 32, 0, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 40, 0, emitter)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 48)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 24)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 4096)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 56)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 64)
	x64.mov32(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 5, 32)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 80, 1<<63, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 88, 3<<32|4096, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 96, 0, emitter)

	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 56)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 4095)
	emitter.jb("fatal")
	x64.groupImm32(true, 4, runtimeTrustedX64RAXV1, 0xfffff000)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 112)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 48)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jb("fatal")

	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 120)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("island_retained_scrub_epoch_valid")
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 16)
	x64.add64Imm32(runtimeTrustedX64RDXV1, -1)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	emitter.label("island_retained_scrub_epoch_valid")

	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 104)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4096)
	emitter.ja("fatal")
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.add64Imm32(runtimeTrustedX64RDXV1, -1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 4, 7)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64RDXV1)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 0, 0, emitter)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R11V1, 0, 1)
	appendRuntimeTrustedStoreDwordImmV1(
		x64,
		runtimeTrustedX64R11V1,
		4,
		runtimeTrustedPlanEntryBytesV1,
	)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R11V1, 8, 0)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
	)
	x64.store32(runtimeTrustedX64R11V1, 12, runtimeTrustedX64RAXV1)
	for _, field := range []struct {
		destination int
		source      int
	}{
		{16, 48}, {24, 112}, {32, 8},
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, field.source)
		x64.store64(runtimeTrustedX64R11V1, field.destination, runtimeTrustedX64RAXV1)
	}
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64R11V1, 40, 1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		48,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeConfigurationDigestOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		80,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 104)
	x64.store64(runtimeTrustedX64R11V1, 112, runtimeTrustedX64RAXV1)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 16)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 16)
	x64.load32(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
	)
	appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x64.store64(runtimeTrustedX64R11V1, 120, runtimeTrustedX64RAXV1)

	appendRuntimeTrustedIncrementFreezeCounterV1(
		x64,
		emitter,
		runtimeTrustedFreezeRetainedCountOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeRetainedBytesOffsetV1,
	)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 112)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jb("fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeRetainedBytesOffsetV1,
		runtimeTrustedX64RAXV1,
	)

	emitter.label("island_row_next")
	x64.add64Imm32(runtimeTrustedX64R10V1, 128)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.jmp("island_row_scan")

	emitter.label("island_row_scan_done")
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeIslandHeaderOffsetV1,
	)
	for _, field := range []struct {
		headerOffset int
		stackOffset  int
	}{
		{28, runtimeTrustedFreezeFreeCountOffsetV1},
		{32, runtimeTrustedFreezeRetiredCountOffsetV1},
		{40, runtimeTrustedFreezeRetainedCountOffsetV1},
	} {
		x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, field.headerOffset)
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBPV1, field.stackOffset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		emitter.jne("fatal")
	}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeFreeCountOffsetV1,
	)
	for _, offset := range []int{
		runtimeTrustedFreezeRetiredCountOffsetV1,
		runtimeTrustedFreezeRetainedCountOffsetV1,
	} {
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBPV1, offset)
		appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		emitter.jb("fatal")
	}
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeVirginCursorOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	emitter.jmp("island_counters_validate")

	emitter.label("island_directory_absent")
	for _, offset := range []int{
		runtimeTrustedRootIslandReservedVirtualOffsetV1,
		runtimeTrustedRootIslandReservedMappingOffsetV1,
		runtimeTrustedRootIslandRetainedVirtualOffsetV1,
		runtimeTrustedRootIslandRetainedMappingOffsetV1,
		runtimeTrustedRootIslandRetentionSequenceOffsetV1,
	} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R12V1,
			offset,
			0,
			emitter,
		)
	}
	emitter.jmp("island_plan_cursor")

	emitter.label("island_counters_validate")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeRetainedCountOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4096)
	emitter.ja("fatal")
	for _, offset := range []int{
		runtimeTrustedRootIslandReservedMappingOffsetV1,
		runtimeTrustedRootIslandRetainedMappingOffsetV1,
		runtimeTrustedRootIslandRetentionSequenceOffsetV1,
	} {
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, offset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		emitter.jne("fatal")
	}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeRetainedBytesOffsetV1,
	)
	for _, offset := range []int{
		runtimeTrustedRootIslandReservedVirtualOffsetV1,
		runtimeTrustedRootIslandRetainedVirtualOffsetV1,
	} {
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, offset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		emitter.jne("fatal")
	}
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeRetainedCountOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("island_plan_cursor")
	for _, offset := range []int{
		runtimeTrustedConfigurationIslandLayoutOffsetV1,
		runtimeTrustedConfigurationIslandProviderOffsetV1,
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
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
		runtimeTrustedX64R14V1,
		runtimeTrustedConfigurationIslandLayoutOffsetV1,
		emitter,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandProviderDigestOffsetV1,
		runtimeTrustedX64R14V1,
		runtimeTrustedConfigurationIslandProviderOffsetV1,
		emitter,
	)
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeIslandHeaderOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R12V1,
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
		runtimeTrustedX64R9V1,
		72,
		emitter,
	)

	emitter.label("island_plan_cursor")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeRetainedCountOffsetV1,
	)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.shift64Imm8(runtimeTrustedX64RAXV1, 4, 7)
	x64.lea64(
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64R13V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RBXV1, runtimeTrustedX64RAXV1)
}

func appendRuntimeTrustedRequireIslandClaimedOrdinalV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
	validLabel string,
) {
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
	)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeVirginCursorOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jb(validLabel)
	emitter.jmp("fatal")
	emitter.label(validLabel)
}

func appendRuntimeTrustedValidateIslandRowIdentityV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
) {
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 4)
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeOwnerOrdinalOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 8)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 16)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64RDXV1, 5, 48)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RDXV1, emitter)
}

func appendRuntimeTrustedIncrementFreezeCounterV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
	offset int,
) {
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBPV1, offset)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	emitter.jb("fatal")
	x64.store64(runtimeTrustedX64RBPV1, offset, runtimeTrustedX64RAXV1)
}
