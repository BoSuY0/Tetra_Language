package trustedunits

const (
	runtimeTrustedFreezeExtentOuterIndexOffsetV1 = runtimeTrustedFreezeFreeCountOffsetV1
	runtimeTrustedFreezeExtentOuterBaseOffsetV1  = runtimeTrustedFreezeRetiredCountOffsetV1
	runtimeTrustedFreezeExtentOuterEndOffsetV1   = runtimeTrustedFreezeOwnerOrdinalOffsetV1
	runtimeTrustedFreezeExtentInnerIndexOffsetV1 = runtimeTrustedFreezeVirginCursorOffsetV1
	runtimeTrustedFreezeEvidencePointerOffsetV1  = runtimeTrustedFreezeIslandHeaderOffsetV1
)

// appendRuntimeTrustedValidatePlanExtentsV1 rejects aliasing teardown targets
// before PlanV5 is authenticated or made read-only. It also keeps every target
// disjoint from the lifecycle control, evidence, and Plan VMAs.
func appendRuntimeTrustedValidatePlanExtentsV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
) {
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 2)
	emitter.jb("plan_extent_fatal")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 4104)
	emitter.ja("plan_extent_fatal")

	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterIndexOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.label("plan_extent_outer")
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterIndexOffsetV1,
	)
	x64.load32(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.je("plan_extent_done")

	// r11 points at the outer PlanV5 row.
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64R10V1, 4, 7)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64R10V1)
	emitter.jb("plan_extent_fatal")
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1, 16)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R8V1, emitter)
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R11V1, 24)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R9V1, emitter)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64R8V1)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64R9V1)
	emitter.jb("plan_extent_fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterBaseOffsetV1,
		runtimeTrustedX64R8V1,
	)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterEndOffsetV1,
		runtimeTrustedX64RDXV1,
	)

	// The authority and mutable storage share one dedicated control page.
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeAuthorityPointerOffsetV1,
	)
	appendRuntimeTrustedValidateStaticPlanDisjointV1(
		x64,
		emitter,
		runtimeTrustedX64R9V1,
		4096,
		"plan_extent_control_overlap_check",
		"plan_extent_control_disjoint",
	)

	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEvidencePointerOffsetV1,
	)
	appendRuntimeTrustedValidateStaticPlanDisjointV1(
		x64,
		emitter,
		runtimeTrustedX64R9V1,
		4096,
		"plan_extent_evidence_overlap_check",
		"plan_extent_evidence_disjoint",
	)

	x64.mov64(runtimeTrustedX64R9V1, runtimeTrustedX64R13V1)
	appendRuntimeTrustedValidateStaticPlanDisjointV1(
		x64,
		emitter,
		runtimeTrustedX64R9V1,
		runtimeTrustedPlanPageExtentV1,
		"plan_extent_plan_overlap_check",
		"plan_extent_plan_disjoint",
	)

	// Compare the outer row with each later row. Equality at either boundary is
	// disjoint; strict intersection is fatal.
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterIndexOffsetV1,
	)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentInnerIndexOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.label("plan_extent_inner")
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentInnerIndexOffsetV1,
	)
	x64.load32(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeEntryCountOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.je("plan_extent_outer_next")
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64R10V1, 4, 7)
	x64.lea64(
		runtimeTrustedX64R11V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedPlanHeaderBytesV1,
	)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R11V1, runtimeTrustedX64R10V1)
	emitter.jb("plan_extent_fatal")
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R11V1, 16)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R9V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R9V1, emitter)
	x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 24)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RCXV1, emitter)
	x64.mov64(runtimeTrustedX64RDXV1, runtimeTrustedX64R9V1)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RCXV1)
	emitter.jb("plan_extent_fatal")
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterEndOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64R9V1)
	emitter.ja("plan_extent_pair_overlap_check")
	emitter.jmp("plan_extent_inner_next")
	emitter.label("plan_extent_pair_overlap_check")
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterBaseOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	emitter.jb("plan_extent_fatal")

	emitter.label("plan_extent_inner_next")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentInnerIndexOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	emitter.jb("plan_extent_fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentInnerIndexOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.jmp("plan_extent_inner")

	emitter.label("plan_extent_outer_next")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterIndexOffsetV1,
	)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	emitter.jb("plan_extent_fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterIndexOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.jmp("plan_extent_outer")

	emitter.label("plan_extent_fatal")
	emitter.jmp("fatal")
	emitter.label("plan_extent_done")
}

func appendRuntimeTrustedValidateStaticPlanDisjointV1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	emitter *runtimeTrustedGateEmitterV1,
	baseRegister int,
	extent int,
	overlapLabel string,
	disjointLabel string,
) {
	appendRuntimeTrustedRequireNonzeroV1(x64, baseRegister, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, baseRegister, emitter)
	x64.mov64(runtimeTrustedX64RDXV1, baseRegister)
	x64.add64Imm32(runtimeTrustedX64RDXV1, extent)
	emitter.jb("plan_extent_fatal")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterEndOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, baseRegister)
	emitter.ja(overlapLabel)
	emitter.jmp(disjointLabel)
	emitter.label(overlapLabel)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedFreezeExtentOuterBaseOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jb("plan_extent_fatal")
	emitter.label(disjointLabel)
}
