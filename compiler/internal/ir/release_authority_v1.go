package ir

// HasReleaseAuthorityV1 identifies lifecycle operations independently of their
// machine opcode. Scalar equivalence does not permit rewriting their authority.
func (instr IRInstr) HasReleaseAuthorityV1() bool {
	return instr.RawLoanGroupV1 != "" || instr.Kind.IsRawScalarAccessV1() ||
		instr.UsesCanonicalSRetV2 || instr.HasOwnerToken ||
		instr.HasConsumeOwnerToken || instr.ReleaseInstallSource != "" ||
		instr.ReleasePlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseProducePlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseTransferPlan != (IRReleasePlanRefV1{}) ||
		instr.ReleaseConsumePlan != (IRReleasePlanRefV1{}) || len(instr.ReleaseConsumePlans) != 0
}

func (kind IRInstrKind) IsRawScalarAccessV1() bool {
	switch kind {
	case IRRawLoadI32V1, IRRawStoreI32V1, IRRawLoadU8V1, IRRawStoreU8V1:
		return true
	default:
		return false
	}
}
