package ir

// HasReleaseAuthorityV1 reports whether an instruction carries release
// lifecycle authority: it destroys an owned value, or it names a release plan,
// an owner token or a leaf the release plan is keyed by. Scalar equivalence
// says nothing about these, so a translation that preserves every value can
// still have moved, dropped or re-pointed one of them.
func (instr IRInstr) HasReleaseAuthorityV1() bool {
	return instr.Kind.IsReleaseAuthorityKindV1() ||
		instr.HasOwnerToken || instr.HasConsumeOwnerToken ||
		instr.ReleaseKind != "" ||
		instr.ReleaseLeafPath != "" || instr.ReleaseLeafDescriptor != "" ||
		len(instr.IslandResultPlansV2) != 0 ||
		instr.ReleasePlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseProducePlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseTransferPlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseConsumePlan != (IRReleasePlanRefV1{})
}

// IsReleaseAuthorityKindV1 names the instruction kinds that destroy an owned
// value. They carry authority by their opcode alone, whether or not the
// canonical release plan annotated them.
func (kind IRInstrKind) IsReleaseAuthorityKindV1() bool {
	switch kind {
	case IRDropOwned, IRReleaseAllocation:
		return true
	default:
		return false
	}
}
