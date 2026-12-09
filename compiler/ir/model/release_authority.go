package ir

// HasReleaseAuthorityV1 reports whether an instruction carries release
// lifecycle authority: it destroys an owned value, or it names a release plan,
// an owner token or a leaf the release plan is keyed by. Scalar equivalence
// says nothing about these, so a translation that preserves every value can
// still have moved, dropped or re-pointed one of them.
//
// The receiver is a pointer because an instruction is large and callers ask
// this of every instruction of a function.
func (instr *IRInstr) HasReleaseAuthorityV1() bool {
	return instr.Kind.IsReleaseAuthorityKindV1() ||
		instr.HasOwnerToken || instr.HasConsumeOwnerToken ||
		instr.ReleaseKind != "" ||
		instr.ReleaseLeafPath != "" || instr.ReleaseLeafDescriptor != "" ||
		len(instr.IslandResultPlansV2) != 0 ||
		!instr.ReleasePlan.isZeroV1() ||
		!instr.ReleaseProducePlan.isZeroV1() ||
		!instr.ReleaseTransferPlan.isZeroV1() ||
		!instr.ReleaseConsumePlan.isZeroV1()
}

// isZeroV1 reports what a comparison with IRReleasePlanRefV1{} reports: no
// field is set. It reads nine lengths and a flag where the comparison calls
// out to compare nine strings. releasePlanRefShapeV1 stops the build when the
// type gets a field this does not read.
func (ref *IRReleasePlanRefV1) isZeroV1() bool {
	return len(ref.PlanID)|len(ref.PlanDigest)|len(ref.ActionID)|
		len(ref.ActionSource)|len(ref.Role)|len(ref.BindingID)|
		len(ref.BindingDigest)|len(ref.DescriptorID)|len(ref.DescriptorAction) == 0 &&
		!ref.EarlyReleaseSafe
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
