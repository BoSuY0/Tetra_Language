package model

// FunctionPrivacySummaryShare carries canonical privacy summaries from one build
// to the next for a fixed set of names; funcSigShare states what it keeps and
// why its answers are the ones CanonicalFunctionPrivacySummaryV1 returns. It is
// safe for concurrent use, and a nil share computes every request.
type FunctionPrivacySummaryShare struct {
	kept *funcSigShare[FunctionPrivacySummaryV1]
}

// NewFunctionPrivacySummaryShare returns an empty share for names.
func NewFunctionPrivacySummaryShare(names []string) *FunctionPrivacySummaryShare {
	return &FunctionPrivacySummaryShare{
		kept: newFuncSigShare[FunctionPrivacySummaryV1](names),
	}
}

// Kept returns how many signatures the share holds.
func (s *FunctionPrivacySummaryShare) Kept() int {
	if s == nil {
		return 0
	}
	return s.kept.keptCount()
}

// Canonical returns CanonicalFunctionPrivacySummaryV1(name, sig). The summary
// shares no storage with the share, so the caller may change it.
func (s *FunctionPrivacySummaryShare) Canonical(
	name string,
	sig FuncSig,
) (FunctionPrivacySummaryV1, error) {
	if s == nil {
		return CanonicalFunctionPrivacySummaryV1(name, sig)
	}
	slot := s.kept.slot(name)
	if entry := slot.find(&sig); entry != nil {
		return copyFunctionPrivacySummaryExactV1(entry.value), nil
	}
	summary, err := CanonicalFunctionPrivacySummaryV1(name, sig)
	if err != nil || slot == nil {
		return summary, err
	}
	slot.offer(newFuncSigShareEntry(sig, copyFunctionPrivacySummaryExactV1(summary)))
	return summary, nil
}

// copyFunctionPrivacySummaryExactV1 returns a copy of summary that shares no
// slice with it and is deeply equal to it. cloneFunctionPrivacySummaryV1 cannot
// serve here: it turns an empty slice into nil, which a JSON encoder writes as
// null instead of [].
func copyFunctionPrivacySummaryExactV1(summary FunctionPrivacySummaryV1) FunctionPrivacySummaryV1 {
	out := summary
	out.Parameters = copySliceExact(summary.Parameters)
	for i := range out.Parameters {
		out.Parameters[i] = copyPrivacyValueContractExactV1(out.Parameters[i])
	}
	out.Result = copyPrivacyValueContractExactV1(summary.Result)
	out.Throws = copyPrivacyValueContractExactV1(summary.Throws)
	out.ObservableEffects = copyPrivacyValueContractExactV1(summary.ObservableEffects)
	return out
}

func copyPrivacyValueContractExactV1(value PrivacyValueContractV1) PrivacyValueContractV1 {
	out := value
	out.Flags = copySliceExact(value.Flags)
	out.ParameterSources = copySliceExact(value.ParameterSources)
	return out
}

// copySliceExact copies a slice and keeps a nil slice nil and an empty one
// empty.
func copySliceExact[T any](values []T) []T {
	if values == nil {
		return nil
	}
	out := make([]T, len(values))
	copy(out, values)
	return out
}
