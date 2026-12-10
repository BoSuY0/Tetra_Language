package ir

// UsesOnlyExplicitLocals identifies instructions with no implicit access to
// private frame slots. Other instructions can keep all original local homes.
func UsesOnlyExplicitLocals(in *IRInstr, body *IRFunc) bool {
	if in.HasMemoryRawBounds || in.HasAsyncSuspendPoint || in.SurfaceTextIntrinsicV1 != nil ||
		in.HasReleaseAuthorityV1() || in.HasGuardedConsumeTransportV2 {
		return false
	}
	switch in.Kind {
	case IRLoadLocal, IRStoreLocal, IRConstI32, IRConstU32, IRConstI64,
		IRLabel, IRJmp, IRJmpIfZero, IRReturn, IRTrap, IRScalar,
		IRI64FromI32, IRI64FromU32,
		IRIndexLoadI32, IRIndexLoadU8, IRIndexLoadU16,
		IRIndexLoadI32Unchecked, IRIndexLoadU8Unchecked, IRIndexLoadU16Unchecked,
		IRIndexStoreI32, IRIndexStoreU8, IRIndexStoreU16:
		return true
	case IRCall:
		// Ordinary self-recursion passes only its explicit operands and results.
		return in.Name == body.Name && in.ArgSlots == body.ParamSlots &&
			in.RetSlots == body.ReturnSlots && in.CABI == nil
	default:
		_, ok := LegacyIntegerOperation(in.Kind)
		return ok
	}
}
